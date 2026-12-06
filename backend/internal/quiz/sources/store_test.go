package sources

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"hash/crc32"
	"os"
	"testing"

	_ "github.com/go-sql-driver/mysql"

	"traceable-ai-quiz/migrations"
)

// 选材层依赖真实 MySQL：已发布代次、定位 JSON 与跨班隔离都必须用真实数据验证。
func sourcesDB(t *testing.T) (*Store, context.Context, string) {
	t.Helper()
	dsn := os.Getenv("MYSQL_TEST_DSN")
	if dsn == "" {
		t.Skip("MYSQL_TEST_DSN 未设置，跳过选材集成测试")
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
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := db.ExecContext(ctx, query, args...); err != nil {
			t.Fatalf("执行失败: %v\nSQL: %s", err, query)
		}
	}
	exec(`INSERT INTO users(id,username,name,password_hash,role) VALUES('u1','teacher1','教师','x','teacher')`)
	exec(`INSERT INTO classrooms(id,name,owner_id,invite_code) VALUES('class-a','班级 A','u1','invite-a')`)
	exec(`INSERT INTO knowledge_profiles(id,model,dimensions,preprocessing_version,similarity_threshold,active) VALUES('profile-1','test-model',4,'v1',0.35,1)`)
	return NewStore(db), ctx, "class-a"
}

func seedHandout(t *testing.T, store *Store, ctx context.Context, classID, handoutID, filename string, published bool) {
	t.Helper()
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := store.db.ExecContext(ctx, query, args...); err != nil {
			t.Fatalf("执行失败: %v\nSQL: %s", err, query)
		}
	}
	exec(`INSERT INTO handouts(id,class_id,title,filename,stored_name,size,mime) VALUES(?,?,?,?,?,?,?)`,
		handoutID, classID, "讲义"+handoutID, filename, "stored-"+handoutID, 10, "text/plain")
	status := "ready"
	if !published {
		return
	}
	exec(`INSERT INTO knowledge_documents(handout_id,class_id,content_hash,status) VALUES(?,?,?,?)`,
		handoutID, classID, "hash-"+handoutID, status)
	exec(`INSERT INTO knowledge_generations(id,handout_id,class_id,profile_id,content_hash,parser_version,status) VALUES(?,?,?,?,?,?,?)`,
		"gen-"+handoutID, handoutID, classID, "profile-1", "hash-"+handoutID, "parser-v1", "ready")
	exec(`UPDATE knowledge_documents SET active_generation_id=? WHERE handout_id=?`, "gen-"+handoutID, handoutID)
}

// seedChunk 写入一条切片；locator 的类型由参数决定，范围用于验证跨界排除。
func seedChunk(t *testing.T, store *Store, ctx context.Context, classID, handoutID, locatorType string, ordinal, start, end int) {
	t.Helper()
	chunkID := fmt.Sprintf("%08x-%04d-0000-0000-%012d", crc32.ChecksumIEEE([]byte(handoutID)), ordinal, ordinal)
	locator := fmt.Sprintf(`{"type":"%s","start":%d,"end":%d}`, locatorType, start, end)
	content := fmt.Sprintf("第%d条切片正文", ordinal)
	if _, err := store.db.ExecContext(ctx, `INSERT INTO knowledge_chunks(id,generation_id,class_id,handout_id,ordinal,char_start,char_end,content,locator)
		VALUES(?,?,?,?,?,?,?,?,?)`,
		chunkID, "gen-"+handoutID, classID, handoutID, ordinal, ordinal*10, ordinal*10+5, content, locator); err != nil {
		t.Fatalf("写入切片失败: %v", err)
	}
}

func mustErrorCode(t *testing.T, err error, want string) {
	t.Helper()
	var validation *ValidationError
	if !errors.As(err, &validation) {
		t.Fatalf("期望 ValidationError，实际 %v", err)
	}
	if validation.Code != want {
		t.Fatalf("错误码 = %s，期望 %s（%s）", validation.Code, want, validation.Reason)
	}
}

func TestCandidatesWholeHandout(t *testing.T) {
	store, ctx, classID := sourcesDB(t)
	seedHandout(t, store, ctx, classID, "h1", "讲义.pdf", true)
	seedChunk(t, store, ctx, classID, "h1", "page", 1, 1, 1)
	seedChunk(t, store, ctx, classID, "h1", "page", 2, 2, 2)
	seedChunk(t, store, ctx, classID, "h1", "page", 3, 3, 3)

	plan, err := Parse([]Selection{{HandoutID: "h1", Scopes: []Scope{{Kind: KindAll}}}})
	if err != nil {
		t.Fatal(err)
	}
	candidates, err := store.Candidates(ctx, classID, plan)
	if err != nil {
		t.Fatalf("整份选材应成功: %v", err)
	}
	if len(candidates) != 3 {
		t.Fatalf("应有 3 条候选，实际 %d", len(candidates))
	}
	if candidates[0].Ordinal != 1 || candidates[2].Ordinal != 3 {
		t.Fatalf("候选应按 ordinal 升序: %+v", candidates)
	}
}

