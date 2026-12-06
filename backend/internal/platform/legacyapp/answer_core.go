package legacyapp

import (
	"context"
	"database/sql"
	"errors"
	"log"
	"time"

	"golang.org/x/text/unicode/norm"

	"strings"
	"unicode/utf8"
)

// AnswerOutcome 是一次问答的可复用结果；HTTP 处理器与评测执行共用同一套逻辑。
type AnswerOutcome struct {
	Status    string
	Answer    string
	Citations []map[string]any
	Ready     int
	Total     int
	Partial   bool
}

// AnswerKnowledge 执行一次知识库问答：检索 → 组装提示 → 调用网关 → 清洗引用。
// 调用方负责鉴权；本方法只做业务，不写 HTTP 响应。history 只接受 user/assistant
// 轮次，客户端注入的 system 消息由 normalizeHistory 丢弃。
func (a *App) AnswerKnowledge(ctx context.Context, classID string, u *User, query, mode string, history []chatMessage) (AnswerOutcome, error) {
	query = strings.TrimSpace(query)
	if utf8.RuneCountInString(query) < 1 || utf8.RuneCountInString(query) > 1000 {
		return AnswerOutcome{}, fail(400, "提问须为 1–1000 字")
	}
	if !a.gateway.configured() || !a.gateway.chatConfigured() {
		return AnswerOutcome{}, fail(503, "课程网关未配置，问答暂不可用")
	}
	evidence, err := a.retrieveAnswerContext(ctx, classID, u, query)
	if err != nil {
		return AnswerOutcome{}, err
	}
	if evidence.NoReady {
		return AnswerOutcome{Status: "no_ready_documents", Answer: "尚无可检索的讲义", Citations: []map[string]any{}, Total: evidence.Total}, nil
	}
	ordered := evidence.Rows
	// 拒答门槛：最高相似度太低说明材料里没有相关内容，直接给固定文案，不调用模型。
	if len(ordered) > 0 && evidence.MaxScore < a.answerMinScore {
		log.Printf("knowledge answer: 最高相似度 %.3f 低于阈值 %.2f，按拒答处理", evidence.MaxScore, a.answerMinScore)
		return AnswerOutcome{
			Status: "no_matches", Answer: noAnswerText, Citations: []map[string]any{},
			Ready: evidence.Ready, Total: evidence.Total, Partial: evidence.Ready < evidence.Total,
		}, nil
	}
	if len(ordered) == 0 {
		return AnswerOutcome{
			Status: "no_matches", Answer: noAnswerText, Citations: []map[string]any{},
			Ready: evidence.Ready, Total: evidence.Total, Partial: evidence.Ready < evidence.Total,
		}, nil
	}
	promptBody, _, err := a.effectivePrompt(ctx, classID)
	if err != nil {
		return AnswerOutcome{}, err
	}
	skills, err := a.effectiveSkills(ctx, classID)
	if err != nil {
		return AnswerOutcome{}, err
	}
	if mode == AnswerModeDirect {
		skills = withoutGuidanceSkill(skills)
	}
	promptBody = renderTemplate(promptBody, a.promptVariables(classID, query, skills))
	taskPrompt, err := a.buildTaskPrompt(appQA, classID, query, skills)
	if err != nil {
		return AnswerOutcome{}, err
	}
	systemPrompt := buildSystemPrompt(promptBody, skills)
	if taskPrompt != "" {
		systemPrompt += "\n\n" + taskPrompt
	}
	if mode == AnswerModeDirect {
		systemPrompt += "\n\n" + directAnswerDirective
	}
	messages := buildAnswerMessages(systemPrompt, query, ordered, normalizeHistory(history))
	promptLength := 0
	for _, message := range messages {
		promptLength += len([]rune(message.Content))
	}
	started := time.Now()
	answer, err := a.gateway.chat(ctx, messages)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return AnswerOutcome{}, fail(503, "问答暂不可用，请稍后重试")
		}
		return AnswerOutcome{}, fail(503, "课程网关暂不可用，请稍后重试")
	}
	log.Printf("knowledge answer: 材料 %d 条，提示 %d 字，耗时 %d ms，模型 %s",
		len(ordered), promptLength, time.Since(started).Milliseconds(), a.gateway.chatModel)
	cleaned, _ := sanitizeAnswer(answer, len(ordered))
	return AnswerOutcome{
		Status: "ok", Answer: cleaned, Citations: citationPayload(ordered),
		Ready: evidence.Ready, Total: evidence.Total, Partial: evidence.Ready < evidence.Total,
	}, nil
}

// 保持 norm 包被引用，避免清洗逻辑迁移后 import 漂移。
var _ = norm.NFC
