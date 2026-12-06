package httpapi

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	_ "github.com/go-sql-driver/mysql"

	"traceable-ai-quiz/internal/quiz/authz"
	"traceable-ai-quiz/internal/quiz/plan"
	"traceable-ai-quiz/internal/quiz/prompt"
	"traceable-ai-quiz/internal/quiz/provenance"
	"traceable-ai-quiz/internal/quiz/sources"
	"traceable-ai-quiz/migrations"
)

type fakePlatform struct {
	user   authz.User
	err    error
	member authz.Membership
}

func (f fakePlatform) Session(context.Context, *http.Request) (authz.User, error) {
	if f.err != nil {
		return authz.User{}, f.err
	}
	return f.user, nil
}

func (f fakePlatform) Membership(context.Context, string, string) (authz.Membership, error) {
	return f.member, nil
}

const (
	testClass   = "class-a"
	testItem    = "item-1"
	testSource  = "source-1"
	testHandout = "handout-1"
)

// 来源入口必须用真实 MySQL：失效判定依赖活动代次与讲义存在性。
func httpapiDB(t *testing.T) (*Handler, context.Context, *sql.DB, fakePlatform) {
	t.Helper()
	dsn := os.Getenv("MYSQL_TEST_DSN")
	if dsn == "" {
		t.Skip("MYSQL_TEST_DSN 未设置，跳过来源入口集成测试")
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
		`INSERT INTO users(id,username,name,password_hash,role) VALUES('u-teacher','teacher1','教师','x','teacher')`,
		`INSERT INTO users(id,username,name,password_hash,role) VALUES('u-student','student1','学生','x','student')`,
		`INSERT INTO classrooms(id,name,owner_id,invite_code) VALUES('` + testClass + `','班级 A','u-teacher','invite-a')`,
		`INSERT INTO handouts(id,class_id,title,filename,stored_name,size,mime) VALUES('` + testHandout + `','` + testClass + `','讲义','讲义.pdf','stored-1',10,'application/pdf')`,
		`INSERT INTO knowledge_profiles(id,model,dimensions,preprocessing_version,similarity_threshold,active) VALUES('profile-1','m',4,'v1',0.35,1)`,
		`INSERT INTO knowledge_documents(handout_id,class_id,content_hash,status) VALUES('` + testHandout + `','` + testClass + `','h','ready')`,
		`INSERT INTO knowledge_generations(id,handout_id,class_id,profile_id,content_hash,parser_version,status) VALUES('gen-1','` + testHandout + `','` + testClass + `','profile-1','h','p','ready')`,
		`UPDATE knowledge_documents SET active_generation_id='gen-1' WHERE handout_id='` + testHandout + `'`,
		`INSERT INTO knowledge_chunks(id,generation_id,class_id,handout_id,ordinal,char_start,char_end,content,locator)
			VALUES('00000000-0000-0000-0000-000000000001','gen-1','` + testClass + `','` + testHandout + `',1,100,110,'网络层负责路由与转发','{"type":"page","start":1,"end":1}')`,
		`INSERT INTO generation_runs(id,class_id,created_by,parameters_json,source_snapshot_json,prompt_version,model_config_version,requested_count)
			VALUES('run-1','` + testClass + `','u-teacher','{}','{}','p1','m1',1)`,
		`INSERT INTO generation_slots(id,class_id,run_id,ordinal,type,difficulty) VALUES('slot-1','` + testClass + `','run-1',0,'single_choice','easy')`,
		`INSERT INTO question_items(id,class_id,run_id,slot_id,type,stem,options_json,answer_json,difficulty,knowledge_points_json,content_hash)
			VALUES('` + testItem + `','` + testClass + `','run-1','slot-1','single_choice','题干','[]','"A"','easy','[]','h-item')`,
		`INSERT INTO question_sources(id,class_id,item_id,item_revision,handout_id,generation_id,chunk_id,ordinal,locator_json,char_start,char_end,quote,content_hash)
			VALUES('` + testSource + `','` + testClass + `','` + testItem + `',1,'` + testHandout + `','gen-1','00000000-0000-0000-0000-000000000001',1,'{"type":"page","start":1,"end":1}',103,107,'负责路由','h-src')`,
	} {
		if _, err = db.ExecContext(ctx, query); err != nil {
			t.Fatalf("初始化失败: %v\nSQL: %s", err, query)
		}
	}
	platform := fakePlatform{user: authz.User{ID: "u-teacher", Role: "teacher"}, member: authz.Membership{Owner: true}}
	promptStore := prompt.NewStore(db)
	if _, err = promptStore.EnsureDefault(ctx, "u-teacher"); err != nil {
		t.Fatalf("预置提示词版本失败: %v", err)
	}
	handler := New(platform, Options{Origin: "http://example.test", Sources: provenance.NewStore(db), Runs: plan.NewStore(db), Catalog: sources.NewStore(db), Prompts: promptStore})
	return handler, ctx, db, platform
}

func doRequest(handler http.Handler, path string, platform fakePlatform) *httptest.ResponseRecorder {
	_ = platform
	r := httptest.NewRequest(http.MethodGet, path, nil)
	r.Host = "example.test"
	r.Header.Set("X-Request-ID", "req-test")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, r)
	return rec
}

