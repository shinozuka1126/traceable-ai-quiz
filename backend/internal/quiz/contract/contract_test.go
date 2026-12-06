package contract

import (
	"strings"
	"testing"
)

// candidateValid 是三种核心题型的合规样例，answer/evidence 内容只用于结构校验。
const (
	singleChoiceValid = `{
  "type": "single_choice",
  "stem": "下列哪一项位于 OSI 参考模型的第三层？",
  "options": [
    {"id": "A", "text": "物理层"},
    {"id": "B", "text": "网络层"},
    {"id": "C", "text": "传输层"},
    {"id": "D", "text": "应用层"}
  ],
  "answer": "B",
  "explanation": "网络层负责路由与寻址，位于第三层。",
  "difficulty": "easy",
  "knowledge_points": ["OSI 参考模型"],
  "evidence": [{"chunk_id": "chunk-1", "quote_start": 0, "quote_end": 12, "quote": "网络层负责路由"}]
}`

	trueFalseValid = `{
  "type": "true_false",
  "stem": "TCP 是面向连接的传输层协议。",
  "options": [],
  "answer": true,
  "explanation": null,
  "difficulty": "medium",
  "knowledge_points": ["TCP", "传输层"],
  "evidence": [{"chunk_id": "chunk-2", "quote_start": 3, "quote_end": 20, "quote": "TCP 提供面向连接的服务"}]
}`

	fillBlankValid = `{
  "type": "fill_blank",
  "stem": "HTTP 的默认端口是 {{blank}}。",
  "options": [],
  "answer": "80",
  "explanation": "HTTP 默认使用 80 端口。",
  "difficulty": "easy",
  "knowledge_points": ["HTTP"],
  "evidence": [{"chunk_id": "chunk-3", "quote_start": 0, "quote_end": 10, "quote": "HTTP 默认端口 80"}]
}`

	qualityPassValid = `{
  "overall": "pass",
  "checks": [{"code": "SCHEMA_INVALID", "status": "pass", "reason": "结构符合契约", "evidence_refs": ["item-1"]}],
  "rule_version": "rules-v1",
  "judge_version": "judge-v1",
  "revision": 1,
  "latency_ms": 12
}`

	qualityFailValid = `{
  "overall": "fail",
  "checks": [{"code": "DUPLICATE", "status": "fail", "reason": "与 item-2 语义等价", "evidence_refs": ["item-2"]}],
  "duplicate_of": "item-2",
  "rule_version": "rules-v1",
  "judge_version": null,
  "revision": 1
}`

	qualityInconclusiveValid = `{
  "overall": "inconclusive",
  "checks": [{"code": "JUDGE_INCONCLUSIVE", "status": "inconclusive", "reason": "语义判定超出预算"}],
  "rule_version": "rules-v1",
  "revision": 2
}`
)

func TestCandidateSchemaAcceptsCoreTypes(t *testing.T) {
	for name, document := range map[string]string{
		"single_choice": singleChoiceValid,
		"true_false":    trueFalseValid,
		"fill_blank":    fillBlankValid,
	} {
		if err := Validate(CandidateSchema, []byte(document)); err != nil {
			t.Fatalf("%s 应通过结构校验：%v", name, err)
		}
	}
}

