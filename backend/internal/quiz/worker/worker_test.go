package worker

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	_ "github.com/go-sql-driver/mysql"

	"traceable-ai-quiz/internal/quiz/attempts"
	"traceable-ai-quiz/internal/quiz/gateway"
	"traceable-ai-quiz/internal/quiz/generate"
	"traceable-ai-quiz/internal/quiz/jobs"
	"traceable-ai-quiz/internal/quiz/plan"
	"traceable-ai-quiz/internal/quiz/prompt"
	"traceable-ai-quiz/internal/quiz/runner"
	"traceable-ai-quiz/internal/quiz/sources"
	"traceable-ai-quiz/migrations"
)

const (
	testClass   = "class-a"
	testHandout = "handout-1"
)

const validCandidate = `{"type":"single_choice","stem":"哪一层负责路由？","options":[{"id":"A","text":"物理层"},{"id":"B","text":"网络层"},{"id":"C","text":"传输层"},{"id":"D","text":"应用层"}],"answer":"B","explanation":"依据原文，网络层负责路由。","difficulty":"easy","knowledge_points":["OSI"],"evidence":[{"chunk_id":"{chunk}","quote_start":0,"quote_end":3,"quote":"网络层"}]}`

// 请求材料里出现的第一个 chunk_id，用于让桩把引用指回真实候选。
var chunkIDPattern = regexp.MustCompile(`chunk_id=([0-9a-f-]{36})`)

