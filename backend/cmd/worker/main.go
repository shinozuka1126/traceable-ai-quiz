package main

import (
	"context"
	"database/sql"
	"errors"
	"flag"
	stdlog "log"
	"log/slog"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"traceable-ai-quiz/internal/platform/config"
	"traceable-ai-quiz/internal/platform/legacyapp"
	"traceable-ai-quiz/internal/platform/logging"
	"traceable-ai-quiz/migrations"
)

func main() { os.Exit(run()) }

func run() int {
	flag.Parse()
	cfg, err := config.Load(os.Getenv, false)
	log := logging.New(os.Stdout, "worker", cfg.Env, cfg.Commit, cfg.LogLevel)
	if err != nil {
		log.Error("startup_failed", "error_code", "CONFIG_INVALID", "message", err.Error())
		return 1
	}
	if !cfg.KnowledgeEnabled || cfg.DatabaseURL == "" {
		log.Error("startup_failed", "error_code", "CONFIG_INVALID", "message", "worker 需要 DATABASE_URL 与 KNOWLEDGE_ENABLED=true")
		return 1
	}
	// 旧平台 worker 使用标准日志；统一改写到 JSON，避免运行日志出现非 JSON 行。
	stdlog.SetFlags(0)
	stdlog.SetOutput(slog.NewLogLogger(log.Handler(), slog.LevelInfo).Writer())
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	db, err := sql.Open("mysql", cfg.DatabaseURL)
	if err != nil {
		log.Error("startup_failed", "error_code", "DB_UNAVAILABLE", "message", err.Error())
		return 1
	}
	defer db.Close()
	pingCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	err = db.PingContext(pingCtx)
	cancel()
	if err != nil {
		log.Error("startup_failed", "error_code", "DB_UNAVAILABLE", "message", err.Error())
		return 1
	}
	if err = legacyapp.CheckServerVariables(ctx, db); err != nil {
		log.Error("startup_failed", "error_code", "DB_CONFIG_INVALID", "message", err.Error())
		return 1
	}
	// 迁移由独立的一次性服务执行；worker 只校验版本，避免与 api 抢跑 DDL。
	verifyCtx, verifyCancel := context.WithTimeout(ctx, 5*time.Second)
	err = migrations.Verify(verifyCtx, db)
	verifyCancel()
	if err != nil {
		log.Error("startup_failed", "error_code", "MIGRATION_NOT_READY", "message", err.Error())
		return 1
	}
	uploads, err := filepath.Abs(cfg.UploadsDir)
	if err != nil {
		return 1
	}
	app, err := legacyapp.New(ctx, legacyapp.Options{
		DB: db, Uploads: uploads, Origin: cfg.AppOrigin, Secure: cfg.CookieSecure,
		Knowledge: true, Dimensions: cfg.EmbeddingDimensions, ProfileID: cfg.EmbeddingProfileID,
		SeedEnabled: cfg.SeedEnabled, SeedDir: cfg.SeedDir, SeedClassName: cfg.SeedClassName,
	})
	if err != nil {
		log.Error("startup_failed", "error_code", "WORKER_START_FAILED", "message", err.Error())
		return 1
	}
	if err = app.EnsureKnowledgeProfile(ctx); err != nil {
		log.Error("startup_failed", "error_code", "WORKER_START_FAILED", "message", err.Error())
		return 1
	}
	log.Info("worker_started")
	done := make(chan error, 1)
	go func() { done <- app.RunWorker(ctx) }()
	select {
	case err = <-done:
		if err != nil && !errors.Is(err, context.Canceled) {
			log.Error("worker_failed", "error_code", "WORKER_FAILED", "message", err.Error())
			return 1
		}
	case <-ctx.Done():
		log.Info("worker_stopping", "timeout_seconds", int(cfg.WorkerShutdownTimeout/time.Second))
		select {
		case err = <-done:
			if err != nil && !errors.Is(err, context.Canceled) {
				log.Error("worker_failed", "error_code", "WORKER_FAILED", "message", err.Error())
				return 1
			}
		case <-time.After(cfg.WorkerShutdownTimeout):
			log.Error("shutdown_failed", "error_code", "SHUTDOWN_TIMEOUT")
			return 1
		}
	}
	log.Info("worker_stopped")
	return 0
}
