// Package sources 负责组卷的选材层：解析并校验讲义范围、把 API 的范围类型映射到
// 知识库定位类型、按稳定顺序取候选切片。
//
// 本文件只做纯逻辑（不查库），便于用表驱动用例覆盖边界；数据库访问见 store.go。
package sources

import (
	"fmt"
	"sort"
	"strings"
)

// 契约里允许的范围类型。
const (
	KindAll           = "all"
	KindPDFPage       = "pdf_page"
	KindPPTSlide      = "ppt_slide"
	KindWordParagraph = "word_paragraph"
	KindTXTLine       = "txt_line"
)

// 每个范围类型对应的 knowledge_chunks.locator.type。
var locatorTypeByKind = map[string]string{
	KindPDFPage:       "page",
	KindPPTSlide:      "slide",
	KindWordParagraph: "paragraph",
	KindTXTLine:       "line",
}

// 契约上限。
const (
	MaxSelections     = 30 // sources 数组最多 30 条
	MaxHandouts       = 10 // 去重后最多 10 份讲义
	MaxQuestions      = 30
	MinQuestions      = 1
	MaxKnowledgePoint = 50
)

// Selection 是请求中的一条来源记录。
type Selection struct {
	HandoutID string
	Scopes    []Scope
}

// Scope 是一条范围。All 为真时 Start/End 无意义。
type Scope struct {
	Kind  string
	Start int
	End   int
}

// Range 是同一范围类型下的闭区间。不同范围类型不会互相合并。
type Range struct {
	Kind  string
	Start int
	End   int
}

// HandoutPlan 是一份讲义的选材计划。
type HandoutPlan struct {
	HandoutID string
	All       bool
	Ranges    []Range
}

// Plan 是按首次出现顺序去重后的选材计划。
type Plan struct {
	Handouts []HandoutPlan
}

// ValidationError 携带契约错误码，传输层据此返回 422 并给出字段。
type ValidationError struct {
	Code   string
	Field  string
	Reason string
}

func (e *ValidationError) Error() string { return e.Reason }

func invalid(field, reason string) error {
	return &ValidationError{Code: "VALIDATION_ERROR", Field: field, Reason: reason}
}

// UnsupportedScope 表示定位类型不受该讲义格式支持。
func UnsupportedScope(field, reason string) error {
	return &ValidationError{Code: "UNSUPPORTED_SCOPE", Field: field, Reason: reason}
}

// SourceEmpty 表示请求范围内没有可用素材。
func SourceEmpty(field, reason string) error {
	return &ValidationError{Code: "SOURCE_EMPTY", Field: field, Reason: reason}
}

// LocatorType 返回范围类型对应的知识库定位类型；未知类型返回空串。
func LocatorType(kind string) string { return locatorTypeByKind[kind] }

// validKind 判断范围类型是否在契约枚举内。
func validKind(kind string) bool {
	if kind == KindAll {
		return true
	}
	_, ok := locatorTypeByKind[kind]
	return ok
}

