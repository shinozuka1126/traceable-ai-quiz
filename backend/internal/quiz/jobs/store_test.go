package jobs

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

func jobsDB(t *testing.T) (*Store, context.Context, *sql.DB) {
	t.Helper()
	dsn := os.Getenv("MYSQL_TEST_DSN")
	if dsn == "" {
		t.Skip("MYSQL_TEST_DSN 未设置，跳过任务租约集成测试")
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
	} {
		if _, err = db.ExecContext(ctx, query); err != nil {
			t.Fatalf("初始化失败: %v", err)
		}
	}
	return NewStore(db), ctx, db
}

func seedJob(t *testing.T, db *sql.DB, ctx context.Context, id, status string, attempts int, next time.Time) {
	t.Helper()
	if _, err := db.ExecContext(ctx, `INSERT INTO quiz_jobs(id,class_id,kind,business_id,status,attempts,next_attempt_at)
		VALUES(?,?,?,?,?,?,?)`, id, "class-a", KindGeneration, "run-"+id, status, attempts, next); err != nil {
		t.Fatalf("插入任务失败: %v", err)
	}
}

func TestClaimMarksRunningWithLease(t *testing.T) {
	store, ctx, db := jobsDB(t)
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	seedJob(t, db, ctx, "job-1", StatusQueued, 0, now.Add(-time.Minute))

	job, err := store.Claim(ctx, KindGeneration, now)
	if err != nil {
		t.Fatalf("领取失败: %v", err)
	}
	if job.ID != "job-1" || job.Token == "" || job.Attempts != 1 {
		t.Fatalf("领取结果不正确: %+v", job)
	}
	if !job.LeaseUntil.Equal(now.Add(LeaseDuration)) {
		t.Fatalf("租约到期时间 = %v，期望 %v", job.LeaseUntil, now.Add(LeaseDuration))
	}
	loaded, err := store.Lookup(ctx, "job-1")
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Status != StatusRunning || loaded.Token != job.Token {
		t.Fatalf("落库状态不正确: %+v", loaded)
	}
	// 租约有效期内第二个 worker 领不到。
	if _, err = store.Claim(ctx, KindGeneration, now.Add(time.Second)); !errors.Is(err, ErrNoJob) {
		t.Fatalf("租约内不应重复领取，实际 %v", err)
	}
}

// 宕机接管：租约过期后另一个 worker 领取，令牌随之更换。
func TestExpiredLeaseIsTakenOver(t *testing.T) {
	store, ctx, db := jobsDB(t)
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	seedJob(t, db, ctx, "job-1", StatusQueued, 0, now.Add(-time.Minute))

	first, err := store.Claim(ctx, KindGeneration, now)
	if err != nil {
		t.Fatal(err)
	}
	second, err := store.Claim(ctx, KindGeneration, now.Add(LeaseDuration+time.Second))
	if err != nil {
		t.Fatalf("租约过期后应可接管: %v", err)
	}
	if second.Token == first.Token {
		t.Fatal("接管必须更换租约令牌")
	}
	if second.Attempts != 2 {
		t.Fatalf("接管后 attempts = %d，期望 2", second.Attempts)
	}

	// 旧 worker 的任何写入都必须被拒绝。
	if _, err = store.Renew(ctx, first, now.Add(LeaseDuration)); !errors.Is(err, ErrLeaseLost) {
		t.Fatalf("旧租约续期应失败，实际 %v", err)
	}
	if err = store.Complete(ctx, first, now.Add(LeaseDuration)); !errors.Is(err, ErrLeaseLost) {
		t.Fatalf("旧租约提交应失败，实际 %v", err)
	}
	if _, err = store.Fail(ctx, first, "X", false, now.Add(LeaseDuration)); !errors.Is(err, ErrLeaseLost) {
		t.Fatalf("旧租约失败写入应被拒绝，实际 %v", err)
	}
	loaded, _ := store.Lookup(ctx, "job-1")
	if loaded.Status != StatusRunning || loaded.Token != second.Token {
		t.Fatalf("旧 worker 的行为不得改变任务状态: %+v", loaded)
	}
}

func TestRenewAndComplete(t *testing.T) {
	store, ctx, db := jobsDB(t)
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	seedJob(t, db, ctx, "job-1", StatusQueued, 0, now.Add(-time.Minute))

	job, err := store.Claim(ctx, KindGeneration, now)
	if err != nil {
		t.Fatal(err)
	}
	until, err := store.Renew(ctx, job, now.Add(RenewInterval))
	if err != nil {
		t.Fatalf("续期失败: %v", err)
	}
	if !until.Equal(now.Add(RenewInterval).Add(LeaseDuration)) {
		t.Fatalf("续期到期时间不正确: %v", until)
	}
	if err = store.Complete(ctx, job, now.Add(time.Minute)); err != nil {
		t.Fatalf("提交失败: %v", err)
	}
	loaded, _ := store.Lookup(ctx, "job-1")
	if loaded.Status != StatusSucceeded || loaded.Token != "" {
		t.Fatalf("完成后状态不正确: %+v", loaded)
	}
	// 已完成的任务再次提交同样视为失去租约。
	if err = store.Complete(ctx, job, now.Add(2*time.Minute)); !errors.Is(err, ErrLeaseLost) {
		t.Fatalf("重复提交应失败，实际 %v", err)
	}
}

