package httpapi

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"

	"traceable-ai-quiz/internal/quiz/authz"
	"traceable-ai-quiz/internal/quiz/quality"
)

// RecheckResult 是一次重新自检的结论。
type recheckResult struct {
	State  string
	Codes  []string
	Report json.RawMessage
}

// Recheck 对当前修订重跑结构与来源校验并写入新的自检记录。
// 不复用旧的 check 结论：结构按当前字段重算，来源按当前活动代次重核。
func (s *ItemStore) Recheck(ctx context.Context, classID, itemID string, now time.Time) (recheckResult, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return recheckResult{}, err
	}
	defer tx.Rollback()

	var (
		revision    int
		itemType    string
		stem        string
		options     []byte
		answer      []byte
		knowledge   []byte
		explanation sql.NullString
		difficulty  string
	)
	err = tx.QueryRowContext(ctx, `SELECT revision,type,stem,options_json,answer_json,knowledge_points_json,
		explanation,difficulty FROM question_items WHERE id=? AND class_id=? FOR UPDATE`, itemID, classID).
		Scan(&revision, &itemType, &stem, &options, &answer, &knowledge, &explanation, &difficulty)
	if errors.Is(err, sql.ErrNoRows) {
		return recheckResult{}, errItemNotFound
	}
	if err != nil {
		return recheckResult{}, err
	}

	var parsedOptions []quality.Option
	if err := json.Unmarshal(options, &parsedOptions); err != nil {
		return recheckResult{}, err
	}
	var parsedKnowledge []string
	if err := json.Unmarshal(knowledge, &parsedKnowledge); err != nil {
		return recheckResult{}, err
	}
	var explanationPtr *string
	if explanation.Valid {
		value := explanation.String
		explanationPtr = &value
	}
	candidate := quality.Candidate{
		Type: itemType, Stem: stem, Options: parsedOptions, Answer: json.RawMessage(answer),
		Explanation: explanationPtr, Difficulty: difficulty, KnowledgePoints: parsedKnowledge,
		// 结构校验不依赖证据；证据由下面的来源复核单独处理。
		Evidence: []quality.Claim{{ChunkID: "kept", QuoteStart: 0, QuoteEnd: 1, Quote: "x"}},
	}
	report := quality.CheckStructure(candidate, quality.Options{ExplanationRequested: explanation.Valid})
	codes := []string{}
	state := "pass"
	if report.Failed() {
		state = "fail"
		for _, check := range report.Checks {
			if check.Status == quality.VerdictFail {
				codes = append(codes, check.Code)
			}
		}
	}

	sourceInvalid, sourceCodes, err := recheckSources(ctx, tx, classID, itemID)
	if err != nil {
		return recheckResult{}, err
	}
	if sourceInvalid > 0 {
		state = "fail"
		codes = append(codes, sourceCodes...)
	}
	sourceValidity := "valid"
	if sourceInvalid > 0 {
		sourceValidity = "invalid"
	}

	checks := append([]quality.Check{}, report.Checks...)
	if sourceInvalid == 0 {
		checks = append(checks, quality.Check{Code: "SOURCE_INVALID", Status: quality.VerdictPass, Reason: "来源复核通过"})
	} else {
		for _, code := range sourceCodes {
			checks = append(checks, quality.Check{Code: code, Status: quality.VerdictFail, Reason: fmt.Sprintf("来源复核：%d 条失效", sourceInvalid)})
		}
	}
	encoded, err := json.Marshal(checks)
	if err != nil {
		return recheckResult{}, err
	}
	if _, err = tx.ExecContext(ctx, `UPDATE question_items SET check_state=?,source_validity=?,updated_at=?
		WHERE id=? AND class_id=?`, state, sourceValidity, now, itemID, classID); err != nil {
		return recheckResult{}, err
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO question_checks(id,class_id,item_id,item_revision,overall,
		rule_version,judge_version,checks_json) VALUES(?,?,?,?,?,?,NULL,?)`,
		newID(), classID, itemID, revision, state, quality.RuleVersion, string(encoded)); err != nil {
		return recheckResult{}, err
	}
	if err = tx.Commit(); err != nil {
		return recheckResult{}, err
	}
	return recheckResult{State: state, Codes: codes, Report: encoded}, nil
}

// recheckSources 逐条复核来源：切片存在、代次仍是活动代次、引用原文仍能对上。
func recheckSources(ctx context.Context, tx *sql.Tx, classID, itemID string) (int, []string, error) {
	rows, err := tx.QueryContext(ctx, `SELECT id,handout_id,generation_id,chunk_id,char_start,char_end,quote
		FROM question_sources WHERE class_id=? AND item_id=? ORDER BY ordinal`, classID, itemID)
	if err != nil {
		return 0, nil, err
	}
	type sourceRow struct {
		id, handoutID, generationID, chunkID, quote string
		charStart, charEnd                          int
	}
	items := []sourceRow{}
	for rows.Next() {
		var item sourceRow
		if err = rows.Scan(&item.id, &item.handoutID, &item.generationID, &item.chunkID,
			&item.charStart, &item.charEnd, &item.quote); err != nil {
			rows.Close()
			return 0, nil, err
		}
		items = append(items, item)
	}
	rows.Close()
	if err = rows.Err(); err != nil {
		return 0, nil, err
	}

	invalid := 0
	codes := []string{}
	for _, item := range items {
		var activeGeneration, chunkGeneration string
		var content string
		var chunkStart int
		err := tx.QueryRowContext(ctx, `SELECT COALESCE(d.active_generation_id,''),c.generation_id,c.content,c.char_start
			FROM knowledge_chunks c
			JOIN knowledge_documents d ON d.handout_id=c.handout_id AND d.class_id=c.class_id
			WHERE c.id=? AND c.class_id=?`, item.chunkID, classID).
			Scan(&activeGeneration, &chunkGeneration, &content, &chunkStart)
		if errors.Is(err, sql.ErrNoRows) {
			invalid++
			codes = append(codes, quality.CodeSourceInvalid)
			continue
		}
		if err != nil {
			return 0, nil, err
		}
		if activeGeneration != item.generationID || chunkGeneration != item.generationID {
			invalid++
			codes = append(codes, quality.CodeSourceInvalid)
			continue
		}
		if !quoteMatches(content, chunkStart, item.charStart, item.charEnd, item.quote) {
			invalid++
			codes = append(codes, quality.CodeQuoteMismatch)
		}
	}
	return invalid, uniqueStrings(codes), nil
}

// quoteMatches 按 Unicode 码点比较引用与正文的对应区间。
func quoteMatches(content string, chunkStart, charStart, charEnd int, quote string) bool {
	runes := []rune(content)
	start := charStart - chunkStart
	end := charEnd - chunkStart
	if start < 0 || end > len(runes) || start >= end {
		return false
	}
	return string(runes[start:end]) == quote
}

func uniqueStrings(values []string) []string {
	seen := map[string]bool{}
	out := []string{}
	for _, value := range values {
		if !seen[value] {
			seen[value] = true
			out = append(out, value)
		}
	}
	return out
}

// POST /api/classes/{class_id}/quiz/items/{item_id}/recheck
func (h *Handler) recheckItem(w http.ResponseWriter, r *http.Request) {
	access, ok := authz.FromContext(r.Context())
	if !ok {
		writeAPIError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "授权上下文缺失")
		return
	}
	if _, err := h.items.Recheck(r.Context(), access.ClassID, r.PathValue("item_id"), time.Now().UTC()); err != nil {
		if errors.Is(err, errItemNotFound) {
			writeAPIError(w, r, http.StatusNotFound, "NOT_FOUND", "题目不存在")
			return
		}
		writeAPIError(w, r, http.StatusServiceUnavailable, "DEPENDENCY_UNAVAILABLE", "重新自检失败")
		return
	}
	item, err := h.items.LoadItem(r.Context(), access.ClassID, r.PathValue("item_id"))
	if err != nil {
		writeAPIError(w, r, http.StatusServiceUnavailable, "DEPENDENCY_UNAVAILABLE", "读取自检结果失败")
		return
	}
	writeJSON(w, http.StatusOK, itemPayload(item))
}
