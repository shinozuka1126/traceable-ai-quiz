package evalmetrics

import (
	"math"
	"testing"
)

func wantValue(t *testing.T, metric Metric, expected float64) {
	t.Helper()
	if metric.Value == nil {
		t.Fatalf("指标缺失：%+v", metric)
	}
	if math.Abs(*metric.Value-expected) > 1e-9 {
		t.Fatalf("value = %v，期望 %v（%+v）", *metric.Value, expected, metric)
	}
}

// 空分母必须是 null，而不是 0。
func TestEmptyDenominatorIsNull(t *testing.T) {
	metric := DeliveryCompletion(0, 0)
	if metric.Value != nil || metric.MissingReason != MissingEmpty {
		t.Fatalf("空分母应为缺失，实际 %+v", metric)
	}
	if got := LabeledAccuracy(0, 0); got.Value != nil {
		t.Fatal("标注为空时指标缺失")
	}
}

func TestDeliveryCompletion(t *testing.T) {
	wantValue(t, DeliveryCompletion(8, 10), 0.8)
	wantValue(t, DeliveryCompletion(10, 10), 1)
}

func TestRecallAt4MacroAverage(t *testing.T) {
	// 样本一：相关 2 条命中 1 条 → 0.5；样本二：相关 2 条命中 2 条 → 1.0；宏平均 0.75。
	samples := []RetrievalSample{
		{Relevant: []string{"a", "b"}, Top4: []string{"a", "x", "y", "z"}},
		{Relevant: []string{"c", "d"}, Top4: []string{"c", "d", "y", "z"}},
	}
	metric := RecallAt4(samples)
	wantValue(t, metric, 0.75)
	if metric.SampleCount != 2 {
		t.Fatalf("样本数 = %d", metric.SampleCount)
	}
}

// 不可回答样本不进入 recall/mrr 的分母。
func TestRetrievalIgnoresUnanswerable(t *testing.T) {
	samples := []RetrievalSample{
		{Relevant: nil, Top4: []string{"a"}},
		{Relevant: []string{"a"}, Top4: []string{"a"}},
	}
	wantValue(t, RecallAt4(samples), 1)
	wantValue(t, MRRAt4(samples), 1)
}

func TestMRRAt4(t *testing.T) {
	// 排名 1 → 1.0；排名 3 → 1/3；未命中 → 0；宏平均 (1 + 1/3 + 0) / 3。
	samples := []RetrievalSample{
		{Relevant: []string{"a"}, Top4: []string{"a", "b", "c", "d"}},
		{Relevant: []string{"c"}, Top4: []string{"a", "b", "c", "d"}},
		{Relevant: []string{"z"}, Top4: []string{"a", "b", "c", "d"}},
	}
	expected := (1 + 1.0/3 + 0) / 3
	wantValue(t, MRRAt4(samples), expected)
}

func TestRefusalAccuracy(t *testing.T) {
	// 4 个样本：可答未拒、可答被误拒、不可答已拒、不可答漏拒。
	report := RefusalAccuracy([]RefusalSample{
		{Answerable: true, Refused: false},
		{Answerable: true, Refused: true},
		{Answerable: false, Refused: true},
		{Answerable: false, Refused: false},
	})
	wantValue(t, report.Accuracy, 0.5)
	wantValue(t, report.FalseRefuse, 0.25)
	wantValue(t, report.MissedRefuse, 0.25)
}

func TestDuplicateRate(t *testing.T) {
	groups := [][]string{{"a", "b", "c"}, {"d"}, {"e", "f"}}
	wantValue(t, DuplicateRate(groups, 6), 3.0/6)
}

func TestTopicCoverage(t *testing.T) {
	wantValue(t, TopicCoverage(2, 4), 0.5)
	if metric := TopicCoverage(0, 0); metric.Value != nil {
		t.Fatal("未预设目标知识点时应为缺失")
	}
}

func TestFaithfulness(t *testing.T) {
	wantValue(t, Faithfulness(3, 4), 0.75)
	if metric := Faithfulness(0, 0); metric.Value != nil {
		t.Fatal("没有可核验断言时应为缺失，不能赋 1")
	}
}

func TestCandidateUsability(t *testing.T) {
	wantValue(t, CandidateUsability(3, 4), 0.75)
}

func TestDurations(t *testing.T) {
	stats, err := Durations([]float64{100, 200, 300, 400}, 2)
	if err != nil {
		t.Fatal(err)
	}
	if stats.MedianMS != 300 {
		t.Fatalf("中位数 = %v", stats.MedianMS)
	}
	if stats.P95MS != 400 {
		t.Fatalf("p95 = %v", stats.P95MS)
	}
	if stats.PerQuestion != 500 {
		t.Fatalf("每题执行时间 = %v，期望 (100+200+300+400)/2", stats.PerQuestion)
	}
	if _, err := Durations(nil, 0); err == nil {
		t.Fatal("空样本应报缺失")
	}
}
