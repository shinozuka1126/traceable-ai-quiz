// Package migrations 执行 backend/migrations 下的只追加 SQL，并记录文件与逐语句结果。
//
// MySQL 的 DDL 会隐式提交，无法整体回滚。本执行器因此把每个语句的结果单独落库：
// 失败后重跑时，已执行的语句按对象定义核验后跳过，未执行的语句继续执行。
// 重复列/重复外键不会被无条件吞掉：只有对象定义与脚本期望一致时才视为已应用。
package migrations

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"embed"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"regexp"
	"sort"
	"strings"
	"time"
)

//go:embed *.sql
var files embed.FS

const lockName = "traceable-ai-quiz-migrations"

// Result 是一次 Apply 中单个迁移文件的结果。
type Result struct {
	Version string
	Applied int
	Skipped int
	Status  string // applied / unchanged
}

type statement struct {
	index int
	body  string
	hash  string
}

var (
	addColumnPattern   = regexp.MustCompile(`(?is)^ALTER\s+TABLE\s+([a-z0-9_]+)\s+ADD\s+COLUMN\s+([a-z0-9_]+)\s+(.+?);?$`)
	addFKPattern       = regexp.MustCompile(`(?is)^ALTER\s+TABLE\s+([a-z0-9_]+)\s+ADD\s+CONSTRAINT\s+([a-z0-9_]+)\s+FOREIGN\s+KEY\s*\(([^)]+)\)\s+REFERENCES\s+([a-z0-9_]+)\s*\(([^)]+)\)(?:\s+ON\s+DELETE\s+(CASCADE|SET\s+NULL|RESTRICT|NO\s+ACTION))?`)
	defaultPattern     = regexp.MustCompile(`(?is)\bDEFAULT\s+('(?:[^']|'')*'|[^\s]+)`)
	typePattern        = regexp.MustCompile(`(?is)^([a-z]+(?:\s*\([^)]*\))?(?:\s+unsigned)?)`)
	createTablePattern = regexp.MustCompile(`(?is)^CREATE\s+TABLE\s+IF\s+NOT\s+EXISTS\s+([a-z0-9_]+)`)
)

// Apply 在独占命名锁内执行全部未应用迁移。返回每个文件的本轮结果，便于入口记录。
func Apply(ctx context.Context, db *sql.DB) ([]Result, error) {
	conn, err := db.Conn(ctx)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	var locked sql.NullInt64
	if err = conn.QueryRowContext(ctx, `SELECT GET_LOCK(?, 30)`, lockName).Scan(&locked); err != nil {
		return nil, err
	}
	if !locked.Valid || locked.Int64 != 1 {
		return nil, errors.New("MIGRATION_LOCK_TIMEOUT: could not acquire migration lock within 30s")
	}
	defer conn.ExecContext(context.Background(), `SELECT RELEASE_LOCK(?)`, lockName)

	if _, err = conn.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS schema_migrations(
		version varchar(190) NOT NULL,
		sha256 char(64) NOT NULL,
		applied_at datetime(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
		PRIMARY KEY (version)
	) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci`); err != nil {
		return nil, err
	}
	if _, err = conn.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS schema_migration_statements(
		version varchar(190) NOT NULL,
		statement_index int NOT NULL,
		sha256 char(64) NOT NULL,
		status varchar(16) NOT NULL,
		applied_at datetime(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
		PRIMARY KEY (version, statement_index)
	) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci`); err != nil {
		return nil, err
	}

	names, err := fs.Glob(files, "*.sql")
	if err != nil {
		return nil, err
	}
	sort.Strings(names)
	results := make([]Result, 0, len(names))
	for _, name := range names {
		result, applyErr := applyFile(ctx, conn, name)
		if applyErr != nil {
			return results, applyErr
		}
		results = append(results, result)
	}
	return results, nil
}

