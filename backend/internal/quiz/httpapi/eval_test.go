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
	evalClass     = "class-eval"
	evalDatasetID = "ds@v1"
	evalRunID     = "run-eval"
)

// evalDB 准备评测所需的班级、评测集、运行与结果行。
func evalDB(t *testing.T) (*Handler, *Handler, *Handler, context.Context, *sql.DB) {
	t.Helper()
	dsn := os.Getenv("MYSQL_TEST_DSN")
	if dsn == "" {
		t.Skip("MYSQL_TEST_DSN 未设置，跳过评测接口集成测试")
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
	for _, user := range []string{"u-teacher", "u-b", "u-c"} {
		exec(`INSERT INTO users(id,username,name,password_hash,role) VALUES(?,?,?,?,?)`, user, user, user, "x", "teacher")
	}
	exec(`INSERT INTO classrooms(id,name,owner_id,invite_code) VALUES(?,?,?,?)`, evalClass, "评测班", "u-teacher", "invite-e")
	exec(`INSERT INTO eval_datasets(id,class_id,version,split,manifest_hash,source_versions_json,rubric_version)
		VALUES(?,?,1,'development','hash-ds','{}','rules-v1')`, evalDatasetID, evalClass)
	for index := 1; index <= 2; index++ {
		exec(`INSERT INTO eval_cases(id,class_id,dataset_id,task_kind,input_json,expected_json,topic_labels_json,source_refs_json)
			VALUES(?,?,?,'qa','{"question":"q"}','{"answerable":true}','["OSI"]','{}')`, evalCaseID(index), evalClass, evalDatasetID)
	}
	exec(`INSERT INTO eval_runs(id,class_id,dataset_id,config_json,config_hash,status)
		VALUES(?,?,?,'{"dataset_id":"ds","dataset_version":1,"prompt_version":"v1","semantic_check":true,"repeat_count":1}','cfg','completed')`,
		evalRunID, evalClass, evalDatasetID)
	for index := 1; index <= 2; index++ {
		exec(`INSERT INTO eval_results(id,class_id,eval_run_id,case_id,repeat_no) VALUES(?,?,?,?,1)`,
			evalResultID(index), evalClass, evalRunID, evalCaseID(index))
	}

	promptStore := prompt.NewStore(db)
	if _, err = promptStore.EnsureDefault(ctx, "u-teacher"); err != nil {
		t.Fatal(err)
	}
	build := func(userID string) *Handler {
		platform := fakePlatform{
			user:   authz.User{ID: userID, Role: "teacher"},
			member: authz.Membership{Owner: true},
		}
		return New(platform, Options{
			Origin: "http://example.test", Sources: provenance.NewStore(db), Runs: plan.NewStore(db),
			Catalog: sources.NewStore(db), Prompts: promptStore,
			Eval: NewEvalStore(db), Annotations: evalannotation.NewStore(db),
		})
	}
	return build("u-teacher"), build("u-b"), build("u-c"), ctx, db
}

func evalCaseID(index int) string   { return evalDatasetID + "/case-" + string(rune('0'+index)) }
func evalResultID(index int) string { return "res-" + string(rune('0'+index)) }

// evalCall 发送一次评测接口请求。
func evalCall(handler http.Handler, method, path string, body any) *httptest.ResponseRecorder {
	var reader *bytes.Reader
	if body == nil {
		reader = bytes.NewReader(nil)
	} else {
		encoded, _ := json.Marshal(body)
		reader = bytes.NewReader(encoded)
	}
	request := httptest.NewRequest(method, path, reader)
	request.Host = "example.test"
	request.Header.Set("X-Request-ID", "req-eval")
	request.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	return recorder
}

func decodeEvalJSON(t *testing.T, recorder *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var payload map[string]any
	if err := json.Unmarshal(recorder.Body.Bytes(), &payload); err != nil {
		t.Fatalf("响应不是 JSON: %v（%s）", err, recorder.Body.String())
	}
	return payload
}

func evalLabels(correct bool) map[string]any {
	return map[string]any{
		"answer_correct": correct, "source_correct": correct,
		"unambiguous": true, "difficulty_match": true,
		"topic_labels": []string{"OSI"},
	}
}

// 完成但标注不足时呈现 awaiting_annotation；两人标完后变为 completed。
func TestEvalRunAwaitingAnnotation(t *testing.T) {
	teacher, second, _, _, _ := evalDB(t)
	path := "/api/classes/" + evalClass + "/quiz/eval/runs/" + evalRunID

	payload := decodeEvalJSON(t, evalCall(teacher, http.MethodGet, path, nil))
	if payload["status"] != "awaiting_annotation" {
		t.Fatalf("未标注时应为 awaiting_annotation，实际 %v", payload["status"])
	}
	if payload["annotation_status"] != "pending" {
		t.Fatalf("标注状态应为 pending，实际 %v", payload["annotation_status"])
	}

	for index := 1; index <= 2; index++ {
		for _, handler := range []http.Handler{teacher, second} {
			body := map[string]any{"result_id": evalResultID(index), "rubric_version": "rules-v1",
				"labels": evalLabels(true), "expected_annotation_version": 0}
			rec := evalCall(handler, http.MethodPost, path+"/annotations", body)
			if rec.Code != http.StatusOK {
				t.Fatalf("提交标注失败: %d %s", rec.Code, rec.Body.String())
			}
		}
	}

	payload = decodeEvalJSON(t, evalCall(teacher, http.MethodGet, path, nil))
	if payload["status"] != "completed" {
		t.Fatalf("标注齐备后应为 completed，实际 %v", payload["status"])
	}
	if payload["annotation_status"] != "complete" {
		t.Fatalf("标注状态应为 complete，实际 %v", payload["annotation_status"])
	}
}

// 指标缺失时省略 metrics 字段，不用 0 冒充。
func TestEvalRunWithoutMetricsOmitsField(t *testing.T) {
	teacher, _, _, _, _ := evalDB(t)
	path := "/api/classes/" + evalClass + "/quiz/eval/runs/" + evalRunID
	payload := decodeEvalJSON(t, evalCall(teacher, http.MethodGet, path, nil))
	if _, present := payload["metrics"]; present {
		t.Fatalf("没有指标时不应出现 metrics 字段: %+v", payload["metrics"])
	}
}

// 报告下载：有报告返回附件头与正文，没有报告返回 409。
func TestEvalReportDownload(t *testing.T) {
	teacher, _, _, ctx, db := evalDB(t)
	path := "/api/classes/" + evalClass + "/quiz/eval/runs/" + evalRunID + "/report"

	rec := evalCall(teacher, http.MethodGet, path, nil)
	if rec.Code != http.StatusConflict {
		t.Fatalf("报告未生成时应 409，实际 %d", rec.Code)
	}

	if _, err := db.ExecContext(ctx, `UPDATE eval_runs SET report_json=? WHERE id=?`,
		`{"schema_version":1,"run_id":"run-eval"}`, evalRunID); err != nil {
		t.Fatal(err)
	}
	rec = evalCall(teacher, http.MethodGet, path, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("应返回 200，实际 %d", rec.Code)
	}
	if disposition := rec.Header().Get("Content-Disposition"); disposition == "" {
		t.Fatal("缺少 Content-Disposition 附件头")
	}
	var reportBody map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &reportBody); err != nil {
		t.Fatalf("报告正文不是 JSON: %v", err)
	}
	if reportBody["run_id"] != evalRunID {
		t.Fatalf("报告正文不正确: %s", rec.Body.String())
	}
}

