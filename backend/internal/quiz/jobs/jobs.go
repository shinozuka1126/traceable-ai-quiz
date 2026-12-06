// Package jobs 管理组卷异步任务的领取、租约与重试。
//
// 约束（design.md D3）：租约 120 秒、每 30 秒续期；领取或恢复最多 3 次；
// 瞬态失败按 2 秒、8 秒退避；所有状态写入都是「租约令牌 + 当前状态」的条件写，
// 失去租约的 worker 无法提交迟到结果。
package jobs

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"time"
)

// 任务种类。
const (
	KindGeneration = "generation"
	KindRecheck    = "recheck"
	KindEvaluation = "evaluation"
)

// 任务状态。
const (
	StatusQueued    = "queued"
	StatusRunning   = "running"
	StatusSucceeded = "succeeded"
	StatusFailed    = "failed"
	StatusCancelled = "cancelled"
	StatusPaused    = "paused"
)

// 租约与重试预算。
const (
	LeaseDuration = 120 * time.Second
	RenewInterval = 30 * time.Second
	MaxClaims     = 3
)

var (
	// ErrNoJob 表示当前没有可领取的任务。
	ErrNoJob = errors.New("没有可领取的任务")
	// ErrLeaseLost 表示租约已失效：任务被接管、已终结或令牌不匹配。
	ErrLeaseLost = errors.New("租约已失效")
)

// Job 是一个被领取的任务。
type Job struct {
	ID         string
	ClassID    string
	Kind       string
	BusinessID string
	Status     string
	Attempts   int
	Token      string
	LeaseUntil time.Time
}

// Backoff 返回第 attempt 次领取失败后的退避时长：2 秒、8 秒，之后按 8 秒封顶。
func Backoff(attempt int) time.Duration {
	switch {
	case attempt <= 1:
		return 2 * time.Second
	case attempt == 2:
		return 8 * time.Second
	default:
		return 8 * time.Second
	}
}

// newToken 生成租约令牌。令牌只用于条件写，不对外暴露。
func newToken() string {
	var buf [16]byte
	if _, err := rand.Read(buf[:]); err != nil {
		panic("crypto/rand unavailable: " + err.Error())
	}
	return hex.EncodeToString(buf[:])
}
