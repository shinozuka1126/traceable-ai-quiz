package quality

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"traceable-ai-quiz/internal/quiz/prompt"
)

// Existing 是已存在的题目，用于判重。
type Existing struct {
	ID       string
	Revision int
	Type     string
	Stem     string
	Answer   json.RawMessage
	ChunkIDs []string
}

// 判重参数与版本。
const (
	// SimilarityThreshold 是进入语义判重的文本相似度下限。
	SimilarityThreshold = 0.5
	// NeighborLimit 是送交语义判重的近邻数量上限。
	NeighborLimit = 3
	// DedupJudgeVersion 记录语义判重所用的提示词版本。
	DedupJudgeVersion = "dedup-v1"
)

// Dedup 做两层判重：规范化精确匹配，以及文本近邻 + 语义判定。
// 判据是题干与答案的语义，不是来源：同源异题保留，异源同题仍算重复。
type Dedup struct {
	Chatter Chatter
}

// Check 返回判重报告。excludeID 用于编辑场景，排除被编辑的题目自身。
func (d *Dedup) Check(ctx context.Context, candidate Candidate, existing []Existing, excludeID string) (Report, error) {
	pool := make([]Existing, 0, len(existing))
	for _, item := range existing {
		if excludeID != "" && item.ID == excludeID {
			continue
		}
		pool = append(pool, item)
	}
	if len(pool) == 0 {
		return noDuplicate(), nil
	}

	key := normalizedKey(candidate)
	for _, item := range pool {
		if normalizedKeyOf(item) == key {
			return duplicateReport(item.ID, "与已有题目规范化后完全一致"), nil
		}
	}

	neighbors := nearest(candidate, pool)
	if len(neighbors) == 0 {
		return noDuplicate(), nil
	}
	if d == nil || d.Chatter == nil {
		// 没有语义通道时不能断言重复，也不能断言不重复，交给人审。
		return duplicateInconclusive("文本近似但未配置语义判重通道"), nil
	}
	duplicateOf, decided, err := askDuplicate(ctx, d.Chatter, candidate, neighbors)
	if err != nil || !decided {
		return duplicateInconclusive("语义判重无法判定"), nil
	}
	if duplicateOf != "" {
		return duplicateReport(duplicateOf, "语义判定与已有题目重复"), nil
	}
	return noDuplicate(), nil
}

// askDuplicate 让模型判断候选是否与近邻等价重复；返回重复对象 ID（空表示不重复）。
func askDuplicate(ctx context.Context, chatter Chatter, candidate Candidate, neighbors []Existing) (string, bool, error) {
	var body strings.Builder
	body.WriteString("候选题目：\n")
	fmt.Fprintf(&body, "题型：%s\n题干：%s\n答案：%s\n\n", candidate.Type, candidate.Stem, normalizeAnswer(candidate.Answer))
	body.WriteString("已有题目：\n")
	for _, item := range neighbors {
		fmt.Fprintf(&body, "id=%s 题干：%s 答案：%s\n", item.ID, item.Stem, normalizeAnswer(item.Answer))
	}
	body.WriteString(`
只在“考查同一事实且题干与答案语义等价”时判为重复；仅来源相同或主题相近不算重复。
只输出一个 JSON 对象：{"duplicate":true|false,"duplicate_of":"<已有题目 id>","reason":"..."}`)

	reply, err := chatter.Chat(ctx, []prompt.Message{
		{Role: "system", Content: "你是题目查重助手，只输出 JSON。"},
		{Role: "user", Content: body.String()},
	})
	if err != nil {
		return "", false, err
	}
	var parsed struct {
		Duplicate   bool   `json:"duplicate"`
		DuplicateOf string `json:"duplicate_of"`
		Reason      string `json:"reason"`
	}
	if err := json.Unmarshal([]byte(stripFence(reply)), &parsed); err != nil {
		return "", false, err
	}
	if strings.TrimSpace(parsed.Reason) == "" {
		return "", false, nil
	}
	if !parsed.Duplicate {
		return "", true, nil
	}
	for _, item := range neighbors {
		if item.ID == parsed.DuplicateOf {
			return item.ID, true, nil
		}
	}
	// 模型声称重复但给不出合法近邻 ID：不可信，按无法判定处理。
	return "", false, nil
}

// nearest 按规范化题干相似度取前 N 条，低于阈值的不进入语义判重。
func nearest(candidate Candidate, pool []Existing) []Existing {
	type scored struct {
		item  Existing
		score float64
	}
	all := []scored{}
	base := normalizeText(candidate.Stem)
	for _, item := range pool {
		score := jaccard(base, normalizeText(item.Stem))
		if score >= SimilarityThreshold {
			all = append(all, scored{item: item, score: score})
		}
	}
	sort.SliceStable(all, func(i, j int) bool { return all[i].score > all[j].score })
	limit := NeighborLimit
	if len(all) < limit {
		limit = len(all)
	}
	out := make([]Existing, 0, limit)
	for _, item := range all[:limit] {
		out = append(out, item.item)
	}
	return out
}

// jaccard 用字符二元组计算相似度，避免依赖分词。
func jaccard(left, right string) float64 {
	if left == "" || right == "" {
		return 0
	}
	a, b := bigrams(left), bigrams(right)
	if len(a) == 0 || len(b) == 0 {
		return 0
	}
	inter := 0
	for gram := range a {
		if b[gram] {
			inter++
		}
	}
	union := len(a) + len(b) - inter
	if union == 0 {
		return 0
	}
	return float64(inter) / float64(union)
}

func bigrams(value string) map[string]bool {
	runes := []rune(value)
	out := map[string]bool{}
	if len(runes) < 2 {
		out[string(runes)] = true
		return out
	}
	for i := 0; i+1 < len(runes); i++ {
		out[string(runes[i:i+2])] = true
	}
	return out
}

// normalizedKey 是判重的规范化键：题型 + 规范化题干 + 规范化答案。
func normalizedKey(candidate Candidate) string {
	return candidate.Type + "|" + normalizeText(candidate.Stem) + "|" + normalizeAnswer(candidate.Answer)
}

func normalizedKeyOf(item Existing) string {
	return item.Type + "|" + normalizeText(item.Stem) + "|" + normalizeAnswer(item.Answer)
}

// normalizeAnswer 去掉答案 JSON 的外层引号与空白，使 `"A"` 与 `" a "` 等价。
func normalizeAnswer(raw json.RawMessage) string {
	var text string
	if err := json.Unmarshal(raw, &text); err == nil {
		return normalizeText(text)
	}
	return normalizeText(strings.TrimSpace(string(raw)))
}

func noDuplicate() Report {
	return Report{
		Overall:     VerdictPass,
		RuleVersion: RuleVersion,
		Checks:      []Check{{Code: CodeDuplicate, Status: VerdictPass, Reason: "未发现重复题目"}},
	}
}

func duplicateReport(id, reason string) Report {
	return Report{
		Overall:      VerdictFail,
		RuleVersion:  RuleVersion,
		JudgeVersion: DedupJudgeVersion,
		DuplicateOf:  id,
		Checks:       []Check{{Code: CodeDuplicate, Status: VerdictFail, Reason: reason}},
	}
}

func duplicateInconclusive(reason string) Report {
	return Report{
		Overall:     VerdictInconclusive,
		RuleVersion: RuleVersion,
		Checks:      []Check{{Code: CodeDuplicate, Status: VerdictInconclusive, Reason: reason}},
	}
}
