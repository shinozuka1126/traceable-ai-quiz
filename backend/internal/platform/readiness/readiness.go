// Package readiness 汇总进程就绪信号：MySQL、迁移版本与 Qdrant。
//
// 探针只做轻量连通性与版本查询，不调用课程网关，因此不会产生付费推理。
// 任何一项失败都返回未就绪；调用方负责把总耗时限制在 2 秒预算内。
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
	db        *sql.DB
	qdrantURL string
	qdrantKey string
	knowledge bool
	http      *http.Client
	shutting  atomic.Bool
}

func New(db *sql.DB, qdrantURL, qdrantKey string, knowledge bool) *Checker {
	return &Checker{
		db: db, qdrantURL: qdrantURL, qdrantKey: qdrantKey, knowledge: knowledge,
		http: &http.Client{Timeout: perCheckBudget},
	}
}

// BeginShutdown 让探针在停机排空期间立即报告未就绪，停止接收新流量。
func (c *Checker) BeginShutdown() { c.shutting.Store(true) }

// Ready 返回各检查项状态与整体是否就绪。状态值固定为 ok/unavailable/not_ready/
// not_configured/disabled/shutting_down，便于日志与断言，不回显 DSN、口令或异常原文。
func (c *Checker) Ready(ctx context.Context) (map[string]string, bool) {
	ctx, cancel := context.WithTimeout(ctx, probeBudget)
	defer cancel()
	checks := map[string]string{}
	ready := true
	if c.shutting.Load() {
		checks["lifecycle"] = "shutting_down"
		return checks, false
	}
	if c.db == nil {
		checks["mysql"] = "not_configured"
		checks["migrations"] = "not_configured"
		return checks, false
	}
	checks["mysql"] = c.checkMySQL(ctx)
	checks["migrations"] = c.checkMigrations(ctx)
	if c.knowledge {
		checks["qdrant"] = c.checkQdrant(ctx)
	} else {
		checks["qdrant"] = "disabled"
	}
	for _, state := range checks {
		if state != "ok" && state != "disabled" {
			ready = false
		}
	}
	return checks, ready
}

func (c *Checker) checkMySQL(ctx context.Context) string {
	sub, cancel := context.WithTimeout(ctx, perCheckBudget)
	defer cancel()
	if err := c.db.PingContext(sub); err != nil {
		return "unavailable"
	}
	return "ok"
}

func (c *Checker) checkMigrations(ctx context.Context) string {
	sub, cancel := context.WithTimeout(ctx, perCheckBudget)
	defer cancel()
	if err := migrations.Verify(sub, c.db); err != nil {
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