// 跨界切片：定位区间跨出所选范围时必须排除，不能把范围外文字当作依据。
func TestCandidatesExcludeCrossBoundary(t *testing.T) {
	store, ctx, classID := sourcesDB(t)
	seedHandout(t, store, ctx, classID, "h1", "讲义.pdf", true)
	seedChunk(t, store, ctx, classID, "h1", "page", 1, 1, 2) // 跨 1–2 页
	seedChunk(t, store, ctx, classID, "h1", "page", 2, 2, 2) // 仅在 2 页
	seedChunk(t, store, ctx, classID, "h1", "page", 3, 3, 3) // 仅在 3 页

	plan, err := Parse([]Selection{{HandoutID: "h1", Scopes: []Scope{{Kind: KindPDFPage, Start: 2, End: 2}}}})
	if err != nil {
		t.Fatal(err)
	}
	candidates, err := store.Candidates(ctx, classID, plan)
	if err != nil {
		t.Fatalf("按页选材应成功: %v", err)
	}
	if len(candidates) != 1 || candidates[0].Ordinal != 2 {
		t.Fatalf("只应保留完整落在第 2 页的切片，实际 %+v", candidates)
	}
}

func TestCandidatesMergedRanges(t *testing.T) {
	store, ctx, classID := sourcesDB(t)
	seedHandout(t, store, ctx, classID, "h1", "讲义.pdf", true)
	seedChunk(t, store, ctx, classID, "h1", "page", 1, 1, 1)
	seedChunk(t, store, ctx, classID, "h1", "page", 2, 2, 2)
	seedChunk(t, store, ctx, classID, "h1", "page", 3, 3, 3)

	plan, err := Parse([]Selection{{HandoutID: "h1", Scopes: []Scope{
		{Kind: KindPDFPage, Start: 1, End: 1},
		{Kind: KindPDFPage, Start: 2, End: 2},
	}}})
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Handouts[0].Ranges) != 1 {
		t.Fatalf("相邻区间应合并为 1 段，实际 %d", len(plan.Handouts[0].Ranges))
	}
	candidates, err := store.Candidates(ctx, classID, plan)
	if err != nil {
		t.Fatal(err)
	}
	if len(candidates) != 2 {
		t.Fatalf("合并后应取到 2 条候选，实际 %d", len(candidates))
	}
}

func TestCandidatesSourceEmpty(t *testing.T) {
	store, ctx, classID := sourcesDB(t)
	seedHandout(t, store, ctx, classID, "h1", "讲义.pdf", true)
	seedChunk(t, store, ctx, classID, "h1", "page", 1, 1, 1)

	plan, err := Parse([]Selection{{HandoutID: "h1", Scopes: []Scope{{Kind: KindPDFPage, Start: 9, End: 10}}}})
	if err != nil {
		t.Fatal(err)
	}
	_, err = store.Candidates(ctx, classID, plan)
	mustErrorCode(t, err, "SOURCE_EMPTY")
}

func TestCandidatesRejectsUnavailableHandout(t *testing.T) {
	store, ctx, classID := sourcesDB(t)
	seedHandout(t, store, ctx, classID, "h-pending", "讲义.pdf", false)

	plan, err := Parse([]Selection{{HandoutID: "h-pending", Scopes: []Scope{{Kind: KindAll}}}})
	if err != nil {
		t.Fatal(err)
	}
	_, err = store.Candidates(ctx, classID, plan)
	mustErrorCode(t, err, "NOT_FOUND")
}

func TestCandidatesRejectsUnsupportedScope(t *testing.T) {
	store, ctx, classID := sourcesDB(t)
	seedHandout(t, store, ctx, classID, "h1", "讲义.pdf", true)
	seedChunk(t, store, ctx, classID, "h1", "page", 1, 1, 1)

	plan, err := Parse([]Selection{{HandoutID: "h1", Scopes: []Scope{{Kind: KindPPTSlide, Start: 1, End: 2}}}})
	if err != nil {
		t.Fatal(err)
	}
	_, err = store.Candidates(ctx, classID, plan)
	mustErrorCode(t, err, "UNSUPPORTED_SCOPE")
}

func TestCandidatesMultipleHandouts(t *testing.T) {
	store, ctx, classID := sourcesDB(t)
	seedHandout(t, store, ctx, classID, "h-a", "讲义.pdf", true)
	seedHandout(t, store, ctx, classID, "h-b", "课件.pptx", true)
	seedChunk(t, store, ctx, classID, "h-a", "page", 1, 1, 1)
	seedChunk(t, store, ctx, classID, "h-b", "slide", 1, 1, 1)
	seedChunk(t, store, ctx, classID, "h-b", "slide", 2, 2, 2)

	plan, err := Parse([]Selection{
		{HandoutID: "h-b", Scopes: []Scope{{Kind: KindAll}}},
		{HandoutID: "h-a", Scopes: []Scope{{Kind: KindAll}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	candidates, err := store.Candidates(ctx, classID, plan)
	if err != nil {
		t.Fatalf("多讲义选材应成功: %v", err)
	}
	if len(candidates) != 3 {
		t.Fatalf("应有 3 条候选，实际 %d", len(candidates))
	}
	if candidates[0].HandoutID != "h-a" || candidates[2].HandoutID != "h-b" {
		t.Fatalf("候选应按讲义标识稳定排序: %+v", candidates)
	}
}

// 跨班隔离：另一个班级的同名讲义不得被选到。
func TestCandidatesRespectClassScope(t *testing.T) {
	store, ctx, classID := sourcesDB(t)
	if _, err := store.db.ExecContext(ctx, `INSERT INTO classrooms(id,name,owner_id,invite_code) VALUES('class-b','班级 B','u1','invite-b')`); err != nil {
		t.Fatal(err)
	}
	seedHandout(t, store, ctx, classID, "h1", "讲义.pdf", true)
	seedChunk(t, store, ctx, classID, "h1", "page", 1, 1, 1)

	plan, err := Parse([]Selection{{HandoutID: "h1", Scopes: []Scope{{Kind: KindAll}}}})
	if err != nil {
		t.Fatal(err)
	}
	_, err = store.Candidates(ctx, "class-b", plan)
	mustErrorCode(t, err, "NOT_FOUND")
}
