package migrations

import (
	"context"
	"database/sql"
	"testing"
)

// quizTables 是 004 新建的表，按依赖倒序便于清理。
var quizTables = []string{
	"question_paper_items", "question_reviews", "question_checks", "question_sources",
	"question_items", "generation_attempts", "generation_slots", "generation_runs", "question_papers",
}

func mustExec(t *testing.T, db *sql.DB, ctx context.Context, query string, args ...any) {
	t.Helper()
	if _, err := db.ExecContext(ctx, query, args...); err != nil {
		t.Fatalf("执行失败: %v\nSQL: %s", err, query)
	}
}

func tryExec(db *sql.DB, ctx context.Context, query string, args ...any) error {
	_, err := db.ExecContext(ctx, query, args...)
	return err
}

type quizScope struct {
	userID string
	classA string
	classB string
}

// seedQuizBase 只写入 000 定义的基础表，供 004 的外键引用。
func seedQuizBase(t *testing.T, db *sql.DB, ctx context.Context) quizScope {
	t.Helper()
	scope := quizScope{userID: "user-1", classA: "class-a", classB: "class-b"}
	mustExec(t, db, ctx, `INSERT INTO users(id,username,name,password_hash,role) VALUES(?,?,?,?,?)`,
		scope.userID, "teacher1", "教师一", "hash", "teacher")
	for _, classID := range []string{scope.classA, scope.classB} {
		mustExec(t, db, ctx, `INSERT INTO classrooms(id,name,owner_id,invite_code) VALUES(?,?,?,?)`,
			classID, "班级"+classID, scope.userID, "invite-"+classID)
	}
	return scope
}

func insertPaper(t *testing.T, db *sql.DB, ctx context.Context, id, classID string) {
	t.Helper()
	mustExec(t, db, ctx, `INSERT INTO question_papers(id,class_id,title,requested_count) VALUES(?,?,?,?)`,
		id, classID, "试卷"+id, 3)
}

func insertRun(t *testing.T, db *sql.DB, ctx context.Context, id, classID, userID string) {
	t.Helper()
	mustExec(t, db, ctx, `INSERT INTO generation_runs(
		id,class_id,created_by,parameters_json,source_snapshot_json,prompt_version,model_config_version,requested_count)
		VALUES(?,?,?,?,?,?,?,?)`,
		id, classID, userID, `{"question_count":3}`, `{}`, "prompt-v1", "model-v1", 3)
}

func insertSlot(t *testing.T, db *sql.DB, ctx context.Context, id, classID, runID string, ordinal int) {
	t.Helper()
	mustExec(t, db, ctx, `INSERT INTO generation_slots(id,class_id,run_id,ordinal,type,difficulty) VALUES(?,?,?,?,?,?)`,
		id, classID, runID, ordinal, "single_choice", "easy")
}

func insertItem(t *testing.T, db *sql.DB, ctx context.Context, id, classID, runID, slotID string) {
	t.Helper()
	mustExec(t, db, ctx, `INSERT INTO question_items(
		id,class_id,run_id,slot_id,type,stem,options_json,answer_json,difficulty,knowledge_points_json,content_hash)
		VALUES(?,?,?,?,?,?,?,?,?,?,?)`,
		id, classID, runID, slotID, "single_choice", "题干"+id,
		`[{"id":"A","text":"选项一"}]`, `"A"`, "easy", `["知识点"]`, "hash-"+id)
}

// dropQuizCore 把库回退到 000–003 的状态，模拟「旧库升级到含 004 的版本」。
func dropQuizCore(t *testing.T, db *sql.DB, ctx context.Context) {
	t.Helper()
	mustExec(t, db, ctx, `SET FOREIGN_KEY_CHECKS=0`)
	for _, table := range quizTables {
		mustExec(t, db, ctx, "DROP TABLE IF EXISTS `"+table+"`")
	}
	mustExec(t, db, ctx, `SET FOREIGN_KEY_CHECKS=1`)
	mustExec(t, db, ctx, `DELETE FROM schema_migration_statements WHERE version='004_quiz_core.sql'`)
	mustExec(t, db, ctx, `DELETE FROM schema_migrations WHERE version='004_quiz_core.sql'`)
}

func countRows(t *testing.T, db *sql.DB, ctx context.Context, query string, args ...any) int {
	t.Helper()
	var count int
	if err := db.QueryRowContext(ctx, query, args...).Scan(&count); err != nil {
		t.Fatalf("计数失败: %v\nSQL: %s", err, query)
	}
	return count
}

