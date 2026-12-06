package plan

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"os"
	"reflect"
	"testing"

	_ "github.com/go-sql-driver/mysql"

	"traceable-ai-quiz/migrations"
)

// 题位计划必须用真实 MySQL 验证：事务、唯一键与跨班隔离无法用假实现覆盖。
func planDB(t *testing.T) (*Store, context.Context) {
	t.Helper()
	dsn := os.Getenv("MYSQL_TEST_DSN")
	if dsn == "" {
		t.Skip("MYSQL_TEST_DSN 未设置，跳过题位计划集成测试")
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
		`INSERT INTO users(id,username,name,password_hash,role) VALUES('u1','teacher1','教师','x','teacher')`,
		`INSERT INTO classrooms(id,name,owner_id,invite_code) VALUES('class-a','班级 A','u1','invite-a')`,
		`INSERT INTO classrooms(id,name,owner_id,invite_code) VALUES('class-b','班级 B','u1','invite-b')`,
	} {
		if _, err = db.ExecContext(ctx, query); err != nil {
			t.Fatalf("初始化失败: %v", err)
		}
	}
	return NewStore(db), ctx
}

func sampleInput(classID string) (CreateInput, []Slot) {
	slots, _ := Expand(Quotas{
		QuestionCount:    4,
		TypeCounts:       map[string]int{"single_choice": 2, "true_false": 1, "fill_blank": 1},
		DifficultyCounts: map[string]int{"easy": 2, "medium": 1, "hard": 1},
	})
	parameters, _ := json.Marshal(map[string]any{
		"title":             "第一讲巩固练习",
		"question_count":    4,
		"type_counts":       map[string]int{"single_choice": 2, "true_false": 1, "fill_blank": 1},
		"difficulty_counts": map[string]int{"easy": 2, "medium": 1, "hard": 1},
	})
	snapshot, _ := json.Marshal([]map[string]any{
		{"handout_id": "h1", "scope": map[string]any{"kind": "pdf_page", "start": 1, "end": 3}},
	})
	return CreateInput{
		ClassID:            classID,
		CreatedBy:          "u1",
		Title:              "第一讲巩固练习",
		QuestionCount:      4,
		ParametersJSON:     parameters,
		SourceSnapshotJSON: snapshot,
		PromptVersion:      "prompt-v1",
		ModelConfigVersion: "model-v1",
		Slots:              slots,
	}, slots
}

func TestCreateRunPersistsSlotPlan(t *testing.T) {
	store, ctx := planDB(t)
	input, slots := sampleInput("class-a")
	run, err := store.CreateRun(ctx, input)
	if err != nil {
		t.Fatalf("创建任务失败: %v", err)
	}
	if run.ID == "" || run.PaperID == "" {
		t.Fatal("任务与题卷标识不能为空")
	}
	if run.Status != "queued" || run.RequestedCount != 4 {
		t.Fatalf("初始状态不正确: %+v", run)
	}

	loaded, err := store.LoadRun(ctx, "class-a", run.ID)
	if err != nil {
		t.Fatalf("读取任务失败: %v", err)
	}
	if len(loaded.Slots) != 4 {
		t.Fatalf("应有 4 个题位，实际 %d", len(loaded.Slots))
	}
	if !equalSlots(loaded.Slots, slots) {
		t.Fatalf("持久化的题位与计划不一致: %+v", loaded.Slots)
	}
	if loaded.Title != "第一讲巩固练习" {
		t.Fatalf("题卷标题丢失: %q", loaded.Title)
	}
}

// 无隐式范围扩展：落库的来源快照必须与请求逐字节一致。
func TestCreateRunDoesNotExpandSources(t *testing.T) {
	store, ctx := planDB(t)
	input, _ := sampleInput("class-a")
	run, err := store.CreateRun(ctx, input)
	if err != nil {
		t.Fatal(err)
	}
	loaded, err := store.LoadRun(ctx, "class-a", run.ID)
	if err != nil {
		t.Fatal(err)
	}
	// MySQL 的 JSON 列会规范化键序与空白，因此比较语义而不是字节。
	if !sameJSON(loaded.SourceSnapshotJSON, input.SourceSnapshotJSON) {
		t.Fatalf("来源快照被改写:\n落库 %s\n请求 %s", loaded.SourceSnapshotJSON, input.SourceSnapshotJSON)
	}
	if !sameJSON(loaded.ParametersJSON, input.ParametersJSON) {
		t.Fatal("参数快照被改写")
	}
}

// sameJSON 比较两份 JSON 的语义结构，忽略键序与空白。
func sameJSON(left, right []byte) bool {
	var a, b any
	if err := json.Unmarshal(left, &a); err != nil {
		return false
	}
	if err := json.Unmarshal(right, &b); err != nil {
		return false
	}
	return reflect.DeepEqual(a, b)
}

func TestCreateRunIsRepeatableWithDistinctIDs(t *testing.T) {
	store, ctx := planDB(t)
	input, slots := sampleInput("class-a")
	first, err := store.CreateRun(ctx, input)
	if err != nil {
		t.Fatal(err)
	}
	second, err := store.CreateRun(ctx, input)
	if err != nil {
		t.Fatal(err)
	}
	if first.ID == second.ID || first.PaperID == second.PaperID {
		t.Fatal("两次创建应得到不同标识")
	}
	for _, run := range []Run{first, second} {
		loaded, loadErr := store.LoadRun(ctx, "class-a", run.ID)
		if loadErr != nil {
			t.Fatal(loadErr)
		}
		if !equalSlots(loaded.Slots, slots) {
			t.Fatalf("同一请求的题位计划应一致: %+v", loaded.Slots)
		}
	}
}

func TestLoadRunRejectsCrossClass(t *testing.T) {
	store, ctx := planDB(t)
	input, _ := sampleInput("class-a")
	run, err := store.CreateRun(ctx, input)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = store.LoadRun(ctx, "class-b", run.ID); !errors.Is(err, ErrRunNotFound) {
		t.Fatalf("跨班读取应返回 ErrRunNotFound，实际 %v", err)
	}
}

func TestCreateRunRejectsInconsistentPlan(t *testing.T) {
	store, ctx := planDB(t)
	input, slots := sampleInput("class-a")
	broken := input
	broken.Slots = slots[:3]
	if _, err := store.CreateRun(ctx, broken); err == nil {
		t.Fatal("题位数量与题量不一致时必须拒绝")
	}
	broken = input
	broken.Slots = []Slot{slots[0], slots[0], slots[2], slots[3]}
	if _, err := store.CreateRun(ctx, broken); err == nil {
		t.Fatal("题位序号不连续时必须拒绝")
	}
	broken = input
	broken.SourceSnapshotJSON = json.RawMessage(`{not json`)
	if _, err := store.CreateRun(ctx, broken); err == nil {
		t.Fatal("非法来源快照必须拒绝")
	}
}

func equalSlots(a, b []Slot) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
