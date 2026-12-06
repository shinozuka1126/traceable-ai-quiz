package httpapi

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

// controlRequest 发送带自定义头的 JSON 请求，供任务控制端点测试复用。
func controlRequest(handler http.Handler, method, path string, body any, headers map[string]string) *httptest.ResponseRecorder {
	var request *http.Request
	if body == nil {
		request = httptest.NewRequest(method, path, nil)
	} else {
		encoded, _ := json.Marshal(body)
		request = httptest.NewRequest(method, path, bytes.NewReader(encoded))
	}
	request.Host = "example.test"
	request.Header.Set("X-Request-ID", "req-control")
	request.Header.Set("Content-Type", "application/json")
	for key, value := range headers {
		request.Header.Set(key, value)
	}
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	return recorder
}

func controlBody(t *testing.T, recorder *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var payload map[string]any
	if err := json.Unmarshal(recorder.Body.Bytes(), &payload); err != nil {
		t.Fatalf("响应不是 JSON: %v（%s）", err, recorder.Body.String())
	}
	return payload
}

func sourcesPath() string { return "/api/classes/" + paperClass + "/quiz/sources" }

func TestListSourcesReturnsOnlyPublishedHandouts(t *testing.T) {
	handler, _, db := papersDB(t, 1)
	// 未发布讲义（没有 knowledge_documents）不应出现在选材列表。
	if _, err := db.Exec(`INSERT INTO handouts(id,class_id,title,filename,stored_name,size,mime)
		VALUES('handout-2',?,?,?,?,?,?)`, paperClass, "未索引讲义", "other.txt", "stored-2", 8, "text/plain"); err != nil {
		t.Fatal(err)
	}
	rec := controlRequest(handler, http.MethodGet, sourcesPath(), nil, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d，body=%s", rec.Code, rec.Body.String())
	}
	payload := controlBody(t, rec)
	items, _ := payload["items"].([]any)
	if len(items) != 1 {
		t.Fatalf("应只返回 1 份已发布讲义，实际 %d：%v", len(items), payload)
	}
	item := items[0].(map[string]any)
	if item["handout_id"] != "handout-1" || item["generation_id"] != "gen-active" {
		t.Fatalf("选材摘要不正确: %v", item)
	}
	types, _ := item["locator_types"].([]any)
	if len(types) != 2 || types[0] != "all" || types[1] != "pdf_page" {
		t.Fatalf("PDF 应支持 all/pdf_page，实际 %v", types)
	}
	if item["max_ordinal"] != float64(0) {
		t.Fatalf("max_ordinal 应为 0，实际 %v", item["max_ordinal"])
	}
	if _, ok := item["updated_at"].(string); !ok {
		t.Fatalf("缺少 updated_at: %v", item)
	}

	if rec := controlRequest(handler, http.MethodGet, sourcesPath()+"?handout_id=handout-1", nil, nil); rec.Code != http.StatusOK {
		t.Fatalf("按讲义过滤应 200，实际 %d", rec.Code)
	}
	if rec := controlRequest(handler, http.MethodGet, sourcesPath()+"?handout_id=missing", nil, nil); rec.Code != http.StatusOK {
		t.Fatalf("不存在的讲义过滤应返回空列表，实际 %d", rec.Code)
	} else if len(controlBody(t, rec)["items"].([]any)) != 0 {
		t.Fatal("不存在的讲义不应返回条目")
	}
	for _, query := range []string{"sort=title", "limit=0", "limit=101", "limit=abc", "cursor=bad"} {
		rec := controlRequest(handler, http.MethodGet, sourcesPath()+"?"+query, nil, nil)
		if rec.Code != http.StatusUnprocessableEntity {
			t.Fatalf("%s 应为 422，实际 %d", query, rec.Code)
		}
	}
}

