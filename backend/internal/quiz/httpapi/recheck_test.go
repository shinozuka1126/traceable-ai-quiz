package httpapi

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"os"
	"testing"

	"github.com/go-sql-driver/mysql"

	"traceable-ai-quiz/internal/quiz/authz"
	"traceable-ai-quiz/internal/quiz/evalannotation"
	"traceable-ai-quiz/internal/quiz/plan"
	"traceable-ai-quiz/internal/quiz/prompt"
	"traceable-ai-quiz/internal/quiz/provenance"
	"traceable-ai-quiz/internal/quiz/sources"
	"traceable-ai-quiz/migrations"
)

const (
	recheckClass   = "class-recheck"
	recheckChunkID = "11111111-1111-1111-1111-111111111111"
)

// recheckDB 准备带真实切片的题目，便于验证来源复核。
func recheckDB(t *testing.T) (*Handler, context.Context, *sql.DB) {
	t.Helper()
	dsn := os.Getenv("MYSQL_TEST_DSN")
	if dsn == "" {
		t.Skip("MYSQL_TEST_DSN 未设置，跳过重新自检集成测试")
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
	exec(`INSERT INTO classrooms(id,name,owner_id,invite_code) VALUES(?,?,?,?)`, recheckClass, "自检班", "u-teacher", "invite-rc")
	exec(`INSERT INTO handouts(id,class_id,title,filename,stored_name,size,mime) VALUES('handout-1',?,?,?,?,?,?)`,
		recheckClass, "讲义", "讲义.pdf", "stored-1", 10, "application/pdf")
	exec(`INSERT INTO knowledge_profiles(id,model,dimensions,preprocessing_version,similarity_threshold,active)
		VALUES('profile-1','m',4,'v1',0.35,1)`)
	exec(`INSERT INTO knowledge_documents(handout_id,class_id,content_hash,status) VALUES('handout-1',?,?,?)`,
		recheckClass, "h", "ready")
	exec(`INSERT INTO knowledge_generations(id,handout_id,class_id,profile_id,content_hash,parser_version,status)
		VALUES('gen-1','handout-1',?,'profile-1','h','p','ready')`, recheckClass)
	exec(`UPDATE knowledge_documents SET active_generation_id='gen-1' WHERE handout_id='handout-1'`)
	exec(`INSERT INTO knowledge_chunks(id,generation_id,class_id,handout_id,ordinal,char_start,char_end,content,locator)
		VALUES(?,?,?,?,1,100,110,?,?)`, recheckChunkID, "gen-1", recheckClass, "handout-1",
		"网络层负责路由与转发", `{"type":"page","start":1,"end":1}`)

	exec(`INSERT INTO question_papers(id,class_id,title,status,version,requested_count) VALUES('paper-1',?,?,'draft',1,1)`,
		recheckClass, "练习")
	exec(`INSERT INTO generation_runs(id,class_id,created_by,paper_id,mode,status,parameters_json,source_snapshot_json,
		prompt_version,model_config_version,requested_count)
		VALUES('run-1',?,'u-teacher','paper-1','production','succeeded','{}','{}','v1','m1',1)`, recheckClass)
	exec(`INSERT INTO generation_slots(id,class_id,run_id,ordinal,type,difficulty,status,attempts)
		VALUES('slot-1',?,'run-1',0,'single_choice','easy','accepted',1)`, recheckClass)
	exec(`INSERT INTO question_items(id,class_id,run_id,slot_id,revision,type,stem,options_json,answer_json,
		explanation,difficulty,knowledge_points_json,review_state,check_state,source_validity,content_hash)
		VALUES('item-1',?,'run-1','slot-1',1,'single_choice','哪一层负责路由？',
		'[{"id":"A","text":"物理层"},{"id":"B","text":"网络层"},{"id":"C","text":"传输层"},{"id":"D","text":"应用层"}]',
		'"B"','解析','easy','["OSI"]','draft','pending','valid','hash-1')`, recheckClass)
	exec(`INSERT INTO question_sources(id,class_id,item_id,item_revision,handout_id,generation_id,chunk_id,ordinal,
		locator_json,char_start,char_end,quote,content_hash)
		VALUES('src-1',?, 'item-1',1,'handout-1','gen-1',?,1,'{"type":"page","start":1,"end":1}',103,107,'负责路由','hash-s')`,
		recheckClass, recheckChunkID)
	exec(`INSERT INTO question_paper_items(class_id,paper_id,item_id,item_revision,position) VALUES(?,'paper-1','item-1',1,1)`, recheckClass)

	promptStore := prompt.NewStore(db)
	if _, err = promptStore.EnsureDefault(ctx, "u-teacher"); err != nil {
		t.Fatal(err)
	}
	platform := fakePlatform{user: authz.User{ID: "u-teacher", Role: "teacher"}, member: authz.Membership{Owner: true}}
	handler := New(platform, Options{
		Origin: "http://example.test", Sources: provenance.NewStore(db), Runs: plan.NewStore(db),
		Catalog: sources.NewStore(db), Prompts: promptStore,
		Eval: NewEvalStore(db), Annotations: evalannotation.NewStore(db),
		Items: NewItemStore(db), Papers: NewPaperStore(db),
	})
	return handler, ctx, db
}

func recheckPath() string {
	return "/api/classes/" + recheckClass + "/quiz/items/item-1/recheck"
}

func recheck(handler http.Handler) (int, map[string]any) {
	rec := itemRequest(handler, http.MethodPost, recheckPath(), nil)
	var payload map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &payload)
	return rec.Code, payload
}

