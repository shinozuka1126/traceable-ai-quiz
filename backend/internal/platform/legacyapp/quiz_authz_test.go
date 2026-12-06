package legacyapp

import (
	"context"
	"database/sql"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"traceable-ai-quiz/internal/quiz/authz"
	"traceable-ai-quiz/migrations"
)

const quizProbePattern = "/api/classes/{class_id}/quiz/probe"
const quizProbePath = "/api/classes/class-a/quiz/probe"

// 授权守卫需要真实 MySQL：会话解析与班级关系都走真实查询，撤权与归档必须即时生效。
func quizAuthzApp(t *testing.T) (*App, context.Context) {
	t.Helper()
	dsn := os.Getenv("MYSQL_TEST_DSN")
	if dsn == "" {
		t.Skip("MYSQL_TEST_DSN 未设置，跳过组卷授权集成测试")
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
	return &App{db: db, uploads: t.TempDir(), origin: "http://localhost:8080", attempts: map[string]attempt{}}, ctx
}

type quizActors struct {
	teacherToken  string
	studentToken  string
	outsiderToken string
	expiredToken  string
	classA        string
	classB        string
}

func seedQuizActors(t *testing.T, a *App, ctx context.Context) quizActors {
	t.Helper()
	actors := quizActors{classA: "class-a", classB: "class-b"}
	mustInsert := func(query string, args ...any) {
		t.Helper()
		if _, err := a.db.ExecContext(ctx, query, args...); err != nil {
			t.Fatalf("插入失败: %v\nSQL: %s", err, query)
		}
	}
	mustInsert(`INSERT INTO users(id,username,name,password_hash,role) VALUES(?,?,?,'x','teacher')`, "u-teacher", "teacher1", "教师一")
	mustInsert(`INSERT INTO users(id,username,name,password_hash,role) VALUES(?,?,?,'x','student')`, "u-student", "student1", "学生一")
	mustInsert(`INSERT INTO users(id,username,name,password_hash,role) VALUES(?,?,?,'x','teacher')`, "u-outsider", "teacher2", "教师二")
	mustInsert(`INSERT INTO classrooms(id,name,owner_id,invite_code) VALUES(?,?,?,?)`, actors.classA, "班级 A", "u-teacher", "invite-a")
	mustInsert(`INSERT INTO classrooms(id,name,owner_id,invite_code) VALUES(?,?,?,?)`, actors.classB, "班级 B", "u-outsider", "invite-b")
	mustInsert(`INSERT INTO memberships(class_id,user_id) VALUES(?,?)`, actors.classA, "u-student")

	issue := func(userID string, ttl time.Duration) string {
		t.Helper()
		raw := randomID(32)
		if _, err := a.db.ExecContext(ctx, `INSERT INTO sessions(token_hash,user_id,expires_at) VALUES(?,?,?)`,
			tokenHash(raw), userID, time.Now().UTC().Add(ttl)); err != nil {
			t.Fatalf("写入会话失败: %v", err)
		}
		return raw
	}
	actors.teacherToken = issue("u-teacher", time.Hour)
	actors.studentToken = issue("u-student", time.Hour)
	actors.outsiderToken = issue("u-outsider", time.Hour)
	actors.expiredToken = issue("u-teacher", -time.Hour)
	return actors
}

func quizProbe(guard *authz.Guard, write bool) http.Handler {
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		access, ok := authz.FromContext(r.Context())
		if !ok || access.ClassID == "" {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	mux := http.NewServeMux()
	mux.Handle("GET "+quizProbePattern, authz.Middleware(guard, write, "class_id", next))
	mux.Handle("POST "+quizProbePattern, authz.Middleware(guard, write, "class_id", next))
	return mux
}

func doQuizProbe(handler http.Handler, method, path, token, origin string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, nil)
	r.Host = "example.test"
	r.Header.Set("X-Request-ID", "req-authz")
	if token != "" {
		r.AddCookie(&http.Cookie{Name: "teaching_session", Value: token})
	}
	if origin != "" {
		r.Header.Set("Origin", origin)
	}
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, r)
	return rec
}

func TestQuizGuardAgainstRealPlatform(t *testing.T) {
	app, ctx := quizAuthzApp(t)
	actors := seedQuizActors(t, app, ctx)
	guard := authz.New(app, []string{"http://localhost:8080"})

	cases := []struct {
		name   string
		write  bool
		method string
		path   string
		token  string
		origin string
		status int
	}{
		{"未登录", false, http.MethodGet, quizProbePath, "", "", 401},
		{"会话过期", false, http.MethodGet, quizProbePath, actors.expiredToken, "", 401},
		{"本班学生", false, http.MethodGet, quizProbePath, actors.studentToken, "", 403},
		{"跨班教师", false, http.MethodGet, quizProbePath, actors.outsiderToken, "", 404},
		{"不存在的班级", false, http.MethodGet, "/api/classes/missing-class/quiz/probe", actors.teacherToken, "", 404},
		{"教师读取", false, http.MethodGet, quizProbePath, actors.teacherToken, "", 204},
		{"教师写入", true, http.MethodPost, quizProbePath, actors.teacherToken, "http://localhost:8080", 204},
		{"跨站写请求", true, http.MethodPost, quizProbePath, actors.teacherToken, "http://evil.example", 403},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := doQuizProbe(quizProbe(guard, tc.write), tc.method, tc.path, tc.token, tc.origin)
			if rec.Code != tc.status {
				t.Fatalf("status = %d，期望 %d（body=%s）", rec.Code, tc.status, rec.Body.String())
			}
		})
	}
}

// 撤权与归档是状态变化：同一个会话在数据变化后必须立刻改变判定。
func TestQuizGuardReflectsRevocationAndArchive(t *testing.T) {
	app, ctx := quizAuthzApp(t)
	actors := seedQuizActors(t, app, ctx)
	guard := authz.New(app, []string{"http://localhost:8080"})
	read := quizProbe(guard, false)
	write := quizProbe(guard, true)

	if rec := doQuizProbe(read, http.MethodGet, quizProbePath, actors.studentToken, ""); rec.Code != 403 {
		t.Fatalf("移除前学生应为 403，实际 %d", rec.Code)
	}
	if _, err := app.db.ExecContext(ctx, `DELETE FROM memberships WHERE class_id=? AND user_id=?`, actors.classA, "u-student"); err != nil {
		t.Fatal(err)
	}
	if rec := doQuizProbe(read, http.MethodGet, quizProbePath, actors.studentToken, ""); rec.Code != 404 {
		t.Fatalf("撤权后应按不存在处理为 404，实际 %d", rec.Code)
	}

	if rec := doQuizProbe(write, http.MethodPost, quizProbePath, actors.teacherToken, "http://localhost:8080"); rec.Code != 204 {
		t.Fatalf("归档前教师写应为 204，实际 %d", rec.Code)
	}
	if _, err := app.db.ExecContext(ctx, `UPDATE classrooms SET archived=1 WHERE id=?`, actors.classA); err != nil {
		t.Fatal(err)
	}
	if rec := doQuizProbe(write, http.MethodPost, quizProbePath, actors.teacherToken, "http://localhost:8080"); rec.Code != 403 {
		t.Fatalf("归档后写操作应为 403，实际 %d", rec.Code)
	}
	if rec := doQuizProbe(read, http.MethodGet, quizProbePath, actors.teacherToken, ""); rec.Code != 204 {
		t.Fatalf("归档后读操作仍应允许，实际 %d", rec.Code)
	}
}