func TestListSourcesIsClassScoped(t *testing.T) {
	handler, _, db := papersDB(t, 1)
	if _, err := db.Exec(`INSERT INTO classrooms(id,name,owner_id,invite_code) VALUES('class-b','班级 B','u-teacher','invite-b')`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO handouts(id,class_id,title,filename,stored_name,size,mime)
		VALUES('handout-b','class-b','他班讲义','x.pdf','stored-b',10,'application/pdf')`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO knowledge_documents(handout_id,class_id,content_hash,status) VALUES('handout-b','class-b','h','ready')`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO knowledge_generations(id,handout_id,class_id,profile_id,content_hash,parser_version,status)
		VALUES('gen-b','handout-b','class-b','profile-1','h','p','ready')`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`UPDATE knowledge_documents SET active_generation_id='gen-b' WHERE handout_id='handout-b'`); err != nil {
		t.Fatal(err)
	}
	payload := controlBody(t, controlRequest(handler, http.MethodGet, sourcesPath(), nil, nil))
	for _, raw := range payload["items"].([]any) {
		if raw.(map[string]any)["handout_id"] == "handout-b" {
			t.Fatal("不应返回其他班级的讲义")
		}
	}
}

func TestGetRunReturnsFrozenParametersAndTimeline(t *testing.T) {
	handler, _, db := papersDB(t, 1)
	parameters := `{"title":"练习","sources":[{"handout_id":"handout-1","scope":{"kind":"all"}}],"question_count":1,"type_counts":{"single_choice":1,"true_false":0,"fill_blank":0},"difficulty_counts":{"easy":1,"medium":0,"hard":0}}`
	if _, err := db.Exec(`UPDATE generation_runs SET parameters_json=?,error_code='',started_at='2026-01-01 00:00:00'
		WHERE id='run-1'`, parameters); err != nil {
		t.Fatal(err)
	}
	rec := controlRequest(handler, http.MethodGet, "/api/classes/"+paperClass+"/quiz/runs/run-1", nil, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d，body=%s", rec.Code, rec.Body.String())
	}
	payload := controlBody(t, rec)
	if payload["status"] != "succeeded" || payload["requested_count"] != float64(1) || payload["mode"] != "production" {
		t.Fatalf("任务详情不正确: %v", payload)
	}
	params, _ := payload["parameters"].(map[string]any)
	if params["title"] != "练习" {
		t.Fatalf("应返回冻结参数: %v", payload["parameters"])
	}
	if payload["error_code"] != nil {
		t.Fatalf("error_code 应为 null: %v", payload["error_code"])
	}
	if _, ok := payload["started_at"].(string); !ok {
		t.Fatalf("started_at 应为时间字符串: %v", payload["started_at"])
	}
	if payload["finished_at"] != nil {
		t.Fatalf("finished_at 应为 null: %v", payload["finished_at"])
	}

	for _, path := range []string{
		"/api/classes/" + paperClass + "/quiz/runs/missing",
	} {
		if rec := controlRequest(handler, http.MethodGet, path, nil, nil); rec.Code != http.StatusNotFound {
			t.Fatalf("%s 应为 404，实际 %d", path, rec.Code)
		}
	}
	if rec := controlRequest(handler, http.MethodGet, "/api/classes/"+paperClass+"/quiz/runs/run-1?foo=1", nil, nil); rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("未知查询参数应 422，实际 %d", rec.Code)
	}
}

func TestGetRunHidesEvaluationAndForeignRuns(t *testing.T) {
	handler, _, db := papersDB(t, 1)
	if _, err := db.Exec(`INSERT INTO generation_runs(id,class_id,created_by,mode,status,parameters_json,
		source_snapshot_json,prompt_version,model_config_version,requested_count)
		VALUES('run-eval',?,'u-teacher','evaluation','succeeded','{}','{}','v1','m1',1)`, paperClass); err != nil {
		t.Fatal(err)
	}
	if rec := controlRequest(handler, http.MethodGet, "/api/classes/"+paperClass+"/quiz/runs/run-eval", nil, nil); rec.Code != http.StatusNotFound {
		t.Fatalf("评测任务应 404，实际 %d body=%s", rec.Code, rec.Body.String())
	}
	if _, err := db.Exec(`INSERT INTO classrooms(id,name,owner_id,invite_code) VALUES('class-b','班级 B','u-teacher','invite-b')`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO generation_runs(id,class_id,created_by,status,parameters_json,
		source_snapshot_json,prompt_version,model_config_version,requested_count)
		VALUES('run-b','class-b','u-teacher','queued','{}','{}','v1','m1',1)`); err != nil {
		t.Fatal(err)
	}
	if rec := controlRequest(handler, http.MethodGet, "/api/classes/"+paperClass+"/quiz/runs/run-b", nil, nil); rec.Code != http.StatusNotFound {
		t.Fatalf("跨班任务应 404，实际 %d body=%s", rec.Code, rec.Body.String())
	}
}

