// Package quality 是生成线与质量线之间的判定层：结构、来源与语义三层检查。
//
// 本文件的 CheckStructure 只做确定性结构校验（题型契约、长度、选项、空标记、
// 知识点与证据数量、解析是否按要求给出），不调用模型，也不查库。
// 来源校验见 source.go，语义评审见 judge.go，去重见 dedup.go。
package quality

import (
	"encoding/json"
	"strings"
	"unicode/utf8"
)

// RuleVersion 是结构规则的版本，随报告一起记录。
const RuleVersion = "rules-v1"

// 质量码，与 api-contract.md 的质量失败码一致。
const (
	CodeSchemaInvalid      = "SCHEMA_INVALID"
	CodeOptionsInvalid     = "OPTIONS_INVALID"
	CodeAnswerNotInSource  = "ANSWER_NOT_IN_SOURCE"
	CodeQuoteMismatch      = "QUOTE_MISMATCH"
	CodeSourceInvalid      = "SOURCE_INVALID"
	CodeSourceOutOfScope   = "SOURCE_OUT_OF_SCOPE"
	CodeDuplicate          = "DUPLICATE"
	CodeLowQuality         = "LOW_QUALITY"
	CodeDifficultyMismatch = "DIFFICULTY_MISMATCH"
	CodeAmbiguous          = "AMBIGUOUS"
	CodeAnswerUnsupported  = "ANSWER_UNSUPPORTED"
	CodeJudgeInconclusive  = "JUDGE_INCONCLUSIVE"
)

// 判定结论。
const (
	VerdictPass         = "pass"
	VerdictFail         = "fail"
	VerdictInconclusive = "inconclusive"
)

// 题型。
const (
	TypeSingleChoice = "single_choice"
	TypeTrueFalse    = "true_false"
	TypeFillBlank    = "fill_blank"
)

// 长度上限，与契约一致。
const (
	MaxStemRunes      = 1000
	MaxExplanation    = 2000
	MaxOptionText     = 300
	MaxFillAnswer     = 200
	MaxKnowledgePoint = 50
	MaxKnowledgeCount = 5
	MaxEvidenceCount  = 3
)

// Check 是一条检查结论。
type Check struct {
	Code   string
	Status string
	Reason string
}

// Report 是质量线对单个候选的判定。
type Report struct {
	Overall      string
	Checks       []Check
	RuleVersion  string
	JudgeVersion string
	DuplicateOf  string
}

// Failed 表示是否存在未通过的检查。
func (r Report) Failed() bool { return r.Overall == VerdictFail }

// Option 是一个选项。
type Option struct {
	ID   string
	Text string
}

// Claim 是一条引用声明。
type Claim struct {
	ChunkID    string
	QuoteStart int
	QuoteEnd   int
	Quote      string
}

// Candidate 是待判定的候选题目，与模型输出结构一一对应。
type Candidate struct {
	Type            string
	Stem            string
	Options         []Option
	Answer          json.RawMessage
	Explanation     *string
	Difficulty      string
	KnowledgePoints []string
	Evidence        []Claim
}

// Options 是判定所需的外部条件。
type Options struct {
	// ExplanationRequested 表示请求要求给出解析。
	ExplanationRequested bool
}

// CheckStructure 执行确定性结构校验并返回报告。任一项失败即整体 fail。
func CheckStructure(candidate Candidate, options Options) Report {
	checks := []Check{}
	fail := func(code, reason string) {
		checks = append(checks, Check{Code: code, Status: VerdictFail, Reason: reason})
	}
	pass := func(code, reason string) {
		checks = append(checks, Check{Code: code, Status: VerdictPass, Reason: reason})
	}

	// 题干与解析
	switch {
	case strings.TrimSpace(candidate.Stem) == "":
		fail(CodeSchemaInvalid, "题干不能为空")
	case utf8.RuneCountInString(candidate.Stem) > MaxStemRunes:
		fail(CodeSchemaInvalid, "题干超过 1000 个字符")
	default:
		pass(CodeSchemaInvalid, "题干长度符合要求")
	}
	switch {
	case options.ExplanationRequested && candidate.Explanation == nil:
		fail(CodeSchemaInvalid, "请求要求解析，但模型未给出")
	case !options.ExplanationRequested && candidate.Explanation != nil:
		fail(CodeSchemaInvalid, "未请求解析时 explanation 必须为 null")
	case candidate.Explanation != nil && utf8.RuneCountInString(*candidate.Explanation) == 0:
		fail(CodeSchemaInvalid, "解析不能是空串")
	case candidate.Explanation != nil && utf8.RuneCountInString(*candidate.Explanation) > MaxExplanation:
		fail(CodeSchemaInvalid, "解析超过 2000 个字符")
	default:
		pass(CodeSchemaInvalid, "解析是否符合请求要求")
	}

	// 题型专属规则
	switch candidate.Type {
	case TypeSingleChoice:
		checks = append(checks, checkSingleChoice(candidate)...)
	case TypeTrueFalse:
		checks = append(checks, checkTrueFalse(candidate)...)
	case TypeFillBlank:
		checks = append(checks, checkFillBlank(candidate)...)
	default:
		fail(CodeSchemaInvalid, "未知题型 "+candidate.Type)
	}

	// 知识点
	switch {
	case len(candidate.KnowledgePoints) == 0 || len(candidate.KnowledgePoints) > MaxKnowledgeCount:
		fail(CodeSchemaInvalid, "知识点须为 1–5 个")
	default:
		seen := map[string]bool{}
		duplicated, tooLong, blank := false, false, false
		for _, point := range candidate.KnowledgePoints {
			trimmed := strings.TrimSpace(point)
			if trimmed == "" {
				blank = true
			}
			if utf8.RuneCountInString(point) > MaxKnowledgePoint {
				tooLong = true
			}
			key := normalizeText(trimmed)
			if seen[key] {
				duplicated = true
			}
			seen[key] = true
		}
		switch {
		case blank:
			fail(CodeSchemaInvalid, "知识点不能为空")
		case tooLong:
			fail(CodeSchemaInvalid, "单个知识点超过 50 个字符")
		case duplicated:
			fail(CodeSchemaInvalid, "知识点重复")
		default:
			pass(CodeSchemaInvalid, "知识点数量与内容符合要求")
		}
	}

	// 证据数量
	if len(candidate.Evidence) == 0 || len(candidate.Evidence) > MaxEvidenceCount {
		fail(CodeSchemaInvalid, "证据须为 1–3 条")
	}

	return summarize(checks)
}

