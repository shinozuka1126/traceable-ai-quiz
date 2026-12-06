package httpapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const validSubmitBody = `{
  "title": "第一讲巩固练习",
  "sources": [{"handout_id": "handout-1", "scope": {"kind": "all"}}],
  "question_count": 2,
  "type_counts": {"single_choice": 1, "true_false": 1, "fill_blank": 0},
  "difficulty_counts": {"easy": 1, "medium": 1, "hard": 0}
}`

func postRun(handler http.Handler, key, body, origin string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(http.MethodPost, "/api/classes/"+testClass+"/quiz/runs", strings.NewReader(body))
	r.Host = "example.test"
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("X-Request-ID", "req-submit")
	if key != "" {
		r.Header.Set("Idempotency-Key", key)
	}
	if origin != "" {
		r.Header.Set("Origin", origin)
	}
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, r)
	return rec
}

func decodeBody(t *testing.T, rec *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("响应不是 JSON: %v（%s）", err, rec.Body.String())
	}
	return body
}

// 提交在单一事务内创建题卷、运行记录、题位与任务。
func TestSubmitRunCreatesJobAtomically(t *testing.T) {
	handler, deps := httpapiWithDeps(t)
	rec := postRun(handler, "key-1", validSubmitBody, "http://example.test")
	if rec.Code != http.StatusAccepted {
		t.Fatalf("status = %d，body=%s", rec.Code, rec.Body.String())
	}
	body := decodeBody(t, rec)
	runID := body["run_id"].(string)
	if runID == "" || body["paper_id"] == nil || body["status"] != "queued" {
		t.Fatalf("响应字段不正确: %v", body)
	}

	check := func(query string, want int, args ...any) {
		t.Helper()
		var got int
		if err := deps.db.QueryRow(query, args...).Scan(&got); err != nil {
			t.Fatalf("查询失败: %v", err)
		}
		if got != want {
			t.Fatalf("%s = %d，期望 %d", query, got, want)
		}
	}
	check(`SELECT COUNT(*) FROM generation_runs WHERE id=?`, 1, runID)
	check(`SELECT COUNT(*) FROM generation_slots WHERE run_id=?`, 2, runID)
	check(`SELECT COUNT(*) FROM quiz_jobs WHERE kind='generation' AND business_id=?`, 1, runID)
	check(`SELECT COUNT(*) FROM request_idempotency WHERE idempotency_key='key-1'`, 1)
	check(`SELECT COUNT(*) FROM question_papers WHERE id=(SELECT paper_id FROM generation_runs WHERE id=?)`, 1, runID)
}

// 同一幂等键与同一请求体：重放首次结果，不新建任务。
func TestSubmitRunReplaysIdempotentRequest(t *testing.T) {
	handler, deps := httpapiWithDeps(t)
	first := postRun(handler, "key-2", validSubmitBody, "http://example.test")
	if first.Code != http.StatusAccepted {
		t.Fatalf("首次提交失败: %d %s", first.Code, first.Body.String())
	}
	second := postRun(handler, "key-2", validSubmitBody, "http://example.test")
	if second.Code != http.StatusAccepted {
		t.Fatalf("重放应为 202，实际 %d %s", second.Code, second.Body.String())
	}
	firstRun := decodeBody(t, first)["run_id"]
	secondRun := decodeBody(t, second)["run_id"]
	if firstRun != secondRun {
		t.Fatalf("重放应返回同一任务：%v vs %v", firstRun, secondRun)
	}
	var jobs int
	if err := deps.db.QueryRow(`SELECT COUNT(*) FROM quiz_jobs WHERE kind='generation'`).Scan(&jobs); err != nil {
		t.Fatal(err)
	}
	if jobs != 1 {
		t.Fatalf("重放不得创建新任务，实际 %d 个", jobs)
	}
}

