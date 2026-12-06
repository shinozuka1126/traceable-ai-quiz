package evalbaseline

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"os"
	"testing"
	"time"

	_ "github.com/go-sql-driver/mysql"

	"traceable-ai-quiz/migrations"
)

const testClass = "class-a"

func baselineDB(t *testing.T) (*Store, context.Context, *sql.DB) {
	t.Helper()
	dsn := os.Getenv("MYSQL_TEST_DSN")
	if dsn == "" {
		t.Skip("MYSQL_TEST_DSN 未设置，跳过基线冻结集成测试")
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

	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := db.ExecContext(ctx, query, args...); err != nil {
			t.Fatalf("执行失败: %v\nSQL: %s", err, query)
		}
	}
	exec(`INSERT INTO users(id,username,name,password_hash,role) VALUES('u-a','a','A','x','teacher')`)
	exec(`INSERT INTO classrooms(id,name,owner_id,invite_code) VALUES(?,?,?,?)`, testClass, "班级 A", "u-a", "invite-a")
	exec(`INSERT INTO eval_datasets(id,class_id,version,split,manifest_hash,source_versions_json,rubric_version)
		VALUES('ds@v1',?,1,'development','hash-ds','{}','rules-v1')`, testClass)
	exec(`INSERT INTO eval_runs(id,class_id,dataset_id,config_json,config_hash,status)
		VALUES('run-1',?,'ds@v1','{}','cfg','completed')`, testClass)
	return NewStore(db), ctx, db
}

func freezeInput(done int) FreezeInput {
	return FreezeInput{
		ClassID: testClass, SourceEvalRunID: "run-1", DatasetHash: "hash-ds",
		Thresholds:      json.RawMessage(`{"answerable_precision":0.9}`),
		AnnotationsDone: done, AnnotationsNeed: 30,
		Approvals: []Approval{{ActorID: "u-a", ApprovedAt: time.Date(2026, 12, 5, 0, 0, 0, 0, time.UTC), Note: "首次基线"}},
	}
}

// 标注不足时不能冻结。
func TestFreezeRequiresFullAnnotations(t *testing.T) {
	store, ctx, db := baselineDB(t)
	if _, err := store.Freeze(ctx, freezeInput(12)); !errors.Is(err, ErrNotEnoughAnnotations) {
		t.Fatalf("标注不足应被拒绝，实际 %v", err)
	}
	var count int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM eval_baselines`).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatal("拒绝时不得写入基线")
	}
}

func TestFreezeRequiresApproval(t *testing.T) {
	store, ctx, _ := baselineDB(t)
	input := freezeInput(30)
	input.Approvals = nil
	if _, err := store.Freeze(ctx, input); !errors.Is(err, ErrApprovalRequired) {
		t.Fatalf("缺少审批应被拒绝，实际 %v", err)
	}
}

// 重新冻结产生新版本，旧版本原样保留（不静默覆盖）。
func TestFreezeAppendsVersions(t *testing.T) {
	store, ctx, db := baselineDB(t)
	first, err := store.Freeze(ctx, freezeInput(30))
	if err != nil {
		t.Fatalf("首次冻结失败: %v", err)
	}
	if first.Version != 1 {
		t.Fatalf("首次版本应为 1，实际 %d", first.Version)
	}

	secondInput := freezeInput(45)
	secondInput.Thresholds = json.RawMessage(`{"answerable_precision":0.95}`)
	second, err := store.Freeze(ctx, secondInput)
	if err != nil {
		t.Fatalf("再次冻结失败: %v", err)
	}
	if second.Version != 2 || second.ID == first.ID {
		t.Fatalf("应产生新版本: %+v", second)
	}

	// 旧版本仍在且内容未变。
	var thresholds string
	if err := db.QueryRowContext(ctx, `SELECT thresholds_json FROM eval_baselines WHERE id=?`, first.ID).Scan(&thresholds); err != nil {
		t.Fatal(err)
	}
	if thresholds != `{"answerable_precision": 0.9}` && thresholds != `{"answerable_precision":0.9}` {
		t.Fatalf("旧版本阈值被改写: %s", thresholds)
	}
	var count int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM eval_baselines`).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 2 {
		t.Fatalf("应保留两个版本，实际 %d", count)
	}

	current, err := store.Current(ctx, testClass)
	if err != nil {
		t.Fatal(err)
	}
	if current.Version != 2 {
		t.Fatalf("当前应为版本 2，实际 %d", current.Version)
	}
	if len(current.Approvals) != 1 || current.Approvals[0].ActorID != "u-a" {
		t.Fatalf("审批记录不完整: %+v", current.Approvals)
	}
}

func TestFreezeRejectsUnknownRun(t *testing.T) {
	store, ctx, _ := baselineDB(t)
	input := freezeInput(30)
	input.SourceEvalRunID = "run-missing"
	if _, err := store.Freeze(ctx, input); !errors.Is(err, ErrNoRun) {
		t.Fatalf("未知运行应被拒绝，实际 %v", err)
	}
}

func TestCurrentWithoutBaseline(t *testing.T) {
	store, ctx, _ := baselineDB(t)
	if _, err := store.Current(ctx, testClass); !errors.Is(err, ErrNoBaseline) {
		t.Fatalf("没有基线时应返回 ErrNoBaseline，实际 %v", err)
	}
}
