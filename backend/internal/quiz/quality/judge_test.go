package quality

import (
	"context"
	"errors"
	"strings"
	"testing"

	"traceable-ai-quiz/internal/quiz/prompt"
)

type stubChatter struct {
	reply    string
	err      error
	captured []prompt.Message
}

func (s *stubChatter) Chat(_ context.Context, messages []prompt.Message) (string, error) {
	s.captured = messages
	return s.reply, s.err
}

func newJudge(reply string, err error) (*Judge, *stubChatter) {
	chatter := &stubChatter{reply: reply, err: err}
	return &Judge{Chatter: chatter, Version: prompt.Version{Kind: prompt.KindJudge, Version: "j1", Body: "你是题目评审。"}}, chatter
}

func evidenceTexts() []string { return []string{"网络层负责路由与转发"} }

func TestJudgeVerdicts(t *testing.T) {
	cases := []struct {
		name  string
		reply string
		want  string
		code  string
	}{
		{"全部通过", `{"checks":[{"code":"ANSWER_UNSUPPORTED","status":"pass","reason":"原文支持"}]}`, VerdictPass, ""},
		{"答案不支持", `{"checks":[{"code":"ANSWER_UNSUPPORTED","status":"fail","reason":"原文未提及"}]}`, VerdictFail, CodeAnswerUnsupported},
		{"歧义", `{"checks":[{"code":"AMBIGUOUS","status":"fail","reason":"两种理解"}]}`, VerdictFail, CodeAmbiguous},
		{"无法判定", `{"checks":[{"code":"JUDGE_INCONCLUSIVE","status":"inconclusive","reason":"材料不足"}]}`, VerdictInconclusive, CodeJudgeInconclusive},
		{"难度不符", `{"checks":[{"code":"DIFFICULTY_MISMATCH","status":"fail","reason":"实际为难题"}]}`, VerdictFail, CodeDifficultyMismatch},
		{"判断题缺反证", `{"checks":[{"code":"ANSWER_UNSUPPORTED","status":"fail","reason":"原文未否定该说法"}]}`, VerdictFail, CodeAnswerUnsupported},
		{"一通过一失败", `{"checks":[{"code":"AMBIGUOUS","status":"pass","reason":"无歧义"},{"code":"LOW_QUALITY","status":"fail","reason":"过于简单"}]}`, VerdictFail, CodeLowQuality},
		{"非 JSON", `这不是 JSON`, VerdictInconclusive, CodeJudgeInconclusive},
		{"未知检查码", `{"checks":[{"code":"MADE_UP","status":"pass","reason":"x"}]}`, VerdictInconclusive, CodeJudgeInconclusive},
		{"未知状态", `{"checks":[{"code":"AMBIGUOUS","status":"maybe","reason":"x"}]}`, VerdictInconclusive, CodeJudgeInconclusive},
		{"空检查项", `{"checks":[]}`, VerdictInconclusive, CodeJudgeInconclusive},
		{"缺少原因", `{"checks":[{"code":"AMBIGUOUS","status":"fail","reason":"  "}]}`, VerdictInconclusive, CodeJudgeInconclusive},
		{"代码块包裹", "```json\n{\"checks\":[{\"code\":\"AMBIGUOUS\",\"status\":\"pass\",\"reason\":\"无歧义\"}]}\n```", VerdictPass, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			judge, _ := newJudge(tc.reply, nil)
			report, err := judge.Review(context.Background(), validSingleChoice(), evidenceTexts(), "easy")
			if err != nil {
				t.Fatalf("评审不应返回错误: %v", err)
			}
			if report.Overall != tc.want {
				t.Fatalf("结论 = %s，期望 %s（%+v）", report.Overall, tc.want, report.Checks)
			}
			if tc.code != "" {
				found := false
				for _, check := range report.Checks {
					if check.Code == tc.code {
						found = true
					}
				}
				if !found {
					t.Fatalf("未找到检查码 %s：%+v", tc.code, report.Checks)
				}
			}
			if report.JudgeVersion == "" && tc.want != VerdictInconclusive {
				t.Fatal("通过的评审必须记录 judge 版本")
			}
		})
	}
}

// 网关不可用时必须是 inconclusive，绝不能变成通过。
func TestJudgeGatewayFailureIsInconclusive(t *testing.T) {
	judge, _ := newJudge("", errors.New("网关超时"))
	report, err := judge.Review(context.Background(), validSingleChoice(), evidenceTexts(), "easy")
	if err != nil {
		t.Fatalf("评审失败应转为结论而不是错误: %v", err)
	}
	if report.Overall != VerdictInconclusive {
		t.Fatalf("结论 = %s，期望 inconclusive", report.Overall)
	}
}

func TestJudgePromptContainsMaterialAndRules(t *testing.T) {
	judge, chatter := newJudge(`{"checks":[{"code":"AMBIGUOUS","status":"pass","reason":"ok"}]}`, nil)
	if _, err := judge.Review(context.Background(), validSingleChoice(), evidenceTexts(), "hard"); err != nil {
		t.Fatal(err)
	}
	if len(chatter.captured) != 2 {
		t.Fatalf("应发送 system + user 两条消息，实际 %d", len(chatter.captured))
	}
	if chatter.captured[0].Role != "system" || !strings.Contains(chatter.captured[0].Content, "题目评审") {
		t.Fatal("系统消息应为评审提示词版本正文")
	}
	user := chatter.captured[1].Content
	for _, want := range []string{"网络层负责路由与转发", "题位要求难度：hard", "不要改写题目", "inconclusive", "不能用“原文没提到”代替反证"} {
		if !strings.Contains(user, want) {
			t.Fatalf("评审输入缺少 %q：\n%s", want, user)
		}
	}
}
