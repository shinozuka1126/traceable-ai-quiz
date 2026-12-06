package httpapi

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"strings"
	"time"

	"traceable-ai-quiz/internal/quiz/authz"
	"traceable-ai-quiz/internal/quiz/focus"
	"traceable-ai-quiz/internal/quiz/worker"
)

// POST /api/classes/{class_id}/quiz/papers/{paper_id}/items/{item_id}/regenerate
func (h *Handler) regenerateItem(w http.ResponseWriter, r *http.Request) {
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
		ExpectedVersion  int    `json:"expected_version"`
		ExpectedRevision int    `json:"expected_revision"`
		Reason           string `json:"reason"`
		FocusPoint       string `json:"focus_point"`
	}
	if !decodeEvalBody(w, r, &body, 8<<10) {
		return
	}
	if body.Reason == "" {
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
	if version != body.ExpectedVersion {
		writeAPIError(w, r, http.StatusConflict, "VERSION_CONFLICT", "试卷版本已变化，请刷新后重试")
		return
	}
	if revision != body.ExpectedRevision {
		writeAPIError(w, r, http.StatusConflict, "REVISION_CONFLICT", "修订版本已变化，请刷新后重试")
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
	result, err := h.regenerator.RegenerateItem(r.Context(), access.ClassID, itemID, focusPoint, time.Now().UTC())
	switch {
	case errors.Is(err, worker.ErrItemImmutable):
		writeAPIError(w, r, http.StatusConflict, "PUBLISHED_IMMUTABLE", "已发布试卷中的题目不可替换")
		return
	case errors.Is(err, worker.ErrItemNotFound):
		writeAPIError(w, r, http.StatusNotFound, "NOT_FOUND", "题目不存在")
		return
	case err != nil:
		// 新候选失败：旧题保持不变，返回可重试的失败码。
		writeAPIError(w, r, http.StatusUnprocessableEntity, "REGENERATE_FAILED",
			"新候选未通过校验，旧题保持不变")
		return
	}

	item, err := h.items.LoadItem(r.Context(), access.ClassID, itemID)
	if err != nil {
		writeAPIError(w, r, http.StatusServiceUnavailable, "DEPENDENCY_UNAVAILABLE", "读取替换后的题目失败")
		return
	}
	payload := itemPayload(item)
	payload["generated_revision"] = result.Revision
	writeJSON(w, http.StatusOK, payload)
}

// itemPlacement 读取试卷版本、题目修订与试卷状态。
func (h *Handler) itemPlacement(ctx context.Context, classID, paperID, itemID string) (int, int, string, error) {
	var version, revision int
	var status string
	err := h.items.db.QueryRowContext(ctx, `SELECT p.version,i.revision,p.status
		FROM question_paper_items pi
		JOIN question_papers p ON p.id=pi.paper_id AND p.class_id=pi.class_id
		JOIN question_items i ON i.id=pi.item_id AND i.class_id=pi.class_id
		WHERE pi.paper_id=? AND pi.item_id=? AND pi.class_id=?`, paperID, itemID, classID).
		Scan(&version, &revision, &status)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, 0, "", errItemNotFound
	}
	return version, revision, status, err
}
