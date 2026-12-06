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
)

var (
	errPaperNotFound      = errors.New("试卷不存在")
	errPaperVersion       = errors.New("试卷版本冲突")
	errPaperPublished     = errors.New("试卷已发布，不可再次发布")
	errPaperEmpty         = errors.New("试卷没有题目")
	errPaperCountMismatch = errors.New("确认题数与实际题数不一致")
	errPaperNotReady      = errors.New("存在未审核、自检未通过或来源失效的题目")
	errPaperStaleSource   = errors.New("来源代次已切换，请刷新后重试")
)

// paperSummary 是试卷列表条目。
type paperSummary struct {
	ID          string
	Title       string
	Status      string
	Version     int
	ItemCount   int
	Requested   int
	Validity    string
	PublishedAt sql.NullTime
	CreatedAt   time.Time
}

// paperItem 是试卷内的一道题。
type paperItem struct {
	ItemID      string
	Position    int
	Revision    int
	Type        string
	CheckState  string
	ReviewState string
	Validity    string
	RunID       string
}

// paperDetail 是试卷详情。
type paperDetail struct {
	paperSummary
	ClassID string
	Items   []paperItem
}

// PaperStore 读写试卷、题目归属与发布快照。
type PaperStore struct{ db *sql.DB }

func NewPaperStore(db *sql.DB) *PaperStore { return &PaperStore{db: db} }

