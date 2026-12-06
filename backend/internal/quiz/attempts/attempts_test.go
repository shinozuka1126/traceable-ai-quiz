package attempts

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"sync"
	"testing"
	"time"

	_ "github.com/go-sql-driver/mysql"

	"traceable-ai-quiz/migrations"
)

const (
	testClass = "class-a"
	testRun   = "run-1"
	testSlot  = "slot-1"
)

func attemptsDB(t *testing.T) (*Store, context.Context, *sql.DB) {
	t.Helper()
	dsn := os.Getenv("MYSQL_TEST_DSN")
	if dsn == "" {
		t.Skip("MYSQL_TEST_DSN 未设置，跳过题位预算集成测试")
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
		`INSERT INTO generation_runs(id,class_id,created_by,parameters_json,source_snapshot_json,prompt_version,model_config_version,requested_count)
			VALUES('` + testRun + `','` + testClass + `','u1','{}','{}','v1','m1',1)`,
		`INSERT INTO generation_slots(id,class_id,run_id,ordinal,type,difficulty) VALUES('` + testSlot + `','` + testClass + `','` + testRun + `',0,'single_choice','easy')`,
	} {
		if _, err = db.ExecContext(ctx, query); err != nil {
			t.Fatalf("初始化失败: %v", err)
		}
	}
	return NewStore(db), ctx, db
}

func TestBeginUsesBudgetInOrder(t *testing.T) {
	store, ctx, _ := attemptsDB(t)
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	for number := 1; number <= MaxAttemptsPerSlot; number++ {
		attempt, err := store.Begin(ctx, testClass, testSlot, now)
		if err != nil {
			t.Fatalf("第 %d 次 Begin 失败: %v", number, err)
		}
		if attempt.Number != number || attempt.Status != StatusStarted {
			t.Fatalf("第 %d 次尝试记录不正确: %+v", number, attempt)
		}
	}
	if _, err := store.Begin(ctx, testClass, testSlot, now); !errors.Is(err, ErrBudgetExhausted) {
		t.Fatalf("第 4 次 Begin 应耗尽预算，实际 %v", err)
	}
	listed, err := store.List(ctx, testClass, testSlot)
	if err != nil {
		t.Fatal(err)
	}
	if len(listed) != MaxAttemptsPerSlot {
		t.Fatalf("应有 %d 条尝试记录，实际 %d", MaxAttemptsPerSlot, len(listed))
	}
	remaining, err := store.Remaining(ctx, testClass, testSlot)
	if err != nil || remaining != 0 {
		t.Fatalf("剩余预算 = %d，期望 0（err=%v）", remaining, err)
	}
}

func TestFinishIsOneShot(t *testing.T) {
	store, ctx, _ := attemptsDB(t)
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	attempt, err := store.Begin(ctx, testClass, testSlot, now)
	if err != nil {
		t.Fatal(err)
	}
	if err = store.Finish(ctx, attempt, StatusSucceeded, "", now); err != nil {
		t.Fatalf("结束尝试失败: %v", err)
	}
	if err = store.Finish(ctx, attempt, StatusFailed, "X", now); !errors.Is(err, ErrAttemptGone) {
		t.Fatalf("重复结束应返回 ErrAttemptGone，实际 %v", err)
	}
	if err = store.Finish(ctx, attempt, "bogus", "", now); err == nil {
		t.Fatal("非法终态必须拒绝")
	}
}

