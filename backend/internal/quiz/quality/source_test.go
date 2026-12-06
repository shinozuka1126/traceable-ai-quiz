package quality

import (
	"encoding/json"
	"testing"

	"traceable-ai-quiz/internal/quiz/provenance"
)

func whitelist() provenance.Whitelist {
	return provenance.NewWhitelist([]provenance.Chunk{
		{ChunkID: "chunk-1", HandoutID: "h1", Ordinal: 1, CharStart: 100, CharEnd: 110,
			Content: "网络层负责路由与转发", ContentHash: "hash-1", Locator: json.RawMessage(`{"type":"page","start":1,"end":1}`)},
		{ChunkID: "chunk-2", HandoutID: "h1", Ordinal: 2, CharStart: 200, CharEnd: 203,
			Content: "😀😁😂", ContentHash: "hash-2", Locator: json.RawMessage(`{"type":"page","start":2,"end":2}`)},
	})
}

func sourceCandidate(claim Claim) Candidate {
	candidate := validSingleChoice()
	candidate.Evidence = []Claim{claim}
	return candidate
}

func TestSourceAcceptsValidQuote(t *testing.T) {
	report, evidence := CheckSource(sourceCandidate(Claim{ChunkID: "chunk-1", QuoteStart: 3, QuoteEnd: 7, Quote: "负责路由"}), whitelist())
	if report.Overall != VerdictPass {
		t.Fatalf("应通过，实际 %+v", report.Checks)
	}
	if len(evidence) != 1 || evidence[0].CharStart != 103 || evidence[0].CharEnd != 107 {
		t.Fatalf("派生区间不正确: %+v", evidence)
	}
}

func TestSourceRejectsUntrustedReferences(t *testing.T) {
	cases := []struct {
		name  string
		claim Claim
		code  string
	}{
		{"伪造 chunk", Claim{ChunkID: "chunk-other", QuoteStart: 0, QuoteEnd: 3, Quote: "网络层"}, CodeSourceOutOfScope},
		{"quote 不匹配", Claim{ChunkID: "chunk-1", QuoteStart: 0, QuoteEnd: 3, Quote: "传输层"}, CodeQuoteMismatch},
		{"负起点", Claim{ChunkID: "chunk-1", QuoteStart: -1, QuoteEnd: 2, Quote: "网络"}, CodeSourceOutOfScope},
		{"终点越界", Claim{ChunkID: "chunk-1", QuoteStart: 0, QuoteEnd: 11, Quote: "网络层负责路由与转发"}, CodeSourceOutOfScope},
		{"起止相等", Claim{ChunkID: "chunk-1", QuoteStart: 2, QuoteEnd: 2, Quote: ""}, CodeSourceOutOfScope},
		// 把 UTF-8 字节偏移当作码点：中文每字 3 字节，9–21 超出 10 个码点的正文。
		{"字节偏移误用", Claim{ChunkID: "chunk-1", QuoteStart: 9, QuoteEnd: 21, Quote: "负责路由"}, CodeSourceOutOfScope},
		// 把 UTF-16 下标当作码点：两个 emoji 在 UTF-16 里占 4 个单元。
		{"UTF-16 偏移误用", Claim{ChunkID: "chunk-2", QuoteStart: 2, QuoteEnd: 4, Quote: "😁"}, CodeSourceOutOfScope},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			report, evidence := CheckSource(sourceCandidate(tc.claim), whitelist())
			if report.Overall != VerdictFail {
				t.Fatalf("应判定失败，实际 %s", report.Overall)
			}
			if evidence != nil {
				t.Fatal("失败时不得返回证据")
			}
			if report.Checks[0].Code != tc.code {
				t.Fatalf("错误码 = %s，期望 %s（%s）", report.Checks[0].Code, tc.code, report.Checks[0].Reason)
			}
		})
	}
}

// 讲义代次切换后白名单为空，旧引用无法再派生。
func TestSourceRejectsEmptyWhitelist(t *testing.T) {
	report, _ := CheckSource(sourceCandidate(Claim{ChunkID: "chunk-1", QuoteStart: 0, QuoteEnd: 3, Quote: "网络层"}), provenance.NewWhitelist(nil))
	if report.Overall != VerdictFail || report.Checks[0].Code != CodeSourceOutOfScope {
		t.Fatalf("空白名单应判 SOURCE_OUT_OF_SCOPE，实际 %+v", report.Checks)
	}
}

// 填空题答案必须能在引用原文中核对。
func TestSourceChecksFillBlankAnswer(t *testing.T) {
	candidate := validFillBlank()
	candidate.Evidence = []Claim{{ChunkID: "chunk-1", QuoteStart: 0, QuoteEnd: 3, Quote: "网络层"}}

	if report, _ := CheckSource(candidate, whitelist()); report.Overall != VerdictPass {
		t.Fatalf("答案在原文中应通过: %+v", report.Checks)
	}
	broken := candidate
	broken.Answer = json.RawMessage(`"传输层"`)
	report, evidence := CheckSource(broken, whitelist())
	if report.Overall != VerdictFail || evidence != nil {
		t.Fatal("答案不在原文中必须失败")
	}
	if report.Checks[0].Code != CodeAnswerNotInSource {
		t.Fatalf("错误码 = %s，期望 %s", report.Checks[0].Code, CodeAnswerNotInSource)
	}
}