// 标注版本冲突：过期版本返回 409，正确版本自增。
func TestAnnotationVersionConflict(t *testing.T) {
	teacher, _, _, _, _ := evalDB(t)
	path := "/api/classes/" + evalClass + "/quiz/eval/runs/" + evalRunID + "/annotations"
	body := map[string]any{"result_id": evalResultID(1), "rubric_version": "rules-v1",
		"labels": evalLabels(true), "expected_annotation_version": 0}

	rec := evalCall(teacher, http.MethodPost, path, body)
	if rec.Code != http.StatusOK {
		t.Fatalf("首次标注应成功: %d %s", rec.Code, rec.Body.String())
	}
	payload := decodeEvalJSON(t, rec)
	if payload["version"] != float64(1) {
		t.Fatalf("首次版本应为 1，实际 %v", payload["version"])
	}

	// 仍按版本 0 提交应冲突。
	if rec := evalCall(teacher, http.MethodPost, path, body); rec.Code != http.StatusConflict {
		t.Fatalf("过期版本应 409，实际 %d", rec.Code)
	}

	body["expected_annotation_version"] = 1
	body["labels"] = evalLabels(false)
	rec = evalCall(teacher, http.MethodPost, path, body)
	if rec.Code != http.StatusOK {
		t.Fatalf("正确版本应成功: %d %s", rec.Code, rec.Body.String())
	}
	if version := decodeEvalJSON(t, rec)["version"]; version != float64(2) {
		t.Fatalf("更新后版本应为 2，实际 %v", version)
	}
}

