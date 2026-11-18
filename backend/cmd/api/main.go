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

	_ "github.com/go-sql-driver/mysql"

	"traceable-ai-quiz/internal/application/health"
	"traceable-ai-quiz/internal/platform/config"
	"traceable-ai-quiz/internal/platform/legacyapp"
	"traceable-ai-quiz/internal/platform/logging"
	"traceable-ai-quiz/internal/platform/readiness"
	"traceable-ai-quiz/internal/transport/httpapi"
	"traceable-ai-quiz/migrations"
)

func main() { os.Exit(run()) }

func run() int {
	probe := flag.Bool("healthcheck", false, "check liveness, or readiness when the platform is configured")
	migrate := flag.Bool("migrate", false, "apply migrations once and exit")
	flag.Parse()
	cfg, err := config.Load(os.Getenv, false)
	service := "api"
	if *migrate {
		service = "migrate"
	}
	log := logging.New(os.Stdout, service, cfg.Env, cfg.Commit, cfg.LogLevel)
	if err != nil {
		log.Error("startup_failed", "error_code", "CONFIG_INVALID", "message", err.Error())
		return 1
	}
	if *migrate {
		return migrateDatabase(cfg, log)
	}
	if *probe {
		return healthcheck(cfg)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	var platform httpapi.Business
	var ready httpapi.Readiness
	if cfg.DatabaseURL != "" {
		app, checker, closeDB, err := startPlatform(ctx, cfg, log)
		if err != nil {
			log.Error("startup_failed", "error_code", "PLATFORM_START_FAILED", "message", err.Error())
			return 1
		}
		defer closeDB()
		platform = app
		ready = checker
	} else {
		log.Info("platform_disabled", "message", "DATABASE_URL 未配置，仅启动骨架运维入口")
	}

	server := &http.Server{
		Addr:              net.JoinHostPort(cfg.ListenHost, strconv.Itoa(cfg.APIPort)),
		Handler:           newHandler(health.New(cfg.Name, cfg.Version), log, ready, platform),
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
		// 先让 readyz 立即返回 503，再停止接收新连接并排空在途请求。
		if checker, ok := ready.(*readiness.Checker); ok {
			checker.BeginShutdown()
		}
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

// healthcheck 是容器探针入口：配置了数据库时检查就绪，否则只检查进程存活。
// 这样 default 骨架不因未配置 MySQL 被判不健康，platform 模式又不会在迁移完成前放行 web。
func healthcheck(cfg config.Config) int {
	path := "/api/healthz"
	if cfg.DatabaseURL != "" {
		path = "/api/readyz"
	}
	client := http.Client{Timeout: 2 * time.Second}
	resp, err := client.Get("http://" + net.JoinHostPort("127.0.0.1", strconv.Itoa(cfg.APIPort)) + path)
	if err != nil {
		return 1
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return 1
	}
	return 0
}

func newHandler(service health.Service, log *slog.Logger, ready httpapi.Readiness, platform httpapi.Business) http.Handler {
	if platform == nil {
		return httpapi.New(service, log, ready)
	}
	return httpapi.New(service, log, ready, platform)
}

// migrateDatabase 是一次性迁移阶段的入口：等待 MySQL 可达，执行迁移后退出。
// api/worker 不再执行迁移，只校验迁移版本，避免多个服务抢跑 DDL。
func migrateDatabase(cfg config.Config, log *slog.Logger) int {
	if cfg.DatabaseURL == "" {
		log.Error("startup_failed", "error_code", "CONFIG_INVALID", "message", "migrate 需要 DATABASE_URL")
		return 1
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	db, err := sql.Open("mysql", cfg.DatabaseURL)
	if err != nil {
		log.Error("startup_failed", "error_code", "DB_UNAVAILABLE", "message", err.Error())
		return 1
	}
	defer db.Close()
	if !waitForDatabase(ctx, db, 60*time.Second) {
		log.Error("startup_failed", "error_code", "DB_UNAVAILABLE", "message", "MySQL 在 60 秒内不可达")
		return 1
	}
	if cfg.KnowledgeEnabled {
		if err = legacyapp.CheckServerVariables(ctx, db); err != nil {
			log.Error("startup_failed", "error_code", "DB_CONFIG_INVALID", "message", err.Error())
			return 1
		}
	}
	results, err := migrations.Apply(ctx, db)
	if err != nil {
		log.Error("migration_failed", "error_code", "MIGRATION_FAILED", "message", err.Error())
		return 1
	}
	for _, result := range results {
		log.Info("migration", "version", result.Version, "status", result.Status, "applied", result.Applied, "skipped", result.Skipped)
	}
	log.Info("migration_complete", "versions", len(results))
	return 0
}

func waitForDatabase(ctx context.Context, db *sql.DB, budget time.Duration) bool {
	deadline := time.Now().Add(budget)
	for {
		ping, cancel := context.WithTimeout(ctx, 5*time.Second)
		err := db.PingContext(ping)
		cancel()
		if err == nil {
			return true
		}
		if ctx.Err() != nil || time.Now().After(deadline) {
			return false
		}
		select {
		case <-ctx.Done():
			return false
		case <-time.After(2 * time.Second):
		}
	}
}

// startPlatform 打开数据库、校验迁移阶段已完成并组装基础平台。
func startPlatform(ctx context.Context, cfg config.Config, log *slog.Logger) (*legacyapp.App, *readiness.Checker, func(), error) {
	db, err := sql.Open("mysql", cfg.DatabaseURL)
	if err != nil {
		return nil, nil, nil, err
	}
	db.SetMaxOpenConns(20)
	db.SetMaxIdleConns(10)
	db.SetConnMaxLifetime(5 * time.Minute)
	pingCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if err = db.PingContext(pingCtx); err != nil {
		db.Close()
		return nil, nil, nil, err
	}
	closeDB := func() { _ = db.Close() }
	if cfg.KnowledgeEnabled {
		if err = legacyapp.CheckServerVariables(ctx, db); err != nil {
			closeDB()
			return nil, nil, nil, err
		}
	}
	// 迁移是独立的一次性阶段；api 启动只确认版本，不执行 DDL。
	verifyCtx, verifyCancel := context.WithTimeout(ctx, 5*time.Second)
	err = migrations.Verify(verifyCtx, db)
	verifyCancel()
	if err != nil {
		closeDB()
		return nil, nil, nil, err
	}
	uploads, err := filepath.Abs(cfg.UploadsDir)
	if err != nil {
		closeDB()
		return nil, nil, nil, err
	}
	if err = os.MkdirAll(uploads, 0700); err != nil {
		closeDB()
		return nil, nil, nil, err
	}
	if len(cfg.AdminPassword) < 8 {
		closeDB()
		return nil, nil, nil, errors.New("ADMIN_PASSWORD must contain 8–72 bytes when DATABASE_URL is configured")
	}
	app, err := legacyapp.New(ctx, legacyapp.Options{
		DB: db, Uploads: uploads, Origin: cfg.AppOrigin, Secure: cfg.CookieSecure,
		Knowledge: cfg.KnowledgeEnabled, Dimensions: cfg.EmbeddingDimensions, ProfileID: cfg.EmbeddingProfileID,
		SeedEnabled: cfg.SeedEnabled, SeedDir: cfg.SeedDir, SeedClassName: cfg.SeedClassName,
	})
	if err != nil {
		closeDB()
		return nil, nil, nil, err
	}
	if err = app.EnsureKnowledgeProfile(ctx); err != nil {
		closeDB()
		return nil, nil, nil, err
	}
	if err = app.Bootstrap(ctx, cfg.AdminUsername, cfg.AdminPassword); err != nil {
		closeDB()
		return nil, nil, nil, err
	}
	if cfg.KnowledgeEnabled {
		if err = app.EnsurePlatformPrompts(ctx); err != nil {
			closeDB()
			return nil, nil, nil, err
		}
	}
	if err = app.Seed(ctx); err != nil {
		log.Error("seed_failed", "message", err.Error())
	}
	checker := readiness.New(db, cfg.QdrantURL, cfg.QdrantAPIKey, cfg.KnowledgeEnabled)
	return app, checker, closeDB, nil
}
