package main

import (
	"context"
	"database/sql"
	"errors"
	"flag"
	stdlog "log"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"syscall"
	"time"

	"traceable-ai-quiz/internal/application/health"
	"traceable-ai-quiz/internal/platform/config"
	"traceable-ai-quiz/internal/platform/legacyapp"
	"traceable-ai-quiz/internal/platform/logging"
	"traceable-ai-quiz/internal/transport/httpapi"
	"traceable-ai-quiz/migrations"
)

func main() { os.Exit(run()) }

func run() int {
	probe := flag.Bool("healthcheck", false, "check process liveness")
	flag.Parse()
	cfg, err := config.Load(os.Getenv, false)
	log := logging.New(os.Stdout, "api", cfg.Env, cfg.Commit, cfg.LogLevel)
	if err != nil {
		log.Error("startup_failed", "error_code", "CONFIG_INVALID", "message", err.Error())
		return 1
	}
	if *probe {
		client := http.Client{Timeout: 2 * time.Second}
		resp, err := client.Get("http://" + net.JoinHostPort("127.0.0.1", strconv.Itoa(cfg.APIPort)) + "/health")
		if err != nil {
			return 1
		}
		defer resp.Body.Close()
		if resp.StatusCode != 200 {
			return 1
		}
		return 0
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	var platform httpapi.Business
	if cfg.DatabaseURL != "" {
		app, closeDB, err := startPlatform(ctx, cfg, log)
		if err != nil {
			log.Error("startup_failed", "error_code", "PLATFORM_START_FAILED", "message", err.Error())
			return 1
		}
		defer closeDB()
		platform = app
	} else {
		log.Info("platform_disabled", "message", "DATABASE_URL 未配置，仅启动骨架运维入口")
	}

	server := &http.Server{
		Addr:              net.JoinHostPort(cfg.ListenHost, strconv.Itoa(cfg.APIPort)),
		Handler:           newHandler(health.New(cfg.Name, cfg.Version), log, platform),
		ReadHeaderTimeout: cfg.ReadTimeout,
		ReadTimeout:       cfg.ReadTimeout,
		WriteTimeout:      cfg.WriteTimeout,
		IdleTimeout:       cfg.IdleTimeout,
	}
	// Route the standard library's diagnostics through the same JSON writer.
	server.ErrorLog = slogAdapter(log)
	// 旧平台使用标准日志；统一改写到 JSON 日志，避免出现非 JSON 行。
	stdlog.SetFlags(0)
	stdlog.SetOutput(slog.NewLogLogger(log.Handler(), slog.LevelInfo).Writer())

	ended := make(chan error, 1)
	go func() { ended <- server.ListenAndServe() }()
	log.Info("server_starting", "port", cfg.APIPort, "platform", platform != nil)
	select {
	case err := <-ended:
		if !errors.Is(err, http.ErrServerClosed) {
			log.Error("server_failed", "error_code", "LISTEN_FAILED", "message", err.Error())
			return 1
		}
	case <-ctx.Done():
		log.Info("shutdown_started")
		closing, cancel := context.WithTimeout(context.Background(), cfg.ShutdownTimeout)
		defer cancel()
		if err := server.Shutdown(closing); err != nil {
			_ = server.Close()
			log.Error("shutdown_failed", "error_code", "SHUTDOWN_TIMEOUT")
			return 1
		}
		log.Info("shutdown_complete")
	}
	return 0
}

func newHandler(service health.Service, log *slog.Logger, platform httpapi.Business) http.Handler {
	if platform == nil {
		return httpapi.New(service, log)
	}
	return httpapi.New(service, log, platform)
}

// startPlatform 打开数据库、执行受控迁移并组装基础平台。
func startPlatform(ctx context.Context, cfg config.Config, log *slog.Logger) (*legacyapp.App, func(), error) {
	db, err := sql.Open("mysql", cfg.DatabaseURL)
	if err != nil {
		return nil, nil, err
	}
	db.SetMaxOpenConns(20)
	db.SetMaxIdleConns(10)
	db.SetConnMaxLifetime(5 * time.Minute)
	pingCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if err = db.PingContext(pingCtx); err != nil {
		db.Close()
		return nil, nil, err
	}
	closeDB := func() { _ = db.Close() }
	if cfg.KnowledgeEnabled {
		if err = legacyapp.CheckServerVariables(ctx, db); err != nil {
			closeDB()
			return nil, nil, err
		}
	}
	results, err := migrations.Apply(ctx, db)
	if err != nil {
		closeDB()
		return nil, nil, err
	}
	for _, result := range results {
		log.Info("migration", "version", result.Version, "status", result.Status, "applied", result.Applied, "skipped", result.Skipped)
	}
	uploads, err := filepath.Abs(cfg.UploadsDir)
	if err != nil {
		closeDB()
		return nil, nil, err
	}
	if err = os.MkdirAll(uploads, 0700); err != nil {
		closeDB()
		return nil, nil, err
	}
	if len(cfg.AdminPassword) < 8 {
		closeDB()
		return nil, nil, errors.New("ADMIN_PASSWORD must contain 8–72 bytes when DATABASE_URL is configured")
	}
	app, err := legacyapp.New(ctx, legacyapp.Options{
		DB: db, Uploads: uploads, Origin: cfg.AppOrigin, Secure: cfg.CookieSecure,
		Knowledge: cfg.KnowledgeEnabled, Dimensions: cfg.EmbeddingDimensions, ProfileID: cfg.EmbeddingProfileID,
		SeedEnabled: cfg.SeedEnabled, SeedDir: cfg.SeedDir, SeedClassName: cfg.SeedClassName,
	})
	if err != nil {
		closeDB()
		return nil, nil, err
	}
	if err = app.EnsureKnowledgeProfile(ctx); err != nil {
		closeDB()
		return nil, nil, err
	}
	if err = app.Bootstrap(ctx, cfg.AdminUsername, cfg.AdminPassword); err != nil {
		closeDB()
		return nil, nil, err
	}
	if cfg.KnowledgeEnabled {
		if err = app.EnsurePlatformPrompts(ctx); err != nil {
			closeDB()
			return nil, nil, err
		}
	}
	if err = app.Seed(ctx); err != nil {
		log.Error("seed_failed", "message", err.Error())
	}
	return app, closeDB, nil
}