// 来源与结构都合规时自检通过，并写入一条新的自检记录。
func TestRecheckPasses(t *testing.T) {
	handler, _, db := recheckDB(t)
	code, payload := recheck(handler)
	if code != http.StatusOK {
		t.Fatalf("重新自检应成功: %d %+v", code, payload)
	}
	if payload["check_state"] != "pass" || payload["source_validity"] != "valid" {
		t.Fatalf("自检结果不正确: %+v", payload)
	}
	var records int
	if err := db.QueryRowContext(context.Background(),
		`SELECT COUNT(*) FROM question_checks WHERE item_id='item-1'`).Scan(&records); err != nil {
		t.Fatal(err)
	}
	if records != 1 {
		t.Fatalf("应写入一条自检记录，实际 %d", records)
	}
}

// 活动代次切换后自检失败，且来源标记为失效。
func TestRecheckDetectsStaleGeneration(t *testing.T) {
	handler, ctx, db := recheckDB(t)
	if _, err := db.ExecContext(ctx, `INSERT INTO knowledge_generations(id,handout_id,class_id,profile_id,content_hash,parser_version,status)
		VALUES('gen-2','handout-1',?,'profile-1','h','p','ready')`, recheckClass); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `UPDATE knowledge_documents SET active_generation_id='gen-2' WHERE handout_id='handout-1'`); err != nil {
		t.Fatal(err)
	}
	code, payload := recheck(handler)
	if code != http.StatusOK {
		t.Fatalf("自检失败也应返回 200 详情: %d", code)
	}
	if payload["check_state"] != "fail" || payload["source_validity"] != "invalid" {
		t.Fatalf("应判定来源失效: %+v", payload)
	}
}

// 引用原文与切片内容不一致时自检失败。
func TestRecheckDetectsQuoteMismatch(t *testing.T) {
	handler, ctx, db := recheckDB(t)
	if _, err := db.ExecContext(ctx, `UPDATE question_sources SET quote='传输层' WHERE id='src-1'`); err != nil {
		t.Fatal(err)
	}
	code, payload := recheck(handler)
	if code != http.StatusOK {
		t.Fatalf("应返回 200: %d", code)
	}
	if payload["check_state"] != "fail" {
		t.Fatalf("引用不一致应失败: %+v", payload)
	}
	check, _ := payload["check"].(map[string]any)
	codes, _ := check["codes"].([]any)
	found := false
	for _, item := range codes {
		if item == "QUOTE_MISMATCH" {
			found = true
		}
	}
	if !found {
		t.Fatalf("应记录 QUOTE_MISMATCH，实际 %+v", codes)
	}
}

// 结构不合规（如题干为空）时自检失败。
func TestRecheckDetectsStructuralProblem(t *testing.T) {
	handler, ctx, db := recheckDB(t)
	if _, err := db.ExecContext(ctx, `UPDATE question_items SET stem='   ' WHERE id='item-1'`); err != nil {
		t.Fatal(err)
	}
	_, payload := recheck(handler)
	if payload["check_state"] != "fail" {
		t.Fatalf("空题干应判定失败: %+v", payload)
	}
}
