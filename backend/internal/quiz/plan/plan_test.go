package plan

import (
	"errors"
	"reflect"
	"testing"
)

func quotas(count int, types, difficulties map[string]int) Quotas {
	return Quotas{QuestionCount: count, TypeCounts: types, DifficultyCounts: difficulties}
}

func TestExpandProducesFixedOrder(t *testing.T) {
	slots, err := Expand(quotas(4,
		map[string]int{"single_choice": 2, "true_false": 1, "fill_blank": 1},
		map[string]int{"easy": 2, "medium": 1, "hard": 1},
	))
	if err != nil {
		t.Fatalf("合法配额不应报错: %v", err)
	}
	want := []Slot{
		{Ordinal: 0, Type: "single_choice", Difficulty: "easy"},
		{Ordinal: 1, Type: "single_choice", Difficulty: "easy"},
		{Ordinal: 2, Type: "true_false", Difficulty: "medium"},
		{Ordinal: 3, Type: "fill_blank", Difficulty: "hard"},
	}
	if !reflect.DeepEqual(slots, want) {
		t.Fatalf("题位计划 = %+v，期望 %+v", slots, want)
	}
}

// 同一请求必须得到同一计划：这是重试不改变配额的前提。
func TestExpandIsDeterministic(t *testing.T) {
	input := quotas(6,
		map[string]int{"single_choice": 3, "true_false": 2, "fill_blank": 1},
		map[string]int{"easy": 1, "medium": 3, "hard": 2},
	)
	first, err := Expand(input)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 5; i++ {
		again, err := Expand(input)
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(first, again) {
			t.Fatalf("第 %d 次结果不同", i+2)
		}
	}
	types, difficulties := Tally(first)
	if types["single_choice"] != 3 || types["true_false"] != 2 || types["fill_blank"] != 1 {
		t.Fatalf("题型统计与配额不一致: %v", types)
	}
	if difficulties["easy"] != 1 || difficulties["medium"] != 3 || difficulties["hard"] != 2 {
		t.Fatalf("难度统计与配额不一致: %v", difficulties)
	}
}

func TestExpandRejectsInvalidQuotas(t *testing.T) {
	validTypes := map[string]int{"single_choice": 2, "true_false": 1, "fill_blank": 1}
	validDifficulty := map[string]int{"easy": 2, "medium": 1, "hard": 1}
	cases := []struct {
		name  string
		input Quotas
		field string
	}{
		{"题量为零", quotas(0, validTypes, validDifficulty), "question_count"},
		{"题量超过 30", quotas(31, validTypes, validDifficulty), "question_count"},
		{"题型和不等于题量", quotas(5, validTypes, validDifficulty), "type_counts"},
		{"难度和不等于题量", quotas(4, validTypes, map[string]int{"easy": 1, "medium": 1, "hard": 1}), "difficulty_counts"},
		{"缺少题型键", quotas(3, map[string]int{"single_choice": 1, "true_false": 2}, validDifficulty), "type_counts.fill_blank"},
		{"未知题型", quotas(4, map[string]int{"single_choice": 1, "true_false": 1, "fill_blank": 1, "multi_choice": 1}, validDifficulty), "type_counts.multi_choice"},
		{"负配额", quotas(4, map[string]int{"single_choice": -1, "true_false": 3, "fill_blank": 2}, validDifficulty), "type_counts.single_choice"},
		{"单项超过题量", quotas(4, map[string]int{"single_choice": 5, "true_false": 0, "fill_blank": -1}, validDifficulty), "type_counts.single_choice"},
		{"缺少难度键", quotas(4, validTypes, map[string]int{"easy": 4}), "difficulty_counts.medium"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := Expand(tc.input)
			var target *Error
			if !errors.As(err, &target) {
				t.Fatalf("应返回配额错误，实际 %v", err)
			}
			if target.Code != "VALIDATION_ERROR" {
				t.Fatalf("错误码 = %s", target.Code)
			}
			if target.Field != tc.field {
				t.Fatalf("字段 = %s，期望 %s（%s）", target.Field, tc.field, target.Reason)
			}
		})
	}
}

func TestTypesAndDifficultiesAreCopies(t *testing.T) {
	types := Types()
	types[0] = "tampered"
	if Types()[0] != "single_choice" {
		t.Fatal("Types 必须返回副本")
	}
	difficulties := Difficulties()
	difficulties[0] = "tampered"
	if Difficulties()[0] != "easy" {
		t.Fatal("Difficulties 必须返回副本")
	}
}
