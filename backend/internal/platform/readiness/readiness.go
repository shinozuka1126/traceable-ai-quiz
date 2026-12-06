// Package readiness 汇总进程就绪信号：MySQL、迁移版本与 Qdrant。
//
// 只要基础平台已配置，三项都是就绪依赖；KNOWLEDGE_ENABLED 只控制知识库路由
// 与 worker，不改变 /api/readyz 的检查范围。探针只做轻量连通性与版本查询，
// 不调用课程网关，因此不会产生付费推理。任何一项失败都返回未就绪；调用方
// 负责把总耗时限制在 2 秒预算内。
package readiness

import (
	"context"
	"database/sql"
	"fmt"
	"io"
	"net/http"
	"sync/atomic"
	"time"

	"traceable-ai-quiz/migrations"
)

const (
	probeBudget    = 2 * time.Second
	perCheckBudget = 600 * time.Millisecond
)

// Checker 由 api 入口组装；零值不可用。
type Checker struct {
	ping      func(context.Context) error
	verify    func(context.Context) error
	qdrantURL string
	qdrantKey string
	http      *http.Client
	shutting  atomic.Bool
}

// New 组装就绪检查器。db 为 nil 表示基础平台未配置，此时三项均报告
// not_configured；只要 db 非空，Qdrant 就必须参与检查，与知识库开关无关。
func New(db *sql.DB, qdrantURL, qdrantKey string) *Checker {
	checker := &Checker{
		qdrantURL: qdrantURL, qdrantKey: qdrantKey,
		http: &http.Client{Timeout: perCheckBudget},
	}
	if db != nil {
		checker.ping = db.PingContext
		checker.verify = func(ctx context.Context) error { return migrations.Verify(ctx, db) }
	}
	return checker
}

// BeginShutdown 让探针在停机排空期间立即报告未就绪，停止接收新流量。
func (c *Checker) BeginShutdown() { c.shutting.Store(true) }

// Ready 返回各检查项状态与整体是否就绪。状态值固定为 ok/unavailable/not_ready/
// not_configured/unavailable_<状态码>/shutting_down，便于日志与断言，不回显
// DSN、口令或异常原文。只有全部检查为 ok 才就绪。
func (c *Checker) Ready(ctx context.Context) (map[string]string, bool) {
	ctx, cancel := context.WithTimeout(ctx, probeBudget)
	defer cancel()
	checks := map[string]string{}
	ready := true
	if c.shutting.Load() {
		checks["lifecycle"] = "shutting_down"
		return checks, false
	}
	if c.ping == nil || c.verify == nil {
		checks["mysql"] = "not_configured"
		checks["migrations"] = "not_configured"
		checks["qdrant"] = "not_configured"
		return checks, false
	}
	checks["mysql"] = c.checkMySQL(ctx)
	checks["migrations"] = c.checkMigrations(ctx)
	// 不按 KNOWLEDGE_ENABLED 跳过：基础平台配置后 Qdrant 是就绪依赖。
	checks["qdrant"] = c.checkQdrant(ctx)
	for _, state := range checks {
		if state != "ok" {
			ready = false
		}
	}
	return checks, ready
}

func (c *Checker) checkMySQL(ctx context.Context) string {
	sub, cancel := context.WithTimeout(ctx, perCheckBudget)
	defer cancel()
	if err := c.ping(sub); err != nil {
		return "unavailable"
	}
	return "ok"
}

func (c *Checker) checkMigrations(ctx context.Context) string {
	sub, cancel := context.WithTimeout(ctx, perCheckBudget)
	defer cancel()
	if err := c.verify(sub); err != nil {
		return "not_ready"
	}
	return "ok"
}

func (c *Checker) checkQdrant(ctx context.Context) string {
	if c.qdrantURL == "" {
		return "not_configured"
	}
	sub, cancel := context.WithTimeout(ctx, perCheckBudget)
	defer cancel()
	req, err := http.NewRequestWithContext(sub, http.MethodGet, c.qdrantURL+"/readyz", nil)
	if err != nil {
		return "unavailable"
	}
	if c.qdrantKey != "" {
		req.Header.Set("api-key", c.qdrantKey)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return "unavailable"
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4<<10))
	if resp.StatusCode != http.StatusOK {
		return fmt.Sprintf("unavailable_%d", resp.StatusCode)
	}
	return "ok"
}