// ListPapers 返回班级内的试卷，按创建时间倒序。
func (s *PaperStore) ListPapers(ctx context.Context, classID string) ([]paperSummary, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT p.id,p.title,p.status,p.version,
		(SELECT COUNT(*) FROM question_paper_items pi WHERE pi.paper_id=p.id),p.requested_count,
		p.published_at,p.created_at
		FROM question_papers p WHERE p.class_id=? ORDER BY p.created_at DESC,p.id DESC`, classID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []paperSummary{}
	for rows.Next() {
		var item paperSummary
		if err = rows.Scan(&item.ID, &item.Title, &item.Status, &item.Version, &item.ItemCount,
			&item.Requested, &item.PublishedAt, &item.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

// LoadPaper 读取试卷详情与其题目。
func (s *PaperStore) LoadPaper(ctx context.Context, classID, paperID string) (paperDetail, error) {
	var detail paperDetail
	err := s.db.QueryRowContext(ctx, `SELECT p.id,p.title,p.status,p.version,
		(SELECT COUNT(*) FROM question_paper_items pi WHERE pi.paper_id=p.id),p.requested_count,
		p.published_at,p.created_at
		FROM question_papers p WHERE p.id=? AND p.class_id=?`, paperID, classID).
		Scan(&detail.ID, &detail.Title, &detail.Status, &detail.Version, &detail.ItemCount,
			&detail.Requested, &detail.PublishedAt, &detail.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return paperDetail{}, errPaperNotFound
	}
	if err != nil {
		return paperDetail{}, err
	}
	rows, err := s.db.QueryContext(ctx, `SELECT pi.item_id,pi.position,i.revision,i.type,i.check_state,i.review_state,
		i.run_id,i.source_validity
		FROM question_paper_items pi
		JOIN question_items i ON i.id=pi.item_id AND i.class_id=pi.class_id
		WHERE pi.paper_id=? AND pi.class_id=? ORDER BY pi.position`, paperID, classID)
	if err != nil {
		return paperDetail{}, err
	}
	defer rows.Close()
	detail.Items = []paperItem{}
	for rows.Next() {
		var item paperItem
		if err = rows.Scan(&item.ItemID, &item.Position, &item.Revision, &item.Type,
			&item.CheckState, &item.ReviewState, &item.RunID, &item.Validity); err != nil {
			return paperDetail{}, err
		}
		detail.Items = append(detail.Items, item)
	}
	if err = rows.Err(); err != nil {
		return paperDetail{}, err
	}
	detail.Validity = paperValidity(detail.Items)
	return detail, nil
}

// SourceRun 是题卷首次生成时的任务参数快照，整卷重生成据此复刻同一组选材与配额。
type paperSourceRun struct {
	RunID              string
	ParametersJSON     json.RawMessage
	SourceSnapshotJSON json.RawMessage
	PromptVersion      string
	ModelConfigVersion string
	Mode               string
}

// LoadSourceRun 返回题卷对应的最近一次生成任务。题卷不存在或没有任务时返回 errPaperNotFound。
func (s *PaperStore) LoadSourceRun(ctx context.Context, classID, paperID string) (paperSourceRun, error) {
	var run paperSourceRun
	err := s.db.QueryRowContext(ctx, `SELECT id,parameters_json,source_snapshot_json,prompt_version,model_config_version,mode
		FROM generation_runs WHERE class_id=? AND paper_id=? ORDER BY created_at DESC,id DESC LIMIT 1`, classID, paperID).
		Scan(&run.RunID, &run.ParametersJSON, &run.SourceSnapshotJSON, &run.PromptVersion, &run.ModelConfigVersion, &run.Mode)
	if errors.Is(err, sql.ErrNoRows) {
		return paperSourceRun{}, errPaperNotFound
	}
	if err != nil {
		return paperSourceRun{}, err
	}
	return run, nil
}

// paperValidity 汇总题目来源有效性：任一题失效即 stale。
func paperValidity(items []paperItem) string {
	for _, item := range items {
		if item.Validity != "valid" {
			return "stale"
		}
	}
	return "valid"
}

// Publish 在单事务内发布试卷：复核题量、审核、自检与来源代次，并写入不可变快照。
func (s *PaperStore) Publish(ctx context.Context, classID, paperID, actorID string, expectedVersion, confirmCount int, now time.Time) (paperDetail, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return paperDetail{}, err
	}
	defer tx.Rollback()

	var status string
	var version, requested int
	err = tx.QueryRowContext(ctx, `SELECT status,version,requested_count FROM question_papers
		WHERE id=? AND class_id=? FOR UPDATE`, paperID, classID).Scan(&status, &version, &requested)
	if errors.Is(err, sql.ErrNoRows) {
		return paperDetail{}, errPaperNotFound
	}
	if err != nil {
		return paperDetail{}, err
	}
	if status == "published" {
		return paperDetail{}, errPaperPublished
	}
	if version != expectedVersion {
		return paperDetail{}, errPaperVersion
	}

	type row struct {
		itemID      string
		position    int
		revision    int
		checkState  string
		reviewState string
		validity    string
		runMode     string
		runStatus   string
	}
	rows, err := tx.QueryContext(ctx, `SELECT pi.item_id,pi.position,i.revision,i.check_state,i.review_state,
		i.source_validity,r.mode,r.status
		FROM question_paper_items pi
		JOIN question_items i ON i.id=pi.item_id AND i.class_id=pi.class_id
		JOIN generation_runs r ON r.id=i.run_id AND r.class_id=i.class_id
		WHERE pi.paper_id=? AND pi.class_id=? ORDER BY pi.position`, paperID, classID)
	if err != nil {
		return paperDetail{}, err
	}
	items := []row{}
	for rows.Next() {
		var item row
		if err = rows.Scan(&item.itemID, &item.position, &item.revision, &item.checkState,
			&item.reviewState, &item.validity, &item.runMode, &item.runStatus); err != nil {
			rows.Close()
			return paperDetail{}, err
		}
		items = append(items, item)
	}
	rows.Close()
	if err = rows.Err(); err != nil {
		return paperDetail{}, err
	}

	switch {
	case len(items) == 0:
		return paperDetail{}, errPaperEmpty
	case confirmCount != len(items):
		return paperDetail{}, fmt.Errorf("%w：确认 %d 题，实际 %d 题", errPaperCountMismatch, confirmCount, len(items))
	}
	for _, item := range items {
		// 评测运行的题目不得进入生产卷。
		if item.runMode != "production" {
			return paperDetail{}, fmt.Errorf("%w：题目 %s 来自评测运行", errPaperNotReady, item.itemID)
		}
		if item.runStatus == "queued" || item.runStatus == "running" {
			return paperDetail{}, fmt.Errorf("%w：题目 %s 所属任务仍在进行", errPaperNotReady, item.itemID)
		}
		if item.checkState != "pass" || item.reviewState != "approved" || item.validity != "valid" {
			return paperDetail{}, fmt.Errorf("%w：题目 %s（自检 %s / 审核 %s / 来源 %s）",
				errPaperNotReady, item.itemID, item.checkState, item.reviewState, item.validity)
		}
	}

	// 来源代次复核：引用的代次必须仍是该讲义的活动代次。
	var stale int
	if err = tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM question_sources qs
		JOIN question_paper_items pi ON pi.item_id=qs.item_id AND pi.class_id=qs.class_id
		JOIN knowledge_documents d ON d.handout_id=qs.handout_id AND d.class_id=qs.class_id
		WHERE pi.paper_id=? AND pi.class_id=? AND qs.generation_id <> '' AND d.active_generation_id <> qs.generation_id`,
		paperID, classID).Scan(&stale); err != nil {
		return paperDetail{}, err
	}
	if stale > 0 {
		return paperDetail{}, errPaperStaleSource
	}

	// 写入不可变快照。
	for _, item := range items {
		snapshot, snapErr := snapshotOf(ctx, tx, classID, item.itemID)
		if snapErr != nil {
			return paperDetail{}, snapErr
		}
		if _, err = tx.ExecContext(ctx, `UPDATE question_paper_items SET published_snapshot_json=?
			WHERE paper_id=? AND position=?`, string(snapshot), paperID, item.position); err != nil {
			return paperDetail{}, err
		}
	}
	if _, err = tx.ExecContext(ctx, `UPDATE question_papers SET status='published',published_by=?,published_at=?,
		version=version+1 WHERE id=? AND class_id=?`, actorID, now, paperID, classID); err != nil {
		return paperDetail{}, err
	}
	if err = tx.Commit(); err != nil {
		return paperDetail{}, err
	}
	return s.LoadPaper(ctx, classID, paperID)
}