// Verify 只读校验启动时所需的迁移是否全部应用且文件哈希一致，不执行任何 DDL。
// 独立迁移服务先写库，api/worker 启动时用本函数确认迁移阶段已经完成。
func Verify(ctx context.Context, db *sql.DB) error {
	names, err := fs.Glob(files, "*.sql")
	if err != nil {
		return err
	}
	sort.Strings(names)
	rows, err := db.QueryContext(ctx, `SELECT version, sha256 FROM schema_migrations`)
	if err != nil {
		return fmt.Errorf("MIGRATION_NOT_READY: %w", err)
	}
	defer rows.Close()
	recorded := map[string]string{}
	for rows.Next() {
		var version, hash string
		if err = rows.Scan(&version, &hash); err != nil {
			return err
		}
		recorded[version] = hash
	}
	if err = rows.Err(); err != nil {
		return err
	}
	for _, name := range names {
		body, readErr := files.ReadFile(name)
		if readErr != nil {
			return readErr
		}
		sum := sha256.Sum256(body)
		want := hex.EncodeToString(sum[:])
		got, ok := recorded[name]
		if !ok {
			return fmt.Errorf("MIGRATION_NOT_READY: %s has not been applied", name)
		}
		if got != want {
			return fmt.Errorf("MIGRATION_CHECKSUM_MISMATCH: %s recorded %s, file is %s", name, got, want)
		}
	}
	return nil
}

func applyFile(ctx context.Context, conn *sql.Conn, name string) (Result, error) {
	body, err := files.ReadFile(name)
	if err != nil {
		return Result{}, err
	}
	sum := sha256.Sum256(body)
	hash := hex.EncodeToString(sum[:])
	result := Result{Version: name, Status: "unchanged"}

	var recorded string
	err = conn.QueryRowContext(ctx, `SELECT sha256 FROM schema_migrations WHERE version=?`, name).Scan(&recorded)
	switch {
	case err == nil:
		if recorded != hash {
			return result, fmt.Errorf("MIGRATION_CHECKSUM_MISMATCH: %s recorded %s, file is %s; applied migrations are append-only", name, recorded, hash)
		}
		if err = verifyKnown(ctx, conn, name); err != nil {
			return result, err
		}
		return result, nil
	case !errors.Is(err, sql.ErrNoRows):
		return result, err
	}

	statements := splitStatements(string(body))
	for i, raw := range statements {
		stmt := statement{index: i + 1, body: raw, hash: hashText(raw)}
		var recordedHash string
		err = conn.QueryRowContext(ctx, `SELECT sha256 FROM schema_migration_statements WHERE version=? AND statement_index=?`, name, stmt.index).Scan(&recordedHash)
		switch {
		case err == nil:
			if recordedHash != stmt.hash {
				return result, fmt.Errorf("MIGRATION_STATEMENT_MISMATCH: %s statement %d changed after it was applied", name, stmt.index)
			}
			applied, verifyErr := statementApplied(ctx, conn, stmt)
			if verifyErr != nil {
				return result, verifyErr
			}
			if applied {
				result.Skipped++
				continue
			}
			// 记录存在但对象已被删除：这是受控恢复场景，重新执行该语句。
		case !errors.Is(err, sql.ErrNoRows):
			return result, err
		}
		skipped, execErr := executeStatement(ctx, conn, stmt)
		if execErr != nil {
			return result, fmt.Errorf("MIGRATION_FAILED: %s statement %d: %w", name, stmt.index, execErr)
		}
		if _, err = conn.ExecContext(ctx, `INSERT INTO schema_migration_statements(version,statement_index,sha256,status) VALUES(?,?,?,?)`,
			name, stmt.index, stmt.hash, "applied"); err != nil {
			return result, err
		}
		if skipped {
			result.Skipped++
		} else {
			result.Applied++
		}
	}
	if _, err = conn.ExecContext(ctx, `INSERT INTO schema_migrations(version,sha256) VALUES(?,?)`, name, hash); err != nil {
		return result, err
	}
	if err = verifyKnown(ctx, conn, name); err != nil {
		return result, err
	}
	result.Status = "applied"
	return result, nil
}

// executeStatement 在真正执行前核验可能已存在的对象，避免把“已存在但定义不同”当成成功。
func executeStatement(ctx context.Context, conn *sql.Conn, stmt statement) (bool, error) {
	normalized := strings.TrimSpace(stmt.body)
	if match := addColumnPattern.FindStringSubmatch(normalized); match != nil {
		table, column, definition := match[1], match[2], match[3]
		exists, err := columnExists(ctx, conn, table, column)
		if err != nil {
			return false, err
		}
		if exists {
			if err = verifyColumnDefinition(ctx, conn, table, column, definition); err != nil {
				return false, err
			}
			return true, nil
		}
	}
	if match := addFKPattern.FindStringSubmatch(normalized); match != nil {
		table, constraint := match[1], match[2]
		exists, err := foreignKeyExists(ctx, conn, table, constraint)
		if err != nil {
			return false, err
		}
		if exists {
			if err = verifyForeignKey(ctx, conn, table, constraint, match[3], match[4], match[5], match[6]); err != nil {
				return false, err
			}
			return true, nil
		}
	}
	_, err := conn.ExecContext(ctx, normalized)
	return false, err
}

