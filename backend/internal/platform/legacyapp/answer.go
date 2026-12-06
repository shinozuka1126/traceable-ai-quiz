package legacyapp

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"regexp"
	"strings"
	"unicode/utf8"
)

const (
	// answerTopK 是交给对话模块的切片上限：既控制提示长度，也让编号范围有限。
	answerTopK = 4
	// 历史轮次与单条消息的长度上限，避免客户端塞入超长上下文。
	maxHistoryMessages = 6
	maxHistoryRunes    = 2000
	// 单条摘录进入提示的上限。
	maxExcerptRunes = 1200
	// 无命中时的固定文案。
	noAnswerText = "资料中未找到相关内容"
)

type answerInput struct {
	Query   string        `json:"query"`
	App     string        `json:"app"`
	History []chatMessage `json:"history"`
	// Mode 选择问答场景：空值或 guided 走解题引导，direct 直接作答。
	Mode string `json:"mode"`
}

// normalizeHistory 丢弃客户端构造的 system 消息与其他角色，并限制轮次与长度。
func normalizeHistory(history []chatMessage) []chatMessage {
	out := []chatMessage{}
	total := 0
	for _, message := range history {
		role := strings.ToLower(strings.TrimSpace(message.Role))
		if role != "user" && role != "assistant" {
			// 客户端注入的指令类消息一律不进对话模块。
			continue
		}
		content := strings.TrimSpace(message.Content)
		if content == "" {
			continue
		}
		if utf8.RuneCountInString(content) > maxHistoryRunes {
			content = string([]rune(content)[:maxHistoryRunes])
		}
		total += utf8.RuneCountInString(content)
		if total > maxHistoryRunes*2 {
			break
		}
		out = append(out, chatMessage{Role: role, Content: content})
	}
	if len(out) > maxHistoryMessages {
		out = out[len(out)-maxHistoryMessages:]
	}
	return out
}

// buildAnswerMessages 组装对话输入：系统提示（固定约束 + 提示词 + 技能）、此前轮次，
// 以及包含材料标题、切片序号与正文的最新一句。MUST NOT 出现向量、其他班级切片或内部字段。
func buildAnswerMessages(systemPrompt, question string, rows []chunkRow, history []chatMessage) []chatMessage {
	var contextText strings.Builder
	for i, row := range rows {
		excerpt := row.Content
		if utf8.RuneCountInString(excerpt) > maxExcerptRunes {
			excerpt = string([]rune(excerpt)[:maxExcerptRunes])
		}
		fmt.Fprintf(&contextText, "[%d] 材料：%s（第 %d 片，第 %d–%d 字）\n%s\n\n", i+1, row.Title, row.Ordinal, row.CharStart+1, row.CharEnd, excerpt)
	}
	messages := []chatMessage{{Role: "system", Content: systemPrompt}}
	messages = append(messages, history...)
	messages = append(messages, chatMessage{Role: "user", Content: "材料片段：\n" + contextText.String() + "问题：" + question})
	return messages
}

var citationPattern = regexp.MustCompile(`\[(\d{1,3})\]`)

// sanitizeAnswer 校正回答里的引用编号：只有落在命中范围内的编号才作为引用呈现，
// 越界编号去掉方括号后保留数字文本，使其不再看起来像出处。
func sanitizeAnswer(answer string, count int) (string, []int) {
	used := []int{}
	seen := map[int]bool{}
	cleaned := citationPattern.ReplaceAllStringFunc(answer, func(match string) string {
		index := 0
		if _, err := fmt.Sscanf(match, "[%d]", &index); err != nil {
			return match
		}
		if index >= 1 && index <= count {
			if !seen[index] {
				seen[index] = true
				used = append(used, index)
			}
			return match
		}
		return fmt.Sprintf("%d", index)
	})
	return cleaned, used
}

