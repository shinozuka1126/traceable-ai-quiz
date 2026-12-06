package runner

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

const (
	testClass = "class-a"
	testRun   = "run-1"
)

func runnerDB(t *testing.T) (*Store, context.Context, *sql.DB) {
	t.Helper()
	dsn := os.Getenv("MYSQL_TEST_DSN")
	if dsn == "" {
		t.Skip("MYSQL_TEST_DSN 未设置，跳过结算集成测试")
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
		`INSERT INTO classrooms(id,name,owner_id,invite_code) VALUES('` + testClass + `','班级 A','u1','invite-a')`,
		`INSERT INTO question_papers(id,class_id,title,status,version,requested_count) VALUES('paper-1','` + testClass + `','练习','draft',1,2)`,
		`INSERT INTO generation_runs(id,class_id,created_by,paper_id,mode,status,parameters_json,source_snapshot_json,
			prompt_version,model_config_version,requested_count)
			VALUES('` + testRun + `','` + testClass + `','u1','paper-1','production','queued','{}','{}','v1','m1',2)`,
	} {
		if _, err = db.ExecContext(ctx, query); err != nil {
			t.Fatalf("初始化失败: %v", err)
		}
	}
	return NewStore(db), ctx, db
}

type slotFixture struct {
	slotID    string
	attemptID string
}

// seedSlots 建 requested 个题位，每个带一条进行中的尝试。
func seedSlots(t *testing.T, db *sql.DB, ctx context.Context, requested int) []slotFixture {
	t.Helper()
	out := make([]slotFixture, 0, requested)
	for i := 0; i < requested; i++ {
		slotID := "slot-" + string(rune('a'+i))
		attemptID := "attempt-" + string(rune('a'+i))
		if _, err := db.ExecContext(ctx, `INSERT INTO generation_slots(id,class_id,run_id,ordinal,type,difficulty,attempts)
			VALUES(?,?,?,?,?,?,1)`, slotID, testClass, testRun, i, "single_choice", "easy"); err != nil {
			t.Fatal(err)
		}
		if _, err := db.ExecContext(ctx, `INSERT INTO generation_attempts(id,class_id,slot_id,attempt_no,status)
			VALUES(?,?,?,1,'started')`, attemptID, testClass, slotID); err != nil {
			t.Fatal(err)
		}
		out = append(out, slotFixture{slotID: slotID, attemptID: attemptID})
	}
	return out
}

func passedReport() QualityReport {
	return QualityReport{
		Overall:     "pass",
		Checks:      []Check{{Code: "SCHEMA_INVALID", Status: "pass", Reason: "结构符合契约"}},
		RuleVersion: "rules-v1",
	}
}

func failedReport(code string) QualityReport {
	return QualityReport{
		Overall:     "fail",
		Checks:      []Check{{Code: code, Status: "fail", Reason: "自检未通过"}},
		RuleVersion: "rules-v1",
	}
}

func testItem(seed string) *Item {
	explanation := "依据引用解释答案。"
	return &Item{
		Type:            "single_choice",
		Stem:            "题干" + seed,
		OptionsJSON:     json.RawMessage(`[{"id":"A","text":"甲"}]`),
		AnswerJSON:      json.RawMessage(`"A"`),
		Explanation:     &explanation,
		Difficulty:      "easy",
		KnowledgePoints: json.RawMessage(`["知识点"]`),
		ContentHash:     "hash-" + seed,
		Sources: []Source{{
			HandoutID: "handout-1", GenerationID: "gen-1", ChunkID: "chunk-1", Ordinal: 1,
			Locator:   json.RawMessage(`{"type":"page","start":1,"end":1}`),
			CharStart: 103, CharEnd: 107, Quote: "负责路由", ContentHash: "h-src",
		}},
	}
}

func count(t *testing.T, db *sql.DB, ctx context.Context, query string, args ...any) int {
	t.Helper()
	var got int
	if err := db.QueryRowContext(ctx, query, args...).Scan(&got); err != nil {
		t.Fatalf("查询失败: %v\nSQL: %s", err, query)
	}
	return got
}

func TestCommitAcceptedSlotPersistsEverything(t *testing.T) {
	store, ctx, db := runnerDB(t)
	slots := seedSlots(t, db, ctx, 2)
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

	settled, err := store.Commit(ctx, Outcome{
		ClassID: testClass, RunID: testRun, SlotID: slots[0].slotID, AttemptID: slots[0].attemptID,
		Report: passedReport(), Item: testItem("a"), Status: SlotAccepted,
	}, now)
	if err != nil {
		t.Fatalf("结算失败: %v", err)
	}
	if settled.Accepted != 1 || settled.Finished != 1 || settled.RunStatus != "" {
		t.Fatalf("计数不正确: %+v", settled)
	}
	if count(t, db, ctx, `SELECT COUNT(*) FROM question_items WHERE slot_id=?`, slots[0].slotID) != 1 {
		t.Fatal("题目未落库")
	}
	if count(t, db, ctx, `SELECT COUNT(*) FROM question_sources s JOIN question_items i ON i.id=s.item_id WHERE i.slot_id=?`, slots[0].slotID) != 1 {
		t.Fatal("来源未落库")
	}
	if count(t, db, ctx, `SELECT COUNT(*) FROM question_checks WHERE attempt_id=? AND item_id IS NOT NULL`, slots[0].attemptID) != 1 {
		t.Fatal("自检记录未同时关联尝试与题目")
	}
	var status, accepted string
	if err := db.QueryRowContext(ctx, `SELECT status,COALESCE(accepted_item_id,'') FROM generation_slots WHERE id=?`, slots[0].slotID).Scan(&status, &accepted); err != nil {
		t.Fatal(err)
	}
	if status != SlotAccepted || accepted == "" {
		t.Fatalf("题位状态不正确: %s %s", status, accepted)
	}
}

