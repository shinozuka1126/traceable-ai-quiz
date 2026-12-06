package worker

import (
	"context"
	"strings"
	"testing"
	"time"

	"traceable-ai-quiz/internal/quiz/prompt"
	"traceable-ai-quiz/internal/quiz/quality"
)

// stubJudgeChatter 让语义评审返回固定结论。
type stubJudgeChatter struct{ reply string }

func (s *stubJudgeChatter) Chat(context.Context, []prompt.Message) (string, error) {
	return s.reply, nil
}

func failingJudge() *quality.Judge {
	return &quality.Judge{
		Chatter: &stubJudgeChatter{reply: `{"checks":[{"code":"AMBIGUOUS","status":"fail","reason":"题干有歧义"}]}`},
		Version: prompt.Version{Kind: prompt.KindJudge, Version: "j1", Body: "你是题目评审。"},
	}
}

// 关闭语义自检后，结构层与来源层仍然拦截：伪造引用照样被拒。
func TestSemanticCheckOffKeepsSafetyChecks(t *testing.T) {
	base, ctx, db, submitted := workerDB(t)
	// 桩返回的候选引用了不存在的切片。
	forged := strings.Replace(validCandidate, `"chunk_id":"{chunk}"`, `"chunk_id":"chunk-missing"`, 1)
	client, _ := stubGateway(t, forged)
	w := withGateway(base, client)
	w.Judge = failingJudge()
	w.SemanticCheck = false
	w.Clock = func() time.Time { return time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC) }

	if _, err := w.Once(ctx); err != nil {
		t.Fatalf("处理失败: %v", err)
	}
	var codes []string
	rows, err := db.QueryContext(ctx, `SELECT COALESCE(reason_codes_json,'') FROM generation_attempts ORDER BY attempt_no`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var code string
		if err := rows.Scan(&code); err != nil {
			t.Fatal(err)
		}
		codes = append(codes, code)
	}
	if len(codes) == 0 {
		t.Fatal("应有尝试记录")
	}
	for _, code := range codes {
		if !strings.Contains(code, quality.CodeSourceOutOfScope) {
			t.Fatalf("语义关闭时伪造引用仍应被来源校验拒绝，实际 %s", code)
		}
	}
	var items int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM question_items WHERE run_id=?`, submitted.RunID).Scan(&items); err != nil {
		t.Fatal(err)
	}
	if items != 0 {
		t.Fatal("伪造引用的候选不得落库")
	}
}

// 关闭语义自检后不再因语义结论拒绝（结构合法的候选会被接受）。
func TestSemanticCheckOnRejectsAmbiguousCandidate(t *testing.T) {
	base, ctx, db, submitted := workerDB(t)
	client, _ := stubGateway(t, validCandidate)
	w := withGateway(base, client)
	w.Judge = failingJudge()
	w.SemanticCheck = true
	w.Clock = func() time.Time { return time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC) }

	if _, err := w.Once(ctx); err != nil {
		t.Fatalf("处理失败: %v", err)
	}
	var items int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM question_items WHERE run_id=?`, submitted.RunID).Scan(&items); err != nil {
		t.Fatal(err)
	}
	if items != 0 {
		t.Fatalf("语义不通过时不应落库，实际 %d 道", items)
	}
	var code string
	if err := db.QueryRowContext(ctx, `SELECT COALESCE(reason_codes_json,'') FROM generation_attempts LIMIT 1`).Scan(&code); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(code, quality.CodeAmbiguous) {
		t.Fatalf("应记录语义失败码，实际 %s", code)
	}
}