func TestCancelRunIsIdempotent(t *testing.T) {
	handler, _, db := papersDB(t, 1)
	if _, err := db.Exec(`INSERT INTO generation_runs(id,class_id,created_by,status,parameters_json,
		source_snapshot_json,prompt_version,model_config_version,requested_count)
		VALUES('run-queued',?,'u-teacher','queued','{}','{}','v1','m1',1)`, paperClass); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO quiz_jobs(id,class_id,kind,business_id,status) VALUES('job-1',?,'generation','run-queued','queued')`, paperClass); err != nil {
		t.Fatal(err)
	}
	path := "/api/classes/" + paperClass + "/quiz/runs/run-queued/cancel"
	rec := controlRequest(handler, http.MethodPost, path, nil, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("取消应 200，实际 %d（%s）", rec.Code, rec.Body.String())
	}
	if status := controlBody(t, rec)["status"]; status != "cancelled" {
		t.Fatalf("取消后状态应为 cancelled，实际 %v", status)
	}
	var jobStatus string
	if err := db.QueryRow(`SELECT status FROM quiz_jobs WHERE id='job-1'`).Scan(&jobStatus); err != nil {
		t.Fatal(err)
	}
	if jobStatus != "cancelled" {
		t.Fatalf("任务队列状态应 cancelled，实际 %s", jobStatus)
	}
	// 幂等：再次取消仍返回 200 与 cancelled。
	if rec := controlRequest(handler, http.MethodPost, path, nil, nil); rec.Code != http.StatusOK || controlBody(t, rec)["status"] != "cancelled" {
		t.Fatalf("重复取消应幂等，实际 %d %s", rec.Code, rec.Body.String())
	}
	if rec := controlRequest(handler, http.MethodPost, "/api/classes/"+paperClass+"/quiz/runs/missing/cancel", nil, nil); rec.Code != http.StatusNotFound {
		t.Fatalf("不存在任务应 404，实际 %d", rec.Code)
	}
	if rec := controlRequest(handler, http.MethodPost, path+"?foo=1", nil, nil); rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("未知查询参数应 422，实际 %d", rec.Code)
	}
}

func regenerateBody(version int, reason any) map[string]any {
	body := map[string]any{"expected_version": version}
	if reason != nil {
		body["reason"] = reason
	}
	return body
}

func TestRegeneratePaperCreatesNewDraftAndReplays(t *testing.T) {
	handler, _, db := papersDB(t, 1)
	parameters := `{"title":"练习","sources":[{"handout_id":"handout-1","scope":{"kind":"all"}}],"question_count":1,"type_counts":{"single_choice":1,"true_false":0,"fill_blank":0},"difficulty_counts":{"easy":1,"medium":0,"hard":0},"include_explanation":true}`
	if _, err := db.Exec(`UPDATE generation_runs SET parameters_json=?,source_snapshot_json=?
		WHERE id='run-1'`, parameters, `[{"handout_id":"handout-1","scope":{"kind":"all"}}]`); err != nil {
		t.Fatal(err)
	}
	path := "/api/classes/" + paperClass + "/quiz/papers/" + paperID + "/regenerate"
	headers := map[string]string{"Idempotency-Key": "regen-1"}
	rec := controlRequest(handler, http.MethodPost, path, regenerateBody(1, "重生成"), headers)
	if rec.Code != http.StatusAccepted {
		t.Fatalf("整卷重生成应 202，实际 %d（%s）", rec.Code, rec.Body.String())
	}
	created := controlBody(t, rec)
	newRun := created["run_id"].(string)
	newPaper := created["paper_id"].(string)
	if newRun == "run-1" || newPaper == paperID {
		t.Fatalf("应创建新任务与新题卷: %v", created)
	}
	var status string
	var requested int
	if err := db.QueryRow(`SELECT status,requested_count FROM question_papers WHERE id=?`, newPaper).Scan(&status, &requested); err != nil {
		t.Fatal(err)
	}
	if status != "draft" || requested != 1 {
		t.Fatalf("新题卷应为 draft/1 题，实际 %s/%d", status, requested)
	}
	var oldStatus string
	if err := db.QueryRow(`SELECT status FROM question_papers WHERE id=?`, paperID).Scan(&oldStatus); err != nil {
		t.Fatal(err)
	}
	if oldStatus != "draft" {
		t.Fatalf("旧题卷不应被改写，实际 %s", oldStatus)
	}
	var operation string
	if err := db.QueryRow(`SELECT operation FROM request_idempotency WHERE idempotency_key='regen-1'`).Scan(&operation); err != nil {
		t.Fatal(err)
	}
	if operation != "regenerate_paper" {
		t.Fatalf("幂等操作应为 regenerate_paper，实际 %s", operation)
	}
	// 同键同体重放返回同一结果。
	replay := controlBody(t, controlRequest(handler, http.MethodPost, path, regenerateBody(1, "重生成"), headers))
	if replay["run_id"] != newRun || replay["paper_id"] != newPaper {
		t.Fatalf("同键重放应返回原结果: %v", replay)
	}
	// 同键不同体（reason 不同）应 409。
	if rec := controlRequest(handler, http.MethodPost, path, regenerateBody(1, "另一个理由"), headers); rec.Code != http.StatusConflict {
		t.Fatalf("同键不同体应 409，实际 %d", rec.Code)
	}
	// 版本过期应 409 PAPER_LOCKED。
	rec = controlRequest(handler, http.MethodPost, path, regenerateBody(2, nil), map[string]string{"Idempotency-Key": "regen-2"})
	if rec.Code != http.StatusConflict || controlBody(t, rec)["code"] != "PAPER_LOCKED" {
		t.Fatalf("版本冲突应 409 PAPER_LOCKED，实际 %d %s", rec.Code, rec.Body.String())
	}
	// 缺少幂等键应 422。
	if rec := controlRequest(handler, http.MethodPost, path, regenerateBody(1, nil), nil); rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("缺少幂等键应 422，实际 %d", rec.Code)
	}
}

func TestRegeneratePublishedPaperKeepsOldSnapshot(t *testing.T) {
	handler, _, db := papersDB(t, 1)
	parameters := `{"title":"练习","sources":[{"handout_id":"handout-1","scope":{"kind":"all"}}],"question_count":1,"type_counts":{"single_choice":1,"true_false":0,"fill_blank":0},"difficulty_counts":{"easy":1,"medium":0,"hard":0},"include_explanation":true}`
	if _, err := db.Exec(`UPDATE generation_runs SET parameters_json=?,source_snapshot_json=?
		WHERE id='run-1'`, parameters, `[{"handout_id":"handout-1","scope":{"kind":"all"}}]`); err != nil {
		t.Fatal(err)
	}
	if code, payload := publish(handler, 1, 1); code != http.StatusOK {
		t.Fatalf("前置发布失败: %d %v", code, payload)
	}
	path := "/api/classes/" + paperClass + "/quiz/papers/" + paperID + "/regenerate"
	rec := controlRequest(handler, http.MethodPost, path, regenerateBody(2, nil), map[string]string{"Idempotency-Key": "regen-pub"})
	if rec.Code != http.StatusAccepted {
		t.Fatalf("已发布卷重生成应 202，实际 %d（%s）", rec.Code, rec.Body.String())
	}
	var status string
	var version int
	if err := db.QueryRow(`SELECT status,version FROM question_papers WHERE id=?`, paperID).Scan(&status, &version); err != nil {
		t.Fatal(err)
	}
	if status != "published" || version != 2 {
		t.Fatalf("旧卷应保持 published/2，实际 %s/%d", status, version)
	}
}
