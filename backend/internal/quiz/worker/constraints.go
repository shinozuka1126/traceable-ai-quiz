package worker

import (
	"encoding/json"
	"strings"

	"traceable-ai-quiz/internal/quiz/generate"
	"traceable-ai-quiz/internal/quiz/provenance"
)

// 约束相关的失败码。
const (
	CodeQuoteTooShort     = "QUOTE_TOO_SHORT"
	CodeEvidenceNotForced = "EVIDENCE_NOT_FORCED"
	// CodeFocusPointMissed 表示候选没有覆盖本次练习声明的重点。
	CodeFocusPointMissed = "FOCUS_POINT_MISSED"
)

// runConstraints 是提交时写入 parameters_json 的约束。
type runConstraints struct {
	Constraints *struct {
		MinSourceQuoteChars *int     `json:"min_source_quote_chars"`
		ForcedChunkIDs      []string `json:"forced_chunk_ids"`
	} `json:"constraints"`
}

// parseConstraints 从运行参数里取出约束；解析失败按“无约束”处理，不阻断生成。
func parseConstraints(parameters json.RawMessage) (minQuoteChars int, forced []string) {
	if len(parameters) == 0 {
		return 0, nil
	}
	var parsed runConstraints
	if err := json.Unmarshal(parameters, &parsed); err != nil || parsed.Constraints == nil {
		return 0, nil
	}
	if parsed.Constraints.MinSourceQuoteChars != nil {
		minQuoteChars = *parsed.Constraints.MinSourceQuoteChars
	}
	return minQuoteChars, parsed.Constraints.ForcedChunkIDs
}

// applyToPrompt 把约束带进提示词，让模型有机会一次就满足。
func applyToPrompt(request *generate.Request, minQuoteChars int, forced []string) {
	request.MinQuoteChars = minQuoteChars
	request.ForcedChunkIDs = forced
}

// checkEvidenceConstraints 在派生出证据后复核约束，返回失败码与原因。
func checkEvidenceConstraints(evidence []provenance.Evidence, minQuoteChars int, forced []string) (string, string, bool) {
	if minQuoteChars > 0 {
		for _, item := range evidence {
			if len([]rune(item.Quote)) < minQuoteChars {
				return CodeQuoteTooShort, "引用原文短于要求的长度", true
			}
		}
	}
	if len(forced) > 0 {
		allowed := make(map[string]bool, len(forced))
		for _, id := range forced {
			allowed[strings.TrimSpace(id)] = true
		}
		matched := false
		for _, item := range evidence {
			if allowed[item.ChunkID] {
				matched = true
				break
			}
		}
		if !matched {
			return CodeEvidenceNotForced, "引用未落在指定切片内", true
		}
	}
	return "", "", false
}

// parseFocusPoints 从运行参数里取出本次重点。
func parseFocusPoints(parameters json.RawMessage) []string {
	if len(parameters) == 0 {
		return nil
	}
	var parsed struct {
		FocusPoints []string `json:"focus_points"`
	}
	if err := json.Unmarshal(parameters, &parsed); err != nil {
		return nil
	}
	return parsed.FocusPoints
}
