package httpapi

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/go-sql-driver/mysql"

	"traceable-ai-quiz/internal/quiz/attempts"
	"traceable-ai-quiz/internal/quiz/authz"
	"traceable-ai-quiz/internal/quiz/evalannotation"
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

const regenClass = "class-regen"

const regenCandidate = `{"type":"single_choice","stem":"网络层的主要功能是什么？","options":[{"id":"A","text":"路由与转发"},{"id":"B","text":"加密"},{"id":"C","text":"压缩"},{"id":"D","text":"渲染"}],"answer":"A","explanation":"网络层负责路由。","difficulty":"easy","knowledge_points":["OSI"],"evidence":[{"chunk_id":"{chunk}","quote_start":0,"quote_end":3,"quote":"网络层"}]}`

func regenGateway(t *testing.T, reply string) *gateway.Client {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body := make([]byte, 1<<16)
		n, _ := r.Body.Read(body)
		chunk := ""
		if index := indexOf(string(body[:n]), "chunk_id="); index >= 0 && index+9+36 <= n {
			chunk = string(body[index+9 : index+9+36])
		}
		content := reply
		if chunk != "" {
			content = replaceAll(reply, "{chunk}", chunk)
		}
		encoded, _ := json.Marshal(content)
		_, _ = fmt.Fprintf(w, `{"choices":[{"message":{"content":%s}}]}`, encoded)
	}))
	t.Cleanup(server.Close)
	client, err := gateway.New(gateway.Config{BaseURL: server.URL, Model: "stub", Timeout: 5 * 1e9})
	if err != nil {
		t.Fatal(err)
	}
	return client
}

func indexOf(haystack, needle string) int {
	for i := 0; i+len(needle) <= len(haystack); i++ {
		if haystack[i:i+len(needle)] == needle {
			return i
		}
	}
	return -1
}

func replaceAll(haystack, old, replacement string) string {
	out := ""
	for {
		index := indexOf(haystack, old)
		if index < 0 {
			return out + haystack
		}
		out += haystack[:index] + replacement
		haystack = haystack[index+len(old):]
	}
}

// regenDB 准备可替换题目的完整链路：讲义、切片、运行、题位、题目与来源。
func regenDB(t *testing.T, reply string) (*Handler, context.Context, *sql.DB) {
	t.Helper()
	dsn := os.Getenv("MYSQL_TEST_DSN")
	if dsn == "" {
		t.Skip("MYSQL_TEST_DSN 未设置，跳过逐题替换集成测试")
	}
	ctx := context.Background()
	cfg, err := mysql.ParseDSN(dsn)
	if err != nil {
		t.Fatalf("解析 DSN 失败: %v", err)
	}
	db, err := sql.Open("mysql", cfg.FormatDSN())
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
	exec(`INSERT INTO users(id,username,name,password_hash,role) VALUES('u-teacher','t','T','x','teacher')`)
	exec(`INSERT INTO classrooms(id,name,owner_id,invite_code) VALUES(?,?,?,?)`, regenClass, "替换班", "u-teacher", "invite-r")
	exec(`INSERT INTO handouts(id,class_id,title,filename,stored_name,size,mime) VALUES('handout-1',?,?,?,?,?,?)`,
		regenClass, "讲义", "讲义.pdf", "stored-1", 10, "application/pdf")
	exec(`INSERT INTO knowledge_profiles(id,model,dimensions,preprocessing_version,similarity_threshold,active)
		VALUES('profile-1','m',4,'v1',0.35,1)`)
	exec(`INSERT INTO knowledge_documents(handout_id,class_id,content_hash,status) VALUES('handout-1',?,?,?)`,
		regenClass, "h", "ready")
	exec(`INSERT INTO knowledge_generations(id,handout_id,class_id,profile_id,content_hash,parser_version,status)
		VALUES('gen-1','handout-1',?,'profile-1','h','p','ready')`, regenClass)
	exec(`UPDATE knowledge_documents SET active_generation_id='gen-1' WHERE handout_id='handout-1'`)
	for i := 1; i <= 3; i++ {
		exec(`INSERT INTO knowledge_chunks(id,generation_id,class_id,handout_id,ordinal,char_start,char_end,content,locator)
			VALUES(?,?,?,?,?,?,?,?,?)`,
			fmt.Sprintf("00000000-0000-0000-0000-%012d", i), "gen-1", regenClass, "handout-1", i,
			i*10, i*10+10, "网络层负责路由与转发", `{"type":"page","start":1,"end":1}`)
	}

	exec(`INSERT INTO question_papers(id,class_id,title,status,version,requested_count) VALUES('paper-1',?,?,'draft',1,1)`,
		regenClass, "练习")
	exec(`INSERT INTO generation_runs(id,class_id,created_by,paper_id,mode,status,parameters_json,source_snapshot_json,
		prompt_version,model_config_version,requested_count)
		VALUES('run-1',?,'u-teacher','paper-1','production','succeeded','{}',?,'v1','m1',1)`,
		regenClass, `[{"handout_id":"handout-1","scope":{"kind":"all"}}]`)
	exec(`INSERT INTO generation_slots(id,class_id,run_id,ordinal,type,difficulty,status,attempts)
		VALUES('slot-1',?,'run-1',0,'single_choice','easy','accepted',1)`, regenClass)
	exec(`INSERT INTO question_items(id,class_id,run_id,slot_id,revision,type,stem,options_json,answer_json,
		explanation,difficulty,knowledge_points_json,review_state,check_state,source_validity,content_hash)
		VALUES('item-1',?,'run-1','slot-1',1,'single_choice','哪一层负责路由？',
		'[{"id":"A","text":"物理层"},{"id":"B","text":"网络层"},{"id":"C","text":"传输层"},{"id":"D","text":"应用层"}]',
		'"B"','解析','easy','["OSI"]','approved','pass','valid','hash-1')`, regenClass)
	exec(`INSERT INTO question_sources(id,class_id,item_id,item_revision,handout_id,generation_id,chunk_id,ordinal,
		locator_json,char_start,char_end,quote,content_hash)
		VALUES('src-1',?,'item-1',1,'handout-1','gen-1','chunk-1',1,'{"type":"page","start":1,"end":1}',103,107,'负责路由','hash-s')`,
		regenClass)
	exec(`INSERT INTO question_checks(id,class_id,item_id,item_revision,overall,rule_version,checks_json)
		VALUES('chk-1',?,'item-1',1,'pass','rules-v1','[]')`, regenClass)
	exec(`INSERT INTO question_paper_items(class_id,paper_id,item_id,item_revision,position) VALUES(?,'paper-1','item-1',1,1)`, regenClass)

	promptStore := prompt.NewStore(db)
	if _, err = promptStore.EnsureDefault(ctx, "u-teacher"); err != nil {
		t.Fatal(err)
	}
	planStore := plan.NewStore(db)
	attemptStore := attempts.NewStore(db)
	w := &worker.Worker{
		Jobs: jobs.NewStore(db), Attempts: attemptStore, Runs: planStore,
		Catalog: sources.NewStore(db), Prompts: promptStore,
		Gen:      &generate.Generator{Gateway: regenGateway(t, reply)},
		Outcomes: runner.NewStore(db), DB: db,
	}
	platform := fakePlatform{user: authz.User{ID: "u-teacher", Role: "teacher"}, member: authz.Membership{Owner: true}}
	handler := New(platform, Options{
		Origin: "http://example.test", Sources: provenance.NewStore(db), Runs: planStore,
		Catalog: sources.NewStore(db), Prompts: promptStore,
		Eval: NewEvalStore(db), Annotations: evalannotation.NewStore(db),
		Items: NewItemStore(db), Papers: NewPaperStore(db), Regenerator: w,
	})
	return handler, ctx, db
}

