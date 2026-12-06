package evalannotation

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"testing"

	_ "github.com/go-sql-driver/mysql"

	"traceable-ai-quiz/migrations"
)

const (
	testClass   = "class-a"
	testDataset = "ds@v1"
)

func annotationDB(t *testing.T) (*Store, context.Context, *sql.DB) {
	t.Helper()
	dsn := os.Getenv("MYSQL_TEST_DSN")
	if dsn == "" {
		t.Skip("MYSQL_TEST_DSN 未设置，跳过标注集成测试")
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
	for _, user := range []string{"u-a", "u-b", "u-c"} {
		exec(`INSERT INTO users(id,username,name,password_hash,role) VALUES(?,?,?,?,?)`, user, user, user, "x", "teacher")
	}
	exec(`INSERT INTO classrooms(id,name,owner_id,invite_code) VALUES(?,?,?,?)`, testClass, "班级 A", "u-a", "invite-a")
	exec(`INSERT INTO eval_datasets(id,class_id,version,split,manifest_hash,source_versions_json,rubric_version)
		VALUES(?,?,1,'development','hash-ds','{}','rules-v1')`, testDataset, testClass)
	for index, topic := range []string{"OSI 分层", "OSI 分层", "HTTP 方法"} {
		exec(`INSERT INTO eval_cases(id,class_id,dataset_id,task_kind,input_json,expected_json,topic_labels_json,source_refs_json)
			VALUES(?,?,?,'qa','{"question":"q"}','{"answerable":true}',?,'{}')`,
			caseID(index+1), testClass, testDataset, `["`+topic+`"]`)
	}
	exec(`INSERT INTO eval_runs(id,class_id,dataset_id,config_json,config_hash,status)
		VALUES('run-1',?,?,'{}','cfg-hash','completed')`, testClass, testDataset)
	for index := 1; index <= 3; index++ {
		exec(`INSERT INTO eval_results(id,class_id,eval_run_id,case_id,repeat_no) VALUES(?,?,?,?,1)`,
			resultID(index), testClass, "run-1", caseID(index))
	}
	return NewStore(db), ctx, db
}

func caseID(index int) string   { return testDataset + "/case-" + string(rune('0'+index)) }
func resultID(index int) string { return "res-" + string(rune('0'+index)) }

func labels(correct bool, topic string) Labels {
	value := correct
	return Labels{
		AnswerCorrect: &value, SourceCorrect: &correct, Unambiguous: &correct, DifficultyMatch: &correct,
		TopicLabels: []string{topic},
	}
}

func annotate(t *testing.T, store *Store, ctx context.Context, actor string, correct bool) {
	t.Helper()
	if _, err := store.Submit(ctx, testClass, actor, resultID(1), "rules-v1", labels(correct, "OSI"), 0); err != nil {
		t.Fatalf("标注失败: %v", err)
	}
}

func updateAnnotation(t *testing.T, store *Store, ctx context.Context, actor string, correct bool) {
	t.Helper()
	all, err := store.List(ctx, testClass, resultID(1))
	if err != nil {
		t.Fatal(err)
	}
	version := 0
	for _, item := range all {
		if item.AnnotatorID == actor && !item.Adjudicated {
			version = item.Version
		}
	}
	if version == 0 {
		t.Fatalf("%s 尚无标注", actor)
	}
	if _, err := store.Submit(ctx, testClass, actor, resultID(1), "rules-v1", labels(correct, "OSI"), version); err != nil {
		t.Fatalf("更新标注失败: %v", err)
	}
}

func annotationIDs(t *testing.T, store *Store, ctx context.Context) []string {
	t.Helper()
	all, err := store.List(ctx, testClass, resultID(1))
	if err != nil {
		t.Fatal(err)
	}
	ids := []string{}
	for _, item := range all {
		if !item.Adjudicated {
			ids = append(ids, item.ID)
		}
	}
	return ids
}

// 同一标注者重复提交必须带正确版本，否则视为版本冲突。
func TestSubmitRequiresMatchingVersion(t *testing.T) {
	store, ctx, _ := annotationDB(t)
	annotate(t, store, ctx, "u-a", true)

	if _, err := store.Submit(ctx, testClass, "u-a", resultID(1), "rules-v1", labels(false, "OSI"), 0); !errors.Is(err, ErrVersionConflict) {
		t.Fatalf("过期版本应冲突，实际 %v", err)
	}
	updated, err := store.Submit(ctx, testClass, "u-a", resultID(1), "rules-v1", labels(false, "OSI"), 1)
	if err != nil {
		t.Fatalf("正确版本应成功: %v", err)
	}
	if updated.Version != 2 {
		t.Fatalf("更新后版本 = %d，期望 2", updated.Version)
	}
}

func TestIdentityRequired(t *testing.T) {
	store, ctx, _ := annotationDB(t)
	if _, err := store.Submit(ctx, testClass, "", resultID(1), "rules-v1", labels(true, "OSI"), 0); err == nil {
		t.Fatal("缺少标注者身份必须拒绝")
	}
}

func TestIncompleteLabelsRejected(t *testing.T) {
	store, ctx, _ := annotationDB(t)
	if _, err := store.Submit(ctx, testClass, "u-a", resultID(1), "rules-v1", Labels{TopicLabels: []string{"OSI"}}, 0); !errors.Is(err, ErrInvalidLabels) {
		t.Fatalf("标签不完整应被拒绝，实际 %v", err)
	}
}

// 分歧必须留痕：两份原始标注都保留，裁定是第三条记录并记录引用与原因。
func TestDivergenceAndAdjudication(t *testing.T) {
	store, ctx, _ := annotationDB(t)
	annotate(t, store, ctx, "u-a", true)
	annotate(t, store, ctx, "u-b", false)

	divergence, err := store.Divergence(ctx, testClass, resultID(1))
	if err != nil {
		t.Fatal(err)
	}
	if !divergence.Ready || !divergence.Divergent {
		t.Fatalf("应判定为已齐备且分歧: %+v", divergence)
	}
	ids := annotationIDs(t, store, ctx)
	if len(ids) != 2 {
		t.Fatalf("应有两份独立标注，实际 %d", len(ids))
	}

	for _, actor := range []string{"u-a", "u-b"} {
		if _, err := store.Adjudicate(ctx, testClass, actor, resultID(1), "rules-v1", labels(true, "OSI"), ids, "以原文为准"); !errors.Is(err, ErrAdjudicatorConflict) {
			t.Fatalf("%s 不应能裁定自己参与的结果，实际 %v", actor, err)
		}
	}

	annotation, err := store.Adjudicate(ctx, testClass, "u-c", resultID(1), "rules-v1", labels(true, "OSI"), ids, "以原文为准")
	if err != nil {
		t.Fatalf("第三方裁定应成功: %v", err)
	}
	if !annotation.Adjudicated || annotation.Reason != "以原文为准" || len(annotation.AnnotationIDs) != 2 {
		t.Fatalf("裁定记录不完整: %+v", annotation)
	}

	all, err := store.List(ctx, testClass, resultID(1))
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 3 {
		t.Fatalf("应保留两份原始标注加一条裁定，实际 %d 条", len(all))
	}
}

func TestAdjudicateRequiresDivergenceAndReason(t *testing.T) {
	store, ctx, _ := annotationDB(t)
	if _, err := store.Adjudicate(ctx, testClass, "u-c", resultID(1), "rules-v1", labels(true, "OSI"), []string{"x"}, "原因"); !errors.Is(err, ErrNotReady) {
		t.Fatalf("没有标注时应 ErrNotReady，实际 %v", err)
	}

	annotate(t, store, ctx, "u-a", true)
	ids := annotationIDs(t, store, ctx)
	// 缺原因先于分歧检查。
	if _, err := store.Adjudicate(ctx, testClass, "u-c", resultID(1), "rules-v1", labels(true, "OSI"), ids, "  "); !errors.Is(err, ErrReasonRequired) {
		t.Fatalf("缺原因应 ErrReasonRequired，实际 %v", err)
	}
	if _, err := store.Adjudicate(ctx, testClass, "u-c", resultID(1), "rules-v1", labels(true, "OSI"), ids, "原因"); !errors.Is(err, ErrNotReady) {
		t.Fatalf("只有一份标注时应 ErrNotReady，实际 %v", err)
	}

	annotate(t, store, ctx, "u-b", true)
	ids = annotationIDs(t, store, ctx)
	if _, err := store.Adjudicate(ctx, testClass, "u-c", resultID(1), "rules-v1", labels(true, "OSI"), ids, "原因"); !errors.Is(err, ErrNoDivergence) {
		t.Fatalf("一致时应 ErrNoDivergence，实际 %v", err)
	}

	// 引用不存在的标注 id 必须拒绝。
	updateAnnotation(t, store, ctx, "u-b", false)
	ids = annotationIDs(t, store, ctx)
	if _, err := store.Adjudicate(ctx, testClass, "u-c", resultID(1), "rules-v1", labels(true, "OSI"), []string{"missing"}, "原因"); !errors.Is(err, ErrUnknownAnnotation) {
		t.Fatalf("未知标注 id 应被拒绝，实际 %v", err)
	}
}

// 分层进度：按知识点分别统计用例数与已标注数。
func TestStrataReportsPerTopic(t *testing.T) {
	store, ctx, _ := annotationDB(t)
	annotate(t, store, ctx, "u-a", true)
	strata, err := store.Strata(ctx, testClass, testDataset)
	if err != nil {
		t.Fatal(err)
	}
	byTopic := map[string]Stratum{}
	for _, item := range strata {
		byTopic[item.Topic] = item
	}
	if got := byTopic["OSI 分层"]; got.Cases != 2 || got.Annotated != 1 {
		t.Fatalf("OSI 分层进度不正确: %+v", got)
	}
	if got := byTopic["HTTP 方法"]; got.Cases != 1 || got.Annotated != 0 {
		t.Fatalf("HTTP 方法进度不正确: %+v", got)
	}
}