// 裁定守卫：参与标注者不能裁定；缺原因 422；第三方带合法标注 id 与原因可裁定。
func TestAdjudicationGuards(t *testing.T) {
	teacher, second, third, ctx, db := evalDB(t)
	base := "/api/classes/" + evalClass + "/quiz/eval/runs/" + evalRunID
	annotationPath := base + "/annotations"
	for index, handler := range []http.Handler{teacher, second} {
		body := map[string]any{"result_id": evalResultID(1), "rubric_version": "rules-v1",
			"labels": evalLabels(index == 1), "expected_annotation_version": 0}
		if rec := evalCall(handler, http.MethodPost, annotationPath, body); rec.Code != http.StatusOK {
			t.Fatalf("准备标注失败: %d %s", rec.Code, rec.Body.String())
		}
	}

	ids := make([]string, 0, 2)
	rows, err := db.QueryContext(ctx, `SELECT id FROM eval_annotations WHERE result_id=? AND adjudicated=0 ORDER BY created_at`, evalResultID(1))
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var id string
		if err = rows.Scan(&id); err != nil {
			t.Fatal(err)
		}
		ids = append(ids, id)
	}
	rows.Close()
	if len(ids) != 2 {
		t.Fatalf("应有两份独立标注，实际 %d", len(ids))
	}

	adjudicationPath := base + "/adjudications"
	valid := map[string]any{"result_id": evalResultID(1), "annotation_ids": ids,
		"final_labels": evalLabels(true), "reason": "以原文为准"}

	// 参与标注的人裁定：403。
	if rec := evalCall(teacher, http.MethodPost, adjudicationPath, valid); rec.Code != http.StatusForbidden {
		t.Fatalf("标注者裁定应 403，实际 %d %s", rec.Code, rec.Body.String())
	}

	// 缺原因：422。
	missingReason := map[string]any{"result_id": evalResultID(1), "annotation_ids": ids,
		"final_labels": evalLabels(true), "reason": ""}
	if rec := evalCall(third, http.MethodPost, adjudicationPath, missingReason); rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("缺原因应 422，实际 %d %s", rec.Code, rec.Body.String())
	}

	// 第三方合法裁定：200，且回显引用与原因。
	rec := evalCall(third, http.MethodPost, adjudicationPath, valid)
	if rec.Code != http.StatusOK {
		t.Fatalf("第三方裁定应成功: %d %s", rec.Code, rec.Body.String())
	}
	payload := decodeEvalJSON(t, rec)
	if payload["reason"] != "以原文为准" || payload["adjudicator_id"] != "u-c" {
		t.Fatalf("裁定回显不正确: %+v", payload)
	}
	if len(payload["annotation_ids"].([]any)) != 2 {
		t.Fatalf("应回显引用的两份标注: %+v", payload["annotation_ids"])
	}
}
