// Package focus 提供「本次重点考点」的归一化匹配与覆盖计算。
//
// 生成侧（题位绑定与候选校验）、覆盖视图与定向换题必须共用同一套判定，
// 否则会出现「生成时算命中、界面上算未覆盖」的自相矛盾。
package focus

import (
	"strings"
)

// Normalize 去掉全部空白并转小写，用于宽松比较。
// 中文不受大小写影响，但英文知识点大小写写法不一致很常见。
func Normalize(value string) string {
	var builder strings.Builder
	for _, r := range value {
		if r == ' ' || r == '\t' || r == '\n' || r == '\r' || r == '\u3000' {
			continue
		}
		builder.WriteRune(r)
	}
	return strings.ToLower(builder.String())
}

// Matches 判断知识点集合是否命中某个重点：归一化后任一方包含另一方即命中。
// 空重点或空知识点一律不命中。
func Matches(knowledgePoints []string, point string) bool {
	target := Normalize(point)
	if target == "" {
		return false
	}
	for _, knowledge := range knowledgePoints {
		candidate := Normalize(knowledge)
		if candidate == "" {
			continue
		}
		if strings.Contains(candidate, target) || strings.Contains(target, candidate) {
			return true
		}
	}
	return false
}

// PointForSlot 返回第 ordinal 个题位（从 0 起）应考查的重点。
// 无重点时返回空串；否则按序号轮流分配，保证每个重点都有题位。
func PointForSlot(points []string, ordinal int) string {
	if len(points) == 0 {
		return ""
	}
	if ordinal < 0 {
		ordinal = 0
	}
	return points[ordinal%len(points)]
}

// CoverageEntry 是一个重点的覆盖情况。
type CoverageEntry struct {
	Point   string   `json:"point"`
	ItemIDs []string `json:"item_ids"`
	Covered bool     `json:"covered"`
}

// Coverage 按重点顺序计算覆盖；items 的键是题目 ID，值是该题的知识点。
func Coverage(points []string, items map[string][]string) []CoverageEntry {
	if len(points) == 0 {
		return []CoverageEntry{}
	}
	entries := make([]CoverageEntry, 0, len(points))
	for _, point := range points {
		entry := CoverageEntry{Point: point, ItemIDs: []string{}}
		for itemID, knowledgePoints := range items {
			if Matches(knowledgePoints, point) {
				entry.ItemIDs = append(entry.ItemIDs, itemID)
			}
		}
		entry.Covered = len(entry.ItemIDs) > 0
		entries = append(entries, entry)
	}
	return entries
}

// ValidatePoints 校验提交的重点列表：非空、去空白后不重复、每个 1–50 字、最多 10 个。
// 返回归一化后的列表与错误信息。
func ValidatePoints(raw []string) ([]string, string) {
	if len(raw) == 0 {
		return nil, ""
	}
	if len(raw) > 10 {
		return nil, "focus_points 最多 10 个"
	}
	seen := make(map[string]bool, len(raw))
	out := make([]string, 0, len(raw))
	for _, item := range raw {
		trimmed := strings.TrimSpace(item)
		if trimmed == "" {
			return nil, "focus_points 不能包含空串"
		}
		if len([]rune(trimmed)) > 50 {
			return nil, "focus_points 每项最多 50 字"
		}
		key := Normalize(trimmed)
		if seen[key] {
			return nil, "focus_points 不能重复"
		}
		seen[key] = true
		out = append(out, trimmed)
	}
	return out, ""
}

// Contains 判断某个重点是否在声明列表里（归一化比较）。
func Contains(points []string, point string) bool {
	target := Normalize(point)
	if target == "" {
		return false
	}
	for _, item := range points {
		if Normalize(item) == target {
			return true
		}
	}
	return false
}
