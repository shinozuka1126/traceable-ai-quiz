package evaldriver

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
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
	"traceable-ai-quiz/internal/quiz/provenance"
	"traceable-ai-quiz/internal/quiz/runner"
	"traceable-ai-quiz/internal/quiz/sources"
	"traceable-ai-quiz/internal/quiz/worker"
	"traceable-ai-quiz/migrations"
)

const (
	testClass   = "class-a"
	testHandout = "synthetic-osi-1"
	testActor   = "u-admin"
)

const validCandidate = `{"type":"single_choice","stem":"哪一层负责路由？","options":[{"id":"A","text":"物理层"},{"id":"B","text":"网络层"},{"id":"C","text":"传输层"},{"id":"D","text":"应用层"}],"answer":"B","explanation":"网络层负责路由。","difficulty":"easy","knowledge_points":["OSI"],"evidence":[{"chunk_id":"{chunk}","quote_start":0,"quote_end":3,"quote":"网络层"}]}`

func stubGateway(t *testing.T, replies ...string) *gateway.Client {
	t.Helper()
	var calls int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var payload struct {
			Messages []struct {
				Content string `json:"content"`
			} `json:"messages"`
		}
		_ = json.NewDecoder(r.Body).Decode(&payload)
		chunk := extractChunk(payload)
		index := int(atomic.AddInt32(&calls, 1)) - 1
		if index >= len(replies) {
			index = len(replies) - 1
		}
		reply := replaceChunk(replies[index], chunk)
		encoded, _ := json.Marshal(reply)
		_, _ = fmt.Fprintf(w, `{"choices":[{"message":{"content":%s}}]}`, encoded)
	}))
	t.Cleanup(server.Close)
	client, err := gateway.New(gateway.Config{BaseURL: server.URL, Model: "stub", Timeout: 5 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	return client
}

// setup 重建库并准备一份可出题的班级，返回驱动依赖。
func setup(t *testing.T, client *gateway.Client) (Deps, *sql.DB, context.Context) {
	t.Helper()
	dsn := os.Getenv("MYSQL_TEST_DSN")
	if dsn == "" {
		t.Skip("MYSQL_TEST_DSN 未设置，跳过出题驱动集成测试")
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
	exec(`INSERT INTO users(id,username,name,password_hash,role) VALUES(?,?,?,?,?)`, testActor, "admin1", "管理员", "x", "admin")
	exec(`INSERT INTO classrooms(id,name,owner_id,invite_code) VALUES(?,?,?,?)`, testClass, "班级 A", testActor, "invite-a")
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
	if _, err = promptStore.EnsureDefault(ctx, testActor); err != nil {
		t.Fatalf("预置提示词失败: %v", err)
	}
	planStore := plan.NewStore(db)
	attemptStore := attempts.NewStore(db)
	deps := Deps{
		Runs:     planStore,
		Attempts: attemptStore,
		Worker: &worker.Worker{
			Jobs: jobs.NewStore(db), Attempts: attemptStore, Runs: planStore,
			Catalog: sources.NewStore(db), Prompts: promptStore,
			Gen:      &generate.Generator{Gateway: client},
			Outcomes: runner.NewStore(db),
		},
	}
	return deps, db, ctx
}

func joints(db *sql.DB) *jobs.Store { return jobs.NewStore(db) }

func extractChunk(payload struct {
	Messages []struct {
		Content string `json:"content"`
	} `json:"messages"`
}) string {
	for _, message := range payload.Messages {
		if index := findChunk(message.Content); index != "" {
			return index
		}
	}
	return ""
}

func findChunk(text string) string {
	const marker = "chunk_id="
	for i := 0; i+len(marker) <= len(text); i++ {
		if text[i:i+len(marker)] == marker {
			rest := text[i+len(marker):]
			if len(rest) >= 36 {
				return rest[:36]
			}
		}
	}
	return ""
}

func replaceChunk(template, chunk string) string {
	if chunk == "" {
		return template
	}
	out := []byte{}
	for i := 0; i < len(template); i++ {
		if i+len("{chunk}") <= len(template) && template[i:i+len("{chunk}")] == "{chunk}" {
			out = append(out, chunk...)
			i += len("{chunk}") - 1
			continue
		}
		out = append(out, template[i])
	}
	return string(out)
}

func testCases() []Case {
	easy := map[string]int{"easy": 1, "medium": 0, "hard": 0}
	return []Case{
		{ID: "gen-1", HandoutID: testHandout, QuestionCount: 1,
			TypeCounts: map[string]int{"single_choice": 1, "true_false": 0, "fill_blank": 0}, DifficultyCounts: easy},
		{ID: "gen-2", HandoutID: testHandout, QuestionCount: 1,
			TypeCounts: map[string]int{"single_choice": 1, "true_false": 0, "fill_blank": 0}, DifficultyCounts: easy},
	}
}

func options() Options {
	return Options{
		DatasetID: "quiz-generation", ClassID: testClass, ActorID: testActor,
		PromptVersion: prompt.DefaultGenerationVersion, ModelConfigVersion: "stub", MaxRounds: 6,
	}
}

// 端到端：一例通过、一例三次非法输出后失败；全部尝试都留有受限原始输出。
func TestRunProducesReport(t *testing.T) {
	client := stubGateway(t, validCandidate, "这不是 JSON")
	deps, db, ctx := setup(t, client)

	report, err := Run(ctx, deps, testCases(), options())
	if err != nil {
		t.Fatalf("驱动失败: %v", err)
	}
	if len(report.Cases) != 2 || report.Mode != ModeEvaluation {
		t.Fatalf("报告不正确: %+v", report)
	}
	for _, item := range report.Cases {
		if item.Mode != ModeEvaluation {
			t.Fatalf("运行模式必须为 evaluation，实际 %s", item.Mode)
		}
	}
	if report.Cases[0].Status != runner.RunSucceeded || report.Cases[0].Accepted != 1 {
		t.Fatalf("第一例应成功: %+v", report.Cases[0])
	}
	if report.Cases[1].Status != runner.RunFailed {
		t.Fatalf("第二例应失败: %+v", report.Cases[1])
	}
	if len(report.Cases[1].Attempts) != 3 {
		t.Fatalf("第二例应有 3 次尝试，实际 %d", len(report.Cases[1].Attempts))
	}
	for _, attempt := range report.Cases[1].Attempts {
		if attempt.Status != attempts.StatusFailed || attempt.Reason != `["SCHEMA_INVALID"]` {
			t.Fatalf("失败尝试应记录 SCHEMA_INVALID: %+v", attempt)
		}
		if !attempt.HasOutput || attempt.OutputHash == "" {
			t.Fatalf("失败尝试仍应保留受限原始输出与哈希: %+v", attempt)
		}
	}

	var published int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM question_papers WHERE status='published'`).Scan(&published); err != nil {
		t.Fatal(err)
	}
	if published != 0 {
		t.Fatal("评测运行不得发布试卷")
	}
}

// 同配置重跑结果一致：状态与错误码完全相同。
func TestRunIsRepeatable(t *testing.T) {
	client := stubGateway(t, validCandidate, "这不是 JSON")
	deps, _, ctx := setup(t, client)
	first, err := Run(ctx, deps, testCases(), options())
	if err != nil {
		t.Fatalf("第一次驱动失败: %v", err)
	}

	// 重建数据库，模拟同一配置在新环境重跑。
	deps2, _, ctx2 := setup(t, stubGateway(t, validCandidate, "这不是 JSON"))
	second, err := Run(ctx2, deps2, testCases(), options())
	if err != nil {
		t.Fatalf("第二次驱动失败: %v", err)
	}
	if len(first.Cases) != len(second.Cases) {
		t.Fatalf("用例数不一致")
	}
	for index := range first.Cases {
		a, b := first.Cases[index], second.Cases[index]
		if a.ID != b.ID || a.Status != b.Status || a.Accepted != b.Accepted {
			t.Fatalf("第 %d 例结果不一致: %+v vs %+v", index, a, b)
		}
		if len(a.Attempts) != len(b.Attempts) {
			t.Fatalf("第 %d 例尝试数不一致", index)
		}
		for i := range a.Attempts {
			if a.Attempts[i].Status != b.Attempts[i].Status || a.Attempts[i].Reason != b.Attempts[i].Reason {
				t.Fatalf("第 %d 例第 %d 次尝试不一致", index, i)
			}
		}
	}
}

var _ = provenance.NewWhitelist

// 来源不可用（讲义不在该班级或未发布）时，驱动不得产出任何题目，且运行必须终结。
func TestRunStopsUnavailableSource(t *testing.T) {
	client := stubGateway(t, validCandidate)
	deps, db, ctx := setup(t, client)
	missing := []Case{{
		ID: "gen-missing", HandoutID: "synthetic-missing", QuestionCount: 1,
		TypeCounts:       map[string]int{"single_choice": 1, "true_false": 0, "fill_blank": 0},
		DifficultyCounts: map[string]int{"easy": 1, "medium": 0, "hard": 0},
	}}
	report, err := Run(ctx, deps, missing, options())
	if err != nil {
		t.Fatalf("驱动不应返回错误: %v", err)
	}
	item := report.Cases[0]
	if item.Status != runner.RunFailed {
		t.Fatalf("来源不可用应把运行终结为 failed，实际 %s", item.Status)
	}
	if item.Accepted != 0 || len(item.Attempts) != 0 {
		t.Fatalf("来源不可用不应占用题位预算: %+v", item)
	}
	var items int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM question_items`).Scan(&items); err != nil {
		t.Fatal(err)
	}
	if items != 0 {
		t.Fatalf("不得产出题目，实际 %d 道", items)
	}
}