func checkSingleChoice(candidate Candidate) []Check {
	checks := []Check{}
	fail := func(reason string) {
		checks = append(checks, Check{Code: CodeOptionsInvalid, Status: VerdictFail, Reason: reason})
	}
	if len(candidate.Options) != 4 {
		fail("单选题必须恰好 4 个选项")
		return checks
	}
	wantIDs := []string{"A", "B", "C", "D"}
	seenIDs := map[string]bool{}
	seenTexts := map[string]bool{}
	for index, option := range candidate.Options {
		if option.ID != wantIDs[index] {
			fail("选项标识必须按 A–D 顺序排列")
			return checks
		}
		seenIDs[option.ID] = true
		text := strings.TrimSpace(option.Text)
		if text == "" {
			fail("选项内容不能为空")
			return checks
		}
		if utf8.RuneCountInString(text) > MaxOptionText {
			fail("选项内容超过 300 个字符")
			return checks
		}
		key := normalizeText(text)
		if seenTexts[key] {
			fail("选项内容规范化后重复")
			return checks
		}
		seenTexts[key] = true
	}
	var answer string
	if err := json.Unmarshal(candidate.Answer, &answer); err != nil {
		fail("单选题答案必须是选项标识字符串")
		return checks
	}
	if !seenIDs[answer] {
		fail("答案不在选项标识中")
		return checks
	}
	return append(checks, Check{Code: CodeOptionsInvalid, Status: VerdictPass, Reason: "选项与答案符合要求"})
}

func checkTrueFalse(candidate Candidate) []Check {
	var answer bool
	if err := json.Unmarshal(candidate.Answer, &answer); err != nil {
		return []Check{{Code: CodeOptionsInvalid, Status: VerdictFail, Reason: "判断题答案必须是布尔值"}}
	}
	if len(candidate.Options) != 0 {
		return []Check{{Code: CodeOptionsInvalid, Status: VerdictFail, Reason: "判断题不应带选项"}}
	}
	return []Check{{Code: CodeOptionsInvalid, Status: VerdictPass, Reason: "判断题结构与答案符合要求"}}
}

func checkFillBlank(candidate Candidate) []Check {
	if len(candidate.Options) != 0 {
		return []Check{{Code: CodeOptionsInvalid, Status: VerdictFail, Reason: "填空题不应带选项"}}
	}
	if count := strings.Count(candidate.Stem, "{{blank}}"); count != 1 {
		return []Check{{Code: CodeSchemaInvalid, Status: VerdictFail, Reason: "填空题题干必须恰好一个 {{blank}} 标记"}}
	}
	var answer string
	if err := json.Unmarshal(candidate.Answer, &answer); err != nil {
		return []Check{{Code: CodeSchemaInvalid, Status: VerdictFail, Reason: "填空题答案必须是字符串"}}
	}
	if trimmed := strings.TrimSpace(answer); trimmed == "" {
		return []Check{{Code: CodeSchemaInvalid, Status: VerdictFail, Reason: "填空题答案不能为空"}}
	}
	if utf8.RuneCountInString(answer) > MaxFillAnswer {
		return []Check{{Code: CodeSchemaInvalid, Status: VerdictFail, Reason: "填空题答案超过 200 个字符"}}
	}
	return []Check{{Code: CodeSchemaInvalid, Status: VerdictPass, Reason: "填空题结构与答案符合要求"}}
}

// summarize 汇总检查项：任一 fail 即 fail，否则 pass。
func summarize(checks []Check) Report {
	report := Report{Overall: VerdictPass, Checks: checks, RuleVersion: RuleVersion}
	for _, check := range checks {
		if check.Status == VerdictFail {
			report.Overall = VerdictFail
			return report
		}
	}
	return report
}

// normalizeText 去掉首尾空白、折叠内部空白并转小写，用于比较“规范化后重复”。
func normalizeText(value string) string {
	return strings.ToLower(strings.Join(strings.Fields(value), " "))
}
