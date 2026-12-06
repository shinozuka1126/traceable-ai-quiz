package httpapi

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"traceable-ai-quiz/internal/quiz/focus"

	"traceable-ai-quiz/internal/quiz/authz"
	"traceable-ai-quiz/internal/quiz/worker"
)

// previewTTL 是换题草稿的有效期。
const previewTTL = 30 * time.Minute

var errPreviewNotFound = errors.New("换题预览不存在或已过期")

// replacementPreview 是落库的换题草稿。
type replacementPreview struct {
	ID         string
	ClassID    string
	PaperID    string
	ItemID     string
	FocusPoint string
	Revision   int
	Payload    json.RawMessage
	Sources    json.RawMessage
	Check      json.RawMessage
	CreatedBy  string
	ExpiresAt  time.Time
}

// insertPreview 写一条换题草稿。
func (h *Handler) insertPreview(ctx context.Context, preview *replacementPreview) error {
	preview.ID = newPreviewID()
	_, err := h.items.db.ExecContext(ctx, `INSERT INTO question_replacement_previews(
		id,class_id,paper_id,item_id,focus_point,item_revision,payload_json,sources_json,check_json,created_by,expires_at)
		VALUES(?,?,?,?,?,?,?,?,?,?,?)`,
		preview.ID, preview.ClassID, preview.PaperID, preview.ItemID, preview.FocusPoint,
		preview.Revision, string(preview.Payload), string(preview.Sources), string(preview.Check),
		preview.CreatedBy, preview.ExpiresAt)
	return err
}

// loadPreview 读取草稿；不存在或已过期返回 errPreviewNotFound。
func (h *Handler) loadPreview(ctx context.Context, classID, paperID, itemID, previewID string) (replacementPreview, error) {
	var item replacementPreview
	var expires time.Time
	err := h.items.db.QueryRowContext(ctx, `SELECT id,class_id,paper_id,item_id,focus_point,item_revision,
		payload_json,sources_json,check_json,created_by,expires_at
		FROM question_replacement_previews
		WHERE id=? AND class_id=? AND paper_id=? AND item_id=?`,
		previewID, classID, paperID, itemID).
		Scan(&item.ID, &item.ClassID, &item.PaperID, &item.ItemID, &item.FocusPoint, &item.Revision,
			&item.Payload, &item.Sources, &item.Check, &item.CreatedBy, &expires)
	if errors.Is(err, sql.ErrNoRows) {
		return replacementPreview{}, errPreviewNotFound
	}
	if err != nil {
		return replacementPreview{}, err
	}
	if time.Now().UTC().After(expires.UTC()) {
		return replacementPreview{}, errPreviewNotFound
	}
	item.ExpiresAt = expires
	return item, nil
}

// dropPreviews 清掉某道题的草稿（应用成功后其余草稿作废）。
func (h *Handler) dropPreviews(ctx context.Context, itemID string) {
	_, _ = h.items.db.ExecContext(ctx, `DELETE FROM question_replacement_previews WHERE item_id=?`, itemID)
}

// POST /papers/{paper_id}/items/{item_id}/replacement-previews
func (h *Handler) previewReplacement(w http.ResponseWriter, r *http.Request) {
	access, ok := authz.FromContext(r.Context())
	if !ok {
		writeAPIError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "授权上下文缺失")
		return
	}
	if h.regenerator == nil {
		writeAPIError(w, r, http.StatusServiceUnavailable, "DEPENDENCY_UNAVAILABLE", "生成通道未配置")
		return
	}
	var body struct {
		FocusPoint string `json:"focus_point"`
	}
	if !decodeEvalBody(w, r, &body, 8<<10) {
		return
	}
	paperID := r.PathValue("paper_id")
	itemID := r.PathValue("item_id")
	_, _, status, err := h.itemPlacement(r.Context(), access.ClassID, paperID, itemID)
	if errors.Is(err, errPaperNotFound) || errors.Is(err, errItemNotFound) {
		writeAPIError(w, r, http.StatusNotFound, "NOT_FOUND", "试卷或题目不存在")
		return
	}
	if err != nil {
		writeAPIError(w, r, http.StatusServiceUnavailable, "DEPENDENCY_UNAVAILABLE", "读取题目归属失败")
		return
	}
	if status == "published" {
		writeAPIError(w, r, http.StatusConflict, "PUBLISHED_IMMUTABLE", "已发布试卷中的题目不可替换")
		return
	}
	focusPoint := strings.TrimSpace(body.FocusPoint)
	if focusPoint != "" {
		points, focusErr := h.itemRunFocusPoints(r.Context(), access.ClassID, itemID)
		if focusErr != nil {
			writeAPIError(w, r, http.StatusServiceUnavailable, "DEPENDENCY_UNAVAILABLE", "读取本次重点失败")
			return
		}
		if !focus.Contains(points, focusPoint) {
			writeAPIError(w, r, http.StatusUnprocessableEntity, "VALIDATION_ERROR", "focus_point 不是本次运行声明的重点")
			return
		}
	}
	// 生成候选要调用模型，可能超过服务端默认 10 秒写超时；单独延长本响应。
	if err := http.NewResponseController(w).SetWriteDeadline(time.Now().Add(120 * time.Second)); err != nil {
		// 不支持延长时继续执行，失败会以 503 暴露而不是静默截断。
		_ = err
	}
	candidate, err := h.regenerator.PreviewReplacement(r.Context(), access.ClassID, itemID, focusPoint)
	switch {
	case errors.Is(err, worker.ErrItemImmutable):
		writeAPIError(w, r, http.StatusConflict, "PUBLISHED_IMMUTABLE", "已发布试卷中的题目不可替换")
		return
	case errors.Is(err, worker.ErrItemNotFound):
		writeAPIError(w, r, http.StatusNotFound, "NOT_FOUND", "题目不存在")
		return
	case err != nil:
		writeAPIError(w, r, http.StatusUnprocessableEntity, "PREVIEW_FAILED", "新候选未通过校验，旧题保持不变")
		return
	}

	now := time.Now().UTC()
	preview := replacementPreview{
		ClassID: access.ClassID, PaperID: paperID, ItemID: itemID, FocusPoint: focusPoint,
		Revision: candidate.Revision, Payload: candidate.Payload, Sources: candidate.Sources,
		Check: candidate.Check, CreatedBy: access.User.ID, ExpiresAt: now.Add(previewTTL),
	}
	if err = h.insertPreview(r.Context(), &preview); err != nil {
		writeAPIError(w, r, http.StatusServiceUnavailable, "DEPENDENCY_UNAVAILABLE", "保存换题预览失败")
		return
	}
	old, err := h.items.LoadItem(r.Context(), access.ClassID, itemID)
	if err != nil {
		writeAPIError(w, r, http.StatusServiceUnavailable, "DEPENDENCY_UNAVAILABLE", "读取原题失败")
		return
	}
	var newPayload map[string]any
	_ = json.Unmarshal(candidate.Payload, &newPayload)
	var sources []map[string]any
	_ = json.Unmarshal(candidate.Sources, &sources)
	writeJSON(w, http.StatusCreated, map[string]any{
		"preview_id": preview.ID, "focus_point": focusPoint,
		"old": itemPayload(old), "new": newPayload, "sources": sources,
		"expires_at": preview.ExpiresAt.Format(time.RFC3339),
	})
}

