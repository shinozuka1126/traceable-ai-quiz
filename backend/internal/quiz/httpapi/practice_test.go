package httpapi

import (
	"testing"
)

func practiceAnswers(values ...practiceAnswerInput) []practiceAnswerInput {
	return values
}

func TestValidatePracticeAnswers(t *testing.T) {
	items := []practiceItem{
		{Position: 1, Type: "single_choice", Options: []practiceOption{{ID: "A"}, {ID: "B"}}},
		{Position: 2, Type: "true_false"},
		{Position: 3, Type: "fill_blank"},
	}
	valid := practiceAnswers(
		practiceAnswerInput{Position: 1, Value: "A"},
		practiceAnswerInput{Position: 2, Value: true},
		practiceAnswerInput{Position: 3, Value: " 签名 "},
	)
	raw, normalized, message := validatePracticeAnswers(items, valid)
	if message != "" {
		t.Fatalf("合法答案被拒绝：%s", message)
	}
	if len(raw) == 0 || len(normalized) != 3 {
		t.Fatalf("规范化失败: %s %v", string(raw), normalized)
	}
	if normalized[2]["value"] != "签名" {
		t.Fatalf("填空未去首尾空白: %v", normalized[2]["value"])
	}

	cases := []struct {
		name    string
		answers []practiceAnswerInput
		want    string
	}{
		{"漏题", practiceAnswers(practiceAnswerInput{Position: 1, Value: "A"}), "题数与试卷不一致，请每题都作答"},
		{"重复题位", practiceAnswers(
			practiceAnswerInput{Position: 1, Value: "A"},
			practiceAnswerInput{Position: 1, Value: "B"},
			practiceAnswerInput{Position: 2, Value: true},
		), "同一题位不能重复作答"},
		{"单选越界", practiceAnswers(
			practiceAnswerInput{Position: 1, Value: "E"},
			practiceAnswerInput{Position: 2, Value: true},
			practiceAnswerInput{Position: 3, Value: "x"},
		), "单选题答案不是有效选项"},
		{"判断类型错误", practiceAnswers(
			practiceAnswerInput{Position: 1, Value: "A"},
			practiceAnswerInput{Position: 2, Value: "true"},
			practiceAnswerInput{Position: 3, Value: "x"},
		), "判断题答案必须是布尔值"},
		{"填空为空", practiceAnswers(
			practiceAnswerInput{Position: 1, Value: "A"},
			practiceAnswerInput{Position: 2, Value: true},
			practiceAnswerInput{Position: 3, Value: "   "},
		), "填空题答案须为 1–500 字"},
	}
	for _, tc := range cases {
		if _, _, message := validatePracticeAnswers(items, tc.answers); message != tc.want {
			t.Fatalf("%s: 得到 %q，期望 %q", tc.name, message, tc.want)
		}
	}
}

func TestHashAnswersStable(t *testing.T) {
	a := []map[string]any{{"position": 1, "value": "A"}, {"position": 2, "value": true}}
	b := []map[string]any{{"position": 2, "value": true}, {"position": 1, "value": "A"}}
	if hashAnswers(a) != hashAnswers(b) {
		t.Fatal("题位顺序不同应得到相同哈希")
	}
	c := []map[string]any{{"position": 1, "value": "B"}, {"position": 2, "value": true}}
	if hashAnswers(a) == hashAnswers(c) {
		t.Fatal("不同答案应得到不同哈希")
	}
}
