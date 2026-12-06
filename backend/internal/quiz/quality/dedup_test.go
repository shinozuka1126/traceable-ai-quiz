package quality

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
)

func existingItem(id, stem, answer string, chunks ...string) Existing {
	encoded, _ := json.Marshal(answer)
	return Existing{ID: id, Type: TypeSingleChoice, Stem: stem, Answer: encoded, ChunkIDs: chunks}
}

// 同源异题保留：来源相同但考查点不同，不算重复。
func TestDedupKeepsSameSourceDifferentQuestion(t *testing.T) {
	candidate := validSingleChoice()
	existing := []Existing{existingItem("item-1", "网络层的主要功能是什么？", "A", "chunk-1")}
	report, err := (&Dedup{}).Check(context.Background(), candidate, existing, "")
	if err != nil {
		t.Fatal(err)
	}
	if report.Overall != VerdictPass {
		t.Fatalf("同源同题应被判重，实际 %+v", report.Checks)
	}
}

// 规范化精确匹配：空白、大小写与答案引号差异不影响判定。
func TestDedupMatchesNormalizedExact(t *testing.T) {
	candidate := validSingleChoice()
	existing := []Existing{existingItem("item-9", "  哪一层负责路由？ ", " B ", "chunk-2")}
	report, _ := (&Dedup{}).Check(context.Background(), candidate, existing, "")
	if report.Overall != VerdictFail || report.DuplicateOf != "item-9" {
		t.Fatalf("规范化后一致应判重复，实际 %+v", report)
	}
}

// 异源同题：来源不同但题干与答案等价，仍算重复。
func TestDedupDetectsCrossSourceDuplicate(t *testing.T) {
	candidate := validSingleChoice()
	existing := []Existing{existingItem("item-2", "哪一层负责路由？", "B", "chunk-999")}
	report, _ := (&Dedup{}).Check(context.Background(), candidate, existing, "")
	if report.DuplicateOf != "item-2" {
		t.Fatalf("异源同题应判重复，实际 %+v", report)
	}
}

// 编辑场景排除自身。
func TestDedupExcludesSelfWhenEditing(t *testing.T) {
	candidate := validSingleChoice()
	existing := []Existing{existingItem("item-3", "哪一层负责路由？", "B", "chunk-1")}
	report, _ := (&Dedup{}).Check(context.Background(), candidate, existing, "item-3")
	if report.Overall != VerdictPass {
		t.Fatalf("排除自身后不应判重，实际 %+v", report.Checks)
	}
}

// 文本近似但语义不等价：由模型判定不重复。
func TestDedupUsesSemanticJudge(t *testing.T) {
	candidate := validSingleChoice()
	existing := []Existing{existingItem("item-4", "哪一层负责路由与转发？", "B", "chunk-1")}
	chatter := &stubChatter{reply: `{"duplicate":false,"reason":"考查点不同"}`}
	report, err := (&Dedup{Chatter: chatter}).Check(context.Background(), candidate, existing, "")
	if err != nil {
		t.Fatal(err)
	}
	if report.Overall != VerdictPass {
		t.Fatalf("语义判定不重复时应通过，实际 %+v", report.Checks)
	}
	if len(chatter.captured) != 2 {
		t.Fatal("应发生一次语义判重调用")
	}
}

func TestDedupSemanticDuplicateReportsID(t *testing.T) {
	candidate := validSingleChoice()
	existing := []Existing{existingItem("item-5", "哪一层负责路由与转发？", "B", "chunk-2")}
	chatter := &stubChatter{reply: `{"duplicate":true,"duplicate_of":"item-5","reason":"同一事实"}`}
	report, err := (&Dedup{Chatter: chatter}).Check(context.Background(), candidate, existing, "")
	if err != nil {
		t.Fatal(err)
	}
	if report.Overall != VerdictFail || report.DuplicateOf != "item-5" {
		t.Fatalf("应判重复并给出目标 ID，实际 %+v", report)
	}
}

// 模型给不出合法近邻 ID 或返回非法 JSON：inconclusive，不放行也不判重。
func TestDedupInconclusiveCases(t *testing.T) {
	candidate := validSingleChoice()
	existing := []Existing{existingItem("item-6", "哪一层负责路由与转发？", "B", "chunk-1")}
	cases := map[string]string{
		"非法 JSON":   "这不是 JSON",
		"缺原因":       `{"duplicate":true,"duplicate_of":"item-6","reason":""}`,
		"目标 ID 不存在": `{"duplicate":true,"duplicate_of":"item-missing","reason":"重复"}`,
	}
	for name, reply := range cases {
		t.Run(name, func(t *testing.T) {
			report, err := (&Dedup{Chatter: &stubChatter{reply: reply}}).Check(context.Background(), candidate, existing, "")
			if err != nil {
				t.Fatal(err)
			}
			if report.Overall != VerdictInconclusive {
				t.Fatalf("应为 inconclusive，实际 %+v", report)
			}
		})
	}
}

func TestDedupWithoutChatterIsInconclusiveForNeighbors(t *testing.T) {
	candidate := validSingleChoice()
	existing := []Existing{existingItem("item-7", "哪一层负责路由与转发？", "B", "chunk-1")}
	report, _ := (&Dedup{}).Check(context.Background(), candidate, existing, "")
	if report.Overall != VerdictInconclusive {
		t.Fatalf("无语义通道且文本近似时应 inconclusive，实际 %+v", report)
	}
}

func TestDedupChatterFailureIsInconclusive(t *testing.T) {
	candidate := validSingleChoice()
	existing := []Existing{existingItem("item-8", "哪一层负责路由与转发？", "B", "chunk-1")}
	report, err := (&Dedup{Chatter: &stubChatter{err: errors.New("超时")}}).Check(context.Background(), candidate, existing, "")
	if err != nil {
		t.Fatal(err)
	}
	if report.Overall != VerdictInconclusive {
		t.Fatalf("应为 inconclusive，实际 %+v", report)
	}
}

func TestJaccardBoundary(t *testing.T) {
	if jaccard("", "abc") != 0 {
		t.Fatal("空串相似度应为 0")
	}
	if jaccard("路由器", "路由器") != 1 {
		t.Fatal("相同文本相似度应为 1")
	}
	if score := jaccard("网络层", "网络传输层"); score <= 0 || score >= 1 {
		t.Fatalf("部分重叠应介于 0 与 1 之间，实际 %v", score)
	}
}