func statementApplied(ctx context.Context, conn *sql.Conn, stmt statement) (bool, error) {
	normalized := strings.TrimSpace(stmt.body)
	if match := createTablePattern.FindStringSubmatch(normalized); match != nil {
		var count int
		if err := conn.QueryRowContext(ctx, `SELECT COUNT(*) FROM information_schema.TABLES WHERE TABLE_SCHEMA=DATABASE() AND TABLE_NAME=?`, match[1]).Scan(&count); err != nil {
			return false, err
		}
		return count > 0, nil
	}
	if match := addColumnPattern.FindStringSubmatch(normalized); match != nil {
		exists, err := columnExists(ctx, conn, match[1], match[2])
		if err != nil || !exists {
			return false, err
		}
		return true, verifyColumnDefinition(ctx, conn, match[1], match[2], match[3])
	}
	if match := addFKPattern.FindStringSubmatch(normalized); match != nil {
		exists, err := foreignKeyExists(ctx, conn, match[1], match[2])
		if err != nil || !exists {
			return false, err
		}
		return true, verifyForeignKey(ctx, conn, match[1], match[2], match[3], match[4], match[5], match[6])
	}
	return true, nil
}

func columnExists(ctx context.Context, conn *sql.Conn, table, column string) (bool, error) {
	var count int
	err := conn.QueryRowContext(ctx, `SELECT COUNT(*) FROM information_schema.COLUMNS WHERE TABLE_SCHEMA=DATABASE() AND TABLE_NAME=? AND COLUMN_NAME=?`, table, column).Scan(&count)
	return count > 0, err
}

func verifyColumnDefinition(ctx context.Context, conn *sql.Conn, table, column, definition string) error {
	var columnType, nullable, extra string
	var defaultValue sql.NullString
	err := conn.QueryRowContext(ctx, `SELECT LOWER(COLUMN_TYPE), IS_NULLABLE, COLUMN_DEFAULT, LOWER(EXTRA)
		FROM information_schema.COLUMNS WHERE TABLE_SCHEMA=DATABASE() AND TABLE_NAME=? AND COLUMN_NAME=?`, table, column).
		Scan(&columnType, &nullable, &defaultValue, &extra)
	if err != nil {
		return fmt.Errorf("MIGRATION_SCHEMA_MISMATCH: cannot inspect %s.%s: %w", table, column, err)
	}
	expectedType := ""
	if match := typePattern.FindStringSubmatch(strings.TrimSpace(definition)); match != nil {
		expectedType = strings.ToLower(strings.Join(strings.Fields(match[1]), " "))
	}
	if expectedType != "" && columnType != expectedType {
		return fmt.Errorf("MIGRATION_SCHEMA_MISMATCH: %s.%s type is %q, script expects %q", table, column, columnType, expectedType)
	}
	expectedNullable := "YES"
	if regexp.MustCompile(`(?i)\bNOT\s+NULL\b`).MatchString(definition) {
		expectedNullable = "NO"
	}
	if nullable != expectedNullable {
		return fmt.Errorf("MIGRATION_SCHEMA_MISMATCH: %s.%s nullable is %q, script expects %q", table, column, nullable, expectedNullable)
	}
	expectedDefault := ""
	expectsDefault := false
	if match := defaultPattern.FindStringSubmatch(definition); match != nil {
		expectsDefault = true
		expectedDefault = strings.Trim(match[1], "'")
		expectedDefault = strings.ReplaceAll(expectedDefault, "''", "'")
	}
	if expectsDefault {
		if !defaultValue.Valid || defaultValue.String != expectedDefault {
			return fmt.Errorf("MIGRATION_SCHEMA_MISMATCH: %s.%s default is %v, script expects %q", table, column, defaultValue, expectedDefault)
		}
	}
	return nil
}

func foreignKeyExists(ctx context.Context, conn *sql.Conn, table, constraint string) (bool, error) {
	var count int
	err := conn.QueryRowContext(ctx, `SELECT COUNT(*) FROM information_schema.TABLE_CONSTRAINTS
		WHERE CONSTRAINT_SCHEMA=DATABASE() AND TABLE_NAME=? AND CONSTRAINT_NAME=? AND CONSTRAINT_TYPE='FOREIGN KEY'`, table, constraint).Scan(&count)
	return count > 0, err
}

