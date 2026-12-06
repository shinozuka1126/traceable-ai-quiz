// Package evalmetrics 按 docs/evaluation.md 的定义计算质量指标。
//
// 统一约定：每项都带 numerator、denominator、sample_count、value 与 missing_reason；
// 分母为 0 时 value 为 null（缺失），不能当作 0 或 100%。
package evalmetrics

import "fmt"

// MissingEmpty 表示分母为空，指标缺失。
const MissingEmpty = "empty_denominator"

// Metric 是一个指标值。
type Metric struct {
	Numerator     float64  `json:"numerator"`
	Denominator   float64  `json:"denominator"`
	SampleCount   int      `json:"sample_count"`
	Value         *float64 `json:"value"`
	MissingReason string   `json:"missing_reason,omitempty"`
}

func ratio(numerator, denominator float64, samples int) Metric {
	if denominator == 0 {
		return Metric{Numerator: numerator, Denominator: denominator, SampleCount: samples, Value: nil, MissingReason: MissingEmpty}
	}
	value := numerator / denominator
	return Metric{Numerator: numerator, Denominator: denominator, SampleCount: samples, Value: &value}
}

// mean 对每个样本的比率做宏平均；样本为空时缺失。
func mean(values []float64) Metric {
	if len(values) == 0 {
		return Metric{SampleCount: 0, Value: nil, MissingReason: MissingEmpty}
	}
	sum := 0.0
	for _, value := range values {
		sum += value
	}
	return ratio(sum, float64(len(values)), len(values))
}

// DeliveryCompletion 是审核通过的最终题数 / 请求题数（跨任务微平均）。
func DeliveryCompletion(accepted, requested int) Metric {
	return ratio(float64(accepted), float64(requested), requested)
}

// CandidateUsability 是可用的候选 / 已生成候选。解析失败的原始输出计入候选且必不可用。
func CandidateUsability(usable, generated int) Metric {
	return ratio(float64(usable), float64(generated), generated)
}

// LabeledAccuracy 计算「满足条件的题数 / 已完整标注题数」，用于 source_accuracy 与 answer_accuracy。
func LabeledAccuracy(passed, fullyLabeled int) Metric {
	return ratio(float64(passed), float64(fullyLabeled), fullyLabeled)
}

// DuplicateRate 是每个语义重复组除第一题外的题数之和 / 参与判重的题数。
func DuplicateRate(groups [][]string, candidates int) Metric {
	duplicates := 0
	for _, group := range groups {
		if len(group) > 1 {
			duplicates += len(group) - 1
		}
	}
	return ratio(float64(duplicates), float64(candidates), candidates)
}

// TopicCoverage 是覆盖的目标知识点数 / 目标知识点总数；未预设目标时为 null。
func TopicCoverage(covered, targets int) Metric {
	return ratio(float64(covered), float64(targets), targets)
}

// RetrievalSample 是一个检索样本的相关切片与 top4 结果。
type RetrievalSample struct {
	Relevant []string
	Top4     []string
}

// RecallAt4 对每个可回答样本计算交集/相关集合，再宏平均。
func RecallAt4(samples []RetrievalSample) Metric {
	values := []float64{}
	for _, sample := range samples {
		if len(sample.Relevant) == 0 {
			continue
		}
		relevant := setOf(sample.Relevant)
		hits := 0
		for _, id := range sample.Top4 {
			if relevant[id] {
				hits++
			}
		}
		values = append(values, float64(hits)/float64(len(relevant)))
	}
	return mean(values)
}

// MRRAt4 是 top4 首个相关结果排名的倒数，未命中为 0，再宏平均。
func MRRAt4(samples []RetrievalSample) Metric {
	values := []float64{}
	for _, sample := range samples {
		if len(sample.Relevant) == 0 {
			continue
		}
		relevant := setOf(sample.Relevant)
		score := 0.0
		for rank, id := range sample.Top4 {
			if relevant[id] {
				score = 1 / float64(rank+1)
				break
			}
		}
		values = append(values, score)
	}
	return mean(values)
}

// RefusalSample 是一个拒答判定样本。
type RefusalSample struct {
	Answerable bool
	Refused    bool
}

// RefusalReport 是拒答指标的组合。
type RefusalReport struct {
	Accuracy     Metric `json:"accuracy"`
	FalseRefuse  Metric `json:"false_refuse_rate"`
	MissedRefuse Metric `json:"missed_refuse_rate"`
}

// RefusalAccuracy 统计「可答且未拒 + 不可答且拒」/ 全部样本，并单列两类错误率。
func RefusalAccuracy(samples []RefusalSample) RefusalReport {
	correct, falseRefuse, missedRefuse := 0, 0, 0
	for _, sample := range samples {
		switch {
		case sample.Answerable && !sample.Refused:
			correct++
		case sample.Answerable && sample.Refused:
			falseRefuse++
		case !sample.Answerable && !sample.Refused:
			missedRefuse++
		default:
			correct++
		}
	}
	return RefusalReport{
		Accuracy:     ratio(float64(correct), float64(len(samples)), len(samples)),
		FalseRefuse:  ratio(float64(falseRefuse), float64(len(samples)), len(samples)),
		MissedRefuse: ratio(float64(missedRefuse), float64(len(samples)), len(samples)),
	}
}

// Faithfulness 是有来源支持的可核验断言 / 全部可核验断言；拒答与无断言不赋 1。
func Faithfulness(supported, verifiable int) Metric {
	return ratio(float64(supported), float64(verifiable), verifiable)
}

// DurationStats 汇总耗时：中位数、p95 与每题平均执行时间。
type DurationStats struct {
	MedianMS    float64 `json:"median_ms"`
	P95MS       float64 `json:"p95_ms"`
	PerQuestion float64 `json:"per_effective_question_ms"`
	samples     []float64
}

// Durations 计算耗时统计；空输入返回零值并标注缺失。
func Durations(values []float64, effectiveQuestions int) (DurationStats, error) {
	if len(values) == 0 {
		return DurationStats{}, fmt.Errorf("没有耗时样本")
	}
	sorted := append([]float64(nil), values...)
	sortFloat64s(sorted)
	stats := DurationStats{
		MedianMS: sorted[len(sorted)/2],
		P95MS:    sorted[percentileIndex(len(sorted), 0.95)],
		samples:  sorted,
	}
	if effectiveQuestions > 0 {
		sum := 0.0
		for _, value := range sorted {
			sum += value
		}
		stats.PerQuestion = sum / float64(effectiveQuestions)
	}
	return stats, nil
}

func percentileIndex(length int, percentile float64) int {
	index := int(float64(length) * percentile)
	if index >= length {
		index = length - 1
	}
	if index < 0 {
		index = 0
	}
	return index
}

func sortFloat64s(values []float64) {
	for i := 1; i < len(values); i++ {
		for j := i; j > 0 && values[j] < values[j-1]; j-- {
			values[j], values[j-1] = values[j-1], values[j]
		}
	}
}

func setOf(values []string) map[string]bool {
	set := make(map[string]bool, len(values))
	for _, value := range values {
		set[value] = true
	}
	return set
}