// stubGateway 按调用顺序返回预设内容；回复里的 {chunk} 会被替换成请求中第一个 chunk_id，
// 超出预设时重复最后一个。这样测试不必硬编码切片主键。
func stubGateway(t *testing.T, replies ...string) (*gateway.Client, *int32) {
	t.Helper()
	var calls int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		chunkID := ""
		if match := chunkIDPattern.FindSubmatch(body); len(match) == 2 {
			chunkID = string(match[1])
		}
		index := int(atomic.AddInt32(&calls, 1)) - 1
		if index >= len(replies) {
			index = len(replies) - 1
		}
		reply := strings.ReplaceAll(replies[index], "{chunk}", chunkID)
		w.Header().Set("Content-Type", "application/json")
		encoded, _ := json.Marshal(reply)
		_, _ = fmt.Fprintf(w, `{"choices":[{"message":{"content":%s}}]}`, encoded)
	}))
	t.Cleanup(server.Close)
	client, err := gateway.New(gateway.Config{BaseURL: server.URL, Model: "stub", Timeout: 5 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	return client, &calls
}

// workerDB 准备一份可组卷的班级：已发布讲义 + 3 条切片 + 内置提示词。
func workerDB(t *testing.T) (*Worker, context.Context, *sql.DB, plan.SubmitResult) {
	t.Helper()
	dsn := os.Getenv("MYSQL_TEST_DSN")
	if dsn == "" {
		t.Skip("MYSQL_TEST_DSN 未设置，跳过 worker 端到端测试")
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
	exec(`INSERT INTO users(id,username,name,password_hash,role) VALUES('u-admin','admin1','管理员','x','admin')`)
	exec(`INSERT INTO classrooms(id,name,owner_id,invite_code) VALUES(?,?,?,?)`, testClass, "班级 A", "u-admin", "invite-a")
	exec(`INSERT INTO handouts(id,class_id,title,filename,stored_name,size,mime) VALUES(?,?,?,?,?,?,?)`,
		testHandout, testClass, "讲义", "讲义.pdf", "stored-1", 10, "application/pdf")
	exec(`INSERT INTO knowledge_profiles(id,model,dimensions,preprocessing_version,similarity_threshold,active)
		VALUES('profile-1','m',4,'v1',0.35,1)`)
	exec(`INSERT INTO knowledge_documents(handout_id,class_id,content_hash,status) VALUES(?,?,?,?)`, testHandout, testClass, "h", "ready")
	exec(`INSERT INTO knowledge_generations(id,handout_id,class_id,profile_id,content_hash,parser_version,status)
		VALUES('gen-1',?,?,'profile-1','h','p','ready')`, testHandout, testClass)
	exec(`UPDATE knowledge_documents SET active_generation_id='gen-1' WHERE handout_id=?`, testHandout)
	for i := 1; i <= 3; i++ {
		exec(`INSERT INTO knowledge_chunks(id,generation_id,class_id,handout_id,ordinal,char_start,char_end,content,locator)
			VALUES(?,?,?,?,?,?,?,?,?)`,
			fmt.Sprintf("00000000-0000-0000-0000-%012d", i), "gen-1", testClass, testHandout, i,
			i*10, i*10+10, "网络层负责路由与转发", `{"type":"page","start":1,"end":1}`)
	}

	promptStore := prompt.NewStore(db)
	if _, err = promptStore.EnsureDefault(ctx, "u-admin"); err != nil {
		t.Fatalf("预置提示词失败: %v", err)
	}

	slots, err := plan.Expand(plan.Quotas{
		QuestionCount:    3,
		TypeCounts:       map[string]int{"single_choice": 3, "true_false": 0, "fill_blank": 0},
		DifficultyCounts: map[string]int{"easy": 3, "medium": 0, "hard": 0},
	})
	if err != nil {
		t.Fatal(err)
	}
	snapshot, _ := json.Marshal([]map[string]any{
		{"handout_id": testHandout, "scope": map[string]any{"kind": "all"}},
	})
	planStore := plan.NewStore(db)
	submitted, err := planStore.Submit(ctx, plan.SubmitInput{
		ClassID: testClass, ActorID: "u-admin", IdempotencyKey: "k1", RequestHash: "hash-1",
		Title: "练习", QuestionCount: 3,
		ParametersJSON: json.RawMessage(`{"question_count":3}`), SourceSnapshotJSON: snapshot,
		PromptVersion: prompt.DefaultGenerationVersion, ModelConfigVersion: "stub", Slots: slots,
	})
	if err != nil {
		t.Fatalf("提交失败: %v", err)
	}
	// 任务默认 next_attempt_at 取数据库当前时间；测试用固定时钟，需要把可领取时间提前。
	if _, err = db.ExecContext(ctx, `UPDATE quiz_jobs SET next_attempt_at='2026-01-01 00:00:00'
		WHERE business_id=?`, submitted.RunID); err != nil {
		t.Fatalf("调整可领取时间失败: %v", err)
	}

	return &Worker{
		Jobs:     jobs.NewStore(db),
		Attempts: attempts.NewStore(db),
		Runs:     planStore,
		Catalog:  sources.NewStore(db),
		Prompts:  promptStore,
		Outcomes: runner.NewStore(db),
	}, ctx, db, submitted
}

func withGateway(base *Worker, client *gateway.Client) *Worker {
	copied := *base
	copied.Gen = &generate.Generator{Gateway: client}
	return &copied
}

// 端到端：三个题位全部通过 → 运行 succeeded，三题落库，各占一次预算。
func TestWorkerCompletesRun(t *testing.T) {
	base, ctx, db, submitted := workerDB(t)
	client, calls := stubGateway(t, validCandidate, validCandidate, validCandidate)
	w := withGateway(base, client)
	w.Clock = func() time.Time { return time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC) }

	result, err := w.Once(ctx)
	if err != nil {
		t.Fatalf("处理失败: %v", err)
	}
	if !result.Processed || result.Status != runner.RunSucceeded {
		t.Fatalf("结果不正确: %+v", result)
	}
	if result.Accepted != 3 || result.Pending != 0 {
		t.Fatalf("计数不正确: %+v", result)
	}
	if got := atomic.LoadInt32(calls); got != 3 {
		t.Fatalf("网关应被调用 3 次，实际 %d", got)
	}

	var status string
	if err := db.QueryRowContext(ctx, `SELECT status FROM generation_runs WHERE id=?`, submitted.RunID).Scan(&status); err != nil {
		t.Fatal(err)
	}
	if status != runner.RunSucceeded {
		t.Fatalf("运行状态 = %s", status)
	}
	for query, want := range map[string]int{
		`SELECT COUNT(*) FROM question_items`:                               3,
		`SELECT COUNT(*) FROM question_sources`:                             3,
		`SELECT COUNT(*) FROM question_checks`:                              3,
		`SELECT COUNT(*) FROM generation_attempts WHERE status='succeeded'`: 3,
	} {
		var got int
		if err := db.QueryRowContext(ctx, query).Scan(&got); err != nil {
			t.Fatal(err)
		}
		if got != want {
			t.Fatalf("%s = %d，期望 %d", query, got, want)
		}
	}
	var jobStatus string
	if err := db.QueryRowContext(ctx, `SELECT status FROM quiz_jobs WHERE business_id=?`, submitted.RunID).Scan(&jobStatus); err != nil {
		t.Fatal(err)
	}
	if jobStatus != jobs.StatusSucceeded {
		t.Fatalf("任务状态 = %s", jobStatus)
	}
}

// 一个题位连续三次输出非法 JSON → 预算耗尽，运行 partial，其余两题保留。
func TestWorkerExhaustsBadSlotAndFailsPartially(t *testing.T) {
	base, ctx, db, submitted := workerDB(t)
	// 前两次调用正常，之后一律非法。
	client, _ := stubGateway(t, validCandidate, validCandidate, "这不是 JSON")
	w := withGateway(base, client)
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	var offsets = []int{0, 10, 20}
	var last Result
	for _, offset := range offsets {
		w.Clock = func() time.Time { return now.Add(time.Duration(offset) * time.Second) }
		result, err := w.Once(ctx)
		if err != nil {
			t.Fatalf("第 %d 轮处理失败: %v", offset, err)
		}
		if !result.Processed {
			t.Fatalf("第 %d 轮应领取到任务", offset)
		}
		last = result
	}
	if last.Status != runner.RunPartial {
		t.Fatalf("运行终态 = %s，期望 partial（%+v）", last.Status, last)
	}
	if last.Accepted != 2 {
		t.Fatalf("接受数 = %d，期望 2", last.Accepted)
	}
	var items, failed int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM question_items`).Scan(&items); err != nil {
		t.Fatal(err)
	}
	if items != 2 {
		t.Fatalf("题目数 = %d，期望 2", items)
	}
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM generation_attempts WHERE status='failed'`).Scan(&failed); err != nil {
		t.Fatal(err)
	}
	if failed != 3 {
		t.Fatalf("失败尝试数 = %d，期望 3（三次非法输出）", failed)
	}
	var checkCode string
	if err := db.QueryRowContext(ctx, `SELECT JSON_UNQUOTE(JSON_EXTRACT(checks_json,'$[0].code')) FROM question_checks WHERE overall='fail' LIMIT 1`).Scan(&checkCode); err != nil {
		t.Fatal(err)
	}
	if checkCode != generate.CodeSchemaInvalid {
		t.Fatalf("自检码 = %s，期望 %s", checkCode, generate.CodeSchemaInvalid)
	}
	var status string
	if err := db.QueryRowContext(ctx, `SELECT status FROM generation_runs WHERE id=?`, submitted.RunID).Scan(&status); err != nil {
		t.Fatal(err)
	}
	if status != runner.RunPartial {
		t.Fatalf("运行状态 = %s", status)
	}
}

