package httpapi

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"traceable-ai-quiz/internal/quiz/authz"
	"traceable-ai-quiz/internal/quiz/quality"
)

var (
	errItemNotFound       = errors.New("题目不存在")
	errRevisionConflict   = errors.New("修订版本冲突")
	errPublishedImmutable = errors.New("已发布试卷中的题目不可修改")
	errCheckNotPassed     = errors.New("自检未通过，不能批准")
	errReviewComment      = errors.New("驳回必须填写原因")
)

// itemDetail 是题目详情的读模型。
type itemDetail struct {
	ID             string
	ClassID        string
	RunID          string
	SlotID         string
	PaperID        string
	Position       int
	Revision       int
	Type           string
	Stem           string
	Options        json.RawMessage
	Answer         json.RawMessage
	Explanation    sql.NullString
	Difficulty     string
	Knowledge      json.RawMessage
	ReviewState    string
	CheckState     string
	SourceValidity string
	UpdatedAt      time.Time
	Check          *checkSummary
	Review         *reviewSummary
	Sources        []itemSourceRef
}

type checkSummary struct {
	Overall      string
	RuleVersion  string
	JudgeVersion sql.NullString
	Codes        json.RawMessage
	UpdatedAt    time.Time
}

type reviewSummary struct {
	Decision  string
	Revision  int
	Comment   sql.NullString
	ActorID   string
	CreatedAt time.Time
}

type itemSourceRef struct {
	ID          string
	HandoutID   string
	Ordinal     int
	Locator     json.RawMessage
	CharStart   int
	CharEnd     int
	Quote       sql.NullString
	ContentHash string
}

// itemPatch 是编辑请求；契约要求完整提交可编辑字段。
type itemPatch struct {
	ExpectedRevision int             `json:"expected_revision"`
	Stem             string          `json:"stem"`
	Options          json.RawMessage `json:"options"`
	Answer           json.RawMessage `json:"answer"`
	Explanation      *string         `json:"explanation"`
	Difficulty       string          `json:"difficulty"`
	KnowledgePoints  []string        `json:"knowledge_points"`
}

// ItemStore 读写题目、来源、自检与审核。
type ItemStore struct{ db *sql.DB }

func NewItemStore(db *sql.DB) *ItemStore { return &ItemStore{db: db} }

// LoadItem 读取题目详情。
func (s *ItemStore) LoadItem(ctx context.Context, classID, itemID string) (itemDetail, error) {
	var item itemDetail
	err := s.db.QueryRowContext(ctx, `SELECT i.id,i.class_id,i.run_id,i.slot_id,
		COALESCE(pi.paper_id,''),COALESCE(pi.position,0),i.revision,i.type,i.stem,i.options_json,i.answer_json,
		i.explanation,i.difficulty,i.knowledge_points_json,i.review_state,i.check_state,i.source_validity,i.updated_at
		FROM question_items i
		LEFT JOIN question_paper_items pi ON pi.item_id=i.id AND pi.class_id=i.class_id
		WHERE i.id=? AND i.class_id=?`, itemID, classID).
		Scan(&item.ID, &item.ClassID, &item.RunID, &item.SlotID, &item.PaperID, &item.Position,
			&item.Revision, &item.Type, &item.Stem, &item.Options, &item.Answer, &item.Explanation,
			&item.Difficulty, &item.Knowledge, &item.ReviewState, &item.CheckState, &item.SourceValidity, &item.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return itemDetail{}, errItemNotFound
	}
	if err != nil {
		return itemDetail{}, err
	}
	if item.Sources, err = s.loadSources(ctx, classID, itemID); err != nil {
		return itemDetail{}, err
	}
	if item.Check, err = s.loadCheck(ctx, classID, itemID); err != nil {
		return itemDetail{}, err
	}
	if item.Review, err = s.loadReview(ctx, classID, itemID); err != nil {
		return itemDetail{}, err
	}
	return item, nil
}