func TestCandidateSchemaRejectsInvalidStructure(t *testing.T) {
	cases := map[string]string{
		"未知题型": strings.Replace(singleChoiceValid, `"single_choice"`, `"multi_choice"`, 1),
		"单选只有三个选项": strings.Replace(singleChoiceValid,
			`{"id": "D", "text": "应用层"}`, ``, 1),
		"单选答案越界":    strings.Replace(singleChoiceValid, `"answer": "B"`, `"answer": "E"`, 1),
		"选项标识越界":    strings.Replace(singleChoiceValid, `{"id": "D", "text": "应用层"}`, `{"id": "E", "text": "应用层"}`, 1),
		"选项文本为空":    strings.Replace(singleChoiceValid, `"text": "物理层"`, `"text": ""`, 1),
		"判断题带选项":    strings.Replace(trueFalseValid, `"options": []`, `"options": [{"id": "A", "text": "是"}]`, 1),
		"判断题答案为字符串": strings.Replace(trueFalseValid, `"answer": true`, `"answer": "true"`, 1),
		"填空题缺少标记":   strings.Replace(fillBlankValid, `{{blank}}`, `空白`, 1),
		"额外字段":      strings.Replace(singleChoiceValid, `"difficulty": "easy"`, `"difficulty": "easy", "hint": "提示"`, 1),
		"知识点为空数组":   strings.Replace(singleChoiceValid, `"knowledge_points": ["OSI 参考模型"]`, `"knowledge_points": []`, 1),
		"知识点超过五个": strings.Replace(singleChoiceValid, `"knowledge_points": ["OSI 参考模型"]`,
			`"knowledge_points": ["a", "b", "c", "d", "e", "f"]`, 1),
		"证据超过三条": strings.Replace(singleChoiceValid,
			`"evidence": [{"chunk_id": "chunk-1", "quote_start": 0, "quote_end": 12, "quote": "网络层负责路由"}]`,
			`"evidence": [
        {"chunk_id": "c1", "quote_start": 0, "quote_end": 1, "quote": "a"},
        {"chunk_id": "c2", "quote_start": 0, "quote_end": 1, "quote": "b"},
        {"chunk_id": "c3", "quote_start": 0, "quote_end": 1, "quote": "c"},
        {"chunk_id": "c4", "quote_start": 0, "quote_end": 1, "quote": "d"}
      ]`, 1),
		"缺少证据": strings.Replace(singleChoiceValid,
			`"evidence": [{"chunk_id": "chunk-1", "quote_start": 0, "quote_end": 12, "quote": "网络层负责路由"}]`, ``, 1),
		"题干为空":   strings.Replace(singleChoiceValid, `"stem": "下列哪一项位于 OSI 参考模型的第三层？"`, `"stem": ""`, 1),
		"证据坐标负数": strings.Replace(singleChoiceValid, `"quote_start": 0`, `"quote_start": -1`, 1),
		"难度越界":   strings.Replace(singleChoiceValid, `"difficulty": "easy"`, `"difficulty": "extreme"`, 1),
	}
	for name, document := range cases {
		if err := Validate(CandidateSchema, []byte(document)); err == nil {
			t.Fatalf("%s 应被结构校验拒绝", name)
		}
	}
}

func TestQualityReportSchemaAcceptsVerdicts(t *testing.T) {
	for name, document := range map[string]string{
		"pass":         qualityPassValid,
		"fail":         qualityFailValid,
		"inconclusive": qualityInconclusiveValid,
	} {
		if err := Validate(QualityReportSchema, []byte(document)); err != nil {
			t.Fatalf("%s 应通过结构校验：%v", name, err)
		}
	}
}

func TestQualityReportSchemaRejectsInvalidStructure(t *testing.T) {
	cases := map[string]string{
		"结论越界":    strings.Replace(qualityPassValid, `"overall": "pass"`, `"overall": "ok"`, 1),
		"检查项为空":   strings.Replace(qualityPassValid, `"checks": [{"code": "SCHEMA_INVALID", "status": "pass", "reason": "结构符合契约", "evidence_refs": ["item-1"]}]`, `"checks": []`, 1),
		"检查项状态越界": strings.Replace(qualityPassValid, `"status": "pass"`, `"status": "ok"`, 1),
		"未知检查码":   strings.Replace(qualityPassValid, `"code": "SCHEMA_INVALID"`, `"code": "UNKNOWN_CODE"`, 1),
		"检查项缺原因":  strings.Replace(qualityPassValid, `"reason": "结构符合契约", `, ``, 1),
		"缺少规则版本":  strings.Replace(qualityPassValid, `"rule_version": "rules-v1",`, ``, 1),
		"修订号为零":   strings.Replace(qualityPassValid, `"revision": 1`, `"revision": 0`, 1),
		"额外顶层字段":  strings.Replace(qualityPassValid, `"latency_ms": 12`, `"latency_ms": 12, "score": 99`, 1),
		"证据引用越界数量": strings.Replace(qualityPassValid, `"evidence_refs": ["item-1"]`,
			`"evidence_refs": ["1", "2", "3", "4", "5", "6", "7", "8", "9", "10", "11"]`, 1),
	}
	for name, document := range cases {
		if err := Validate(QualityReportSchema, []byte(document)); err == nil {
			t.Fatalf("%s 应被结构校验拒绝", name)
		}
	}
}

func TestValidateRejectsMalformedJSON(t *testing.T) {
	if err := Validate(CandidateSchema, []byte(`{"type":`)); err == nil {
		t.Fatal("损坏的 JSON 应返回错误")
	}
}

func TestCompileRejectsUnknownSchemaName(t *testing.T) {
	if _, err := Compile("missing.schema.json"); err == nil {
		t.Fatal("未知 Schema 名称应返回错误")
	}
}