// Parse 校验并规整 sources：限制条数、去重讲义、合并重叠范围、拒绝 all 与范围混用。
func Parse(selections []Selection) (*Plan, error) {
	if len(selections) == 0 {
		return nil, invalid("sources", "至少需要 1 条讲义范围")
	}
	if len(selections) > MaxSelections {
		return nil, invalid("sources", fmt.Sprintf("来源不超过 %d 条", MaxSelections))
	}

	order := []string{}
	byHandout := map[string]*HandoutPlan{}
	for index, selection := range selections {
		field := fmt.Sprintf("sources[%d]", index)
		handoutID := strings.TrimSpace(selection.HandoutID)
		if handoutID == "" {
			return nil, invalid(field+".handout_id", "讲义标识不能为空")
		}
		if len(selection.Scopes) == 0 {
			return nil, invalid(field+".scope", "每条来源必须给出范围")
		}
		plan, seen := byHandout[handoutID]
		if !seen {
			plan = &HandoutPlan{HandoutID: handoutID}
			byHandout[handoutID] = plan
			order = append(order, handoutID)
		}
		for scopeIndex, scope := range selection.Scopes {
			scopeField := fmt.Sprintf("%s.scope[%d]", field, scopeIndex)
			if !validKind(scope.Kind) {
				return nil, UnsupportedScope(scopeField, "不支持的范围类型 "+scope.Kind)
			}
			if scope.Kind == KindAll {
				if scope.Start != 0 || scope.End != 0 {
					return nil, invalid(scopeField, "整份讲义范围不接受 start/end")
				}
				if plan.All || len(plan.Ranges) > 0 {
					return nil, invalid(scopeField, "同一讲义不能把整份与区间混用")
				}
				plan.All = true
				continue
			}
			if plan.All {
				return nil, invalid(scopeField, "同一讲义不能把整份与区间混用")
			}
			if scope.Start < 1 || scope.End < 1 {
				return nil, invalid(scopeField, "区间上下界必须为正整数")
			}
			if scope.End < scope.Start {
				return nil, invalid(scopeField, "区间上界不能小于下界")
			}
			plan.Ranges = append(plan.Ranges, Range{Kind: scope.Kind, Start: scope.Start, End: scope.End})
		}
	}

	if len(order) > MaxHandouts {
		return nil, invalid("sources", fmt.Sprintf("去重后不超过 %d 份讲义", MaxHandouts))
	}

	plan := &Plan{Handouts: make([]HandoutPlan, 0, len(order))}
	for _, handoutID := range order {
		item := byHandout[handoutID]
		if !item.All {
			item.Ranges = MergeRanges(item.Ranges)
		}
		plan.Handouts = append(plan.Handouts, *item)
	}
	return plan, nil
}

// MergeRanges 按范围类型分组，排序并合并重叠或相邻的闭区间；输入不被修改。
func MergeRanges(ranges []Range) []Range {
	if len(ranges) == 0 {
		return nil
	}
	sorted := make([]Range, len(ranges))
	copy(sorted, ranges)
	sort.Slice(sorted, func(i, j int) bool {
		if sorted[i].Kind != sorted[j].Kind {
			return sorted[i].Kind < sorted[j].Kind
		}
		if sorted[i].Start != sorted[j].Start {
			return sorted[i].Start < sorted[j].Start
		}
		return sorted[i].End < sorted[j].End
	})
	merged := []Range{sorted[0]}
	for _, current := range sorted[1:] {
		last := &merged[len(merged)-1]
		if current.Kind == last.Kind && current.Start <= last.End+1 {
			if current.End > last.End {
				last.End = current.End
			}
			continue
		}
		merged = append(merged, current)
	}
	return merged
}

// HandoutCount 返回计划涉及的讲义数。
func (p *Plan) HandoutCount() int { return len(p.Handouts) }

// Supports 判断某讲义格式是否支持给定的范围类型。all 永远支持。
// 依据扩展名判定：基础平台按扩展名决定解析器，定位类型随之固定。
func Supports(filename, kind string) bool {
	if kind == KindAll {
		return true
	}
	lower := strings.ToLower(filename)
	switch {
	case strings.HasSuffix(lower, ".pdf"):
		return kind == KindPDFPage
	case strings.HasSuffix(lower, ".ppt") || strings.HasSuffix(lower, ".pptx"):
		return kind == KindPPTSlide
	case strings.HasSuffix(lower, ".doc") || strings.HasSuffix(lower, ".docx"):
		return kind == KindWordParagraph
	case strings.HasSuffix(lower, ".txt") || strings.HasSuffix(lower, ".md"):
		return kind == KindTXTLine
	default:
		return false
	}
}

// SupportedKinds 返回讲义支持的范围类型，供工作台展示可选项。
func SupportedKinds(filename string) []string {
	kinds := []string{KindAll}
	for _, kind := range []string{KindPDFPage, KindPPTSlide, KindWordParagraph, KindTXTLine} {
		if Supports(filename, kind) {
			kinds = append(kinds, kind)
		}
	}
	return kinds
}
