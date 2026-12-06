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
	"traceable-ai-quiz/internal/quiz/runner"
	"traceable-ai-quiz/internal/quiz/sources"
	"traceable-ai-quiz/migrations"
)

const (
	paperClass = "class-papers"
	paperID    = "paper-1"
)

// papersDB 准备可发布的试卷：生产运行、已批准且自检通过、来源代次当前。
func papersDB(t *testing.T, requested int) (*Handler, context.Context, *sql.DB) {
	t.Helper()
	dsn := os.Getenv("MYSQL_TEST_DSN")
	if dsn == "" {
		t.Skip("MYSQL_TEST_DSN 未设置，跳过发布集成测试")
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
	exec(`INSERT INTO classrooms(id,name,owner_id,invite_code) VALUES(?,?,?,?)`, paperClass, "发布班", "u-teacher", "invite-p")
	exec(`INSERT INTO handouts(id,class_id,title,filename,stored_name,size,mime) VALUES('handout-1',?,?,?,?,?,?)`,
		paperClass, "讲义", "讲义.pdf", "stored-1", 10, "application/pdf")
	exec(`INSERT INTO knowledge_profiles(id,model,dimensions,preprocessing_version,similarity_threshold,active)
		VALUES('profile-1','m',4,'v1',0.35,1)`)
	exec(`INSERT INTO knowledge_documents(handout_id,class_id,content_hash,status) VALUES('handout-1',?,?,?)`,
		paperClass, "h", "ready")
	for _, generation := range []string{"gen-active", "gen-new"} {
		exec(`INSERT INTO knowledge_generations(id,handout_id,class_id,profile_id,content_hash,parser_version,status)
			VALUES(?,?,?,'profile-1','h','p','ready')`, generation, "handout-1", paperClass)
	}
	exec(`UPDATE knowledge_documents SET active_generation_id='gen-active' WHERE handout_id='handout-1'`)
	exec(`INSERT INTO question_papers(id,class_id,title,status,version,requested_count) VALUES(?,?,?,'draft',1,?)`,
		paperID, paperClass, "练习", requested)
	exec(`INSERT INTO generation_runs(id,class_id,created_by,paper_id,mode,status,parameters_json,source_snapshot_json,
		prompt_version,model_config_version,requested_count)
		VALUES('run-1',?,'u-teacher',?,'production','succeeded','{}','{}','v1','m1',?)`, paperClass, paperID, requested)
	exec(`INSERT INTO generation_slots(id,class_id,run_id,ordinal,type,difficulty,status,attempts)
		VALUES('slot-1',?,'run-1',0,'single_choice','easy','accepted',1)`, paperClass)
	exec(`INSERT INTO question_items(id,class_id,run_id,slot_id,revision,type,stem,options_json,answer_json,
		explanation,difficulty,knowledge_points_json,review_state,check_state,source_validity,content_hash)
		VALUES('item-1',?,'run-1','slot-1',1,'single_choice','哪一层负责路由？',
		'[{"id":"A","text":"物理层"},{"id":"B","text":"网络层"},{"id":"C","text":"传输层"},{"id":"D","text":"应用层"}]',
		'"B"','解析','easy','["OSI"]','approved','pass','valid','hash-1')`, paperClass)
	exec(`INSERT INTO question_sources(id,class_id,item_id,item_revision,handout_id,generation_id,chunk_id,ordinal,
		locator_json,char_start,char_end,quote,content_hash)
		VALUES('src-1',?,'item-1',1,'handout-1','gen-active','chunk-1',1,'{"type":"page","start":1,"end":1}',103,107,'负责路由','hash-s')`,
		paperClass)
	exec(`INSERT INTO question_checks(id,class_id,item_id,item_revision,overall,rule_version,checks_json)
		VALUES('chk-1',?,'item-1',1,'pass','rules-v1','[]')`, paperClass)
	exec(`INSERT INTO question_paper_items(class_id,paper_id,item_id,item_revision,position) VALUES(?,?,'item-1',1,1)`,
		paperClass, paperID)

	promptStore := prompt.NewStore(db)
	if _, err = promptStore.EnsureDefault(ctx, "u-teacher"); err != nil {
		t.Fatal(err)
	}
	platform := fakePlatform{user: authz.User{ID: "u-teacher", Role: "teacher"}, member: authz.Membership{Owner: true}}
	handler := New(platform, Options{
		Origin: "http://example.test", Sources: provenance.NewStore(db), Runs: plan.NewStore(db),
		Catalog: sources.NewStore(db), Prompts: promptStore,
		Eval: NewEvalStore(db), Annotations: evalannotation.NewStore(db),
		Items: NewItemStore(db), Papers: NewPaperStore(db), Outcomes: runner.NewStore(db),
	})
	return handler, ctx, db
}

func publishPath() string {
	return "/api/classes/" + paperClass + "/quiz/papers/" + paperID + "/publish"
}

func publish(handler http.Handler, version, count int) (int, map[string]any) {
	rec := itemRequest(handler, http.MethodPost, publishPath(),
		map[string]any{"expected_version": version, "confirm_actual_count": count})
	var payload map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &payload)
	return rec.Code, payload
}

