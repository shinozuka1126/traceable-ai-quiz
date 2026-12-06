// Package evalcompare 执行配置对比实验并汇总重复结果。
//
// 约束（evaluation.md）：同一实验内样本、来源与参数保持一致，只让提示词版本与
// 语义自检开关作为自变量；默认每个配置重复 3 次；报告必须记录配置差异，
// 并给出每次结果与汇总，避免只挑最好的一次。
package evalcompare

import (
	"context"
	"fmt"
	"sort"

	"traceable-ai-quiz/internal/quiz/evaldriver"
)

// Variant 是一个实验配置。
type Variant struct {
	Name          string
	PromptVersion string
	SemanticCheck bool
}

// Runner 执行一次实验并返回驱动报告。
type Runner interface {
	Run(ctx context.Context, cases []evaldriver.Case) (evaldriver.Report, error)
}

// RunnerFactory 按配置构造 Runner。
type RunnerFactory func(variant Variant) Runner

// RunResult 是一次重复的结果。
type RunResult struct {
	Variant   string `json:"variant"`
	Repeat    int    `json:"repeat"`
	Status    string `json:"status"`
	Accepted  int    `json:"accepted"`
	Rejected  int    `json:"rejected"`
	CaseCount int    `json:"case_count"`
}

// Summary 是一个配置的重复汇总。
type Summary struct {
	Variant      string  `json:"variant"`
	Repeats      int     `json:"repeats"`
	AcceptedMean float64 `json:"accepted_mean"`
	AcceptedMin  int     `json:"accepted_min"`
	AcceptedMax  int     `json:"accepted_max"`
	Stable       bool    `json:"stable"`
}

// Report 是对比实验报告。
type Report struct {
	Samples    int         `json:"samples"`
	Repeats    int         `json:"repeats"`
	ConfigDiff []string    `json:"config_diff"`
	Runs       []RunResult `json:"runs"`
	Summaries  []Summary   `json:"summaries"`
}

// Run 执行全部配置的全部重复。任一配置未执行即为错误，不静默跳过。
func Run(ctx context.Context, cases []evaldriver.Case, variants []Variant, repeats int, factory RunnerFactory) (Report, error) {
	if len(variants) == 0 {
		return Report{}, fmt.Errorf("至少需要一个实验配置")
	}
	if repeats <= 0 {
		repeats = 3
	}
	report := Report{Samples: len(cases), Repeats: repeats, ConfigDiff: configDiff(variants)}
	for _, variant := range variants {
		runner := factory(variant)
		if runner == nil {
			return report, fmt.Errorf("配置 %s 没有可用的执行器", variant.Name)
		}
		for repeat := 1; repeat <= repeats; repeat++ {
			result, err := runner.Run(ctx, cases)
			if err != nil {
				return report, fmt.Errorf("配置 %s 第 %d 次执行失败: %w", variant.Name, repeat, err)
			}
			if result.DatasetID != "" && len(result.Cases) != len(cases) {
				return report, fmt.Errorf("配置 %s 第 %d 次返回 %d 条用例，期望 %d 条",
					variant.Name, repeat, len(result.Cases), len(cases))
			}
			accepted, rejected, status := aggregate(result)
			report.Runs = append(report.Runs, RunResult{
				Variant: variant.Name, Repeat: repeat, Status: status,
				Accepted: accepted, Rejected: rejected, CaseCount: len(result.Cases),
			})
		}
	}
	report.Summaries = summarize(report.Runs, variants, repeats)
	return report, nil
}

// configDiff 记录自变量，便于报告说明比较的是什么。
func configDiff(variants []Variant) []string {
	diff := []string{}
	different := false
	for index := 1; index < len(variants); index++ {
		if variants[index].PromptVersion != variants[0].PromptVersion {
			different = true
		}
		if variants[index].SemanticCheck != variants[0].SemanticCheck {
			different = true
		}
	}
	if !different {
		return diff
	}
	for _, variant := range variants {
		diff = append(diff, fmt.Sprintf("%s: prompt=%s semantic_check=%t",
			variant.Name, variant.PromptVersion, variant.SemanticCheck))
	}
	return diff
}

func aggregate(report evaldriver.Report) (int, int, string) {
	accepted, rejected, failed := 0, 0, 0
	for _, item := range report.Cases {
		accepted += item.Accepted
		rejected += item.Rejected
		if item.Status == "failed" || item.Status == "partial" {
			failed++
		}
	}
	status := "succeeded"
	if failed > 0 {
		status = "partial"
	}
	if failed == len(report.Cases) && len(report.Cases) > 0 {
		status = "failed"
	}
	return accepted, rejected, status
}

func summarize(runs []RunResult, variants []Variant, repeats int) []Summary {
	out := make([]Summary, 0, len(variants))
	for _, variant := range variants {
		values := []int{}
		for _, run := range runs {
			if run.Variant == variant.Name {
				values = append(values, run.Accepted)
			}
		}
		summary := Summary{Variant: variant.Name, Repeats: len(values)}
		if len(values) == 0 {
			out = append(out, summary)
			continue
		}
		sorted := append([]int(nil), values...)
		sort.Ints(sorted)
		total := 0
		for _, value := range values {
			total += value
		}
		summary.AcceptedMean = float64(total) / float64(len(values))
		summary.AcceptedMin = sorted[0]
		summary.AcceptedMax = sorted[len(sorted)-1]
		summary.Stable = summary.AcceptedMin == summary.AcceptedMax
		if repeats > 0 && len(values) != repeats {
			summary.Stable = false
		}
		out = append(out, summary)
	}
	return out
}
