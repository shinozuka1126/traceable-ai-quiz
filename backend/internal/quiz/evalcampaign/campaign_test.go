package evalcampaign

import (
	"encoding/json"
	"testing"
)

func TestComputeGate(t *testing.T) {
	metrics := json.RawMessage(`{"delivery_completion":{"value":0.75,"numerator":3,"denominator":4},
		"empty_metric":{"value":null,"numerator":0,"denominator":0}}`)

	cases := []struct {
		name       string
		thresholds string
		want       string
	}{
		{"达标", `{"delivery_completion":{"value":0.5}}`, "passed"},
		{"不达标", `{"delivery_completion":{"value":0.9}}`, "failed"},
		{"指标缺失", `{"missing_metric":{"value":0.1}}`, "blocked"},
		{"指标为空分母", `{"empty_metric":{"value":0.1}}`, "blocked"},
		{"空阈值", `{}`, "blocked"},
	}
	for _, tc := range cases {
		got, err := ComputeGate(metrics, json.RawMessage(tc.thresholds))
		if tc.name == "空阈值" {
			if err == nil {
				t.Fatalf("空阈值应返回错误")
			}
			continue
		}
		if err != nil {
			t.Fatalf("%s: 意外错误 %v", tc.name, err)
		}
		if got != tc.want {
			t.Fatalf("%s: 得到 %s，期望 %s", tc.name, got, tc.want)
		}
	}
}

// 空分母的指标必须给 null，不能算成 0 或 100%。
func TestMetricEmptyDenominator(t *testing.T) {
	value := metric(0, 0)
	if value["value"] != nil {
		t.Fatalf("空分母应为 null，实际 %v", value["value"])
	}
	if value["sample_count"] != 0 {
		t.Fatalf("sample_count = %v", value["sample_count"])
	}
	half := metric(1, 2)
	if half["value"] != 0.5 {
		t.Fatalf("1/2 应为 0.5，实际 %v", half["value"])
	}
}