// 正常发布：状态变为 published、版本 +1、写入不可变快照。
func TestPublishPaperWritesSnapshot(t *testing.T) {
	handler, ctx, db := papersDB(t, 1)
	code, payload := publish(handler, 1, 1)
	if code != http.StatusOK {
		t.Fatalf("发布应成功: %d %+v", code, payload)
	}
	if payload["status"] != "published" {
		t.Fatalf("状态应为 published: %+v", payload["status"])
	}
	if payload["version"] != float64(2) {
		t.Fatalf("发布后版本应为 2，实际 %v", payload["version"])
	}
	var snapshot string
	if err := db.QueryRowContext(ctx, `SELECT published_snapshot_json FROM question_paper_items
		WHERE paper_id=? AND position=1`, paperID).Scan(&snapshot); err != nil {
		t.Fatal(err)
	}
	var decoded map[string]any
	if err := json.Unmarshal([]byte(snapshot), &decoded); err != nil {
		t.Fatalf("快照不是合法 JSON: %v", err)
	}
	if decoded["stem"] != "哪一层负责路由？" || decoded["answer"] != "B" {
		t.Fatalf("快照内容不正确: %+v", decoded)
	}
	if sources, ok := decoded["sources"].([]any); !ok || len(sources) != 1 {
		t.Fatalf("快照应包含来源: %+v", decoded["sources"])
	}
}

// 题量不足时，确认数必须等于实际题数。
func TestPublishShortfallNeedsMatchingConfirmation(t *testing.T) {
	handler, _, _ := papersDB(t, 3)
	if code, _ := publish(handler, 1, 3); code != http.StatusConflict {
		t.Fatalf("确认数不等于实际题数应 409，实际 %d", code)
	}
	if code, payload := publish(handler, 1, 1); code != http.StatusOK {
		t.Fatalf("确认实际题数后应可发布: %d %+v", code, payload)
	}
}

// 未审核、自检未通过、评测运行、来源代次失效都不能发布。
func TestPublishBlocksUnreadyItems(t *testing.T) {
	cases := map[string]struct {
		setup  string
		status int
	}{
		"未审核":    {`UPDATE question_items SET review_state='draft' WHERE id='item-1'`, http.StatusConflict},
		"自检未通过":  {`UPDATE question_items SET check_state='fail' WHERE id='item-1'`, http.StatusConflict},
		"来源失效":   {`UPDATE question_items SET source_validity='invalid' WHERE id='item-1'`, http.StatusConflict},
		"评测运行":   {`UPDATE generation_runs SET mode='evaluation' WHERE id='run-1'`, http.StatusConflict},
		"来源代次切换": {`UPDATE knowledge_documents SET active_generation_id='gen-new' WHERE handout_id='handout-1'`, http.StatusConflict},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			handler, ctx, db := papersDB(t, 1)
			if _, err := db.ExecContext(ctx, tc.setup); err != nil {
				t.Fatal(err)
			}
			if code, payload := publish(handler, 1, 1); code != tc.status {
				t.Fatalf("应阻断发布，实际 %d %+v", code, payload)
			}
			var status string
			if err := db.QueryRowContext(ctx, `SELECT status FROM question_papers WHERE id=?`, paperID).Scan(&status); err != nil {
				t.Fatal(err)
			}
			if status != "draft" {
				t.Fatalf("阻断后试卷应仍为 draft，实际 %s", status)
			}
		})
	}
}

// 版本冲突与重复发布都被拒绝。
func TestPublishVersionAndRepeat(t *testing.T) {
	handler, _, _ := papersDB(t, 1)
	if code, _ := publish(handler, 9, 1); code != http.StatusConflict {
		t.Fatalf("过期版本应 409，实际 %d", code)
	}
	if code, _ := publish(handler, 1, 1); code != http.StatusOK {
		t.Fatalf("首次发布应成功: %d", code)
	}
	if code, _ := publish(handler, 2, 1); code != http.StatusConflict {
		t.Fatalf("重复发布应 409，实际 %d", code)
	}
}

// 发布后试卷详情包含题目与有效来源标记。
func TestGetPaperDetail(t *testing.T) {
	handler, _, _ := papersDB(t, 1)
	if code, payload := publish(handler, 1, 1); code != http.StatusOK {
		t.Fatalf("发布失败: %d %+v", code, payload)
	}
	rec := itemRequest(handler, http.MethodGet, "/api/classes/"+paperClass+"/quiz/papers/"+paperID, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("读取试卷应成功: %d", rec.Code)
	}
	payload := decodeEvalJSON(t, rec)
	if payload["effective_validity"] != "valid" {
		t.Fatalf("有效来源标记不正确: %v", payload["effective_validity"])
	}
	items, _ := payload["items"].([]any)
	if len(items) != 1 {
		t.Fatalf("应有一道题，实际 %d", len(items))
	}
}

// 并发发布：行锁串行化，只有一次成功，另一次看到已发布。
func TestPublishConcurrent(t *testing.T) {
	handler, ctx, db := papersDB(t, 1)
	type outcome struct {
		code int
	}
	results := make(chan outcome, 2)
	for i := 0; i < 2; i++ {
		go func() {
			code, _ := publish(handler, 1, 1)
			results <- outcome{code: code}
		}()
	}
	first := <-results
	second := <-results
	okCount, conflictCount := 0, 0
	for _, item := range []outcome{first, second} {
		switch item.code {
		case http.StatusOK:
			okCount++
		case http.StatusConflict:
			conflictCount++
		}
	}
	if okCount != 1 || conflictCount != 1 {
		t.Fatalf("并发发布应 1 成功 1 冲突，实际 ok=%d conflict=%d", okCount, conflictCount)
	}
	var version int
	var status string
	if err := db.QueryRowContext(ctx, `SELECT version,status FROM question_papers WHERE id=?`, paperID).Scan(&version, &status); err != nil {
		t.Fatal(err)
	}
	if version != 2 || status != "published" {
		t.Fatalf("版本应只 +1 且状态为 published，实际 version=%d status=%s", version, status)
	}
	var snapshots int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM question_paper_items WHERE paper_id=? AND published_snapshot_json IS NOT NULL`, paperID).Scan(&snapshots); err != nil {
		t.Fatal(err)
	}
	if snapshots != 1 {
		t.Fatalf("快照应只写一次，实际 %d", snapshots)
	}
}