// 旧库升级：基础表已有数据时，004 必须能在其上建立全部表且不改动既有数据。
func TestQuizCoreUpgradesExistingSchema(t *testing.T) {
	db, ctx := migrationDB(t)
	apply(t, db, ctx)
	scope := seedQuizBase(t, db, ctx)
	// 旧库里已有的业务数据：班级与讲义。004 必须建表而不改动它们。
	mustExec(t, db, ctx, `INSERT INTO handouts(id,class_id,title,filename,stored_name,size,mime) VALUES(?,?,?,?,?,?,?)`,
		"handout-a", scope.classA, "第一讲", "第一讲.txt", "stored-a", 12, "text/plain")

	dropQuizCore(t, db, ctx)
	if countRows(t, db, ctx, `SELECT COUNT(*) FROM information_schema.TABLES WHERE TABLE_SCHEMA=DATABASE() AND TABLE_NAME='question_items'`) != 0 {
		t.Fatal("回退后不应残留 004 的表")
	}
	if err := Verify(ctx, db); err == nil {
		t.Fatal("只应用 000–003 时不应通过迁移就绪校验")
	}

	results := apply(t, db, ctx)
	applied := ""
	for _, result := range results {
		if result.Version == "004_quiz_core.sql" {
			applied = result.Status
		}
	}
	if applied != "applied" {
		t.Fatalf("004 在旧库上应为 applied，实际 %q", applied)
	}
	for _, table := range quizTables {
		if countRows(t, db, ctx, `SELECT COUNT(*) FROM information_schema.TABLES WHERE TABLE_SCHEMA=DATABASE() AND TABLE_NAME=?`, table) != 1 {
			t.Fatalf("表 %s 未建立", table)
		}
	}
	if countRows(t, db, ctx, `SELECT COUNT(*) FROM classrooms`) != 2 {
		t.Fatal("升级不应改动既有班级数据")
	}
	if countRows(t, db, ctx, `SELECT COUNT(*) FROM handouts WHERE id='handout-a'`) != 1 {
		t.Fatal("升级不应改动既有讲义数据")
	}
	if countRows(t, db, ctx, `SELECT COUNT(*) FROM users`) != 1 {
		t.Fatal("升级不应改动既有账号数据")
	}
	if err := Verify(ctx, db); err != nil {
		t.Fatalf("升级后应通过迁移就绪校验: %v", err)
	}
}

// 跨班隔离：题目、题卷与来源都必须同时匹配 class_id，只校验单个 ID 不足以阻止跨班挂载。
func TestQuizCoreRejectsCrossClassLinks(t *testing.T) {
	db, ctx := migrationDB(t)
	apply(t, db, ctx)
	scope := seedQuizBase(t, db, ctx)

	insertPaper(t, db, ctx, "paper-a", scope.classA)
	insertRun(t, db, ctx, "run-a", scope.classA, scope.userID)
	insertSlot(t, db, ctx, "slot-a", scope.classA, "run-a", 0)
	insertItem(t, db, ctx, "item-a", scope.classA, "run-a", "slot-a")

	insertPaper(t, db, ctx, "paper-b", scope.classB)
	insertRun(t, db, ctx, "run-b", scope.classB, scope.userID)
	insertSlot(t, db, ctx, "slot-b", scope.classB, "run-b", 0)
	insertItem(t, db, ctx, "item-b", scope.classB, "run-b", "slot-b")

	if err := tryExec(db, ctx, `INSERT INTO question_paper_items(class_id,paper_id,item_id,item_revision,position)
		VALUES(?,?,?,?,?)`, scope.classA, "paper-a", "item-b", 1, 1); err == nil {
		t.Fatal("把 B 班题目挂到 A 班题卷必须被外键拒绝")
	}
	if err := tryExec(db, ctx, `INSERT INTO question_paper_items(class_id,paper_id,item_id,item_revision,position)
		VALUES(?,?,?,?,?)`, scope.classA, "paper-a", "item-a", 1, 1); err != nil {
		t.Fatalf("同班挂载应成功: %v", err)
	}

	if err := tryExec(db, ctx, `INSERT INTO question_sources(
		id,class_id,item_id,item_revision,handout_id,chunk_id,ordinal,locator_json,char_start,char_end,quote,content_hash)
		VALUES(?,?,?,?,?,?,?,?,?,?,?,?)`,
		"src-cross", scope.classB, "item-a", 1, "handout-1", "11111111-1111-1111-1111-111111111111", 1, `{}`, 0, 3, "原文", "hash"); err == nil {
		t.Fatal("来源的 class_id 与题目不一致时必须被外键拒绝")
	}
	if err := tryExec(db, ctx, `INSERT INTO question_sources(
		id,class_id,item_id,item_revision,handout_id,chunk_id,ordinal,locator_json,char_start,char_end,quote,content_hash)
		VALUES(?,?,?,?,?,?,?,?,?,?,?,?)`,
		"src-ok", scope.classA, "item-a", 1, "handout-1", "11111111-1111-1111-1111-111111111111", 1, `{}`, 0, 3, "原文", "hash"); err != nil {
		t.Fatalf("同班来源应写入成功: %v", err)
	}
}

