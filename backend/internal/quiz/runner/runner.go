// Package runner 把一次题位的结果落到数据库：来源、自检、题目与运行计数。
//
// 约束（data-model.md / design.md D6）：来源正文、权限与代次以 MySQL 为权威；
// 自检报告不可原地覆盖；计数从题位与尝试记录归约，不由调用方传入；
// 重复消费同一题位不得重复计数。
package runner

import (
	"encoding/json"
	"errors"
)

// 题位终态。
const (
	SlotAccepted  = "accepted"
	SlotExhausted = "exhausted"
	SlotPending   = "pending"
)

// 运行终态。
const (
	RunSucceeded = "succeeded"
	RunPartial   = "partial"
	RunFailed    = "failed"
)

var (
	// ErrSlotSettled 表示题位已经结算过，重复消费应直接忽略。
	ErrSlotSettled = errors.New("题位已结算")
	// ErrSlotNotFound 表示题位不属于该运行或班级。
	ErrSlotNotFound = errors.New("题位不存在")
	// ErrRunNotFound 表示运行不存在或不属于该班级。
	ErrRunNotFound = errors.New("运行不存在")
	// ErrRunCancelled 表示运行已取消或已终结，迟到结果必须丢弃。
	ErrRunCancelled = errors.New("运行已取消，丢弃迟到结果")
	// ErrClassArchived 表示班级已归档，不得继续生成。
	ErrClassArchived = errors.New("班级已归档，停止生成")
)

// Check 是一条自检结论，对应 QualityReport.checks 的元素。
type Check struct {
	Code   string `json:"code"`
	Status string `json:"status"`
	Reason string `json:"reason"`
}

// QualityReport 是质量线对单个候选的判定，字段与契约 Schema 对齐。
type QualityReport struct {
	Overall      string  `json:"overall"`
	Checks       []Check `json:"checks"`
	RuleVersion  string  `json:"rule_version"`
	JudgeVersion string  `json:"judge_version"`
	DuplicateOf  string  `json:"duplicate_of"`
}

// Passed 表示候选是否可进入审核草稿。
func (r QualityReport) Passed() bool { return r.Overall == "pass" }

// Sources 是随题目落库的来源。
type Source struct {
	HandoutID    string
	GenerationID string
	ChunkID      string
	Ordinal      int
	Locator      json.RawMessage
	CharStart    int
	CharEnd      int
	Quote        string
	ContentHash  string
}

// Outcome 是一次题位结算的全部输入。
type Outcome struct {
	ClassID   string
	RunID     string
	SlotID    string
	AttemptID string
	Report    QualityReport
	// Item 只在自检通过时出现；被拒绝的题位留空。
	Item     *Item
	Status   string
	Finalize bool
}

// Item 是即将落库的题目。
type Item struct {
	Type            string
	Stem            string
	OptionsJSON     json.RawMessage
	AnswerJSON      json.RawMessage
	Explanation     *string
	Difficulty      string
	KnowledgePoints json.RawMessage
	ContentHash     string
	Sources         []Source
}

// Settled 是结算后的运行计数。
type Settled struct {
	Requested int
	Accepted  int
	Rejected  int
	Finished  int
	RunStatus string
}
