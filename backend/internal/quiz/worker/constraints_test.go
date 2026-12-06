package worker

import (
	"encoding/json"
	"testing"

	"traceable-ai-quiz/internal/quiz/provenance"
)

func TestParseConstraints(t *testing.T) {
	raw := json.RawMessage(`{"question_count":1,"constraints":{"min_source_quote_chars":40,"forced_chunk_ids":["c1"]}}`)
	min, forced := parseConstraints(raw)
	if min != 40 || len(forced) != 1 || forced[0] != "c1" {
		t.Fatalf("解析结果不正确: min=%d forced=%v", min, forced)
	}
	if min, forced = parseConstraints(nil); min != 0 || len(forced) != 0 {
		t.Fatalf("无参数应返回零值: %d %v", min, forced)
	}
	if min, forced = parseConstraints(json.RawMessage(`not json`)); min != 0 || len(forced) != 0 {
		t.Fatalf("非法 JSON 应按无约束处理: %d %v", min, forced)
	}
}

func TestCheckEvidenceConstraints(t *testing.T) {
	evidence := []provenance.Evidence{{ChunkID: "c1", Quote: "负责路由"}}
	if code, _, violated := checkEvidenceConstraints(evidence, 0, nil); violated {
		t.Fatalf("无约束不应失败: %s", code)
	}
	if code, _, violated := checkEvidenceConstraints(evidence, 3, nil); violated {
		t.Fatalf("引用长度 4 ≥ 3 不应失败: %s", code)
	}
	if code, _, violated := checkEvidenceConstraints(evidence, 40, nil); !violated || code != CodeQuoteTooShort {
		t.Fatalf("引用过短应失败，实际 %s/%v", code, violated)
	}
	if code, _, violated := checkEvidenceConstraints(evidence, 0, []string{"c1"}); violated {
		t.Fatalf("引用命中指定切片不应失败: %s", code)
	}
	if code, _, violated := checkEvidenceConstraints(evidence, 0, []string{"c2"}); !violated || code != CodeEvidenceNotForced {
		t.Fatalf("引用未命中指定切片应失败，实际 %s/%v", code, violated)
	}
}