// snapshotOf 生成一道题的发布快照。
func snapshotOf(ctx context.Context, tx *sql.Tx, classID, itemID string) (json.RawMessage, error) {
	var item struct {
		ID, Type, Stem, Difficulty, Options, Answer, Knowledge string
		Revision                                               int
		Explanation                                            sql.NullString
	}
	var options, answer, knowledge []byte
	err := tx.QueryRowContext(ctx, `SELECT id,revision,type,stem,options_json,answer_json,explanation,difficulty,knowledge_points_json
		FROM question_items WHERE id=? AND class_id=?`, itemID, classID).
		Scan(&item.ID, &item.Revision, &item.Type, &item.Stem, &options, &answer, &item.Explanation,
			&item.Difficulty, &knowledge)
	if err != nil {
		return nil, err
	}
	type source struct {
		HandoutID string          `json:"handout_id"`
		ChunkID   string          `json:"chunk_id"`
		CharStart int             `json:"char_start"`
		CharEnd   int             `json:"char_end"`
		Quote     string          `json:"quote"`
		Locator   json.RawMessage `json:"locator"`
	}
	sources := []source{}
	rows, err := tx.QueryContext(ctx, `SELECT handout_id,chunk_id,char_start,char_end,quote,locator_json
		FROM question_sources WHERE class_id=? AND item_id=? ORDER BY ordinal`, classID, itemID)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var entry source
		if err = rows.Scan(&entry.HandoutID, &entry.ChunkID, &entry.CharStart, &entry.CharEnd, &entry.Quote, &entry.Locator); err != nil {
			rows.Close()
			return nil, err
		}
		sources = append(sources, entry)
	}
	rows.Close()
	if err = rows.Err(); err != nil {
		return nil, err
	}
	return json.Marshal(map[string]any{
		"item_id": item.ID, "revision": item.Revision, "type": item.Type, "stem": item.Stem,
		"options": json.RawMessage(options), "answer": json.RawMessage(answer),
		"explanation": nullableSQLString(item.Explanation), "difficulty": item.Difficulty,
		"knowledge_points": json.RawMessage(knowledge), "sources": sources,
	})
}

func nullableSQLString(value sql.NullString) any {
	if value.Valid {
		return value.String
	}
	return nil
}

// GET /api/classes/{class_id}/quiz/papers
func (h *Handler) listPapers(w http.ResponseWriter, r *http.Request) {
	access, ok := authz.FromContext(r.Context())
	if !ok {
		writeAPIError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "授权上下文缺失")
		return
	}
	items, err := h.papers.ListPapers(r.Context(), access.ClassID)
	if err != nil {
		writeAPIError(w, r, http.StatusServiceUnavailable, "DEPENDENCY_UNAVAILABLE", "读取试卷失败")
		return
	}
	payload := make([]map[string]any, 0, len(items))
	for _, item := range items {
		payload = append(payload, paperSummaryPayload(item))
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": payload})
}