func TestFailBackoffAndTerminal(t *testing.T) {
	store, ctx, db := jobsDB(t)
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	seedJob(t, db, ctx, "job-1", StatusQueued, 0, now.Add(-time.Minute))

	job, err := store.Claim(ctx, KindGeneration, now)
	if err != nil {
		t.Fatal(err)
	}
	status, err := store.Fail(ctx, job, "GATEWAY_TIMEOUT", false, now)
	if err != nil {
		t.Fatalf("可重试失败应成功: %v", err)
	}
	if status != StatusQueued {
		t.Fatalf("可重试失败后状态 = %s，期望 queued", status)
	}
	var next time.Time
	if err := db.QueryRowContext(ctx, `SELECT next_attempt_at FROM quiz_jobs WHERE id='job-1'`).Scan(&next); err != nil {
		t.Fatal(err)
	}
	if delta := next.Sub(now); delta != Backoff(1) {
		t.Fatalf("退避 = %v，期望 %v", delta, Backoff(1))
	}

	// 第二次领取后再失败，领取次数达到 3 时终结。
	job2, err := store.Claim(ctx, KindGeneration, next)
	if err != nil {
		t.Fatal(err)
	}
	if status, err = store.Fail(ctx, job2, "GATEWAY_TIMEOUT", false, next); err != nil {
		t.Fatal(err)
	}
	if status != StatusQueued {
		t.Fatalf("第二次失败仍应重试，实际 %s", status)
	}
	job3, err := store.Claim(ctx, KindGeneration, next.Add(Backoff(2)))
	if err != nil {
		t.Fatalf("第三次领取失败: %v", err)
	}
	status, err = store.Fail(ctx, job3, "GATEWAY_TIMEOUT", false, next)
	if err != nil {
		t.Fatal(err)
	}
	if status != StatusFailed {
		t.Fatalf("领取次数耗尽后应失败终结，实际 %s", status)
	}
	if _, err = store.Claim(ctx, KindGeneration, next.Add(time.Hour)); !errors.Is(err, ErrNoJob) {
		t.Fatalf("终结任务不应再被领取，实际 %v", err)
	}
}

func TestFailPermanentIsTerminal(t *testing.T) {
	store, ctx, db := jobsDB(t)
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	seedJob(t, db, ctx, "job-1", StatusQueued, 0, now.Add(-time.Minute))
	job, err := store.Claim(ctx, KindGeneration, now)
	if err != nil {
		t.Fatal(err)
	}
	status, err := store.Fail(ctx, job, "SOURCE_INVALID", true, now)
	if err != nil {
		t.Fatal(err)
	}
	if status != StatusFailed {
		t.Fatalf("永久错误应直接终结，实际 %s", status)
	}
	loaded, _ := store.Lookup(ctx, "job-1")
	if loaded.Status != StatusFailed {
		t.Fatalf("状态 = %s", loaded.Status)
	}
}

// 两个 worker 同时领取：只有一个拿到任务。
func TestConcurrentClaimYieldsSingleWinner(t *testing.T) {
	store, ctx, db := jobsDB(t)
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	seedJob(t, db, ctx, "job-1", StatusQueued, 0, now.Add(-time.Minute))

	var wg sync.WaitGroup
	var mu sync.Mutex
	wins, misses := 0, 0
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := store.Claim(ctx, KindGeneration, now)
			mu.Lock()
			defer mu.Unlock()
			switch {
			case err == nil:
				wins++
			case errors.Is(err, ErrNoJob):
				misses++
			default:
				t.Errorf("意外错误: %v", err)
			}
		}()
	}
	wg.Wait()
	if wins != 1 || misses != 1 {
		t.Fatalf("并发领取结果 wins=%d misses=%d，期望 1/1", wins, misses)
	}
}

func TestCancelStopsClaiming(t *testing.T) {
	store, ctx, db := jobsDB(t)
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	seedJob(t, db, ctx, "job-1", StatusQueued, 0, now.Add(-time.Minute))

	status, err := store.Cancel(ctx, "job-1", now)
	if err != nil {
		t.Fatal(err)
	}
	if status != StatusCancelled {
		t.Fatalf("取消后状态 = %s", status)
	}
	if _, err = store.Claim(ctx, KindGeneration, now.Add(time.Minute)); !errors.Is(err, ErrNoJob) {
		t.Fatalf("已取消任务不应被领取，实际 %v", err)
	}
}
