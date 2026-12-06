package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"

	"traceable-ai-quiz/internal/quiz/authz"
	"traceable-ai-quiz/internal/quiz/evalimport"
)

// importDatasetRequest 是 POST /quiz/eval/datasets 的请求体。
// content 为 JSONL 文本（UTF-8）；整批要么全部写入，要么一条不写。
type importDatasetRequest struct {
	DatasetKey     string `json:"dataset_key"`
	Version        int    `json:"version"`
	Split          string `json:"split"`
	RubricVersion  string `json:"rubric_version"`
	Content        string `json:"content"`
	SourceVersions any    `json:"source_versions"`
}

// POST /api/classes/{class_id}/quiz/eval/datasets：整批导入评测集。
func (h *Handler) importEvalDataset(w http.ResponseWriter, r *http.Request) {
	access, ok := authz.FromContext(r.Context())
	if !ok {
		writeAPIError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "授权上下文缺失")
		return
	}
	if h.importer == nil {
		writeAPIError(w, r, http.StatusServiceUnavailable, "PLATFORM_DISABLED", "评测导入未启用")
		return
	}
	var input importDatasetRequest
	if !decodeEvalBody(w, r, &input, 6<<20) {
		return
	}
	sources := []byte("{}")
	if input.SourceVersions != nil {
		encoded, err := json.Marshal(input.SourceVersions)
		if err != nil {
			writeAPIError(w, r, http.StatusUnprocessableEntity, "VALIDATION_ERROR", "source_versions 结构非法")
			return
		}
		sources = encoded
	}
	result, rowErrors, err := h.importer.Import(r.Context(), evalimport.Request{
		ClassID: access.ClassID, ActorID: access.User.ID,
		DatasetKey: input.DatasetKey, Version: input.Version, Split: input.Split,
		RubricVersion: input.RubricVersion, SourceVersions: sources,
		Raw: []byte(input.Content),
	})
	if err != nil {
		var batchErr *evalimport.BatchError
		if errors.As(err, &batchErr) {
			writeJSON(w, http.StatusUnprocessableEntity, map[string]any{
				"status": "invalid_batch", "errors": batchErr.Errors,
				"truncated": batchErr.Truncated, "total_errors": batchErr.Total,
			})
			return
		}
		switch {
		case errors.Is(err, evalimport.ErrTooLarge):
			writeAPIError(w, r, http.StatusRequestEntityTooLarge, "PAYLOAD_TOO_LARGE", "批次超过 5 MiB")
		case errors.Is(err, evalimport.ErrTooManyLines):
			writeAPIError(w, r, http.StatusUnprocessableEntity, "VALIDATION_ERROR", "批次超过 500 行")
		default:
			writeAPIError(w, r, http.StatusUnprocessableEntity, "VALIDATION_ERROR", err.Error())
		}
		_ = rowErrors
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"dataset_id": result.DatasetID, "version": result.Version,
		"cases": result.CaseCount, "hash": result.Hash,
	})
}
