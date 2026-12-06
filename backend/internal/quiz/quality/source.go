package quality

import (
	"encoding/json"
	"errors"
	"strings"

	"traceable-ai-quiz/internal/quiz/provenance"
)

// CheckSource 校验引用是否可信：必须命中候选白名单、偏移按 Unicode 码点且不越界、
// quote 与原文逐字相等，并派生全局区间。填空题额外要求答案出现在引用原文中。
//
// 返回的报告失败时证据为 nil；通过时返回派生后的证据供落库。
func CheckSource(candidate Candidate, allowed provenance.Whitelist) (Report, []provenance.Evidence) {
	claims := make([]provenance.Claim, 0, len(candidate.Evidence))
	for _, item := range candidate.Evidence {
		claims = append(claims, provenance.Claim{
			ChunkID: item.ChunkID, QuoteStart: item.QuoteStart, QuoteEnd: item.QuoteEnd, Quote: item.Quote,
		})
	}
	evidence, err := provenance.Derive(allowed, claims)
	if err != nil {
		return failure(sourceCode(err), err.Error()), nil
	}
	checks := []Check{{Code: CodeQuoteMismatch, Status: VerdictPass, Reason: "引用与原文逐字一致"}}

	if candidate.Type == TypeFillBlank {
		var answer string
		if decodeErr := json.Unmarshal(candidate.Answer, &answer); decodeErr != nil {
			return failure(CodeSchemaInvalid, "填空题答案必须是字符串"), nil
		}
		matched := false
		for _, item := range evidence {
			if strings.Contains(item.Quote, strings.TrimSpace(answer)) {
				matched = true
				break
			}
		}
		if !matched {
			return failure(CodeAnswerNotInSource, "填空题答案未出现在引用原文中"), nil
		}
		checks = append(checks, Check{Code: CodeAnswerNotInSource, Status: VerdictPass, Reason: "填空答案可在原文中核对"})
	}

	report := Report{Overall: VerdictPass, Checks: checks, RuleVersion: RuleVersion}
	return report, evidence
}

// sourceCode 把引用错误映射成质量码。
func sourceCode(err error) string {
	var target *provenance.Error
	if errors.As(err, &target) {
		switch target.Code {
		case provenance.CodeOutOfScope:
			return CodeSourceOutOfScope
		case provenance.CodeQuoteMismatch:
			return CodeQuoteMismatch
		case provenance.CodeSourceInvalid:
			return CodeSourceInvalid
		case provenance.CodeInvalidClaim:
			return CodeSchemaInvalid
		}
	}
	return CodeSourceInvalid
}

// failure 构造单条失败报告。
func failure(code, reason string) Report {
	return Report{
		Overall:     VerdictFail,
		RuleVersion: RuleVersion,
		Checks:      []Check{{Code: code, Status: VerdictFail, Reason: reason}},
	}
}