// POST /papers/{paper_id}/items/{item_id}/replacement
func (h *Handler) applyReplacement(w http.ResponseWriter, r *http.Request) {
	access, ok := authz.FromContext(r.Context())
	if !ok {
		writeAPIError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "授权上下文缺失")
		return
	}
	if h.regenerator == nil {
		writeAPIError(w, r, http.StatusServiceUnavailable, "DEPENDENCY_UNAVAILABLE", "生成通道未配置")
		return
	}
	var body struct {
		PreviewID        string `json:"preview_id"`
		ExpectedVersion  int    `json:"expected_version"`
		ExpectedRevision int    `json:"expected_revision"`
		Reason           string `json:"reason"`
	}
	if !decodeEvalBody(w, r, &body, 8<<10) {
		return
	}
	if body.PreviewID == "" {
		writeAPIError(w, r, http.StatusUnprocessableEntity, "VALIDATION_ERROR", "preview_id 必填")
		return
	}
	if strings.TrimSpace(body.Reason) == "" {
		writeAPIError(w, r, http.StatusUnprocessableEntity, "VALIDATION_ERROR", "reason 必填")
		return
	}
	paperID := r.PathValue("paper_id")
	itemID := r.PathValue("item_id")
	version, revision, status, err := h.itemPlacement(r.Context(), access.ClassID, paperID, itemID)
	if errors.Is(err, errPaperNotFound) || errors.Is(err, errItemNotFound) {
		writeAPIError(w, r, http.StatusNotFound, "NOT_FOUND", "试卷或题目不存在")
		return
	}
	if err != nil {
		writeAPIError(w, r, http.StatusServiceUnavailable, "DEPENDENCY_UNAVAILABLE", "读取题目归属失败")
		return
	}
	if status == "published" {
		writeAPIError(w, r, http.StatusConflict, "PUBLISHED_IMMUTABLE", "已发布试卷中的题目不可替换")
		return
	}
	if version != body.ExpectedVersion || revision != body.ExpectedRevision {
		writeAPIError(w, r, http.StatusConflict, "VERSION_CONFLICT", "试卷或题目已变化，请重新预览")
		return
	}
	preview, err := h.loadPreview(r.Context(), access.ClassID, paperID, itemID, body.PreviewID)
	if errors.Is(err, errPreviewNotFound) {
		writeAPIError(w, r, http.StatusConflict, "PREVIEW_EXPIRED", "预览已过期，请重新预览")
		return
	}
	if err != nil {
		writeAPIError(w, r, http.StatusServiceUnavailable, "DEPENDENCY_UNAVAILABLE", "读取预览失败")
		return
	}
	applied, err := h.regenerator.ApplyReplacement(r.Context(), access.ClassID, itemID, worker.ReplacementCandidate{
		Payload: preview.Payload, Sources: preview.Sources, Check: preview.Check, Revision: preview.Revision,
	}, time.Now().UTC())
	if err != nil {
		writeAPIError(w, r, http.StatusConflict, "REPLACEMENT_FAILED", "题目在预览期间被修改，请重新预览")
		return
	}
	// 清理失败不影响已完成的替换。
	h.dropPreviews(r.Context(), itemID)
	item, err := h.items.LoadItem(r.Context(), access.ClassID, itemID)
	if err != nil {
		writeAPIError(w, r, http.StatusServiceUnavailable, "DEPENDENCY_UNAVAILABLE", "读取替换后的题目失败")
		return
	}
	payload := itemPayload(item)
	payload["generated_revision"] = applied
	writeJSON(w, http.StatusOK, payload)
}

// newPreviewID 生成草稿主键。
func newPreviewID() string {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		panic("crypto/rand unavailable: " + err.Error())
	}
	return hex.EncodeToString(buf)
}
