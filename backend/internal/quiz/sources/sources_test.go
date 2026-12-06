package sources

import (
	"errors"
	"reflect"
	"testing"
)

func codeOf(t *testing.T, err error) string {
	t.Helper()
	var validation *ValidationError
	if !errors.As(err, &validation) {
		t.Fatalf("期望 ValidationError，实际 %v", err)
	}
	return validation.Code
}

func TestParseValidPlan(t *testing.T) {
	plan, err := Parse([]Selection{
		{HandoutID: "h1", Scopes: []Scope{{Kind: KindPDFPage, Start: 1, End: 3}, {Kind: KindPDFPage, Start: 2, End: 5}}},
		{HandoutID: "h2", Scopes: []Scope{{Kind: KindAll}}},
		{HandoutID: "h1", Scopes: []Scope{{Kind: KindPDFPage, Start: 6, End: 6}}},
	})
	if err != nil {
		t.Fatalf("合法输入不应报错: %v", err)
	}
	if plan.HandoutCount() != 2 {
		t.Fatalf("应去重为 2 份讲义，实际 %d", plan.HandoutCount())
	}
	if plan.Handouts[0].HandoutID != "h1" || plan.Handouts[1].HandoutID != "h2" {
		t.Fatalf("讲义顺序应按首次出现: %+v", plan.Handouts)
	}
	want := []Range{{Kind: KindPDFPage, Start: 1, End: 6}}
	if !reflect.DeepEqual(plan.Handouts[0].Ranges, want) {
		t.Fatalf("重叠与相邻区间应合并为 %v，实际 %v", want, plan.Handouts[0].Ranges)
	}
	if !plan.Handouts[1].All {
		t.Fatal("整份讲义应标记 All")
	}
}

func TestParseRejectsInvalidInput(t *testing.T) {
	many := make([]Selection, 0, MaxSelections+1)
	for i := 0; i <= MaxSelections; i++ {
		many = append(many, Selection{HandoutID: "h", Scopes: []Scope{{Kind: KindAll}}})
	}
	eleven := make([]Selection, 0, MaxHandouts+1)
	for i := 0; i <= MaxHandouts; i++ {
		eleven = append(eleven, Selection{HandoutID: string(rune('a' + i)), Scopes: []Scope{{Kind: KindAll}}})
	}
	cases := []struct {
		name       string
		selections []Selection
		code       string
	}{
		{"空来源", nil, "VALIDATION_ERROR"},
		{"超过 30 条", many, "VALIDATION_ERROR"},
		{"超过 10 份讲义", eleven, "VALIDATION_ERROR"},
		{"讲义标识为空", []Selection{{HandoutID: "  ", Scopes: []Scope{{Kind: KindAll}}}}, "VALIDATION_ERROR"},
		{"缺少范围", []Selection{{HandoutID: "h1"}}, "VALIDATION_ERROR"},
		{"未知范围类型", []Selection{{HandoutID: "h1", Scopes: []Scope{{Kind: "epub_chapter"}}}}, "UNSUPPORTED_SCOPE"},
		{"整份带上下界", []Selection{{HandoutID: "h1", Scopes: []Scope{{Kind: KindAll, Start: 1, End: 2}}}}, "VALIDATION_ERROR"},
		{"整份与区间混用", []Selection{{HandoutID: "h1", Scopes: []Scope{{Kind: KindAll}, {Kind: KindPDFPage, Start: 1, End: 2}}}}, "VALIDATION_ERROR"},
		{"区间与整份混用", []Selection{
			{HandoutID: "h1", Scopes: []Scope{{Kind: KindPDFPage, Start: 1, End: 2}}},
			{HandoutID: "h1", Scopes: []Scope{{Kind: KindAll}}},
		}, "VALIDATION_ERROR"},
		{"下界为零", []Selection{{HandoutID: "h1", Scopes: []Scope{{Kind: KindPDFPage, Start: 0, End: 2}}}}, "VALIDATION_ERROR"},
		{"上界小于下界", []Selection{{HandoutID: "h1", Scopes: []Scope{{Kind: KindPDFPage, Start: 5, End: 2}}}}, "VALIDATION_ERROR"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := Parse(tc.selections); err == nil {
				t.Fatal("应当被拒绝")
			} else if got := codeOf(t, err); got != tc.code {
				t.Fatalf("错误码 = %s，期望 %s", got, tc.code)
			}
		})
	}
}