func (s *ItemStore) loadSources(ctx context.Context, classID, itemID string) ([]itemSourceRef, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id,handout_id,ordinal,locator_json,char_start,char_end,quote,content_hash
		FROM question_sources WHERE class_id=? AND item_id=? ORDER BY ordinal`, classID, itemID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []itemSourceRef{}
	for rows.Next() {
		var source itemSourceRef
		if err = rows.Scan(&source.ID, &source.HandoutID, &source.Ordinal, &source.Locator,
			&source.CharStart, &source.CharEnd, &source.Quote, &source.ContentHash); err != nil {
			return nil, err
		}
		out = append(out, source)
	}
	return out, rows.Err()
}

func (s *ItemStore) loadCheck(ctx context.Context, classID, itemID string) (*checkSummary, error) {
	var check checkSummary
	err := s.db.QueryRowContext(ctx, `SELECT overall,rule_version,judge_version,checks_json,created_at
		FROM question_checks WHERE class_id=? AND item_id=? ORDER BY created_at DESC,id DESC LIMIT 1`, classID, itemID).
		Scan(&check.Overall, &check.RuleVersion, &check.JudgeVersion, &check.Codes, &check.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &check, nil
}

func (s *ItemStore) loadReview(ctx context.Context, classID, itemID string) (*reviewSummary, error) {
	var review reviewSummary
	err := s.db.QueryRowContext(ctx, `SELECT decision,item_revision,comment,actor_id,created_at
		FROM question_reviews WHERE class_id=? AND item_id=? ORDER BY created_at DESC,id DESC LIMIT 1`, classID, itemID).
		Scan(&review.Decision, &review.Revision, &review.Comment, &review.ActorID, &review.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &review, nil
}

// UpdateItem 全量替换可编辑字段：修订号 +1，审核回到 draft，自检回到 pending。
func (s *ItemStore) UpdateItem(ctx context.Context, classID, itemID string, patch itemPatch) (itemDetail, error) {
	if patch.ExpectedRevision < 1 {
		return itemDetail{}, fmt.Errorf("%w：expected_revision 必填", errInvalidRequest)
	}
	candidate, err := patchCandidate(patch)
	if err != nil {
		return itemDetail{}, err
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return itemDetail{}, err
	}
	defer tx.Rollback()

	var revision int
	var itemType string
	err = tx.QueryRowContext(ctx, `SELECT revision,type FROM question_items WHERE id=? AND class_id=? FOR UPDATE`, itemID, classID).
		Scan(&revision, &itemType)
	if errors.Is(err, sql.ErrNoRows) {
		return itemDetail{}, errItemNotFound
	}
	if err != nil {
		return itemDetail{}, err
	}
	if revision != patch.ExpectedRevision {
		return itemDetail{}, errRevisionConflict
	}
	published, err := itemInPublishedPaper(ctx, tx, classID, itemID)
	if err != nil {
		return itemDetail{}, err
	}
	if published {
		return itemDetail{}, errPublishedImmutable
	}
	// 题型不可编辑：编辑请求不含 type，结构校验需要按原题型进行。
	candidate.Type = itemType
	report := quality.CheckStructure(candidate, quality.Options{ExplanationRequested: patch.Explanation != nil})
	if report.Failed() {
		code, reason := firstQualityFailure(report)
		return itemDetail{}, fmt.Errorf("%w：%s %s", errInvalidRequest, code, reason)
	}

	options, _ := json.Marshal(candidate.Options)
	knowledge, _ := json.Marshal(candidate.KnowledgePoints)
	var explanation any
	if patch.Explanation != nil {
		explanation = *patch.Explanation
	}
	hash := contentHash(candidate)
	if _, err = tx.ExecContext(ctx, `UPDATE question_items SET revision=revision+1,stem=?,options_json=?,answer_json=?,
		explanation=?,difficulty=?,knowledge_points_json=?,review_state='draft',check_state='pending',
		content_hash=?,updated_at=? WHERE id=? AND class_id=?`,
		candidate.Stem, string(options), string(candidate.Answer), explanation, candidate.Difficulty,
		string(knowledge), hash, time.Now().UTC(), itemID, classID); err != nil {
		return itemDetail{}, err
	}
	if err = tx.Commit(); err != nil {
		return itemDetail{}, err
	}
	return s.LoadItem(ctx, classID, itemID)
}

// ReviewItem 记录审核决定。批准要求当前修订自检通过；驳回必须给原因。
func (s *ItemStore) ReviewItem(ctx context.Context, classID, itemID, actorID string, expectedRevision int, decision, comment string) (itemDetail, error) {
	if decision != "approve" && decision != "reject" {
		return itemDetail{}, fmt.Errorf("%w：decision 只能是 approve 或 reject", errInvalidRequest)
	}
	comment = strings.TrimSpace(comment)
	if decision == "reject" && comment == "" {
		return itemDetail{}, errReviewComment
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return itemDetail{}, err
	}
	defer tx.Rollback()

	var revision int
	var checkState string
	err = tx.QueryRowContext(ctx, `SELECT revision,check_state FROM question_items WHERE id=? AND class_id=? FOR UPDATE`, itemID, classID).
		Scan(&revision, &checkState)
	if errors.Is(err, sql.ErrNoRows) {
		return itemDetail{}, errItemNotFound
	}
	if err != nil {
		return itemDetail{}, err
	}
	if revision != expectedRevision {
		return itemDetail{}, errRevisionConflict
	}
	if decision == "approve" && checkState != "pass" {
		return itemDetail{}, errCheckNotPassed
	}
	state := "approved"
	if decision == "reject" {
		state = "rejected"
	}
	var commentValue any
	if comment != "" {
		commentValue = comment
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO question_reviews(id,class_id,item_id,item_revision,actor_id,decision,comment)
		VALUES(?,?,?,?,?,?,?)`, newID(), classID, itemID, revision, actorID, decision, commentValue); err != nil {
		return itemDetail{}, err
	}
	if _, err = tx.ExecContext(ctx, `UPDATE question_items SET review_state=?,updated_at=? WHERE id=? AND class_id=?`,
		state, time.Now().UTC(), itemID, classID); err != nil {
		return itemDetail{}, err
	}
	if err = tx.Commit(); err != nil {
		return itemDetail{}, err
	}
	return s.LoadItem(ctx, classID, itemID)
}

