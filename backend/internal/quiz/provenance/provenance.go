// Package provenance 把模型返回的引用声明变成服务端可信区间。
//
// 模型只允许返回 chunk_id 与相对切片正文的 quote_start/quote_end/quote；
// 全局字符区间、讲义与题位一律由服务端按候选白名单回查派生，不采信模型给的坐标。
// 偏移单位是 Unicode 码点（与 question_sources.char_start/char_end 一致），
// 不是 UTF-8 字节，也不是 JavaScript 的 UTF-16 下标。
package provenance

import (
	"encoding/json"
	"fmt"
)

// 契约上限：每题 1–3 条证据。
const (
	MinClaims = 1
	MaxClaims = 3
)

// 质量线错误码。
const (
	CodeOutOfScope    = "SOURCE_OUT_OF_SCOPE"
	CodeQuoteMismatch = "QUOTE_MISMATCH"
	CodeSourceInvalid = "SOURCE_INVALID"
	CodeInvalidClaim  = "SCHEMA_INVALID"
)

// Error 携带质量线错误码，写入检查记录而不是 HTTP 错误。
type Error struct {
	Code   string
	Index  int
	Reason string
}

func (e *Error) Error() string {
	return fmt.Sprintf("证据 %d：%s（%s）", e.Index, e.Reason, e.Code)
}

func newError(code string, index int, reason string) error {
	return &Error{Code: code, Index: index, Reason: reason}
}

// Claim 是模型给出的引用声明，偏移相对于切片正文。
type Claim struct {
	ChunkID    string
	QuoteStart int
	QuoteEnd   int
	Quote      string
}

// Chunk 是白名单里的候选切片，由服务端按班级与已发布代次加载。
type Chunk struct {
	ChunkID     string
	HandoutID   string
	Ordinal     int
	CharStart   int
	CharEnd     int
	Content     string
	ContentHash string
	Locator     json.RawMessage
}

// Evidence 是派生后的可信引用。
type Evidence struct {
	ChunkID     string
	HandoutID   string
	Ordinal     int
	Quote       string
	CharStart   int
	CharEnd     int
	ContentHash string
	Locator     json.RawMessage
}

// Whitelist 是本次允许引用的候选切片集合，以 chunk_id 索引。
type Whitelist map[string]Chunk

// NewWhitelist 由候选切片构建白名单。
func NewWhitelist(chunks []Chunk) Whitelist {
	allowed := make(Whitelist, len(chunks))
	for _, chunk := range chunks {
		allowed[chunk.ChunkID] = chunk
	}
	return allowed
}

// Derive 校验引用并派生全局区间。任一条不合法即整体失败，不返回部分结果。
func Derive(allowed Whitelist, claims []Claim) ([]Evidence, error) {
	if len(claims) < MinClaims || len(claims) > MaxClaims {
		return nil, newError(CodeInvalidClaim, -1, fmt.Sprintf("证据数量须为 %d–%d 条", MinClaims, MaxClaims))
	}
	out := make([]Evidence, 0, len(claims))
	for index, claim := range claims {
		chunk, ok := allowed[claim.ChunkID]
		if !ok {
			// 伪造或跨出候选范围的 chunk 一律拒绝，避免引用到本任务之外的讲义。
			return nil, newError(CodeOutOfScope, index, "引用不在候选白名单内")
		}
		if chunk.ContentHash == "" {
			return nil, newError(CodeSourceInvalid, index, "候选切片缺少内容哈希")
		}
		body := []rune(chunk.Content)
		if claim.QuoteStart < 0 || claim.QuoteEnd > len(body) || claim.QuoteEnd <= claim.QuoteStart {
			return nil, newError(CodeOutOfScope, index, fmt.Sprintf("引用区间越界（正文 %d 个字符）", len(body)))
		}
		if string(body[claim.QuoteStart:claim.QuoteEnd]) != claim.Quote {
			return nil, newError(CodeQuoteMismatch, index, "引用与原文不一致")
		}
		out = append(out, Evidence{
			ChunkID:     chunk.ChunkID,
			HandoutID:   chunk.HandoutID,
			Ordinal:     chunk.Ordinal,
			Quote:       claim.Quote,
			CharStart:   chunk.CharStart + claim.QuoteStart,
			CharEnd:     chunk.CharStart + claim.QuoteEnd,
			ContentHash: chunk.ContentHash,
			Locator:     chunk.Locator,
		})
	}
	return out, nil
}
