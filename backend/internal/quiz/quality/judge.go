package quality

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"traceable-ai-quiz/internal/quiz/prompt"
)

// Chatter 是语义评审需要的对话能力；gateway.Client 满足该接口。
type Chatter interface {
	Chat(ctx context.Context, messages []prompt.Message) (string, error)
}

// 语义评审允许出现的检查码。模型返回其他码一律按 inconclusive 处理。
var semanticCodes = map[string]bool{
	CodeAnswerUnsupported:  true,
	CodeAmbiguous:          true,
	CodeOptionsInvalid:     true,
	CodeLowQuality:         true,
	CodeDifficultyMismatch: true,
	CodeJudgeInconclusive:  true,
}

// Judge 用模型做语义评审。它只在结构校验通过后调用。
type Judge struct {
	Chatter Chatter
	Version prompt.Version
}

type judgeReply struct {
	Checks []struct {
		Code   string `json:"code"`
		Status string `json:"status"`
		Reason string `json:"reason"`
	} `json:"checks"`
}

// Review 对候选做语义评审。任何无法判定的情况都返回 inconclusive，绝不当作通过。
func (j *Judge) Review(ctx context.Context, candidate Candidate, evidence []string, slotDifficulty string) (Report, error) {
	messages := []prompt.Message{
		{Role: "system", Content: j.Version.Body},
		{Role: "user", Content: buildJudgePrompt(candidate, evidence, slotDifficulty)},
	}
	reply, err := j.Chatter.Chat(ctx, messages)
	if err != nil {
		// 网关超时或不可用：记为 inconclusive，交由调用方按可重试处理。
		return inconclusive(CodeJudgeInconclusive, "语义判定不可用："+err.Error()), nil
	}
	return parseJudgeReply(reply, j.Version.Version), nil
}

// parseJudgeReply 解析并校验模型输出。结构化失败一律 inconclusive。
func parseJudgeReply(raw, judgeVersion string) Report {
	body := stripFence(raw)
	var parsed judgeReply
	if err := json.Unmarshal([]byte(body), &parsed); err != nil {
		return inconclusiveWithVersion(CodeJudgeInconclusive, "语义判定返回的不是合法 JSON", judgeVersion)
	}
	if len(parsed.Checks) == 0 {
		return inconclusiveWithVersion(CodeJudgeInconclusive, "语义判定没有给出任何检查项", judgeVersion)
	}
	checks := make([]Check, 0, len(parsed.Checks))
	hasFail, hasInconclusive := false, false
	for _, item := range parsed.Checks {
		if !semanticCodes[item.Code] {
			return inconclusiveWithVersion(CodeJudgeInconclusive, "语义判定返回了未知检查码 "+item.Code, judgeVersion)
		}
		switch item.Status {
		case VerdictPass:
		case VerdictFail:
			hasFail = true
		case VerdictInconclusive:
			hasInconclusive = true
		default:
			return inconclusiveWithVersion(CodeJudgeInconclusive, "语义判定返回了未知状态 "+item.Status, judgeVersion)
		}
		if strings.TrimSpace(item.Reason) == "" {
			return inconclusiveWithVersion(CodeJudgeInconclusive, "语义判定缺少原因", judgeVersion)
		}
		checks = append(checks, Check{Code: item.Code, Status: item.Status, Reason: item.Reason})
	}

	overall := VerdictPass
	switch {
	case hasFail:
		overall = VerdictFail
	case hasInconclusive:
		overall = VerdictInconclusive
	}
	return Report{Overall: overall, Checks: checks, RuleVersion: RuleVersion, JudgeVersion: judgeVersion}
}

// buildJudgePrompt 组装评审输入。材料以引用原文呈现，要求模型只判断、不改写题目。
func buildJudgePrompt(candidate Candidate, evidence []string, slotDifficulty string) string {
	var body strings.Builder
	fmt.Fprintf(&body, "题干：%s\n", candidate.Stem)
	if len(candidate.Options) > 0 {
		body.WriteString("选项：\n")
		for _, option := range candidate.Options {
			fmt.Fprintf(&body, "%s. %s\n", option.ID, option.Text)
		}
	}
	fmt.Fprintf(&body, "标准答案：%s\n", string(candidate.Answer))
	fmt.Fprintf(&body, "题位要求难度：%s\n", slotDifficulty)
	body.WriteString("引用原文：\n")
	for index, quote := range evidence {
		fmt.Fprintf(&body, "[%d] %s\n", index+1, quote)
	}
	body.WriteString(`
请只判断下面四项，不要改写题目：
1. 标准答案是否被引用原文明确支持（不支持则 ANSWER_UNSUPPORTED）。
   判断题答案为 false 时，原文必须明确否定该说法，不能用“原文没提到”代替反证。
2. 题干或选项是否存在歧义、多解（有则 AMBIGUOUS）。
3. 选项是否互斥且无“以上都对”类废项（有则 OPTIONS_INVALID）。
4. 题目难度是否与题位要求一致（不一致则 DIFFICULTY_MISMATCH）。
无法判断时 status 用 inconclusive，不要猜测。
只输出一个 JSON 对象：{"checks":[{"code":"...","status":"pass|fail|inconclusive","reason":"..."}]}`)
	return body.String()
}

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

func inconclusive(code, reason string) Report {
	return inconclusiveWithVersion(code, reason, "")
}

func inconclusiveWithVersion(code, reason, judgeVersion string) Report {
	return Report{
		Overall:      VerdictInconclusive,
		RuleVersion:  RuleVersion,
		JudgeVersion: judgeVersion,
		Checks:       []Check{{Code: code, Status: VerdictInconclusive, Reason: reason}},
	}
}

// ErrNoChatter 在未配置语义评审时返回。
var ErrNoChatter = errors.New("未配置语义评审通道")