func TestWorkerIdleWhenNoJob(t *testing.T) {
	base, ctx, db, submitted := workerDB(t)
	client, calls := stubGateway(t, validCandidate)
	w := withGateway(base, client)
	if _, err := db.ExecContext(ctx, `UPDATE quiz_jobs SET status='cancelled' WHERE business_id=?`, submitted.RunID); err != nil {
		t.Fatal(err)
	}
	result, err := w.Once(ctx)
	if err != nil {
		t.Fatalf("空转不应报错: %v", err)
	}
	if result.Processed {
		t.Fatalf("没有可领取任务时应返回 Processed=false: %+v", result)
	}
	if atomic.LoadInt32(calls) != 0 {
		t.Fatal("空转不应调用网关")
	}
}

func TestWorkerStopsCancelledRun(t *testing.T) {
	base, ctx, db, submitted := workerDB(t)
	client, calls := stubGateway(t, validCandidate)
	w := withGateway(base, client)
	// 只把运行置为 cancelled，任务仍留在队列里——模拟取消先落库、worker 随后才领取的时序。
	if _, err := db.ExecContext(ctx, `UPDATE generation_runs SET status='cancelled' WHERE id=?`, submitted.RunID); err != nil {
		t.Fatal(err)
	}
	result, err := w.Once(ctx)
	if err != nil {
		t.Fatalf("处理已取消任务不应报错: %v", err)
	}
	if result.Status != jobs.StatusCancelled {
		t.Fatalf("结果状态 = %s，期望 cancelled", result.Status)
	}
	if atomic.LoadInt32(calls) != 0 {
		t.Fatal("已取消的运行不应调用网关")
	}
	var jobStatus string
	if err := db.QueryRowContext(ctx, `SELECT status FROM quiz_jobs WHERE business_id=?`, submitted.RunID).Scan(&jobStatus); err != nil {
		t.Fatal(err)
	}
	if jobStatus != jobs.StatusCancelled {
		t.Fatalf("任务状态 = %s，期望同步取消", jobStatus)
	}
}
