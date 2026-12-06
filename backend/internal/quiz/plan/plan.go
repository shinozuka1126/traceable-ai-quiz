// Package plan 负责组卷的题位计划：校验整数配额，按固定顺序把题型与难度逐位配对，
// 并把计划与运行记录在同一事务内持久化。
//
// 设计约束（design.md D4）：题型与难度各自按固定顺序展开成序列，再逐位配对，
// 因此同一请求必然得到同一计划，重试不改变配额。
package plan

import "fmt"

// 固定顺序。改变顺序会改变题位计划，属于契约变更，必须同步 design.md。
var (
	typeOrder       = []string{"single_choice", "true_false", "fill_blank"}
	difficultyOrder = []string{"easy", "medium", "hard"}
)

// 契约上限。
const (
	MinQuestions = 1
	MaxQuestions = 30
)

// Error 携带契约错误码，传输层据此返回 422 并指出字段。
type Error struct {
	Code   string
	Field  string
	Reason string
}

func (e *Error) Error() string { return e.Reason }

func invalid(field, reason string) error {
	return &Error{Code: "VALIDATION_ERROR", Field: field, Reason: reason}
}

// Quotas 是请求中的题型与难度配额。
type Quotas struct {
	QuestionCount    int
	TypeCounts       map[string]int
	DifficultyCounts map[string]int
}

// Slot 是一个题位：固定题型与难度，序号从 0 开始。
type Slot struct {
	Ordinal    int
	Type       string
	Difficulty string
}

// Expand 校验配额并生成题位计划。
func Expand(quotas Quotas) ([]Slot, error) {
	if quotas.QuestionCount < MinQuestions || quotas.QuestionCount > MaxQuestions {
		return nil, invalid("question_count", fmt.Sprintf("题量须为 %d–%d", MinQuestions, MaxQuestions))
	}
	types, err := expandCounts("type_counts", quotas.TypeCounts, typeOrder, quotas.QuestionCount)
	if err != nil {
		return nil, err
	}
	difficulties, err := expandCounts("difficulty_counts", quotas.DifficultyCounts, difficultyOrder, quotas.QuestionCount)
	if err != nil {
		return nil, err
	}
	slots := make([]Slot, quotas.QuestionCount)
	for index := range slots {
		slots[index] = Slot{Ordinal: index, Type: types[index], Difficulty: difficulties[index]}
	}
	return slots, nil
}

// expandCounts 校验某类配额：键集合必须与固定顺序一致、每项非负且不超过题量、总和等于题量。
func expandCounts(field string, counts map[string]int, order []string, total int) ([]string, error) {
	if len(counts) == 0 {
		return nil, invalid(field, "必须给出完整配额")
	}
	for key := range counts {
		if !contains(order, key) {
			return nil, invalid(field+"."+key, "未知取值")
		}
	}
	sum := 0
	for _, key := range order {
		count, ok := counts[key]
		if !ok {
			return nil, invalid(field+"."+key, "缺少配额")
		}
		if count < 0 || count > total {
			return nil, invalid(field+"."+key, "配额必须在 0 与题量之间")
		}
		sum += count
	}
	if sum != total {
		return nil, invalid(field, fmt.Sprintf("配额之和 %d 与题量 %d 不一致", sum, total))
	}
	expanded := make([]string, 0, total)
	for _, key := range order {
		for i := 0; i < counts[key]; i++ {
			expanded = append(expanded, key)
		}
	}
	return expanded, nil
}

func contains(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}

// Types 返回题型固定顺序的副本，供展示与测试使用。
func Types() []string { return append([]string(nil), typeOrder...) }

// Difficulties 返回难度固定顺序的副本。
func Difficulties() []string { return append([]string(nil), difficultyOrder...) }

// 运行状态枚举，与契约一致。
var runStatuses = []string{"queued", "running", "succeeded", "partial", "failed", "cancelled"}

// RunStatuses 返回任务状态枚举的副本。
func RunStatuses() []string { return append([]string(nil), runStatuses...) }

// ValidRunStatus 判断状态是否在枚举内；空串表示不过滤，由调用方另行处理。
func ValidRunStatus(status string) bool { return contains(runStatuses, status) }

// Tally 统计计划中每个题型与难度的数量，用于与请求配额对账。
func Tally(slots []Slot) (types, difficulties map[string]int) {
	types = map[string]int{}
	difficulties = map[string]int{}
	for _, slot := range slots {
		types[slot.Type]++
		difficulties[slot.Difficulty]++
	}
	return types, difficulties
}