func regeneratePath() string {
	return "/api/classes/" + regenClass + "/quiz/papers/paper-1/items/item-1/regenerate"
}

func regenerate(handler http.Handler, version, revision int) *httptest.ResponseRecorder {
	return itemRequest(handler, http.MethodPost, regeneratePath(),
		map[string]any{"expected_version": version, "expected_revision": revision, "reason": "答案有歧义"})
}

// 替换成功：修订 +1、题干变化、来源被替换、新增自检记录。
func TestRegenerateItemReplacesAtomically(t *testing.T) {
	handler, _, db := regenDB(t, regenCandidate)
	rec := regenerate(handler, 1, 1)
	if rec.Code != http.StatusOK {
		t.Fatalf("替换应成功: %d %s", rec.Code, rec.Body.String())
	}
	payload := decodeEvalJSON(t, rec)
	if payload["revision"] != float64(2) {
		t.Fatalf("修订应为 2，实际 %v", payload["revision"])
	}
	if payload["stem"] != "网络层的主要功能是什么？" {
		t.Fatalf("题干未替换: %v", payload["stem"])
	}
	if payload["review_state"] != "draft" {
		t.Fatalf("替换后应回到 draft，实际 %v", payload["review_state"])
	}
	var checks int
	if err := db.QueryRowContext(context.Background(),
		`SELECT COUNT(*) FROM question_checks WHERE item_id='item-1'`).Scan(&checks); err != nil {
		t.Fatal(err)
	}
	if checks != 2 {
		t.Fatalf("应新增一条自检记录，实际 %d 条", checks)
	}
}

// 新候选不合格：返回 422，旧题保持原样。
func TestRegenerateFailureKeepsOldItem(t *testing.T) {
	handler, _, db := regenDB(t, "这不是 JSON")
	rec := regenerate(handler, 1, 1)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("新候选失败应 422，实际 %d %s", rec.Code, rec.Body.String())
	}
	var revision int
	var stem string
	if err := db.QueryRowContext(context.Background(),
		`SELECT revision,stem FROM question_items WHERE id='item-1'`).Scan(&revision, &stem); err != nil {
		t.Fatal(err)
	}
	if revision != 1 || stem != "哪一层负责路由？" {
		t.Fatalf("旧题必须保持不变，实际 revision=%d stem=%s", revision, stem)
	}
}

func TestRegenerateVersionConflicts(t *testing.T) {
	handler, _, _ := regenDB(t, regenCandidate)
	if rec := regenerate(handler, 9, 1); rec.Code != http.StatusConflict {
		t.Fatalf("试卷版本不符应 409，实际 %d", rec.Code)
	}
	if rec := regenerate(handler, 1, 9); rec.Code != http.StatusConflict {
		t.Fatalf("题目修订不符应 409，实际 %d", rec.Code)
	}
}

func TestRegenerateRejectsPublishedPaper(t *testing.T) {
	handler, ctx, db := regenDB(t, regenCandidate)
	if _, err := db.ExecContext(ctx, `UPDATE question_papers SET status='published',published_at=NOW(6) WHERE id='paper-1'`); err != nil {
		t.Fatal(err)
	}
	if rec := regenerate(handler, 1, 1); rec.Code != http.StatusConflict {
		t.Fatalf("已发布卷应拒绝替换，实际 %d", rec.Code)
	}
}