// 崩溃记账：started 未结束的尝试被判定为 unknown，并且仍占预算。
func TestCrashLeavesUnknownAndConsumesBudget(t *testing.T) {
	store, ctx, _ := attemptsDB(t)
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	if _, err := store.Begin(ctx, testClass, testSlot, now); err != nil {
		t.Fatal(err)
	}
	// 模拟 worker 崩溃：不调用 Finish，直接由重新领取的 worker 判定。
	affected, err := store.ResolveStale(ctx, testClass, testSlot, now.Add(time.Minute))
	if err != nil {
		t.Fatalf("判定 stale 失败: %v", err)
	}
	if affected != 1 {
		t.Fatalf("应把 1 条 started 判为 unknown，实际 %d", affected)
	}
	listed, _ := store.List(ctx, testClass, testSlot)
	if len(listed) != 1 || listed[0].Status != StatusUnknown {
		t.Fatalf("尝试状态应变为 unknown: %+v", listed)
	}
	remaining, _ := store.Remaining(ctx, testClass, testSlot)
	if remaining != MaxAttemptsPerSlot-1 {
		t.Fatalf("崩溃那次必须占预算，剩余 = %d", remaining)
	}
	// 重复判定不会再改任何记录。
	if affected, err = store.ResolveStale(ctx, testClass, testSlot, now.Add(2*time.Minute)); err != nil || affected != 0 {
		t.Fatalf("重复判定应影响 0 行，实际 %d（%v）", affected, err)
	}
}

// 任务重新领取不重置预算：预算存在题位上，与任务领取次数无关。
func TestReclaimDoesNotResetBudget(t *testing.T) {
	store, ctx, db := attemptsDB(t)
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	for i := 0; i < MaxAttemptsPerSlot; i++ {
		if _, err := store.Begin(ctx, testClass, testSlot, now); err != nil {
			t.Fatal(err)
		}
	}
	// 模拟任务重新领取：attempts 归零的只有 quiz_jobs，题位的 attempts 不变。
	if _, err := db.ExecContext(ctx, `UPDATE generation_slots SET status='pending' WHERE id=?`, testSlot); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Begin(ctx, testClass, testSlot, now); !errors.Is(err, ErrBudgetExhausted) {
		t.Fatalf("重新领取后仍应耗尽，实际 %v", err)
	}
}

// 并发占用预算：只有剩余次数个 Begin 能成功，且序号不重复。
func TestConcurrentBeginRespectsRemaining(t *testing.T) {
	store, ctx, _ := attemptsDB(t)
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	if _, err := store.Begin(ctx, testClass, testSlot, now); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Begin(ctx, testClass, testSlot, now); err != nil {
		t.Fatal(err)
	}
	// 只剩 1 次，两个 worker 抢。
	var wg sync.WaitGroup
	var mu sync.Mutex
	var ok, exhausted int
	numbers := []int{}
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			attempt, err := store.Begin(ctx, testClass, testSlot, now)
			mu.Lock()
			defer mu.Unlock()
			switch {
			case err == nil:
				ok++
				numbers = append(numbers, attempt.Number)
			case errors.Is(err, ErrBudgetExhausted):
				exhausted++
			default:
				t.Errorf("意外错误: %v", err)
			}
		}()
	}
	wg.Wait()
	if ok != 1 || exhausted != 1 {
		t.Fatalf("并发结果 ok=%d exhausted=%d，期望 1/1", ok, exhausted)
	}
	if len(numbers) != 1 || numbers[0] != 3 {
		t.Fatalf("成功的尝试序号应为 3，实际 %v", numbers)
	}
}

// 每个题位最多一道有效题：数据库唯一键兜底。
func TestOneItemPerSlot(t *testing.T) {
	_, ctx, db := attemptsDB(t)
	insert := `INSERT INTO question_items(id,class_id,run_id,slot_id,type,stem,options_json,answer_json,
		difficulty,knowledge_points_json,content_hash) VALUES(?,?,?,?,?,?,?,?,?,?,?)`
	if _, err := db.ExecContext(ctx, insert, "item-1", testClass, testRun, testSlot, "single_choice", "题干", "[]", `"A"`, "easy", "[]", "h1"); err != nil {
		t.Fatalf("首题应写入成功: %v", err)
	}
	if _, err := db.ExecContext(ctx, insert, "item-2", testClass, testRun, testSlot, "single_choice", "题干2", "[]", `"A"`, "easy", "[]", "h2"); err == nil {
		t.Fatal("同一题位的第二道题必须被唯一键拒绝")
	}
}