func verifyForeignKey(ctx context.Context, conn *sql.Conn, table, constraint, columns, refTable, refColumns, deleteRule string) error {
	rows, err := conn.QueryContext(ctx, `SELECT k.COLUMN_NAME, k.REFERENCED_TABLE_NAME, k.REFERENCED_COLUMN_NAME, UPPER(r.DELETE_RULE)
		FROM information_schema.KEY_COLUMN_USAGE k
		JOIN information_schema.REFERENTIAL_CONSTRAINTS r
		  ON r.CONSTRAINT_SCHEMA=k.CONSTRAINT_SCHEMA AND r.CONSTRAINT_NAME=k.CONSTRAINT_NAME AND r.TABLE_NAME=k.TABLE_NAME
		WHERE k.CONSTRAINT_SCHEMA=DATABASE() AND k.TABLE_NAME=? AND k.CONSTRAINT_NAME=?
		ORDER BY k.ORDINAL_POSITION`, table, constraint)
	if err != nil {
		return err
	}
	defer rows.Close()
	var gotCols, gotRefTables, gotRefCols []string
	gotDelete := ""
	for rows.Next() {
		var column, refTable, refColumn, rule string
		if err = rows.Scan(&column, &refTable, &refColumn, &rule); err != nil {
			return err
		}
		gotCols = append(gotCols, column)
		gotRefTables = append(gotRefTables, refTable)
		gotRefCols = append(gotRefCols, refColumn)
		gotDelete = rule
	}
	if err = rows.Err(); err != nil {
		return err
	}
	wantCols := splitList(columns)
	wantRefCols := splitList(refColumns)
	wantDelete := strings.ToUpper(strings.Join(strings.Fields(deleteRule), " "))
	if wantDelete == "" {
		wantDelete = "NO ACTION"
	}
	if strings.Join(gotCols, ",") != strings.Join(wantCols, ",") ||
		len(gotRefTables) == 0 || !strings.EqualFold(gotRefTables[0], refTable) ||
		strings.Join(gotRefCols, ",") != strings.Join(wantRefCols, ",") ||
		gotDelete != wantDelete {
		return fmt.Errorf("MIGRATION_SCHEMA_MISMATCH: foreign key %s.%s is (%s)->%s(%s) ON DELETE %s, script expects (%s)->%s(%s) ON DELETE %s",
			table, constraint, strings.Join(gotCols, ","), strings.Join(gotRefTables, ","), strings.Join(gotRefCols, ","), gotDelete,
			strings.Join(wantCols, ","), refTable, strings.Join(wantRefCols, ","), wantDelete)
	}
	return nil
}

func splitList(raw string) []string {
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		if trimmed := strings.TrimSpace(part); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}

