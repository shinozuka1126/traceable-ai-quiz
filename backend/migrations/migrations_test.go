package migrations

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	_ "github.com/go-sql-driver/mysql"
)

// 这些测试只操作 MYSQL_MIGRATION_TEST_DSN 指向的隔离数据库；未设置时跳过。
func migrationDB(t *testing.T) (*sql.DB, context.Context) {
	t.Helper()
	dsn := os.Getenv("MYSQL_MIGRATION_TEST_DSN")
	if dsn == "" {
		t.Skip("MYSQL_MIGRATION_TEST_DSN 未设置，跳过真实 MySQL 迁移测试")
	}
	db, err := sql.Open("mysql", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	resetSchema(t, db)
	return db, context.Background()
}

func resetSchema(t *testing.T, db *sql.DB) {
	t.Helper()
	ctx := context.Background()
	if _, err := db.ExecContext(ctx, `SET FOREIGN_KEY_CHECKS=0`); err != nil {
		t.Fatal(err)
	}
	rows, err := db.QueryContext(ctx, `SELECT TABLE_NAME FROM information_schema.TABLES WHERE TABLE_SCHEMA=DATABASE()`)
	if err != nil {
		t.Fatal(err)
	}
	var tables []string
	for rows.Next() {
		var name string
		if err = rows.Scan(&name); err != nil {
			t.Fatal(err)
		}
		tables = append(tables, name)
	}
	rows.Close()
	for _, table := range tables {
		if _, err = db.ExecContext(ctx, "DROP TABLE IF EXISTS `"+table+"`"); err != nil {
			t.Fatal(err)
		}
	}
	if _, err = db.ExecContext(ctx, `SET FOREIGN_KEY_CHECKS=1`); err != nil {
		t.Fatal(err)
	}
}

func apply(t *testing.T, db *sql.DB, ctx context.Context) []Result {
	t.Helper()
	results, err := Apply(ctx, db)
	if err != nil {
		t.Fatalf("迁移失败: %v", err)
	}
	return results
}

// expectedMigrationCount 从包内实际 SQL 文件数推导期望值，新增迁移时无需再改测试。
func expectedMigrationCount(t *testing.T) int {
	t.Helper()
	names, err := filepath.Glob("*.sql")
	if err != nil {
		t.Fatal(err)
	}
	if len(names) == 0 {
		t.Fatal("未找到任何迁移文件")
	}
	return len(names)
}

func TestEmptyDatabaseRepeatAndConcurrentApply(t *testing.T) {
	db, ctx := migrationDB(t)
	want := expectedMigrationCount(t)
	results := apply(t, db, ctx)
	if len(results) != want {
		t.Fatalf("应执行 %d 个迁移文件，实际 %d", want, len(results))
	}
	for _, result := range results {
		if result.Status != "applied" {
			t.Fatalf("%s 首次执行状态应为 applied，实际 %s", result.Version, result.Status)
		}
	}
	// 重复执行：全部 unchanged，且不重复写入。
	second := apply(t, db, ctx)
	for _, result := range second {
		if result.Status != "unchanged" {
			t.Fatalf("%s 重复执行状态应为 unchanged，实际 %s", result.Version, result.Status)
		}
	}
	var count int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM schema_migrations`).Scan(&count); err != nil || count != want {
		t.Fatalf("schema_migrations 应为 %d 行，实际 %d (%v)", want, count, err)
	}
	// 并发执行：GET_LOCK 串行化，二者都成功。
	resetSchema(t, db)
	var wg sync.WaitGroup
	errs := make([]error, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func(index int) {
			defer wg.Done()
			_, errs[index] = Apply(ctx, db)
		}(i)
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("并发执行 %d 失败: %v", i, err)
		}
	}
}

func TestChunkNotePartialRecoveryAndDefinitionGuard(t *testing.T) {
	db, ctx := migrationDB(t)
	apply(t, db, ctx)
	// 模拟 002 第一条列已执行并记录，第二条列未执行；迁移文件本身未记录。
	if _, err := db.ExecContext(ctx, `ALTER TABLE knowledge_generations DROP COLUMN chunk_note`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `DELETE FROM schema_migration_statements WHERE version='002_chunk_note.sql' AND statement_index=2`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `DELETE FROM schema_migrations WHERE version='002_chunk_note.sql'`); err != nil {
		t.Fatal(err)
	}
	results := apply(t, db, ctx)
	for _, result := range results {
		if result.Version == "002_chunk_note.sql" {
			if result.Applied != 1 || result.Skipped != 1 {
				t.Fatalf("002 恢复应跳过 1 条、执行 1 条，实际 applied=%d skipped=%d", result.Applied, result.Skipped)
			}
		}
	}
	for _, column := range []string{"requested_strategy", "chunk_note"} {
		var count int
		if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM information_schema.COLUMNS WHERE TABLE_SCHEMA=DATABASE() AND TABLE_NAME='knowledge_generations' AND COLUMN_NAME=?`, column).Scan(&count); err != nil || count != 1 {
			t.Fatalf("列 %s 应存在，count=%d err=%v", column, count, err)
		}
	}

	// 漂移：列定义被改成不同长度，去掉迁移记录后必须失败关闭。
	if _, err := db.ExecContext(ctx, `ALTER TABLE knowledge_generations MODIFY COLUMN requested_strategy varchar(64) NOT NULL DEFAULT 'window'`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `DELETE FROM schema_migration_statements WHERE version='002_chunk_note.sql'`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `DELETE FROM schema_migrations WHERE version='002_chunk_note.sql'`); err != nil {
		t.Fatal(err)
	}
	if _, err := Apply(ctx, db); err == nil || !strings.Contains(err.Error(), "MIGRATION_SCHEMA_MISMATCH") {
		t.Fatalf("列定义漂移必须失败并报 MIGRATION_SCHEMA_MISMATCH，实际 %v", err)
	}
}

