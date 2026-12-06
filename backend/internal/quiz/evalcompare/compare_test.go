package evalcompare

import (
	"context"
	"errors"
	"testing"

	"traceable-ai-quiz/internal/quiz/evaldriver"
)

// fakeRunner 记录调用并返回预设结果。
type fakeRunner struct {
	accepted int
	status   string
	calls    *int
	fail     bool
}

func (f *fakeRunner) Run(_ context.Context, cases []evaldriver.Case) (evaldriver.Report, error) {
	if f.calls != nil {
		*f.calls++
	}
	if f.fail {
		return evaldriver.Report{}, errors.New("网关失败")
	}
	report := evaldriver.Report{DatasetID: "ds"}
	for _, item := range cases {
		report.Cases = append(report.Cases, evaldriver.CaseResult{
			ID: item.ID, Status: f.status, Accepted: f.accepted,
		})
	}
	return report, nil
}

func sampleCases(n int) []evaldriver.Case {
	out := make([]evaldriver.Case, 0, n)
	for i := 0; i < n; i++ {
		out = append(out, evaldriver.Case{ID: "case-" + string(rune('a'+i)), QuestionCount: 1})
	}
	return out
}

func twoVariants() []Variant {
	return []Variant{
		{Name: "baseline", PromptVersion: "v1", SemanticCheck: true},
		{Name: "semantic-off", PromptVersion: "v1", SemanticCheck: false},
	}
}

func TestRunsEachVariantThreeTimes(t *testing.T) {
	var calls int
	report, err := Run(context.Background(), sampleCases(2), twoVariants(), 3, func(Variant) Runner {
		return &fakeRunner{accepted: 1, status: "succeeded", calls: &calls}
	})
	if err != nil {
		t.Fatalf("对比失败: %v", err)
	}
	if len(report.Runs) != 6 {
		t.Fatalf("2 配置 × 3 次应为 6 次执行，实际 %d", len(report.Runs))
	}
	if calls != 6 {
		t.Fatalf("执行器调用次数 = %d", calls)
	}
	for _, run := range report.Runs {
		if run.CaseCount != 2 {
			t.Fatalf("每次都应使用相同样本（2 条），实际 %d", run.CaseCount)
		}
	}
}

func TestSummariesAggregateRepeats(t *testing.T) {
	counts := map[string]int{"baseline": 0}
	_ = counts
	report, err := Run(context.Background(), sampleCases(1), twoVariants(), 3, func(variant Variant) Runner {
		accepted := 1
		if variant.Name == "semantic-off" {
			accepted = 2
		}
		return &fakeRunner{accepted: accepted, status: "succeeded"}
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(report.Summaries) != 2 {
		t.Fatalf("应有两个配置的汇总，实际 %d", len(report.Summaries))
	}
	for _, summary := range report.Summaries {
		if summary.Repeats != 3 {
			t.Fatalf("%s 重复次数 = %d", summary.Variant, summary.Repeats)
		}
		if !summary.Stable {
			t.Fatalf("%s 三次结果应稳定: %+v", summary.Variant, summary)
		}
	}
	if report.Summaries[0].AcceptedMean != 1 || report.Summaries[1].AcceptedMean != 2 {
		t.Fatalf("接受数汇总不正确: %+v", report.Summaries)
	}
}

// 配置差异必须写进报告，便于说明比较的是什么。
func TestConfigDiffRecorded(t *testing.T) {
	report, err := Run(context.Background(), sampleCases(1), twoVariants(), 1, func(Variant) Runner {
		return &fakeRunner{accepted: 1, status: "succeeded"}
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(report.ConfigDiff) != 2 {
		t.Fatalf("应记录两个配置的差异，实际 %+v", report.ConfigDiff)
	}
	joined := report.ConfigDiff[0] + report.ConfigDiff[1]
	if !contains(joined, "semantic_check=true") || !contains(joined, "semantic_check=false") {
		t.Fatalf("差异记录不完整: %+v", report.ConfigDiff)
	}
}

func TestNoDiffWhenVariantsIdentical(t *testing.T) {
	same := []Variant{{Name: "a", PromptVersion: "v1"}, {Name: "b", PromptVersion: "v1"}}
	report, err := Run(context.Background(), sampleCases(1), same, 1, func(Variant) Runner {
		return &fakeRunner{accepted: 1, status: "succeeded"}
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(report.ConfigDiff) != 0 {
		t.Fatalf("配置一致时不应有差异记录: %+v", report.ConfigDiff)
	}
}

// 任一配置失败即整体失败，不静默丢弃。
func TestFailureAbortsComparison(t *testing.T) {
	_, err := Run(context.Background(), sampleCases(1), twoVariants(), 2, func(variant Variant) Runner {
		return &fakeRunner{accepted: 1, status: "succeeded", fail: variant.Name == "semantic-off"}
	})
	if err == nil {
		t.Fatal("配置失败应让整体失败")
	}
}

func TestRejectsEmptyVariants(t *testing.T) {
	if _, err := Run(context.Background(), sampleCases(1), nil, 3, func(Variant) Runner { return &fakeRunner{} }); err == nil {
		t.Fatal("空配置列表应被拒绝")
	}
}

func contains(haystack, needle string) bool {
	return len(haystack) >= len(needle) && (func() bool {
		for i := 0; i+len(needle) <= len(haystack); i++ {
			if haystack[i:i+len(needle)] == needle {
				return true
			}
		}
		return false
	})()
}
