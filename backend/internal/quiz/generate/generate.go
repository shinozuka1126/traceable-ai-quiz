// Package generate 把一次题位生成走完：取不可变提示词版本、渲染、调用网关、按契约校验。
//
// 硬边界：模型输出必须先通过 Candidate 的 JSON Schema，再核对难度与题位一致；
// 任何不合规的输出都不会进入后续流程，也不会被当作草稿落库。
package generate

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"traceable-ai-quiz/internal/quiz/contract"
	"traceable-ai-quiz/internal/quiz/gateway"
	"traceable-ai-quiz/internal/quiz/prompt"
)

// 质量线错误码。
const (
	CodeSchemaInvalid      = "SCHEMA_INVALID"
	CodeDifficultyMismatch = "DIFFICULTY_MISMATCH"
	CodeGatewayTimeout     = "GATEWAY_TIMEOUT"
	CodeGatewayError       = "GATEWAY_ERROR"
)

// Error 携带质量线错误码，写入尝试记录而不是 HTTP 错误。
type Error struct {
	Code string
	Err  error
}

func (e *Error) Error() string {
	if e.Err == nil {
		return e.Code
	}
	return e.Code + ": " + e.Err.Error()
}

func (e *Error) Unwrap() error { return e.Err }

// Claim 是模型给出的引用声明。
type Claim struct {
	ChunkID    string `json:"chunk_id"`
	QuoteStart int    `json:"quote_start"`
	QuoteEnd   int    `json:"quote_end"`
	Quote      string `json:"quote"`
}

// Option 是一个选项。
type Option struct {
	ID   string `json:"id"`
	Text string `json:"text"`
}

// Candidate 是解析后的候选题目。
type Candidate struct {
	Type            string          `json:"type"`
	Stem            string          `json:"stem"`
	Options         []Option        `json:"options"`
	Answer          json.RawMessage `json:"answer"`
	Explanation     *string         `json:"explanation"`
	Difficulty      string          `json:"difficulty"`
	KnowledgePoints []string        `json:"knowledge_points"`
	Evidence        []Claim         `json:"evidence"`
}

// Request 是一次题位生成的全部输入。
type Request struct {
	Version     prompt.Version
	SlotType    string
	Difficulty  string
	Explanation bool
	Candidates  []prompt.Candidate
	// MinQuoteChars > 0 时要求引用原文至少这么长（按 Unicode 码点）。
	MinQuoteChars int
	// ForcedChunkIDs 非空时要求引用落在这些切片内。
	ForcedChunkIDs []string
	// FocusPoint 非空时要求这道题必须考查该重点。
	FocusPoint string
}

// Generator 组合网关客户端与校验逻辑。
type Generator struct {
	Gateway *gateway.Client
}

// Slot 生成一道题。网关失败、输出不合规或难度不符都会返回带错误码的 *Error。
func (g *Generator) Slot(ctx context.Context, request Request) (Candidate, string, error) {
	messages := prompt.Render(prompt.Request{
		Version:        request.Version,
		SlotType:       request.SlotType,
		Difficulty:     request.Difficulty,
		Explanation:    request.Explanation,
		Candidates:     request.Candidates,
		MinQuoteChars:  request.MinQuoteChars,
		ForcedChunkIDs: request.ForcedChunkIDs,
		FocusPoint:     request.FocusPoint,
	})
	raw, err := g.Gateway.Chat(ctx, messages)
	if err != nil {
		return Candidate{}, "", classify(err)
	}

	body := normalizeCandidate(stripFence(raw))
	if verr := contract.Validate(contract.CandidateSchema, []byte(body)); verr != nil {
		return Candidate{}, raw, &Error{Code: CodeSchemaInvalid, Err: verr}
	}
	var candidate Candidate
	if err := json.Unmarshal([]byte(body), &candidate); err != nil {
		return Candidate{}, raw, &Error{Code: CodeSchemaInvalid, Err: err}
	}
	if candidate.Difficulty != request.Difficulty {
		return Candidate{}, raw, &Error{
			Code: CodeDifficultyMismatch,
			Err:  fmt.Errorf("题位要求 %s，模型给出 %s", request.Difficulty, candidate.Difficulty),
		}
	}
	return candidate, raw, nil
}

// classify 把网关错误映射成质量线错误码。
func classify(err error) error {
	switch {
	case errors.Is(err, gateway.ErrTimeout):
		return &Error{Code: CodeGatewayTimeout, Err: err}
	case errors.Is(err, gateway.ErrBlocked):
		return &Error{Code: CodeGatewayError, Err: err}
	case errors.Is(err, gateway.ErrUpstream):
		return &Error{Code: CodeGatewayError, Err: err}
	default:
		return &Error{Code: CodeGatewayError, Err: err}
	}
}

// stripFence 去掉模型偶尔包裹的 Markdown 代码块；其余内容原样交给 Schema。
func stripFence(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if !strings.HasPrefix(trimmed, "```") {
		return trimmed
	}
	if newline := strings.IndexByte(trimmed, '\n'); newline >= 0 {
		trimmed = trimmed[newline+1:]
	}
	if end := strings.LastIndex(trimmed, "```"); end >= 0 {
		trimmed = trimmed[:end]
	}
	return strings.TrimSpace(trimmed)
}

// normalizeCandidate 只修正一类真实模型偏差：判断题把布尔答案写成字符串。
// 其余任何不合规都原样交给 Schema 拒绝，不做兜底。
func normalizeCandidate(body string) string {
	var parsed map[string]any
	if err := json.Unmarshal([]byte(body), &parsed); err != nil {
		return body
	}
	if parsed["type"] != "true_false" {
		return body
	}
	answer, ok := parsed["answer"].(string)
	if !ok {
		return body
	}
	switch strings.TrimSpace(answer) {
	case "true", "TRUE", "True", "正确", "对":
		parsed["answer"] = true
	case "false", "FALSE", "False", "错误", "错":
		parsed["answer"] = false
	default:
		return body
	}
	normalized, err := json.Marshal(parsed)
	if err != nil {
		return body
	}
	return string(normalized)
}
