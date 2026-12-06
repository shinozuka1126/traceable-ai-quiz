package quality

import (
	"encoding/json"
	"strings"
	"testing"
)

func validSingleChoice() Candidate {
	return Candidate{
		Type: TypeSingleChoice,
		Stem: "哪一层负责路由？",
		Options: []Option{
			{ID: "A", Text: "物理层"}, {ID: "B", Text: "网络层"},
			{ID: "C", Text: "传输层"}, {ID: "D", Text: "应用层"},
		},
		Answer:          json.RawMessage(`"B"`),
		Difficulty:      "easy",
		KnowledgePoints: []string{"OSI"},
		Evidence:        []Claim{{ChunkID: "c1", QuoteStart: 0, QuoteEnd: 3, Quote: "网络层"}},
	}
}

func validTrueFalse() Candidate {
	return Candidate{
		Type:            TypeTrueFalse,
		Stem:            "网络层负责路由。",
		Answer:          json.RawMessage(`true`),
		Difficulty:      "easy",
		KnowledgePoints: []string{"OSI"},
		Evidence:        []Claim{{ChunkID: "c1", QuoteStart: 0, QuoteEnd: 3, Quote: "网络层"}},
	}
}

func validFillBlank() Candidate {
	return Candidate{
		Type:            TypeFillBlank,
		Stem:            "{{blank}}负责路由与转发。",
		Answer:          json.RawMessage(`"网络层"`),
		Difficulty:      "easy",
		KnowledgePoints: []string{"OSI"},
		Evidence:        []Claim{{ChunkID: "c1", QuoteStart: 0, QuoteEnd: 3, Quote: "网络层"}},
	}
}

func TestStructureAcceptsThreeTypes(t *testing.T) {
	for name, candidate := range map[string]Candidate{
		"单选": validSingleChoice(), "判断": validTrueFalse(), "填空": validFillBlank(),
	} {
		t.Run(name, func(t *testing.T) {
			report := CheckStructure(candidate, Options{})
			if report.Overall != VerdictPass {
				t.Fatalf("应通过，实际 %s：%+v", report.Overall, report.Checks)
			}
			if report.RuleVersion != RuleVersion {
				t.Fatalf("规则版本 = %s", report.RuleVersion)
			}
			if len(report.Checks) == 0 {
				t.Fatal("报告必须包含检查项")
			}
		})
	}
}