// 同一幂等键配不同请求体即冲突。
func TestSubmitRunRejectsIdempotencyConflict(t *testing.T) {
	handler, _ := httpapiWithDeps(t)
	if rec := postRun(handler, "key-3", validSubmitBody, "http://example.test"); rec.Code != http.StatusAccepted {
		t.Fatalf("首次提交失败: %d", rec.Code)
	}
	changed := strings.Replace(validSubmitBody, "第一讲巩固练习", "第二讲巩固练习", 1)
	rec := postRun(handler, "key-3", changed, "http://example.test")
	if rec.Code != http.StatusConflict {
		t.Fatalf("不同请求体应为 409，实际 %d（%s）", rec.Code, rec.Body.String())
	}
	if decodeBody(t, rec)["code"] != "IDEMPOTENCY_CONFLICT" {
		t.Fatalf("错误码不正确: %s", rec.Body.String())
	}
}

// 班级最多 2 个未终结任务：种子已有 1 个，第二次提交填满，第三次 429。
func TestSubmitRunEnforcesRunLimit(t *testing.T) {
	handler, _ := httpapiWithDeps(t)
	if rec := postRun(handler, "limit-1", validSubmitBody, "http://example.test"); rec.Code != http.StatusAccepted {
		t.Fatalf("第二次提交应为 202，实际 %d（%s）", rec.Code, rec.Body.String())
	}
	rec := postRun(handler, "limit-2", validSubmitBody, "http://example.test")
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("第三个未终结任务应为 429，实际 %d（%s）", rec.Code, rec.Body.String())
	}
	if decodeBody(t, rec)["code"] != "RUN_LIMIT" {
		t.Fatalf("错误码不正确: %s", rec.Body.String())
	}
	// 已达上限时，重放既有幂等键仍应成功。
	if replay := postRun(handler, "limit-1", validSubmitBody, "http://example.test"); replay.Code != http.StatusAccepted {
		t.Fatalf("重放不应受限流影响，实际 %d", replay.Code)
	}
}

func TestSubmitRunRejectsInvalidRequests(t *testing.T) {
	handler, _ := httpapiWithDeps(t)
	cases := []struct {
		name   string
		key    string
		body   string
		origin string
		status int
		code   string
	}{
		{"缺少幂等键", "", validSubmitBody, "http://example.test", 422, "VALIDATION_ERROR"},
		{"未知字段", "k1", strings.Replace(validSubmitBody, `"title"`, `"subtitle": "x", "title"`, 1), "http://example.test", 422, "VALIDATION_ERROR"},
		{"标题为空", "k2", strings.Replace(validSubmitBody, "第一讲巩固练习", "", 1), "http://example.test", 422, "VALIDATION_ERROR"},
		{"配额之和不等", "k3", strings.Replace(validSubmitBody, `"single_choice": 1, "true_false": 1, "fill_blank": 0`, `"single_choice": 2, "true_false": 1, "fill_blank": 0`, 1), "http://example.test", 422, "VALIDATION_ERROR"},
		{"整份带页码", "k4", strings.Replace(validSubmitBody, `{"kind": "all"}`, `{"kind": "all", "start": 1}`, 1), "http://example.test", 422, "VALIDATION_ERROR"},
		{"讲义不存在", "k5", strings.Replace(validSubmitBody, "handout-1", "handout-missing", 1), "http://example.test", 404, "NOT_FOUND"},
		{"跨站写请求", "k6", validSubmitBody, "http://evil.example", 403, "ORIGIN_REJECTED"},
		{"JSON 语法错误", "k7", `{"title":`, "http://example.test", 400, "MALFORMED_JSON"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := postRun(handler, tc.key, tc.body, tc.origin)
			if rec.Code != tc.status {
				t.Fatalf("status = %d，期望 %d（%s）", rec.Code, tc.status, rec.Body.String())
			}
			if got := decodeBody(t, rec)["code"]; got != tc.code {
				t.Fatalf("code = %v，期望 %s", got, tc.code)
			}
		})
	}
}