// verifyKnown 复核关键对象，覆盖“文件已记录但对象被改动”的漂移。
func verifyKnown(ctx context.Context, conn *sql.Conn, name string) error {
	switch name {
	case "000_base.sql":
		return requireTables(ctx, conn, "users", "sessions", "classrooms", "memberships", "handouts")
	case "001_knowledge.sql":
		if err := requireTables(ctx, conn, "knowledge_profiles", "knowledge_documents", "knowledge_generations", "knowledge_chunks", "knowledge_jobs"); err != nil {
			return err
		}
		var indexType string
		err := conn.QueryRowContext(ctx, `SELECT LOWER(INDEX_TYPE) FROM information_schema.STATISTICS
			WHERE TABLE_SCHEMA=DATABASE() AND TABLE_NAME='knowledge_chunks' AND INDEX_NAME='knowledge_chunks_content_ft' LIMIT 1`).Scan(&indexType)
		if errors.Is(err, sql.ErrNoRows) {
			return errors.New("MIGRATION_SCHEMA_MISMATCH: knowledge_chunks_content_ft index is missing")
		}
		if err != nil {
			return err
		}
		if indexType != "fulltext" {
			return fmt.Errorf("MIGRATION_SCHEMA_MISMATCH: knowledge_chunks_content_ft is %s, expected fulltext", indexType)
		}
		return verifyForeignKey(ctx, conn, "knowledge_documents", "knowledge_active_generation_fk", "active_generation_id", "knowledge_generations", "id", "SET NULL")
	case "002_chunk_note.sql":
		if err := verifyColumnDefinition(ctx, conn, "knowledge_generations", "requested_strategy", "varchar(32) NOT NULL DEFAULT 'window'"); err != nil {
			return err
		}
		return verifyColumnDefinition(ctx, conn, "knowledge_generations", "chunk_note", "varchar(160) NOT NULL DEFAULT ''")
	case "003_prompt_skills_and_sessions.sql":
		return requireTables(ctx, conn, "prompts", "chat_sessions", "chat_messages")
	case "004_quiz_core.sql":
		if err := requireTables(ctx, conn,
			"question_papers", "generation_runs", "generation_slots", "generation_attempts",
			"question_items", "question_sources", "question_checks", "question_reviews", "question_paper_items"); err != nil {
			return err
		}
		// 组合外键是跨班隔离的唯一结构化保障，单独复核一条以拦截列顺序或引用目标被改动。
		if err := verifyForeignKey(ctx, conn, "question_sources", "question_sources_item_fk", "item_id,class_id", "question_items", "id,class_id", "CASCADE"); err != nil {
			return err
		}
		return verifyForeignKey(ctx, conn, "question_paper_items", "question_paper_items_paper_fk", "paper_id,class_id", "question_papers", "id,class_id", "CASCADE")
	case "008_practice_submissions.sql":
		return requireTables(ctx, conn, "practice_submissions")
	case "007_replacement_previews.sql":
		return requireTables(ctx, conn, "question_replacement_previews")
	case "005_quiz_jobs_eval_audit.sql":
		if err := requireTables(ctx, conn,
			"quiz_prompt_versions", "quiz_jobs", "request_idempotency",
			"eval_datasets", "eval_cases", "eval_runs", "eval_results",
			"eval_annotations", "eval_baselines", "audit_events"); err != nil {
			return err
		}
		return verifyForeignKey(ctx, conn, "eval_results", "eval_results_run_fk", "eval_run_id,class_id", "eval_runs", "id,class_id", "CASCADE")
	}
	return nil
}

func requireTables(ctx context.Context, conn *sql.Conn, tables ...string) error {
	for _, table := range tables {
		var count int
		if err := conn.QueryRowContext(ctx, `SELECT COUNT(*) FROM information_schema.TABLES WHERE TABLE_SCHEMA=DATABASE() AND TABLE_NAME=?`, table).Scan(&count); err != nil {
			return err
		}
		if count == 0 {
			return fmt.Errorf("MIGRATION_SCHEMA_MISMATCH: table %s is missing", table)
		}
	}
	return nil
}

// splitStatements 按行尾分号切分脚本。迁移文件由本仓库维护，不含分号字面量。
func splitStatements(script string) []string {
	out := []string{}
	var builder strings.Builder
	for _, line := range strings.Split(script, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "--") {
			continue
		}
		builder.WriteString(line)
		builder.WriteByte('\n')
		if strings.HasSuffix(trimmed, ";") {
			statement := strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(builder.String()), ";"))
			if statement != "" {
				out = append(out, statement)
			}
			builder.Reset()
		}
	}
	if rest := strings.TrimSpace(builder.String()); rest != "" {
		out = append(out, rest)
	}
	return out
}

func hashText(text string) string {
	sum := sha256.Sum256([]byte(strings.TrimSpace(text)))
	return hex.EncodeToString(sum[:])
}

// CheckServerVariables 校验 ngram 与字符集，两者都是 MySQL 启动参数；
// 不满足时拒绝写入知识库索引，而不是在运行期产生不可重建的切片。
func CheckServerVariables(ctx context.Context, db *sql.DB) error {
	var ngram int
	if err := db.QueryRowContext(ctx, `SELECT @@ngram_token_size`).Scan(&ngram); err != nil {
		return err
	}
	if ngram != 2 {
		return fmt.Errorf("ngram_token_size must be 2, got %d", ngram)
	}
	var charset string
	if err := db.QueryRowContext(ctx, `SELECT @@character_set_server`).Scan(&charset); err != nil {
		return err
	}
	if charset != "utf8mb4" {
		return fmt.Errorf("character_set_server must be utf8mb4, got %s", charset)
	}
	return nil
}

// AppliedAt 仅供调用方记录日志时间。
func AppliedAt() time.Time { return time.Now().UTC() }