func TestCommitRejectedSlotKeepsCheckOnly(t *testing.T) {
	store, ctx, db := runnerDB(t)
	slots := seedSlots(t, db, ctx, 2)
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	// 把这次尝试标为失败，模拟质量线拒绝。
	if err := store.FinishAttempt(ctx, slots[0].attemptID, "failed", "QUOTE_MISMATCH", now); err != nil {
		t.Fatal(err)
	}

	settled, err := store.Commit(ctx, Outcome{
		ClassID: testClass, RunID: testRun, SlotID: slots[0].slotID, AttemptID: slots[0].attemptID,
		Report: failedReport("QUOTE_MISMATCH"), Status: SlotExhausted,
	}, now)
	if err != nil {
		t.Fatalf("结算失败: %v", err)
	}
	if settled.Accepted != 0 || settled.Rejected != 1 || settled.Finished != 1 {
		t.Fatalf("计数不正确: %+v", settled)
	}
	if count(t, db, ctx, `SELECT COUNT(*) FROM question_items WHERE slot_id=?`, slots[0].slotID) != 0 {
		t.Fatal("被拒绝的题位不应产生题目")
	}
	if count(t, db, ctx, `SELECT COUNT(*) FROM question_checks WHERE attempt_id=? AND item_id IS NULL`, slots[0].attemptID) != 1 {
		t.Fatal("应只保留关联尝试的自检记录")
	}
}

func TestFinalizeStatuses(t *testing.T) {
	cases := []struct {
		name   string
		accept int
		want   string
	}{
		{"全部通过", 2, RunSucceeded},
		{"部分通过", 1, RunPartial},
		{"全部未通过", 0, RunFailed},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			store, ctx, db := runnerDB(t)
			slots := seedSlots(t, db, ctx, 2)
			now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
			var settled Settled
			for index, slot := range slots {
				outcome := Outcome{ClassID: testClass, RunID: testRun, SlotID: slot.slotID, AttemptID: slot.attemptID,
					Status: SlotExhausted, Report: failedReport("LOW_QUALITY"), Finalize: index == len(slots)-1}
				if index < tc.accept {
					outcome.Item = testItem(string(rune('a' + index)))
					outcome.Status = SlotAccepted
					outcome.Report = passedReport()
				}
				var err error
				settled, err = store.Commit(ctx, outcome, now)
				if err != nil {
					t.Fatalf("结算失败: %v", err)
				}
			}
			if settled.RunStatus != tc.want {
				t.Fatalf("最后一次结算返回终态 = %s，期望 %s", settled.RunStatus, tc.want)
			}
			// 最后一个题位触发终态。
			var status string
			if err := db.QueryRowContext(ctx, `SELECT status FROM generation_runs WHERE id=?`, testRun).Scan(&status); err != nil {
				t.Fatal(err)
			}
			if status != tc.want {
				t.Fatalf("运行终态 = %s，期望 %s", status, tc.want)
			}
		})
	}
}

// 重复消费同一题位不得重复计数，也不得产生第二道题。
func TestDuplicateConsumptionIsIdempotent(t *testing.T) {
	store, ctx, db := runnerDB(t)
	slots := seedSlots(t, db, ctx, 2)
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	outcome := Outcome{ClassID: testClass, RunID: testRun, SlotID: slots[0].slotID, AttemptID: slots[0].attemptID,
		Report: passedReport(), Item: testItem("a"), Status: SlotAccepted}

	if _, err := store.Commit(ctx, outcome, now); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Commit(ctx, outcome, now); !errors.Is(err, ErrSlotSettled) {
		t.Fatalf("重复消费应返回 ErrSlotSettled，实际 %v", err)
	}
	if count(t, db, ctx, `SELECT COUNT(*) FROM question_items WHERE slot_id=?`, slots[0].slotID) != 1 {
		t.Fatal("重复消费不得产生第二道题")
	}
	var accepted, settled int
	if err := db.QueryRowContext(ctx, `SELECT accepted_count,settled_slots FROM generation_runs WHERE id=?`, testRun).Scan(&accepted, &settled); err != nil {
		t.Fatal(err)
	}
	if accepted != 1 || settled != 1 {
		t.Fatalf("计数被重复累加: accepted=%d settled=%d", accepted, settled)
	}
}

// 跨运行或跨班的题位不得被结算。
func TestCommitRejectsForeignSlot(t *testing.T) {
	store, ctx, db := runnerDB(t)
	slots := seedSlots(t, db, ctx, 1)
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	_, err := store.Commit(ctx, Outcome{
		ClassID: testClass, RunID: "other-run", SlotID: slots[0].slotID, AttemptID: slots[0].attemptID,
		Report: passedReport(), Item: testItem("a"), Status: SlotAccepted,
	}, now)
	if !errors.Is(err, ErrSlotNotFound) {
		t.Fatalf("跨运行结算应被拒绝，实际 %v", err)
	}
}
