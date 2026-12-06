package focus

import (
	"reflect"
	"testing"
)

func TestMatchesNormalization(t *testing.T) {
	cases := []struct {
		name      string
		knowledge []string
		point     string
		wantMatch bool
	}{
		{"精确", []string{"OSI 分层"}, "OSI 分层", true},
		{"知识点更细", []string{"OSI 分层：第三层"}, "OSI 分层", true},
		{"重点更细", []string{"传输层"}, "传输层协议", true},
		{"大小写与空格", []string{"HTTP 缓存"}, "http缓存", true},
		{"只共享无关词", []string{"HTTP 状态码"}, "HTTP 缓存", false},
		{"空重点", []string{"传输层"}, "", false},
		{"空知识点", []string{""}, "传输层", false},
	}
	for _, tc := range cases {
		if got := Matches(tc.knowledge, tc.point); got != tc.wantMatch {
			t.Fatalf("%s: Matches=%v，期望 %v", tc.name, got, tc.wantMatch)
		}
	}
}

func TestPointForSlot(t *testing.T) {
	points := []string{"A", "B"}
	if got := PointForSlot(points, 0); got != "A" {
		t.Fatalf("ordinal 0 = %s", got)
	}
	if got := PointForSlot(points, 1); got != "B" {
		t.Fatalf("ordinal 1 = %s", got)
	}
	if got := PointForSlot(points, 2); got != "A" {
		t.Fatalf("ordinal 2 = %s", got)
	}
	if got := PointForSlot(nil, 3); got != "" {
		t.Fatalf("无重点应返回空串，实际 %s", got)
	}
}

func TestCoverage(t *testing.T) {
	points := []string{"OSI 分层", "传输层"}
	items := map[string][]string{
		"item-1": {"OSI 分层"},
		"item-2": {"传输层协议"},
		"item-3": {"HTTP 缓存"},
	}
	entries := Coverage(points, items)
	if len(entries) != 2 {
		t.Fatalf("应有 2 项，实际 %d", len(entries))
	}
	if !entries[0].Covered || len(entries[0].ItemIDs) != 1 || entries[0].ItemIDs[0] != "item-1" {
		t.Fatalf("OSI 分层覆盖不正确: %+v", entries[0])
	}
	if !entries[1].Covered || entries[1].ItemIDs[0] != "item-2" {
		t.Fatalf("传输层覆盖不正确: %+v", entries[1])
	}
	if empty := Coverage(nil, items); !reflect.DeepEqual(empty, []CoverageEntry{}) {
		t.Fatalf("无重点应返回空数组: %+v", empty)
	}
}

func TestValidatePoints(t *testing.T) {
	if _, msg := ValidatePoints([]string{"OSI 分层", "OSI 分层"}); msg == "" {
		t.Fatal("重复应被拒绝")
	}
	if _, msg := ValidatePoints([]string{""}); msg == "" {
		t.Fatal("空串应被拒绝")
	}
	if _, msg := ValidatePoints(make([]string, 11)); msg == "" {
		t.Fatal("超过 10 个应被拒绝")
	}
	points, msg := ValidatePoints([]string{" OSI 分层 ", "传输层"})
	if msg != "" || len(points) != 2 || points[0] != "OSI 分层" {
		t.Fatalf("合法输入处理不正确: %v %s", points, msg)
	}
}
