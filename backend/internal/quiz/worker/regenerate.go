package worker

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"traceable-ai-quiz/internal/quiz/focus"
	"traceable-ai-quiz/internal/quiz/generate"
	"traceable-ai-quiz/internal/quiz/provenance"
	"traceable-ai-quiz/internal/quiz/quality"
	"traceable-ai-quiz/internal/quiz/runner"
	"traceable-ai-quiz/internal/quiz/sources"
)

var (
	// ErrItemNotFound 表示题目不存在或不属于该班级。
	ErrItemNotFound = errors.New("题目不存在")
	// ErrItemImmutable 表示题目位于已发布试卷，不能替换。
	ErrItemImmutable = errors.New("已发布试卷中的题目不可替换")
)

// Regenerated 是一次逐题替换的结果。
type Regenerated struct {
	ItemID    string
	Revision  int
	CheckCode string
}

// ReplacementCandidate 是一次换题候选（未写入题库）。
type ReplacementCandidate struct {
	Payload     json.RawMessage
	Sources     json.RawMessage
	Check       json.RawMessage
	Revision    int
	FocusPoint  string
	Type        string
	Stem        string
	Explanation *string
}

// RegenerateItem 为已有题目生成新候选并在单事务内原子替换（保留原有语义，供旧接口使用）。
func (w *Worker) RegenerateItem(ctx context.Context, classID, itemID, focusPoint string, now time.Time) (Regenerated, error) {
	candidate, err := w.PreviewReplacement(ctx, classID, itemID, focusPoint)
	if err != nil {
		return Regenerated{}, err
	}
	revision, err := w.ApplyReplacement(ctx, classID, itemID, candidate, now)
	if err != nil {
		return Regenerated{}, err
	}
	return Regenerated{ItemID: itemID, Revision: revision, CheckCode: "pass"}, nil
}

// PreviewReplacement 生成并校验换题候选，但不写入题库。
// 任何校验失败都直接返回错误，调用方不会得到一份「废题」草稿。
func (w *Worker) PreviewReplacement(ctx context.Context, classID, itemID, focusPoint string) (ReplacementCandidate, error) {
	if w.DB == nil {
		return ReplacementCandidate{}, fmt.Errorf("worker 未配置数据库连接")
	}
	var (
		runID, slotID, slotType, slotDifficulty string
		ordinal, revision                       int
	)
	err := w.DB.QueryRowContext(ctx, `SELECT i.run_id,i.slot_id,s.type,s.difficulty,s.ordinal,i.revision
		FROM question_items i
		JOIN generation_slots s ON s.id=i.slot_id AND s.class_id=i.class_id
		WHERE i.id=? AND i.class_id=?`, itemID, classID).
		Scan(&runID, &slotID, &slotType, &slotDifficulty, &ordinal, &revision)
	if errors.Is(err, sql.ErrNoRows) {
		return ReplacementCandidate{}, ErrItemNotFound
	}
	if err != nil {
		return ReplacementCandidate{}, err
	}
	published, err := w.itemPublished(ctx, classID, itemID)
	if err != nil {
		return ReplacementCandidate{}, err
	}
	if published {
		return ReplacementCandidate{}, ErrItemImmutable
	}

	run, err := w.Runs.LoadRun(ctx, classID, runID)
	if err != nil {
		return ReplacementCandidate{}, err
	}
	if run.Mode != "production" {
		return ReplacementCandidate{}, fmt.Errorf("%w：评测运行的题目不可替换", ErrItemImmutable)
	}
	version, err := w.Prompts.Get(ctx, "generation", run.PromptVersion)
	if err != nil {
		return ReplacementCandidate{}, err
	}
	selections, err := decodeSnapshot(run.SourceSnapshotJSON)
	if err != nil {
		return ReplacementCandidate{}, err
	}
	sourcePlan, err := sources.Parse(selections)
	if err != nil {
		return ReplacementCandidate{}, err
	}
	candidates, err := w.Catalog.Candidates(ctx, classID, sourcePlan)
	if err != nil {
		return ReplacementCandidate{}, err
	}
	chosen := pickCandidates(candidates, ordinal)
	candidate, raw, genErr := w.Gen.Slot(ctx, generate.Request{
		Version: version, SlotType: slotType, Difficulty: slotDifficulty,
		Explanation: true, Candidates: promptOf(chosen), FocusPoint: focusPoint,
	})
	if genErr != nil {
		return ReplacementCandidate{}, genErr
	}
	_ = raw // 预览阶段不落尝试记录；应用成功后才写正式修订。

	structured := toQuality(candidate)
	structure := quality.CheckStructure(structured, quality.Options{ExplanationRequested: true})
	if structure.Failed() {
		code, reason := firstFailure(structure, quality.CodeSchemaInvalid)
		return ReplacementCandidate{}, fmt.Errorf("新候选结构校验失败：%s %s", code, reason)
	}
	if focusPoint != "" && !focus.Matches(candidate.KnowledgePoints, focusPoint) {
		return ReplacementCandidate{}, fmt.Errorf("新候选未覆盖指定重点：%s", focusPoint)
	}
	sourceReport, evidence := quality.CheckSource(structured, provenance.NewWhitelist(chunksOf(chosen)))
	if sourceReport.Failed() {
		code, reason := firstFailure(sourceReport, quality.CodeSourceInvalid)
		return ReplacementCandidate{}, fmt.Errorf("新候选来源校验失败：%s %s", code, reason)
	}

	item := itemOf(candidate, evidence)
	payload, err := marshalPayload(item)
	if err != nil {
		return ReplacementCandidate{}, err
	}
	encodedSources, err := marshalSources(item.Sources)
	if err != nil {
		return ReplacementCandidate{}, err
	}
	checks, _ := json.Marshal(map[string]any{"rule_version": sourceReport.RuleVersion, "codes": sourceReport.Checks})
	var explanation *string
	if candidate.Explanation != nil {
		explanation = candidate.Explanation
	}
	return ReplacementCandidate{
		Payload: payload, Sources: encodedSources, Check: checks,
		Revision: revision, FocusPoint: focusPoint,
		Type: candidate.Type, Stem: candidate.Stem, Explanation: explanation,
	}, nil
}

