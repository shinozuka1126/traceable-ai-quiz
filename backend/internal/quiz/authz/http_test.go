package authz

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

const probePath = "/api/classes/class-a/quiz/probe"
const probePattern = "/api/classes/{class_id}/quiz/probe"

func newProbe(guard *Guard, write bool) (http.Handler, *bool, *Access) {
	called := false
	var seen Access
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
		seen, _ = FromContext(r.Context())
		w.WriteHeader(http.StatusNoContent)
	})
	mux := http.NewServeMux()
	// 读与写各注册一条，便于按方法触发不同的守卫分支。
	mux.Handle("GET "+probePattern, Middleware(guard, write, "class_id", next))
	mux.Handle("POST "+probePattern, Middleware(guard, write, "class_id", next))
	return mux, &called, &seen
}

func TestMiddlewareStopsOnAuthorizationFailure(t *testing.T) {
	cases := []struct {
		name     string
		platform fakePlatform
		write    bool
		method   string
		headers  map[string]string
		status   int
		code     string
	}{
		{"未登录", fakePlatform{session: ErrUnauthenticated}, false, http.MethodGet, nil, 401, "UNAUTHENTICATED"},
		{"本班学生", fakePlatform{user: User{ID: "s"}, member: Membership{Member: true}}, false, http.MethodGet, nil, 403, "FORBIDDEN"},
		{"跨班", fakePlatform{user: User{ID: "t"}, member: Membership{}}, true, http.MethodPost, nil, 404, "NOT_FOUND"},
		{"撤权后写入", fakePlatform{user: User{ID: "t"}, member: Membership{}}, true, http.MethodPost, nil, 404, "NOT_FOUND"},
		{"归档班级写入", fakePlatform{user: User{ID: "t"}, member: Membership{Owner: true, Archived: true}}, true, http.MethodPost, nil, 403, "FORBIDDEN"},
		{"跨站写请求", fakePlatform{user: User{ID: "t"}, member: Membership{Owner: true}}, true, http.MethodPost,
			map[string]string{"Origin": "http://evil.example"}, 403, "ORIGIN_REJECTED"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			handler, called, _ := newProbe(New(tc.platform, nil), tc.write)
			r := httptest.NewRequest(tc.method, probePath, nil)
			r.Host = "example.test"
			r.Header.Set("X-Request-ID", "req-1")
			for key, value := range tc.headers {
				r.Header.Set(key, value)
			}
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, r)

			if rec.Code != tc.status {
				t.Fatalf("status = %d，期望 %d", rec.Code, tc.status)
			}
			if *called {
				t.Fatal("授权失败时业务处理器不得被调用")
			}
			if ct := rec.Header().Get("Content-Type"); ct != "application/json; charset=utf-8" {
				t.Fatalf("Content-Type = %q", ct)
			}
			var body struct {
				Code      string `json:"code"`
				Message   string `json:"message"`
				RequestID string `json:"request_id"`
			}
			if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
				t.Fatalf("响应不是合法 JSON: %v", err)
			}
			if body.Code != tc.code {
				t.Fatalf("code = %q，期望 %q", body.Code, tc.code)
			}
			if body.Message == "" || body.RequestID != "req-1" {
				t.Fatalf("错误体缺少消息或请求号: %+v", body)
			}
			if rec.Header().Get("Cache-Control") != "no-store" {
				t.Fatal("授权失败响应必须 no-store")
			}
		})
	}
}

func TestMiddlewarePassesAccessToHandler(t *testing.T) {
	platform := fakePlatform{user: User{ID: "u-teacher", Role: "teacher"}, member: Membership{Owner: true}}
	handler, called, seen := newProbe(New(platform, nil), true)
	r := httptest.NewRequest(http.MethodPost, probePath, nil)
	r.Host = "example.test"
	r.Header.Set("Origin", sameOrigin)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, r)

	if rec.Code != http.StatusNoContent {
		t.Fatalf("status = %d", rec.Code)
	}
	if !*called {
		t.Fatal("授权通过时业务处理器必须被调用")
	}
	if seen.User.ID != "u-teacher" || seen.ClassID != "class-a" {
		t.Fatalf("上下文中的授权结果不正确: %+v", *seen)
	}
}