// askKnowledge 先检索、后生成：只有命中本班切片时才调用对话模块。
func (a *App) askKnowledge(w http.ResponseWriter, r *http.Request, u *User) error {
	if err := a.requireKnowledge(); err != nil {
		return err
	}
	classID := r.PathValue("id")
	if _, err := a.access(r, classID, u); err != nil {
		return err
	}
	var input answerInput
	if err := decodeLenient(w, r, &input); err != nil {
		return err
	}
	input.Query = strings.TrimSpace(input.Query)
	input.App = strings.TrimSpace(input.App)
	if input.App == "" {
		input.App = appQA
	}
	if _, ok := findApp(input.App); !ok {
		return fail(400, "未知应用：当前仅支持 qa（知识库问答）")
	}
	mode, ok := normalizeAnswerMode(input.Mode)
	if !ok {
		return fail(400, "mode 只能是 guided 或 direct")
	}
	// 业务逻辑与评测执行共用 AnswerKnowledge，处理器只负责翻译成 HTTP 响应。
	outcome, err := a.AnswerKnowledge(r.Context(), classID, u, input.Query, mode, input.History)
	if err != nil {
		return err
	}
	payload := map[string]any{
		"status": outcome.Status, "mode": modeHybrid, "answer": outcome.Answer,
		"citations": outcome.Citations, "ready_documents": outcome.Ready, "total_documents": outcome.Total,
	}
	if outcome.Status != "no_ready_documents" {
		payload["partial"] = outcome.Partial
	}
	writeJSON(w, http.StatusOK, payload)
	return nil
}

// answerEvidence 是一次回答所需的检索结果与覆盖统计。
type answerEvidence struct {
	Rows    []chunkRow
	Total   int
	Ready   int
	NoReady bool
	// MaxScore 是本次检索的最高向量相似度；低于拒答阈值说明材料里没有相关内容。
	MaxScore float64
}

// retrieveAnswerContext 执行「覆盖统计 → 本班混合检索（前 4 条）→ 回表复核权限与已发布代次」。
// 单次问答与流式会话共用这一条路径，保证两者的检索与隔离语义一致。
func (a *App) retrieveAnswerContext(ctx context.Context, classID string, u *User, query string) (answerEvidence, error) {
	var out answerEvidence
	if err := a.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM handouts WHERE class_id=?`, classID).Scan(&out.Total); err != nil {
		return out, err
	}
	if err := a.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM handouts h JOIN knowledge_documents d ON d.handout_id=h.id
		JOIN knowledge_generations g ON g.id=d.active_generation_id JOIN knowledge_profiles p ON p.id=g.profile_id AND p.active=1
		WHERE h.class_id=?`, classID).Scan(&out.Ready); err != nil {
		return out, err
	}
	if out.Ready == 0 {
		out.NoReady = true
		return out, nil
	}
	activeProfileID, _, threshold, err := a.activeProfile(ctx)
	if err != nil {
		return out, fail(503, "检索模型配置不可用")
	}
	hits, maxScore, _, err := a.searchCandidates(ctx, modeHybrid, classID, activeProfileID, query, nil, answerTopK, threshold)
	out.MaxScore = maxScore
	if err != nil {
		log.Printf("knowledge answer retrieve: %v", err)
		return out, fail(503, "检索暂不可用，请稍后重试")
	}
	ids := make([]string, 0, len(hits))
	for _, hit := range hits {
		ids = append(ids, hit.ID)
	}
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		return out, err
	}
	defer tx.Rollback()
	if err = knowledgeAccessTx(ctx, tx, classID, u); err != nil {
		return out, err
	}
	rows, err := a.publishedChunks(ctx, tx, classID, activeProfileID, ids, nil)
	if err != nil {
		return out, err
	}
	ordered := make([]chunkRow, 0, len(hits))
	for _, hit := range hits {
		if row, ok := rows[hit.ID]; ok {
			ordered = append(ordered, row)
		}
	}
	if err = tx.Commit(); err != nil {
		return out, err
	}
	out.Rows = ordered
	return out, nil
}

// citationPayload 由服务端从命中切片生成出处：编号即展示顺序，位置与摘录都可核对。
func citationPayload(rows []chunkRow) []map[string]any {
	citations := make([]map[string]any, 0, len(rows))
	for i, row := range rows {
		citations = append(citations, map[string]any{
			"index": i + 1, "chunk_id": row.ChunkID, "handout_id": row.HandoutID, "title": row.Title, "filename": row.Filename,
			"ordinal": row.Ordinal, "char_start": row.CharStart, "char_end": row.CharEnd, "content": row.Content,
			"locator": row.Locator, "download_url": "/api/handouts/" + row.HandoutID + "/file",
		})
	}
	return citations
}
