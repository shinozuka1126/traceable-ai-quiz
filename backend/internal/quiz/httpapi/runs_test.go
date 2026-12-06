package httpapi

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"testing"
)

type testDeps struct{ db *sql.DB }

// httpapiWithDeps 复用 handler_test 的种子数据，额外暴露数据库句柄。
func httpapiWithDeps(t *testing.T) (*Handler, testDeps) {
	t.Helper()
	handler, _, db, _ := httpapiDB(t)
	return handler, testDeps{db: db}
}

// seedRun 插入一条指定状态与创建时间的任务。创建时间相同用于验证稳定分页。
func seedRun(t *testing.T, handlerDeps testDeps, id, classID, status, createdAt string) {
	t.Helper()
	query := `INSERT INTO generation_runs(id,class_id,created_by,parameters_json,source_snapshot_json,
		prompt_version,model_config_version,requested_count,status,created_at)
		VALUES(?,?,'u-teacher','{}','{}','p1','m1',1,?,?)`
	if _, err := handlerDeps.db.Exec(query, id, classID, status, createdAt); err != nil {
		t.Fatalf("插入任务失败: %v", err)
	}
}

func listRuns(t *testing.T, handler http.Handler, query string) (int, map[string]any) {
	t.Helper()
	path := "/api/classes/" + testClass + "/quiz/runs"
	if query != "" {
		path += "?" + query
	}
	rec := doRequest(handler, path, fakePlatform{})
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("响应不是 JSON: %v（%s）", err, rec.Body.String())
	}
	return rec.Code, body
}

// 同一时间戳的 3 条记录必须不漏不重：游标同时携带 created_at 与 id。
func TestListRunsStablePaginationOnEqualTimestamps(t *testing.T) {
	handler, deps := httpapiWithDeps(t)
	if _, err := deps.db.Exec(`DELETE FROM question_sources`); err != nil {
		t.Fatal(err)
	}
	if _, err := deps.db.Exec(`DELETE FROM question_items`); err != nil {
		t.Fatal(err)
	}
	if _, err := deps.db.Exec(`DELETE FROM generation_slots`); err != nil {
		t.Fatal(err)
	}
	if _, err := deps.db.Exec(`DELETE FROM generation_runs`); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"run-a", "run-b", "run-c"} {
		seedRun(t, deps, id, testClass, "queued", "2026-01-01 00:00:00")
	}

	seen := []string{}
	cursor := ""
	for page := 0; page < 5; page++ {
		query := "limit=1"
		if cursor != "" {
			query += "&cursor=" + cursor
		}
		code, body := listRuns(t, handler, query)
		if code != http.StatusOK {
			t.Fatalf("第 %d 页 status = %d body=%v", page+1, code, body)
		}
		items := body["items"].([]any)
		if len(items) != 1 {
			t.Fatalf("第 %d 页应恰好 1 条，实际 %d", page+1, len(items))
		}
		seen = append(seen, items[0].(map[string]any)["id"].(string))
		next, hasNext := body["next_cursor"].(string)
		if !hasNext || next == "" {
			break
		}
		cursor = next
	}
	if len(seen) != 3 {
		t.Fatalf("应取到 3 条，实际 %v", seen)
	}
	unique := map[string]bool{}
	for _, id := range seen {
		unique[id] = true
	}
	if len(unique) != 3 {
		t.Fatalf("分页出现重复: %v", seen)
	}
	// created_at 相同时按 id 降序：run-c、run-b、run-a。
	want := []string{"run-c", "run-b", "run-a"}
	for index, id := range want {
		if seen[index] != id {
			t.Fatalf("第 %d 条 = %s，期望 %s（%v）", index+1, seen[index], id, seen)
		}
	}
}

func TestListRunsFiltersByStatus(t *testing.T) {
	handler, deps := httpapiWithDeps(t)
	seedRun(t, deps, "run-queued", testClass, "queued", "2026-01-02 00:00:00")
	seedRun(t, deps, "run-failed", testClass, "failed", "2026-01-03 00:00:00")

	code, body := listRuns(t, handler, "status=failed&limit=100")
	if code != http.StatusOK {
		t.Fatalf("status = %d", code)
	}
	items := body["items"].([]any)
	if len(items) != 1 || items[0].(map[string]any)["status"] != "failed" {
		t.Fatalf("筛选结果不正确: %v", body)
	}
}

func TestListRunsRejectsStrictFiltering(t *testing.T) {
	handler, _ := httpapiWithDeps(t)
	cases := []string{
		"status=unknown",
		"sort=created_at",
		"limit=0",
		"limit=101",
		"limit=abc",
		"cursor=not-base64",
	}
	for _, query := range cases {
		t.Run(query, func(t *testing.T) {
			code, body := listRuns(t, handler, query)
			if code != http.StatusUnprocessableEntity {
				t.Fatalf("%s 应为 422，实际 %d", query, code)
			}
			if body["code"] != "VALIDATION_ERROR" {
				t.Fatalf("错误码 = %v", body["code"])
			}
		})
	}
}

func TestListRunsIsClassScoped(t *testing.T) {
	handler, deps := httpapiWithDeps(t)
	if _, err := deps.db.Exec(`INSERT INTO classrooms(id,name,owner_id,invite_code) VALUES('class-b','班级 B','u-teacher','invite-b')`); err != nil {
		t.Fatal(err)
	}
	seedRun(t, deps, "run-other", "class-b", "queued", "2026-01-04 00:00:00")

	code, body := listRuns(t, handler, "limit=100")
	if code != http.StatusOK {
		t.Fatalf("status = %d", code)
	}
	for _, raw := range body["items"].([]any) {
		if raw.(map[string]any)["id"] == "run-other" {
			t.Fatalf("不应返回其他班级的任务: %v", body)
		}
	}
}

// 错配来源必须 404，且响应里不得出现原文地址或引用正文。
func TestMismatchedSourceLeaksNothing(t *testing.T) {
	handler, deps := httpapiWithDeps(t)
	if _, err := deps.db.Exec(`INSERT INTO generation_slots(id,class_id,run_id,ordinal,type,difficulty)
		VALUES('slot-2',?, 'run-1',1,'single_choice','easy')`, testClass); err != nil {
		t.Fatalf("插入题位失败: %v", err)
	}
	if _, err := deps.db.Exec(`INSERT INTO question_items(id,class_id,run_id,slot_id,type,stem,options_json,answer_json,difficulty,knowledge_points_json,content_hash)
		VALUES('item-2',?, 'run-1','slot-2','single_choice','题干','[]','"A"','easy','[]','h2')`, testClass); err != nil {
		t.Fatalf("插入题目失败: %v", err)
	}
	// 来源仍挂在 item-1；用 item-2 请求同一个来源必须 404，且不泄露定位或正文。
	rec := doRequest(handler, "/api/classes/"+testClass+"/quiz/items/item-2/sources/"+testSource, fakePlatform{})
	if rec.Code != http.StatusNotFound {
		t.Fatalf("错配题目应为 404，实际 %d（%s）", rec.Code, rec.Body.String())
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if _, has := body["content_url"]; has {
		t.Fatal("404 响应不得包含原文地址")
	}
	if _, has := body["quote"]; has {
		t.Fatal("404 响应不得包含引用正文")
	}
	if _, has := body["locator"]; has {
		t.Fatal("404 响应不得包含定位")
	}
}
