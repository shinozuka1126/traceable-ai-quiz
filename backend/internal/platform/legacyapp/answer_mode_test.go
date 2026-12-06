package legacyapp

import "testing"

func TestNormalizeAnswerMode(t *testing.T) {
	cases := []struct {
		raw    string
		want   string
		wantOK bool
	}{
		{"", AnswerModeGuided, true},
		{"guided", AnswerModeGuided, true},
		{" direct ", AnswerModeDirect, true},
		{"strict", "", false},
	}
	for _, tc := range cases {
		got, ok := normalizeAnswerMode(tc.raw)
		if ok != tc.wantOK || got != tc.want {
			t.Fatalf("normalizeAnswerMode(%q) = (%q,%v)，期望 (%q,%v)", tc.raw, got, ok, tc.want, tc.wantOK)
		}
	}
}

// 直答只去掉「解题引导」，其他技能保持原位。
func TestWithoutGuidanceSkill(t *testing.T) {
	skills := []promptRow{
		{Name: guidanceSkillName, Body: guidanceSkillBody, Kind: promptKindSkill, Enabled: true},
		{Name: "自定义技能", Body: "只讲要点", Kind: promptKindSkill, Enabled: true},
	}
	filtered := withoutGuidanceSkill(skills)
	if len(filtered) != 1 || filtered[0].Name != "自定义技能" {
		t.Fatalf("直答场景应只去掉解题引导，实际 %+v", filtered)
	}
	if len(withoutGuidanceSkill(nil)) != 0 {
		t.Fatal("空列表应保持为空")
	}
}