func TestMergeRangesBoundary(t *testing.T) {
	span := func(start, end int) Range { return Range{Kind: KindPDFPage, Start: start, End: end} }
	cases := []struct {
		name  string
		input []Range
		want  []Range
	}{
		{"空", nil, nil},
		{"单个", []Range{span(3, 4)}, []Range{span(3, 4)}},
		{"重叠合并", []Range{span(1, 3), span(2, 5)}, []Range{span(1, 5)}},
		{"相邻合并", []Range{span(5, 6), span(1, 4)}, []Range{span(1, 6)}},
		{"不相邻保留", []Range{span(1, 2), span(5, 6)}, []Range{span(1, 2), span(5, 6)}},
		{"包含关系", []Range{span(1, 10), span(3, 5)}, []Range{span(1, 10)}},
		{"单页", []Range{span(7, 7)}, []Range{span(7, 7)}},
		{"不同范围类型不合并", []Range{
			{Kind: KindPDFPage, Start: 1, End: 3},
			{Kind: KindPPTSlide, Start: 2, End: 4},
		}, []Range{
			{Kind: KindPDFPage, Start: 1, End: 3},
			{Kind: KindPPTSlide, Start: 2, End: 4},
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := MergeRanges(tc.input); !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("MergeRanges = %v，期望 %v", got, tc.want)
			}
		})
	}
}

func TestLocatorTypeMapping(t *testing.T) {
	cases := map[string]string{
		KindPDFPage:       "page",
		KindPPTSlide:      "slide",
		KindWordParagraph: "paragraph",
		KindTXTLine:       "line",
		KindAll:           "",
		"unknown":         "",
	}
	for kind, want := range cases {
		if got := LocatorType(kind); got != want {
			t.Fatalf("LocatorType(%s) = %q，期望 %q", kind, got, want)
		}
	}
}

func TestSupportsFollowsHandoutFormat(t *testing.T) {
	cases := []struct {
		filename string
		kind     string
		want     bool
	}{
		{"讲义.pdf", KindPDFPage, true},
		{"讲义.pdf", KindPPTSlide, false},
		{"讲义.PDF", KindPDFPage, true},
		{"课件.pptx", KindPPTSlide, true},
		{"课件.ppt", KindPPTSlide, true},
		{"文档.docx", KindWordParagraph, true},
		{"文档.doc", KindWordParagraph, true},
		{"笔记.md", KindTXTLine, true},
		{"笔记.txt", KindTXTLine, true},
		{"讲义.pdf", KindAll, true},
		{"讲义.pdf", KindTXTLine, false},
		{"readme", KindAll, true},
		{"readme", KindPDFPage, false},
	}
	for _, tc := range cases {
		if got := Supports(tc.filename, tc.kind); got != tc.want {
			t.Fatalf("Supports(%s, %s) = %v，期望 %v", tc.filename, tc.kind, got, tc.want)
		}
	}
}

func TestSupportedKinds(t *testing.T) {
	if got := SupportedKinds("讲义.pdf"); !reflect.DeepEqual(got, []string{KindAll, KindPDFPage}) {
		t.Fatalf("PDF 支持的类型 = %v", got)
	}
	if got := SupportedKinds("未知.bin"); !reflect.DeepEqual(got, []string{KindAll}) {
		t.Fatalf("未知格式只支持整份，实际 %v", got)
	}
}
