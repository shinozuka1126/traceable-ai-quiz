package httpapi

import (
	"context"
	"errors"

	"traceable-ai-quiz/internal/quiz/sources"
)

var (
	// errConstraintForbidden 表示请求要求生成材料之外的内容——产品明确拒绝这种请求。
	errConstraintForbidden = errors.New("不支持生成材料之外的内容")
	// errConstraintChunk 表示 forced_chunk_ids 里有切片不在本次来源范围内。
	errConstraintChunk = errors.New("指定的切片不在本次来源范围内")
	// errConstraintQuote 表示 min_source_quote_chars 越界。
	errConstraintQuote = errors.New("min_source_quote_chars 须为 0–1000")
)

// validateConstraints 在提交阶段校验生成约束，避免排进一个必然失败或不该接受的任务。
func (h *Handler) validateConstraints(ctx context.Context, classID string, plan *sources.Plan, constraints *constraintsInput) error {
	if constraints == nil {
		return nil
	}
	if constraints.AllowOutsideMaterial != nil && *constraints.AllowOutsideMaterial {
		return errConstraintForbidden
	}
	if constraints.MinSourceQuoteChars != nil {
		value := *constraints.MinSourceQuoteChars
		if value < 0 || value > 1000 {
			return errConstraintQuote
		}
	}
	if len(constraints.ForcedChunkIDs) > 0 {
		if h.catalog == nil {
			return errConstraintChunk
		}
		candidates, err := h.catalog.Candidates(ctx, classID, plan)
		if err != nil {
			return err
		}
		allowed := make(map[string]bool, len(candidates))
		for _, candidate := range candidates {
			allowed[candidate.ChunkID] = true
		}
		for _, id := range constraints.ForcedChunkIDs {
			if !allowed[id] {
				return errConstraintChunk
			}
		}
	}
	return nil
}

// errorCodeOf 把约束错误映射成 API 错误码。
func errorCodeOf(err error) string {
	if errors.Is(err, errConstraintForbidden) {
		return "UNSUPPORTED_CONSTRAINT"
	}
	return "VALIDATION_ERROR"
}
