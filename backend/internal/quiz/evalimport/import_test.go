package evalimport

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"

	_ "github.com/go-sql-driver/mysql"

	"traceable-ai-quiz/migrations"
)

const testClass = "class-a"

func importDB(t *testing.T) (*Store, context.Context, *sql.DB) {
	t.Helper()
	dsn := os.Getenv("MYSQL_TEST_DSN")
	if dsn == "" {
		t.Skip("MYSQL_TEST_DSN 未设置，跳过评测集导入集成测试")
	}
	ctx := context.Background()
	db, err := sql.Open("mysql", dsn)
	if err != nil {
		t.Fatalf("连接测试数据库失败: %v", err)
	}
	t.Cleanup(func() { db.Close() })
	if _, err = db.ExecContext(ctx, `SET FOREIGN_KEY_CHECKS=0`); err != nil {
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
	if _, err = migrations.Apply(ctx, db); err != nil {
		t.Fatalf("迁移失败: %v", err)
	}
	for _, query := range []string{
		`INSERT INTO users(id,username,name,password_hash,role) VALUES('u-admin','admin1','管理员','x','admin')`,
		`INSERT INTO classrooms(id,name,owner_id,invite_code) VALUES('` + testClass + `','班级 A','u-admin','invite-a')`,
	} {
		if _, err = db.ExecContext(ctx, query); err != nil {
			t.Fatalf("初始化失败: %v", err)
		}
	}
	return NewStore(db), ctx, db
}

func validLine(id string) string {
	return fmt.Sprintf(`{"id":%q,"split":"development","task_kind":"qa","input":{"question":"问题"},"expected":{"answerable":true,"relevant_chunk_ids":["c1"]}}`, id)
}

func request(t *testing.T, raw string, version int) Request {
	t.Helper()
	return Request{
		ClassID: testClass, ActorID: "u-admin", DatasetKey: "quiz-qa",
		Version: version, Split: "development", RubricVersion: "rules-v1", Raw: []byte(raw),
	}
}

func countRows(t *testing.T, db *sql.DB, ctx context.Context, query string, args ...any) int {
	t.Helper()
	var got int
	if err := db.QueryRowContext(ctx, query, args...).Scan(&got); err != nil {
		t.Fatal(err)
	}
	return got
}

func TestImportWritesWholeBatch(t *testing.T) {
	store, ctx, db := importDB(t)
	raw := strings.Join([]string{validLine("qa-001"), validLine("qa-002")}, "\n") + "\n"
	result, rowErrors, err := store.Import(ctx, request(t, raw, 1))
	if err != nil {
		t.Fatalf("导入失败: %v", err)
	}
	if len(rowErrors) != 0 {
		t.Fatalf("不应有行级错误: %+v", rowErrors)
	}
	if result.CaseCount != 2 || result.Version != 1 || result.Replayed {
		t.Fatalf("结果不正确: %+v", result)
	}
	if countRows(t, db, ctx, `SELECT COUNT(*) FROM eval_cases WHERE dataset_id=?`, result.DatasetID) != 2 {
		t.Fatal("用例未全部写入")
	}
}

// 第 10 行非法时整批 0 写入。
func TestInvalidLineRollsBackWholeBatch(t *testing.T) {
	store, ctx, db := importDB(t)
	lines := []string{}
	for i := 1; i <= 12; i++ {
		if i == 10 {
			lines = append(lines, `{"id":"qa-010","task_kind":"qa"`)
			continue
		}
		lines = append(lines, validLine(fmt.Sprintf("qa-%03d", i)))
	}
	_, rowErrors, err := store.Import(ctx, request(t, strings.Join(lines, "\n")+"\n", 1))
	if !errors.Is(err, ErrInvalidBatch) {
		t.Fatalf("应判定整批非法，实际 %v", err)
	}
	if len(rowErrors) != 1 || rowErrors[0].Line != 10 || rowErrors[0].Code != CodeInvalidJSON {
		t.Fatalf("行级错误不正确: %+v", rowErrors)
	}
	if countRows(t, db, ctx, `SELECT COUNT(*) FROM eval_datasets`) != 0 {
		t.Fatal("非法批次不得写入数据集")
	}
	if countRows(t, db, ctx, `SELECT COUNT(*) FROM eval_cases`) != 0 {
		t.Fatal("非法批次不得写入任何用例")
	}
}

// 500 行可以通过，501 行整批拒绝。
func TestLineLimit(t *testing.T) {
	store, ctx, db := importDB(t)
	build := func(n int) string {
		lines := make([]string, 0, n)
		for i := 1; i <= n; i++ {
			lines = append(lines, validLine(fmt.Sprintf("qa-%04d", i)))
		}
		return strings.Join(lines, "\n") + "\n"
	}
	if _, _, err := store.Import(ctx, request(t, build(500), 1)); err != nil {
		t.Fatalf("500 行应可导入: %v", err)
	}
	if countRows(t, db, ctx, `SELECT COUNT(*) FROM eval_cases`) != 500 {
		t.Fatal("500 行应全部写入")
	}

	_, rowErrors, err := store.Import(ctx, request(t, build(501), 2))
	if !errors.Is(err, ErrInvalidBatch) {
		t.Fatalf("501 行应整批拒绝，实际 %v", err)
	}
	if len(rowErrors) != 1 || rowErrors[0].Code != CodeLineLimit || rowErrors[0].Line != 501 {
		t.Fatalf("应报第 501 行超限: %+v", rowErrors)
	}
	if countRows(t, db, ctx, `SELECT COUNT(*) FROM eval_datasets`) != 1 {
		t.Fatal("超限批次不得写入")
	}
}

func TestByteLimit(t *testing.T) {
	store, ctx, _ := importDB(t)
	huge := strings.Repeat("a", MaxBytes+1)
	if _, _, err := store.Import(ctx, request(t, huge, 1)); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("超过 5 MiB 应被拒绝，实际 %v", err)
	}
}