// GET /api/classes/{class_id}/quiz/papers/{paper_id}
func (h *Handler) getPaper(w http.ResponseWriter, r *http.Request) {
	access, ok := authz.FromContext(r.Context())
	if !ok {
		writeAPIError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "授权上下文缺失")
		return
	}
	detail, err := h.papers.LoadPaper(r.Context(), access.ClassID, r.PathValue("paper_id"))
	if errors.Is(err, errPaperNotFound) {
		writeAPIError(w, r, http.StatusNotFound, "NOT_FOUND", "试卷不存在")
		return
	}
	if err != nil {
		writeAPIError(w, r, http.StatusServiceUnavailable, "DEPENDENCY_UNAVAILABLE", "读取试卷失败")
		return
	}
	payload := paperDetailPayload(detail)
	// 重点覆盖：无重点时不返回该字段，前端不显示覆盖视图。
	if points, focusErr := h.papers.paperFocusPoints(r.Context(), access.ClassID, r.PathValue("paper_id")); focusErr == nil && len(points) > 0 {
		coverage, covErr := h.papers.paperCoverage(r.Context(), access.ClassID, r.PathValue("paper_id"), points)
		if covErr == nil {
			payload["focus_points"] = points
			payload["coverage"] = coverage
		}
	}
	writeJSON(w, http.StatusOK, payload)
}

// POST /api/classes/{class_id}/quiz/papers/{paper_id}/publish
func (h *Handler) publishPaper(w http.ResponseWriter, r *http.Request) {
	access, ok := authz.FromContext(r.Context())
	if !ok {
		writeAPIError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "授权上下文缺失")
		return
	}
	var body struct {
		ExpectedVersion    int `json:"expected_version"`
		ConfirmActualCount int `json:"confirm_actual_count"`
	}
	if !decodeEvalBody(w, r, &body, 8<<10) {
		return
	}
	detail, err := h.papers.Publish(r.Context(), access.ClassID, r.PathValue("paper_id"),
		access.User.ID, body.ExpectedVersion, body.ConfirmActualCount, time.Now().UTC())
	switch {
	case errors.Is(err, errPaperNotFound):
		writeAPIError(w, r, http.StatusNotFound, "NOT_FOUND", "试卷不存在")
		return
	case errors.Is(err, errPaperVersion):
		writeAPIError(w, r, http.StatusConflict, "VERSION_CONFLICT", "试卷版本已变化，请刷新后重试")
		return
	case errors.Is(err, errPaperPublished):
		writeAPIError(w, r, http.StatusConflict, "ALREADY_PUBLISHED", "试卷已发布")
		return
	case errors.Is(err, errPaperEmpty):
		writeAPIError(w, r, http.StatusConflict, "EMPTY_PAPER", "试卷没有题目")
		return
	case errors.Is(err, errPaperCountMismatch):
		writeAPIError(w, r, http.StatusConflict, "COUNT_MISMATCH", err.Error())
		return
	case errors.Is(err, errPaperStaleSource):
		writeAPIError(w, r, http.StatusConflict, "STALE_SOURCE", "来源代次已切换，请刷新后重试")
		return
	case errors.Is(err, errPaperNotReady):
		writeAPIError(w, r, http.StatusConflict, "NOT_READY", err.Error())
		return
	case err != nil:
		writeAPIError(w, r, http.StatusServiceUnavailable, "DEPENDENCY_UNAVAILABLE", "发布试卷失败")
		return
	}
	payload := paperDetailPayload(detail)
	// 重点覆盖：无重点时不返回该字段，前端不显示覆盖视图。
	if points, focusErr := h.papers.paperFocusPoints(r.Context(), access.ClassID, r.PathValue("paper_id")); focusErr == nil && len(points) > 0 {
		coverage, covErr := h.papers.paperCoverage(r.Context(), access.ClassID, r.PathValue("paper_id"), points)
		if covErr == nil {
			payload["focus_points"] = points
			payload["coverage"] = coverage
		}
	}
	writeJSON(w, http.StatusOK, payload)
}

func paperSummaryPayload(item paperSummary) map[string]any {
	payload := map[string]any{
		"id": item.ID, "title": item.Title, "status": item.Status, "version": item.Version,
		"item_count": item.ItemCount, "effective_validity": item.Validity,
		"created_at": item.CreatedAt.UTC().Format(time.RFC3339Nano),
	}
	if item.PublishedAt.Valid {
		payload["published_at"] = item.PublishedAt.Time.UTC().Format(time.RFC3339Nano)
	} else {
		payload["published_at"] = nil
	}
	return payload
}

func paperDetailPayload(detail paperDetail) map[string]any {
	payload := paperSummaryPayload(detail.paperSummary)
	payload["class_id"] = detail.ClassID
	payload["requested_count"] = detail.Requested
	items := make([]map[string]any, 0, len(detail.Items))
	for _, item := range detail.Items {
		items = append(items, map[string]any{
			"item_id": item.ItemID, "position": item.Position, "revision": item.Revision,
			"type": item.Type, "check_state": item.CheckState, "review_state": item.ReviewState,
			"source_validity": item.Validity,
		})
	}
	payload["items"] = items
	return payload
}
