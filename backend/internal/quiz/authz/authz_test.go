package authz

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

type fakePlatform struct {
	user     User
	session  error
	member   Membership
	classErr error
}

func (f fakePlatform) Session(context.Context, *http.Request) (User, error) {
	if f.session != nil {
		return User{}, f.session
	}
	return f.user, nil
}

func (f fakePlatform) Membership(context.Context, string, string) (Membership, error) {
	if f.classErr != nil {
		return Membership{}, f.classErr
	}
	return f.member, nil
}

const sameOrigin = "http://example.test"

func newRequest(method string, headers map[string]string) *http.Request {
	r := httptest.NewRequest(method, "/api/classes/class-a/quiz/probe", nil)
	r.Host = "example.test"
	for key, value := range headers {
		r.Header.Set(key, value)
	}
	return r
}

func TestGuardReadAndWrite(t *testing.T) {
	teacher := User{ID: "u-teacher", Role: "teacher"}
	student := User{ID: "u-student", Role: "student"}
	cases := []struct {
		name     string
		platform fakePlatform
		write    bool
		headers  map[string]string
		want     error
	}{
		{"未登录", fakePlatform{session: ErrUnauthenticated}, false, nil, ErrUnauthenticated},
		{"会话为空用户", fakePlatform{user: User{}}, false, nil, ErrUnauthenticated},
		{"本班学生读取", fakePlatform{user: student, member: Membership{Member: true}}, false, nil, ErrForbidden},
		{"本班学生写入", fakePlatform{user: student, member: Membership{Member: true}}, true, nil, ErrForbidden},
		{"跨班教师", fakePlatform{user: teacher, member: Membership{}}, false, nil, ErrNotFound},
		{"撤权后访问", fakePlatform{user: teacher, member: Membership{}}, true, nil, ErrNotFound},
		{"班级不存在", fakePlatform{user: teacher, classErr: ErrNotFound}, false, nil, ErrNotFound},
		{"归档班级读取", fakePlatform{user: teacher, member: Membership{Owner: true, Archived: true}}, false, nil, nil},
		{"归档班级写入", fakePlatform{user: teacher, member: Membership{Owner: true, Archived: true}}, true, nil, ErrArchived},
		{"教师读取", fakePlatform{user: teacher, member: Membership{Owner: true}}, false, nil, nil},
		{"教师写入", fakePlatform{user: teacher, member: Membership{Owner: true}}, true, nil, nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			guard := New(tc.platform, nil)
			method := http.MethodGet
			if tc.write {
				method = http.MethodPost
			}
			r := newRequest(method, tc.headers)
			var access Access
			var err error
			if tc.write {
				access, err = guard.Write(r.Context(), r, "class-a")
			} else {
				access, err = guard.Read(r.Context(), r, "class-a")
			}
			if !errors.Is(err, tc.want) && !(err == nil && tc.want == nil) {
				t.Fatalf("err = %v，期望 %v", err, tc.want)
			}
			if err == nil && access.ClassID != "class-a" {
				t.Fatalf("Access.ClassID = %q", access.ClassID)
			}
		})
	}
}

// 同源只约束写请求：Cookie 写请求必须同源，只带 Bearer 的脚本请求豁免。
func TestGuardOriginRules(t *testing.T) {
	teacher := fakePlatform{user: User{ID: "u", Role: "teacher"}, member: Membership{Owner: true}}
	guard := New(teacher, []string{"https://app.example"})
	cases := []struct {
		name    string
		method  string
		headers map[string]string
		want    error
	}{
		{"GET 不校验来源", http.MethodGet, map[string]string{"Origin": "http://evil.example"}, nil},
		{"无 Origin", http.MethodPost, nil, nil},
		{"同 Host", http.MethodPost, map[string]string{"Origin": sameOrigin}, nil},
		{"允许列表命中", http.MethodPost, map[string]string{"Origin": "https://app.example"}, nil},
		{"跨站来源", http.MethodPost, map[string]string{"Origin": "http://evil.example"}, ErrCrossOrigin},
		{"浏览器标注跨站", http.MethodPost, map[string]string{"Origin": sameOrigin, "Sec-Fetch-Site": "cross-site"}, ErrCrossOrigin},
		{"只带 Bearer 豁免", http.MethodPost, map[string]string{"Origin": "http://evil.example", "Authorization": "Bearer token"}, nil},
		{"Bearer 与 Cookie 并存仍校验", http.MethodPost, map[string]string{
			"Origin": "http://evil.example", "Authorization": "Bearer token", "Cookie": "teaching_session=abc",
		}, ErrCrossOrigin},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := newRequest(tc.method, tc.headers)
			_, err := guard.Write(r.Context(), r, "class-a")
			if !errors.Is(err, tc.want) && !(err == nil && tc.want == nil) {
				t.Fatalf("err = %v，期望 %v", err, tc.want)
			}
		})
	}
}

func TestMapError(t *testing.T) {
	cases := []struct {
		err    error
		status int
		code   string
	}{
		{ErrUnauthenticated, 401, "UNAUTHENTICATED"},
		{ErrForbidden, 403, "FORBIDDEN"},
		{ErrArchived, 403, "FORBIDDEN"},
		{ErrCrossOrigin, 403, "ORIGIN_REJECTED"},
		{ErrNotFound, 404, "NOT_FOUND"},
		{errors.New("数据库断了"), 500, "INTERNAL_ERROR"},
	}
	for _, tc := range cases {
		failure := MapError(tc.err)
		if failure.Status != tc.status || failure.Code != tc.code {
			t.Fatalf("%v → %d/%s，期望 %d/%s", tc.err, failure.Status, failure.Code, tc.status, tc.code)
		}
	}
}