// 行级错误最多返回 100 条。
func TestRowErrorCap(t *testing.T) {
	store, ctx, _ := importDB(t)
	lines := make([]string, 0, 150)
	for i := 0; i < 150; i++ {
		lines = append(lines, `{"id":"x","task_kind":"bogus"}`)
	}
	_, rowErrors, err := store.Import(ctx, request(t, strings.Join(lines, "\n")+"\n", 1))
	if !errors.Is(err, ErrInvalidBatch) {
		t.Fatalf("应整批拒绝，实际 %v", err)
	}
	if len(rowErrors) != MaxRowErrors {
		t.Fatalf("行级错误应截断到 %d 条，实际 %d", MaxRowErrors, len(rowErrors))
	}
}

func TestDuplicateCaseIDRejected(t *testing.T) {
	store, ctx, _ := importDB(t)
	raw := validLine("dup") + "\n" + validLine("dup") + "\n"
	_, rowErrors, err := store.Import(ctx, request(t, raw, 1))
	if !errors.Is(err, ErrInvalidBatch) {
		t.Fatalf("重复 id 应整批拒绝，实际 %v", err)
	}
	if len(rowErrors) != 1 || rowErrors[0].Code != CodeDuplicateID || rowErrors[0].Line != 2 {
		t.Fatalf("行级错误不正确: %+v", rowErrors)
	}
}

func TestSplitMismatchRejected(t *testing.T) {
	store, ctx, _ := importDB(t)
	line := strings.Replace(validLine("qa-001"), `"development"`, `"holdout"`, 1)
	_, rowErrors, err := store.Import(ctx, request(t, line+"\n", 1))
	if !errors.Is(err, ErrInvalidBatch) {
		t.Fatalf("split 不符应整批拒绝，实际 %v", err)
	}
	if rowErrors[0].Code != CodeSplitMismatch {
		t.Fatalf("错误码 = %s", rowErrors[0].Code)
	}
}

// 同哈希重复导入是幂等的，不产生第二个数据集。
func TestImportIsIdempotent(t *testing.T) {
	store, ctx, db := importDB(t)
	raw := validLine("qa-001") + "\n"
	first, _, err := store.Import(ctx, request(t, raw, 1))
	if err != nil {
		t.Fatal(err)
	}
	second, _, err := store.Import(ctx, request(t, raw, 2))
	if err != nil {
		t.Fatalf("重复导入不应失败: %v", err)
	}
	if !second.Replayed || second.DatasetID != first.DatasetID {
		t.Fatalf("应命中幂等重放: %+v", second)
	}
	if countRows(t, db, ctx, `SELECT COUNT(*) FROM eval_datasets`) != 1 {
		t.Fatal("重复导入不得产生第二个数据集")
	}
}