// 唯一键：题位、尝试、题卷位置与同卷题目都必须唯一。
func TestQuizCoreEnforcesUniqueKeys(t *testing.T) {
	db, ctx := migrationDB(t)
	apply(t, db, ctx)
	scope := seedQuizBase(t, db, ctx)
	insertPaper(t, db, ctx, "paper-a", scope.classA)
	insertRun(t, db, ctx, "run-a", scope.classA, scope.userID)
	insertSlot(t, db, ctx, "slot-a", scope.classA, "run-a", 0)
	insertSlot(t, db, ctx, "slot-b", scope.classA, "run-a", 1)
	insertItem(t, db, ctx, "item-a", scope.classA, "run-a", "slot-a")
	insertItem(t, db, ctx, "item-b", scope.classA, "run-a", "slot-b")
	mustExec(t, db, ctx, `INSERT INTO question_paper_items(class_id,paper_id,item_id,item_revision,position)
		VALUES(?,?,?,?,?)`, scope.classA, "paper-a", "item-a", 1, 1)

	attempt := `INSERT INTO generation_attempts(id,class_id,slot_id,attempt_no,status) VALUES(?,?,?,?,?)`
	mustExec(t, db, ctx, attempt, "attempt-1", scope.classA, "slot-a", 1, "started")
	cases := []struct {
		name  string
		query string
		args  []any
	}{
		{"同任务同序号题位", `INSERT INTO generation_slots(id,class_id,run_id,ordinal,type,difficulty) VALUES(?,?,?,?,?,?)`,
			[]any{"slot-dup", scope.classA, "run-a", 0, "single_choice", "easy"}},
		{"同题位同尝试序号", attempt, []any{"attempt-dup", scope.classA, "slot-a", 1, "started"}},
		{"同卷同位置", `INSERT INTO question_paper_items(class_id,paper_id,item_id,item_revision,position) VALUES(?,?,?,?,?)`,
			[]any{scope.classA, "paper-a", "item-b", 1, 1}},
		{"同卷同题目", `INSERT INTO question_paper_items(class_id,paper_id,item_id,item_revision,position) VALUES(?,?,?,?,?)`,
			[]any{scope.classA, "paper-a", "item-a", 1, 2}},
		{"同题位第二道题", `INSERT INTO question_items(
			id,class_id,run_id,slot_id,type,stem,options_json,answer_json,difficulty,knowledge_points_json,content_hash)
			VALUES(?,?,?,?,?,?,?,?,?,?,?)`,
			[]any{"item-dup", scope.classA, "run-a", "slot-a", "single_choice", "重复题干", `[]`, `"A"`, "easy", `[]`, "hash-dup"}},
	}
	for _, tc := range cases {
		if err := tryExec(db, ctx, tc.query, tc.args...); err == nil {
			t.Fatalf("%s 必须被唯一键拒绝", tc.name)
		}
	}
}

// 状态与配额约束：审核拒绝必须写理由，题量必须在 1–30。
func TestQuizCoreEnforcesChecks(t *testing.T) {
	db, ctx := migrationDB(t)
	apply(t, db, ctx)
	scope := seedQuizBase(t, db, ctx)
	insertPaper(t, db, ctx, "paper-a", scope.classA)
	insertRun(t, db, ctx, "run-a", scope.classA, scope.userID)
	insertSlot(t, db, ctx, "slot-a", scope.classA, "run-a", 0)
	insertItem(t, db, ctx, "item-a", scope.classA, "run-a", "slot-a")

	if err := tryExec(db, ctx, `INSERT INTO question_reviews(id,class_id,item_id,item_revision,actor_id,decision)
		VALUES(?,?,?,?,?,?)`, "review-1", scope.classA, "item-a", 1, scope.userID, "reject"); err == nil {
		t.Fatal("审核拒绝缺少理由必须被 CHECK 拒绝")
	}
	mustExec(t, db, ctx, `INSERT INTO question_reviews(id,class_id,item_id,item_revision,actor_id,decision)
		VALUES(?,?,?,?,?,?)`, "review-2", scope.classA, "item-a", 1, scope.userID, "approve")

	if err := tryExec(db, ctx, `INSERT INTO question_papers(id,class_id,title,requested_count) VALUES(?,?,?,?)`,
		"paper-too-many", scope.classA, "超量", 31); err == nil {
		t.Fatal("题量超过 30 必须被 CHECK 拒绝")
	}
	if err := tryExec(db, ctx, `INSERT INTO generation_slots(id,class_id,run_id,ordinal,type,difficulty) VALUES(?,?,?,?,?,?)`,
		"slot-bad-type", scope.classA, "run-a", 5, "multi_choice", "easy"); err == nil {
		t.Fatal("未知题型必须被 CHECK 拒绝")
	}
	if err := tryExec(db, ctx, `INSERT INTO question_checks(id,class_id,item_revision,overall,rule_version,checks_json)
		VALUES(?,?,?,?,?,?)`, "check-orphan", scope.classA, 1, "pass", "rules-v1", `[]`); err == nil {
		t.Fatal("自检记录既无题目也无尝试时必须被 CHECK 拒绝")
	}
}
