package httpapi

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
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
	itemClass = "class-items"
	itemRun   = "run-1"
	itemSlot  = "slot-1"
	itemID    = "item-1"
)

// itemsDB 准备带题目、来源与自检的班级。
func itemsDB(t *testing.T) (*Handler, context.Context, *sql.DB) {
	t.Helper()
	dsn := os.Getenv("MYSQL_TEST_DSN")
	if dsn == "" {
		t.Skip("MYSQL_TEST_DSN 未设置，跳过题目接口集成测试")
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
	exec(`INSERT INTO classrooms(id,name,owner_id,invite_code) VALUES(?,?,?,?)`, itemClass, "题目班", "u-teacher", "invite-i")
	exec(`INSERT INTO question_papers(id,class_id,title,status,version,requested_count) VALUES('paper-1',?,?,'draft',1,1)`,
		itemClass, "练习")
	exec(`INSERT INTO generation_runs(id,class_id,created_by,paper_id,mode,status,parameters_json,source_snapshot_json,
		prompt_version,model_config_version,requested_count)
		VALUES(?,?,'u-teacher','paper-1','production','succeeded','{}','{}','v1','m1',1)`, itemRun, itemClass)
	exec(`INSERT INTO generation_slots(id,class_id,run_id,ordinal,type,difficulty,status,attempts)
		VALUES(?,?,?,0,'single_choice','easy','accepted',1)`, itemSlot, itemClass, itemRun)
	exec(`INSERT INTO question_items(id,class_id,run_id,slot_id,revision,type,stem,options_json,answer_json,
		explanation,difficulty,knowledge_points_json,review_state,check_state,source_validity,content_hash)
		VALUES(?,?,?,?,1,'single_choice','哪一层负责路由？',
		'[{"id":"A","text":"物理层"},{"id":"B","text":"网络层"},{"id":"C","text":"传输层"},{"id":"D","text":"应用层"}]',
		'"B"','解析','easy','["OSI"]','draft','pass','valid','hash-1')`,
		itemID, itemClass, itemRun, itemSlot)
	exec(`INSERT INTO question_sources(id,class_id,item_id,item_revision,handout_id,generation_id,chunk_id,ordinal,
		locator_json,char_start,char_end,quote,content_hash)
		VALUES('src-1',?,?,1,'handout-1','gen-1','chunk-1',1,'{"type":"page","start":1,"end":1}',103,107,'负责路由','hash-s')`,
		itemClass, itemID)
	exec(`INSERT INTO question_checks(id,class_id,item_id,item_revision,overall,rule_version,judge_version,checks_json)
		VALUES('chk-1',?,?,1,'pass','rules-v1','j1','[{"code":"SCHEMA_INVALID","status":"pass","reason":"ok"}]')`,
		itemClass, itemID)
	exec(`INSERT INTO question_paper_items(class_id,paper_id,item_id,item_revision,position) VALUES(?,?,?,1,1)`,
		itemClass, "paper-1", itemID)

	promptStore := prompt.NewStore(db)
	if _, err = promptStore.EnsureDefault(ctx, "u-teacher"); err != nil {
		t.Fatal(err)
	}
	platform := fakePlatform{user: authz.User{ID: "u-teacher", Role: "teacher"}, member: authz.Membership{Owner: true}}
	handler := New(platform, Options{
		Origin: "http://example.test", Sources: provenance.NewStore(db), Runs: plan.NewStore(db),
		Catalog: sources.NewStore(db), Prompts: promptStore,
		Eval: NewEvalStore(db), Annotations: evalannotation.NewStore(db), Items: NewItemStore(db),
	})
	return handler, ctx, db
}

func itemPath(suffix string) string {
	return "/api/classes/" + itemClass + "/quiz/items/" + itemID + suffix
}

func itemRequest(handler http.Handler, method, path string, body any) *httptest.ResponseRecorder {
	var request *http.Request
	if body == nil {
		request = httptest.NewRequest(method, path, nil)
	} else {
		encoded, _ := json.Marshal(body)
		request = httptest.NewRequest(method, path, bytes.NewReader(encoded))
	}
	request.Host = "example.test"
	request.Header.Set("X-Request-ID", "req-item")
	request.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	return recorder
}

// 详情包含来源、自检与审核摘要。
func TestGetItemDetail(t *testing.T) {
	handler, _, _ := itemsDB(t)
	rec := itemRequest(handler, http.MethodGet, itemPath(""), nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("读取题目应成功: %d %s", rec.Code, rec.Body.String())
	}
	payload := decodeEvalJSON(t, rec)
	if payload["revision"] != float64(1) || payload["review_state"] != "draft" || payload["check_state"] != "pass" {
		t.Fatalf("题目字段不正确: %+v", payload)
	}
	sources, _ := payload["sources"].([]any)
	if len(sources) != 1 {
		t.Fatalf("应有一条来源，实际 %d", len(sources))
	}
	check, _ := payload["check"].(map[string]any)
	if check == nil || check["overall"] != "pass" {
		t.Fatalf("自检摘要不正确: %+v", payload["check"])
	}
}

// 编辑成功：修订 +1、审核回到 draft、自检回到 pending。
func TestPatchItemBumpsRevision(t *testing.T) {
	handler, _, _ := itemsDB(t)
	body := map[string]any{
		"expected_revision": 1,
		"stem":              "网络层的主要功能是什么？",
		"options": []map[string]string{
			{"id": "A", "text": "路由与转发"}, {"id": "B", "text": "加密"},
			{"id": "C", "text": "压缩"}, {"id": "D", "text": "渲染"},
		},
		"answer": "A", "difficulty": "easy", "knowledge_points": []string{"OSI"},
	}
	rec := itemRequest(handler, http.MethodPatch, itemPath(""), body)
	if rec.Code != http.StatusOK {
		t.Fatalf("编辑应成功: %d %s", rec.Code, rec.Body.String())
	}
	payload := decodeEvalJSON(t, rec)
	if payload["revision"] != float64(2) {
		t.Fatalf("修订应为 2，实际 %v", payload["revision"])
	}
	if payload["review_state"] != "draft" || payload["check_state"] != "pending" {
		t.Fatalf("编辑后应回到 draft/pending: %+v", payload)
	}
}

func TestPatchItemRejectsStaleRevision(t *testing.T) {
	handler, _, _ := itemsDB(t)
	body := map[string]any{"expected_revision": 9, "stem": "改", "answer": "A",
		"difficulty": "easy", "knowledge_points": []string{"OSI"},
		"options": []map[string]string{{"id": "A", "text": "甲"}, {"id": "B", "text": "乙"},
			{"id": "C", "text": "丙"}, {"id": "D", "text": "丁"}}}
	rec := itemRequest(handler, http.MethodPatch, itemPath(""), body)
	if rec.Code != http.StatusConflict {
		t.Fatalf("过期修订应 409，实际 %d %s", rec.Code, rec.Body.String())
	}
}

// 已发布试卷中的题目不可编辑。
func TestPatchItemRejectsPublishedPaper(t *testing.T) {
	handler, ctx, db := itemsDB(t)
	if _, err := db.ExecContext(ctx, `UPDATE question_papers SET status='published',published_at=NOW(6) WHERE id='paper-1'`); err != nil {
		t.Fatal(err)
	}
	body := map[string]any{"expected_revision": 1, "stem": "改", "answer": "A",
		"difficulty": "easy", "knowledge_points": []string{"OSI"},
		"options": []map[string]string{{"id": "A", "text": "甲"}, {"id": "B", "text": "乙"},
			{"id": "C", "text": "丙"}, {"id": "D", "text": "丁"}}}
	rec := itemRequest(handler, http.MethodPatch, itemPath(""), body)
	if rec.Code != http.StatusConflict {
		t.Fatalf("已发布卷应拒绝编辑，实际 %d %s", rec.Code, rec.Body.String())
	}
}

// 自检未通过不能批准；通过后可以批准。
func TestReviewItemRequiresPassedCheck(t *testing.T) {
	handler, ctx, db := itemsDB(t)
	rec := itemRequest(handler, http.MethodPost, itemPath("/review"),
		map[string]any{"expected_revision": 1, "decision": "approve"})
	if rec.Code != http.StatusOK {
		t.Fatalf("自检通过时应可批准: %d %s", rec.Code, rec.Body.String())
	}
	if state := decodeEvalJSON(t, rec)["review_state"]; state != "approved" {
		t.Fatalf("审核状态应为 approved，实际 %v", state)
	}

	// 重置为自检未通过后再批准应被拒。
	if _, err := db.ExecContext(ctx, `UPDATE question_items SET check_state='fail',review_state='draft' WHERE id=?`, itemID); err != nil {
		t.Fatal(err)
	}
	rec = itemRequest(handler, http.MethodPost, itemPath("/review"),
		map[string]any{"expected_revision": 1, "decision": "approve"})
	if rec.Code != http.StatusConflict {
		t.Fatalf("自检未通过应 409，实际 %d %s", rec.Code, rec.Body.String())
	}
}

func TestReviewRejectRequiresComment(t *testing.T) {
	handler, _, _ := itemsDB(t)
	rec := itemRequest(handler, http.MethodPost, itemPath("/review"),
		map[string]any{"expected_revision": 1, "decision": "reject"})
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("缺原因应 422，实际 %d", rec.Code)
	}
	rec = itemRequest(handler, http.MethodPost, itemPath("/review"),
		map[string]any{"expected_revision": 1, "decision": "reject", "comment": "答案有歧义"})
	if rec.Code != http.StatusOK {
		t.Fatalf("带原因驳回应成功: %d %s", rec.Code, rec.Body.String())
	}
	if state := decodeEvalJSON(t, rec)["review_state"]; state != "rejected" {
		t.Fatalf("审核状态应为 rejected，实际 %v", state)
	}
}