// ApplyReplacement 把一份候选原子写入题库：只动目标题目。
func (w *Worker) ApplyReplacement(ctx context.Context, classID, itemID string, candidate ReplacementCandidate, now time.Time) (int, error) {
	var payload struct {
		Type            string          `json:"type"`
		Stem            string          `json:"stem"`
		Options         json.RawMessage `json:"options"`
		Answer          json.RawMessage `json:"answer"`
		Explanation     *string         `json:"explanation"`
		Difficulty      string          `json:"difficulty"`
		KnowledgePoints []string        `json:"knowledge_points"`
		ContentHash     string          `json:"content_hash"`
	}
	if err := json.Unmarshal(candidate.Payload, &payload); err != nil {
		return 0, err
	}
	var sources []runner.Source
	if len(candidate.Sources) > 0 {
		if err := json.Unmarshal(candidate.Sources, &sources); err != nil {
			return 0, err
		}
	}

	tx, err := w.DB.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()

	var current int
	if err = tx.QueryRowContext(ctx, `SELECT revision FROM question_items WHERE id=? AND class_id=? FOR UPDATE`,
		itemID, classID).Scan(&current); err != nil {
		return 0, err
	}
	if current != candidate.Revision {
		return 0, fmt.Errorf("题目在预览期间被修改")
	}
	knowledge, _ := json.Marshal(payload.KnowledgePoints)
	var explanation any
	if payload.Explanation != nil {
		explanation = *payload.Explanation
	}
	if _, err = tx.ExecContext(ctx, `UPDATE question_items SET revision=revision+1,type=?,stem=?,options_json=?,
		answer_json=?,explanation=?,difficulty=?,knowledge_points_json=?,review_state='draft',check_state='pass',
		source_validity='valid',content_hash=?,updated_at=? WHERE id=? AND class_id=?`,
		payload.Type, payload.Stem, string(payload.Options), string(payload.Answer), explanation,
		payload.Difficulty, string(knowledge), payload.ContentHash, now, itemID, classID); err != nil {
		return 0, err
	}
	if _, err = tx.ExecContext(ctx, `UPDATE question_paper_items SET item_revision=? WHERE item_id=? AND class_id=?`,
		current+1, itemID, classID); err != nil {
		return 0, err
	}
	if _, err = tx.ExecContext(ctx, `DELETE FROM question_sources WHERE item_id=? AND class_id=?`, itemID, classID); err != nil {
		return 0, err
	}
	for _, source := range sources {
		if _, err = tx.ExecContext(ctx, `INSERT INTO question_sources(id,class_id,item_id,item_revision,handout_id,
			generation_id,chunk_id,ordinal,locator_json,char_start,char_end,quote,content_hash)
			VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?)`,
			newID(), classID, itemID, current+1, source.HandoutID, source.GenerationID, source.ChunkID,
			source.Ordinal, string(source.Locator), source.CharStart, source.CharEnd, source.Quote, source.ContentHash); err != nil {
			return 0, err
		}
	}
	var check struct {
		RuleVersion string `json:"rule_version"`
		Codes       any    `json:"codes"`
	}
	_ = json.Unmarshal(candidate.Check, &check)
	codes, _ := json.Marshal(check.Codes)
	if _, err = tx.ExecContext(ctx, `INSERT INTO question_checks(id,class_id,item_id,item_revision,overall,
		rule_version,judge_version,checks_json) VALUES(?,?,?,?,'pass',?,NULL,?)`,
		newID(), classID, itemID, current+1, check.RuleVersion, string(codes)); err != nil {
		return 0, err
	}
	if err = tx.Commit(); err != nil {
		return 0, err
	}
	return current + 1, nil
}

// marshalPayload 把题目正文序列化成草稿负载。
func marshalPayload(item *runner.Item) (json.RawMessage, error) {
	var explanation *string
	if item.Explanation != nil {
		explanation = item.Explanation
	}
	return json.Marshal(map[string]any{
		"type": item.Type, "stem": item.Stem, "options": item.OptionsJSON,
		"answer": item.AnswerJSON, "explanation": explanation, "difficulty": item.Difficulty,
		"knowledge_points": json.RawMessage(item.KnowledgePoints), "content_hash": item.ContentHash,
	})
}

// marshalSources 把引用来源序列化成草稿的一部分。
func marshalSources(sources []runner.Source) (json.RawMessage, error) {
	return json.Marshal(sources)
}

// itemPublished 判断题目是否被已发布试卷引用。
func (w *Worker) itemPublished(ctx context.Context, classID, itemID string) (bool, error) {
	var count int
	err := w.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM question_paper_items pi
		JOIN question_papers p ON p.id=pi.paper_id AND p.class_id=pi.class_id
		WHERE pi.class_id=? AND pi.item_id=? AND p.status='published'`, classID, itemID).Scan(&count)
	return count > 0, err
}

// newID 生成随机主键。
func newID() string {
	var buf [16]byte
	if _, err := rand.Read(buf[:]); err != nil {
		panic("crypto/rand unavailable: " + err.Error())
	}
	return hex.EncodeToString(buf[:])
}
