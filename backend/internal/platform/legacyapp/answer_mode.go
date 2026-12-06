package legacyapp

import "strings"

// 问答场景：按请求选择是否套用「解题引导」。
//
// 默认 guided 保持学生向的引导行为；教师查阅与自动评测用 direct 直接给结论。
// 这是请求级开关，不是把平台技能默认关掉——同一班级里两种场景可并存。
const (
	AnswerModeGuided = "guided"
	AnswerModeDirect = "direct"
)

// directAnswerDirective 追加到系统提示末尾，明确本次允许直接作答。
const directAnswerDirective = "本次为直答场景：直接给出结论与依据，保留材料编号 [n]；" +
	"不要使用“请自查”“不直接公布答案”这类引导式表述。"

// normalizeAnswerMode 校验并归一化场景参数；空值按 guided 处理。
func normalizeAnswerMode(raw string) (string, bool) {
	switch strings.TrimSpace(raw) {
	case "", AnswerModeGuided:
		return AnswerModeGuided, true
	case AnswerModeDirect:
		return AnswerModeDirect, true
	default:
		return "", false
	}
}

// withoutGuidanceSkill 在直答场景下去掉「解题引导」技能，其余技能保持不变。
func withoutGuidanceSkill(skills []promptRow) []promptRow {
	if len(skills) == 0 {
		return skills
	}
	out := make([]promptRow, 0, len(skills))
	for _, skill := range skills {
		if skill.Name == guidanceSkillName {
			continue
		}
		out = append(out, skill)
	}
	return out
}