func TestForeignKeyRecoveryAndNgramGuard(t *testing.T) {
	db, ctx := migrationDB(t)
	apply(t, db, ctx)
	// 删除外键并重放 001：重复外键名不应被无条件吞掉，应核验后重建。
	if _, err := db.ExecContext(ctx, `ALTER TABLE knowledge_documents DROP FOREIGN KEY knowledge_active_generation_fk`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `DELETE FROM schema_migration_statements WHERE version='001_knowledge.sql'`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `DELETE FROM schema_migrations WHERE version='001_knowledge.sql'`); err != nil {
		t.Fatal(err)
	}
	apply(t, db, ctx)
	var count int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM information_schema.TABLE_CONSTRAINTS WHERE CONSTRAINT_SCHEMA=DATABASE() AND TABLE_NAME='knowledge_documents' AND CONSTRAINT_NAME='knowledge_active_generation_fk' AND CONSTRAINT_TYPE='FOREIGN KEY'`).Scan(&count); err != nil || count != 1 {
		t.Fatalf("外键应恢复，count=%d err=%v", count, err)
	}

	ngramDSN := os.Getenv("MYSQL_TEST_DSN_NGRAM3")
	if ngramDSN == "" {
		t.Log("MYSQL_TEST_DSN_NGRAM3 未设置，跳过 ngram 守卫")
		return
	}
	ngramDB, err := sql.Open("mysql", ngramDSN)
	if err != nil {
		t.Fatal(err)
	}
	defer ngramDB.Close()
	if err = CheckServerVariables(ctx, ngramDB); err == nil || !strings.Contains(err.Error(), "ngram_token_size") {
		t.Fatalf("ngram_token_size=3 应被拒绝，实际 %v", err)
	}
}

func TestAppliedFileIsAppendOnly(t *testing.T) {
	db, ctx := migrationDB(t)
	apply(t, db, ctx)
	if _, err := db.ExecContext(ctx, `UPDATE schema_migrations SET sha256=REPEAT('0',64) WHERE version='000_base.sql'`); err != nil {
		t.Fatal(err)
	}
	_, err := Apply(ctx, db)
	if err == nil || !strings.Contains(err.Error(), "MIGRATION_CHECKSUM_MISMATCH") {
		t.Fatalf("已应用文件哈希变化必须失败，实际 %v", err)
	}
}

func TestVerifyReflectsAppliedMigrations(t *testing.T) {
	db, ctx := migrationDB(t)
	if err := Verify(ctx, db); err == nil {
		t.Fatal("空库不应通过迁移就绪校验")
	}
	apply(t, db, ctx)
	if err := Verify(ctx, db); err != nil {
		t.Fatalf("迁移全部应用后应通过校验: %v", err)
	}
	if _, err := db.ExecContext(ctx, `DELETE FROM schema_migrations WHERE version='002_chunk_note.sql'`); err != nil {
		t.Fatal(err)
	}
	if err := Verify(ctx, db); err == nil {
		t.Fatal("缺少已应用迁移时不应通过校验")
	}
}