func TestStructureRejectsInvalidCandidates(t *testing.T) {
	withExplanation := func(candidate Candidate, text string) Candidate {
		candidate.Explanation = &text
		return candidate
	}
	cases := []struct {
		name      string
		candidate Candidate
		options   Options
		code      string
	}{
		{"题干为空", func() Candidate { c := validSingleChoice(); c.Stem = "  "; return c }(), Options{}, CodeSchemaInvalid},
		{"题干超长", func() Candidate { c := validSingleChoice(); c.Stem = strings.Repeat("字", MaxStemRunes+1); return c }(), Options{}, CodeSchemaInvalid},
		{"请求解析但缺失", validSingleChoice(), Options{ExplanationRequested: true}, CodeSchemaInvalid},
		{"未请求解析却给出", withExplanation(validSingleChoice(), "解析"), Options{}, CodeSchemaInvalid},
		{"解析为空串", withExplanation(validSingleChoice(), ""), Options{ExplanationRequested: true}, CodeSchemaInvalid},
		{"选项不足四个", func() Candidate { c := validSingleChoice(); c.Options = c.Options[:3]; return c }(), Options{}, CodeOptionsInvalid},
		{"选项标识乱序", func() Candidate {
			c := validSingleChoice()
			c.Options[0].ID, c.Options[1].ID = "B", "A"
			return c
		}(), Options{}, CodeOptionsInvalid},
		{"选项内容为空", func() Candidate { c := validSingleChoice(); c.Options[2].Text = "  "; return c }(), Options{}, CodeOptionsInvalid},
		{"选项规范化后重复", func() Candidate {
			c := validSingleChoice()
			c.Options[2].Text = " 网络层 "
			return c
		}(), Options{}, CodeOptionsInvalid},
		{"答案不在选项内", func() Candidate { c := validSingleChoice(); c.Answer = json.RawMessage(`"E"`); return c }(), Options{}, CodeOptionsInvalid},
		{"单选答案非字符串", func() Candidate { c := validSingleChoice(); c.Answer = json.RawMessage(`1`); return c }(), Options{}, CodeOptionsInvalid},
		{"判断题答案非布尔", func() Candidate { c := validTrueFalse(); c.Answer = json.RawMessage(`"true"`); return c }(), Options{}, CodeOptionsInvalid},
		{"判断题带选项", func() Candidate { c := validTrueFalse(); c.Options = []Option{{ID: "A", Text: "对"}}; return c }(), Options{}, CodeOptionsInvalid},
		{"填空无标记", func() Candidate { c := validFillBlank(); c.Stem = "网络层负责路由"; return c }(), Options{}, CodeSchemaInvalid},
		{"填空两个标记", func() Candidate { c := validFillBlank(); c.Stem = "{{blank}}与{{blank}}"; return c }(), Options{}, CodeSchemaInvalid},
		{"填空答案为空", func() Candidate { c := validFillBlank(); c.Answer = json.RawMessage(`"  "`); return c }(), Options{}, CodeSchemaInvalid},
		{"填空答案超长", func() Candidate {
			c := validFillBlank()
			c.Answer = json.RawMessage(`"` + strings.Repeat("字", MaxFillAnswer+1) + `"`)
			return c
		}(), Options{}, CodeSchemaInvalid},
		{"知识点为空", func() Candidate { c := validSingleChoice(); c.KnowledgePoints = nil; return c }(), Options{}, CodeSchemaInvalid},
		{"知识点超过五个", func() Candidate {
			c := validSingleChoice()
			c.KnowledgePoints = []string{"a", "b", "c", "d", "e", "f"}
			return c
		}(), Options{}, CodeSchemaInvalid},
		{"知识点重复", func() Candidate {
			c := validSingleChoice()
			c.KnowledgePoints = []string{"OSI", " osi "}
			return c
		}(), Options{}, CodeSchemaInvalid},
		{"知识点为空串", func() Candidate { c := validSingleChoice(); c.KnowledgePoints = []string{" "}; return c }(), Options{}, CodeSchemaInvalid},
		{"无证据", func() Candidate { c := validSingleChoice(); c.Evidence = nil; return c }(), Options{}, CodeSchemaInvalid},
		{"证据超过三条", func() Candidate {
			c := validSingleChoice()
			c.Evidence = []Claim{{}, {}, {}, {}}
			return c
		}(), Options{}, CodeSchemaInvalid},
		{"未知题型", func() Candidate { c := validSingleChoice(); c.Type = "multi_choice"; return c }(), Options{}, CodeSchemaInvalid},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			report := CheckStructure(tc.candidate, tc.options)
			if report.Overall != VerdictFail {
				t.Fatalf("应判定为 fail，实际 %s", report.Overall)
			}
			found := false
			for _, check := range report.Checks {
				if check.Status == VerdictFail && check.Code == tc.code {
					found = true
					if check.Reason == "" {
						t.Fatal("失败检查必须带原因")
					}
				}
			}
			if !found {
				t.Fatalf("未找到 %s 的失败检查：%+v", tc.code, report.Checks)
			}
		})
	}
}

func TestStructureAcceptsExplanationWhenRequested(t *testing.T) {
	explanation := "网络层位于第三层。"
	candidate := validSingleChoice()
	candidate.Explanation = &explanation
	if report := CheckStructure(candidate, Options{ExplanationRequested: true}); report.Overall != VerdictPass {
		t.Fatalf("请求解析时应通过: %+v", report.Checks)
	}
}