// itemInPublishedPaper 判断题目是否属于已发布试卷。
func itemInPublishedPaper(ctx context.Context, tx *sql.Tx, classID, itemID string) (bool, error) {
	var count int
	err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM question_paper_items pi
		JOIN question_papers p ON p.id=pi.paper_id AND p.class_id=pi.class_id
		WHERE pi.class_id=? AND pi.item_id=? AND p.status='published'`, classID, itemID).Scan(&count)
	return count > 0, err
}

// patchCandidate 把编辑请求转成质量线候选。
func patchCandidate(patch itemPatch) (quality.Candidate, error) {
	var options []quality.Option
	if len(patch.Options) > 0 {
		if err := json.Unmarshal(patch.Options, &options); err != nil {
			return quality.Candidate{}, fmt.Errorf("%w：options 结构非法", errInvalidRequest)
		}
	}
	return quality.Candidate{
		Type:            "",
		Stem:            patch.Stem,
		Options:         options,
		Answer:          patch.Answer,
		Explanation:     patch.Explanation,
		Difficulty:      patch.Difficulty,
		KnowledgePoints: patch.KnowledgePoints,
		// 编辑不改来源，证据校验沿用原有引用；这里只做结构校验，因此给占位证据。
		Evidence: []quality.Claim{{ChunkID: "kept", QuoteStart: 0, QuoteEnd: 1, Quote: "x"}},
	}, nil
}

func firstQualityFailure(report quality.Report) (string, string) {
	for _, check := range report.Checks {
		if check.Status == quality.VerdictFail {
			return check.Code, check.Reason
		}
	}
	return quality.CodeSchemaInvalid, "结构校验未通过"
}

func contentHash(candidate quality.Candidate) string {
	payload, _ := json.Marshal(struct {
		Type      string
		Stem      string
		Options   []quality.Option
		Answer    json.RawMessage
		Diff      string
		Knowledge []string
	}{Type: candidate.Type, Stem: candidate.Stem, Options: candidate.Options,
		Answer: candidate.Answer, Diff: candidate.Difficulty, Knowledge: candidate.KnowledgePoints})
	sum := sha256.Sum256(payload)
	return hex.EncodeToString(sum[:])
}

// GET /api/classes/{class_id}/quiz/items/{item_id}
func (h *Handler) getItem(w http.ResponseWriter, r *http.Request) {
	access, ok := authz.FromContext(r.Context())
	if !ok {
		writeAPIError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "授权上下文缺失")
		return
	}
	item, err := h.items.LoadItem(r.Context(), access.ClassID, r.PathValue("item_id"))
	if errors.Is(err, errItemNotFound) {
		writeAPIError(w, r, http.StatusNotFound, "NOT_FOUND", "题目不存在")
		return
	}
	if err != nil {
		writeAPIError(w, r, http.StatusServiceUnavailable, "DEPENDENCY_UNAVAILABLE", "读取题目失败")
		return
	}
	writeJSON(w, http.StatusOK, itemPayload(item))
}

// PATCH /api/classes/{class_id}/quiz/items/{item_id}
func (h *Handler) patchItem(w http.ResponseWriter, r *http.Request) {
	access, ok := authz.FromContext(r.Context())
	if !ok {
		writeAPIError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "授权上下文缺失")
		return
	}
	var patch itemPatch
	if !decodeEvalBody(w, r, &patch, 64<<10) {
		return
	}
	item, err := h.items.UpdateItem(r.Context(), access.ClassID, r.PathValue("item_id"), patch)
	switch {
	case errors.Is(err, errItemNotFound):
		writeAPIError(w, r, http.StatusNotFound, "NOT_FOUND", "题目不存在")
		return
	case errors.Is(err, errRevisionConflict):
		writeAPIError(w, r, http.StatusConflict, "REVISION_CONFLICT", "修订版本已变化，请刷新后重试")
		return
	case errors.Is(err, errPublishedImmutable):
		writeAPIError(w, r, http.StatusConflict, "PUBLISHED_IMMUTABLE", "已发布试卷中的题目不可修改")
		return
	case errors.Is(err, errInvalidRequest):
		writeAPIError(w, r, http.StatusUnprocessableEntity, "VALIDATION_ERROR", err.Error())
		return
	case err != nil:
		writeAPIError(w, r, http.StatusServiceUnavailable, "DEPENDENCY_UNAVAILABLE", "保存题目失败")
		return
	}
	writeJSON(w, http.StatusOK, itemPayload(item))
}

// POST /api/classes/{class_id}/quiz/items/{item_id}/review
func (h *Handler) reviewItem(w http.ResponseWriter, r *http.Request) {
	access, ok := authz.FromContext(r.Context())
	if !ok {
		writeAPIError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "授权上下文缺失")
		return
	}
	var body struct {
		ExpectedRevision int     `json:"expected_revision"`
		Decision         string  `json:"decision"`
		Comment          *string `json:"comment"`
	}
	if !decodeEvalBody(w, r, &body, 16<<10) {
		return
	}
	comment := ""
	if body.Comment != nil {
		comment = *body.Comment
	}
	item, err := h.items.ReviewItem(r.Context(), access.ClassID, r.PathValue("item_id"),
		access.User.ID, body.ExpectedRevision, body.Decision, comment)
	switch {
	case errors.Is(err, errItemNotFound):
		writeAPIError(w, r, http.StatusNotFound, "NOT_FOUND", "题目不存在")
		return
	case errors.Is(err, errRevisionConflict):
		writeAPIError(w, r, http.StatusConflict, "REVISION_CONFLICT", "修订版本已变化，请刷新后重试")
		return
	case errors.Is(err, errCheckNotPassed):
		writeAPIError(w, r, http.StatusConflict, "CHECK_NOT_PASSED", "自检未通过，不能批准")
		return
	case errors.Is(err, errReviewComment):
		writeAPIError(w, r, http.StatusUnprocessableEntity, "VALIDATION_ERROR", "驳回必须填写原因")
		return
	case errors.Is(err, errInvalidRequest):
		writeAPIError(w, r, http.StatusUnprocessableEntity, "VALIDATION_ERROR", err.Error())
		return
	case err != nil:
		writeAPIError(w, r, http.StatusServiceUnavailable, "DEPENDENCY_UNAVAILABLE", "写入审核失败")
		return
	}
	writeJSON(w, http.StatusOK, itemPayload(item))
}

// itemPayload 组装契约 ItemDetail。
func itemPayload(item itemDetail) map[string]any {
	payload := map[string]any{
		"id": item.ID, "class_id": item.ClassID, "revision": item.Revision,
		"type": item.Type, "stem": item.Stem, "options": json.RawMessage(item.Options),
		"answer": json.RawMessage(item.Answer), "difficulty": item.Difficulty,
		"knowledge_points": json.RawMessage(item.Knowledge),
		"review_state":     item.ReviewState, "check_state": item.CheckState,
		"source_validity": item.SourceValidity,
		"updated_at":      item.UpdatedAt.UTC().Format(time.RFC3339Nano),
	}
	if item.PaperID != "" {
		payload["paper_id"] = item.PaperID
		payload["position"] = item.Position
	}
	if item.Explanation.Valid {
		payload["explanation"] = item.Explanation.String
	} else {
		payload["explanation"] = nil
	}
	if item.Check != nil {
		check := map[string]any{"overall": item.Check.Overall, "rule_version": item.Check.RuleVersion,
			"codes": codesOf(item.Check.Codes), "updated_at": item.Check.UpdatedAt.UTC().Format(time.RFC3339Nano)}
		if item.Check.JudgeVersion.Valid {
			check["judge_version"] = item.Check.JudgeVersion.String
		} else {
			check["judge_version"] = nil
		}
		payload["check"] = check
	}
	if item.Review != nil {
		review := map[string]any{"decision": item.Review.Decision, "revision": item.Review.Revision,
			"actor_id": item.Review.ActorID, "created_at": item.Review.CreatedAt.UTC().Format(time.RFC3339Nano)}
		if item.Review.Comment.Valid {
			review["comment"] = item.Review.Comment.String
		} else {
			review["comment"] = nil
		}
		payload["review"] = review
	}
	sources := make([]map[string]any, 0, len(item.Sources))
	for _, source := range item.Sources {
		entry := map[string]any{
			"id": source.ID, "handout_id": source.HandoutID, "ordinal": source.Ordinal,
			"locator": json.RawMessage(source.Locator), "char_start": source.CharStart,
			"char_end": source.CharEnd, "validity": item.SourceValidity,
		}
		if source.Quote.Valid {
			entry["quote"] = source.Quote.String
		} else {
			entry["quote"] = nil
		}
		sources = append(sources, entry)
	}
	payload["sources"] = sources
	return payload
}

func codesOf(raw json.RawMessage) []string {
	var checks []struct {
		Code string `json:"code"`
	}
	if err := json.Unmarshal(raw, &checks); err != nil {
		return []string{}
	}
	out := make([]string, 0, len(checks))
	for _, check := range checks {
		if check.Code != "" {
			out = append(out, check.Code)
		}
	}
	return out
}

// errInvalidRequest 表示请求字段不合法。
var errInvalidRequest = errors.New("请求字段不合法")

var _ = strconv.Atoi

// newID 生成随机主键。
func newID() string {
	var buf [16]byte
	if _, err := rand.Read(buf[:]); err != nil {
		panic("crypto/rand unavailable: " + err.Error())
	}
	return hex.EncodeToString(buf[:])
}