func TestItemSourceReturnsDerivedRange(t *testing.T) {
	handler, _, _, platform := httpapiDB(t)
	rec := doRequest(handler, "/api/classes/"+testClass+"/quiz/items/"+testItem+"/sources/"+testSource, platform)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d，body=%s", rec.Code, rec.Body.String())
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body["source_id"] != testSource || body["handout_id"] != testHandout || body["validity"] != "valid" {
		t.Fatalf("响应字段不正确: %s", rec.Body.String())
	}
	if body["char_start"] != float64(103) || body["char_end"] != float64(107) {
		t.Fatalf("全局区间不正确: %s", rec.Body.String())
	}
	if body["content_url"] != "/api/handouts/"+testHandout+"/file" {
		t.Fatalf("原文地址不正确: %v", body["content_url"])
	}
	if rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("来源响应必须 no-store")
	}
}

func TestItemSourceNotFound(t *testing.T) {
	handler, _, _, platform := httpapiDB(t)
	rec := doRequest(handler, "/api/classes/"+testClass+"/quiz/items/"+testItem+"/sources/missing", platform)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("未知来源应为 404，实际 %d", rec.Code)
	}
	rec = doRequest(handler, "/api/classes/"+testClass+"/quiz/items/missing/sources/"+testSource, platform)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("来源不属于该题目时应为 404，实际 %d", rec.Code)
	}
}

// 讲义删除后来源立即失效：410 而不是 404，明确告诉调用方“曾经存在但已失效”。
func TestItemSourceInvalidAfterHandoutDeleted(t *testing.T) {
	handler, _, db, platform := httpapiDB(t)
	if _, err := db.Exec(`DELETE FROM handouts WHERE id=?`, testHandout); err != nil {
		t.Fatal(err)
	}
	rec := doRequest(handler, "/api/classes/"+testClass+"/quiz/items/"+testItem+"/sources/"+testSource, platform)
	if rec.Code != http.StatusGone {
		t.Fatalf("讲义删除后应为 410，实际 %d（body=%s）", rec.Code, rec.Body.String())
	}
	if !json.Valid(rec.Body.Bytes()) {
		t.Fatal("410 响应必须是 JSON")
	}
}

// 代次重建后旧来源失效。
func TestItemSourceInvalidAfterGenerationSwitch(t *testing.T) {
	handler, ctx, db, platform := httpapiDB(t)
	if _, err := db.ExecContext(ctx, `INSERT INTO knowledge_generations(id,handout_id,class_id,profile_id,content_hash,parser_version,status)
		VALUES('gen-2',?,?,'profile-1','h2','p','ready')`, testHandout, testClass); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `UPDATE knowledge_documents SET active_generation_id='gen-2' WHERE handout_id=?`, testHandout); err != nil {
		t.Fatal(err)
	}
	rec := doRequest(handler, "/api/classes/"+testClass+"/quiz/items/"+testItem+"/sources/"+testSource, platform)
	if rec.Code != http.StatusGone {
		t.Fatalf("代次切换后应为 410，实际 %d", rec.Code)
	}
}

// 不同格式的来源定位：PDF 页码、PPT 幻灯片、Word 段落、TXT/MD 行号都按原样返回，
// 没有页码的类型回退到段落/行，不伪造定位。
func TestItemSourceReturnsFormatSpecificLocators(t *testing.T) {
	handler, ctx, db, platform := httpapiDB(t)
	cases := []struct {
		name    string
		locator string
	}{
		{"PDF 页码", `{"type":"page","start":3,"end":3}`},
		{"PPT 幻灯片", `{"type":"slide","start":5,"end":6}`},
		{"Word 段落", `{"type":"paragraph","start":12,"end":14}`},
		{"TXT 行号", `{"type":"line","start":20,"end":21}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := db.ExecContext(ctx, `UPDATE question_sources SET locator_json=? WHERE id=?`, tc.locator, testSource); err != nil {
				t.Fatal(err)
			}
			rec := doRequest(handler, "/api/classes/"+testClass+"/quiz/items/"+testItem+"/sources/"+testSource, platform)
			if rec.Code != http.StatusOK {
				t.Fatalf("status = %d，body=%s", rec.Code, rec.Body.String())
			}
			var body struct {
				Locator map[string]any `json:"locator"`
			}
			if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
				t.Fatal(err)
			}
			want := map[string]string{"PDF 页码": "page", "PPT 幻灯片": "slide", "Word 段落": "paragraph", "TXT 行号": "line"}[tc.name]
			if body.Locator["type"] != want {
				t.Fatalf("定位类型 = %v，期望 %s（body=%s）", body.Locator["type"], want, rec.Body.String())
			}
		})
	}
}

func TestItemSourceRequiresTeacher(t *testing.T) {
	_, _, db, _ := httpapiDB(t)
	student := fakePlatform{user: authz.User{ID: "u-student", Role: "student"}, member: authz.Membership{Member: true}}
	studentHandler := New(student, Options{Origin: "http://example.test", Sources: provenance.NewStore(db), Runs: plan.NewStore(db), Catalog: sources.NewStore(db)})
	rec := doRequest(studentHandler, "/api/classes/"+testClass+"/quiz/items/"+testItem+"/sources/"+testSource, student)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("学生应为 403，实际 %d", rec.Code)
	}
	anonymous := fakePlatform{err: authz.ErrUnauthenticated}
	anonymousHandler := New(anonymous, Options{Origin: "http://example.test", Sources: provenance.NewStore(db), Runs: plan.NewStore(db), Catalog: sources.NewStore(db)})
	rec = doRequest(anonymousHandler, "/api/classes/"+testClass+"/quiz/items/"+testItem+"/sources/"+testSource, anonymous)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("未登录应为 401，实际 %d", rec.Code)
	}
}
