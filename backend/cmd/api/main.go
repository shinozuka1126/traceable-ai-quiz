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
	"strings"
	"syscall"
	"time"

	_ "github.com/go-sql-driver/mysql"

	"traceable-ai-quiz/internal/application/health"
	"traceable-ai-quiz/internal/platform/config"
	"traceable-ai-quiz/internal/platform/legacyapp"
	"traceable-ai-quiz/internal/platform/logging"
	"traceable-ai-quiz/internal/platform/readiness"
	"traceable-ai-quiz/internal/quiz/attempts"
	"traceable-ai-quiz/internal/quiz/evalannotation"
	"traceable-ai-quiz/internal/quiz/evalcampaign"
	"traceable-ai-quiz/internal/quiz/evalimport"
	"traceable-ai-quiz/internal/quiz/gateway"
	"traceable-ai-quiz/internal/quiz/generate"
	quizhttp "traceable-ai-quiz/internal/quiz/httpapi"
	"traceable-ai-quiz/internal/quiz/jobs"
	"traceable-ai-quiz/internal/quiz/plan"
	"traceable-ai-quiz/internal/quiz/prompt"
	"traceable-ai-quiz/internal/quiz/provenance"
	"traceable-ai-quiz/internal/quiz/runner"
	"traceable-ai-quiz/internal/quiz/sources"
	"traceable-ai-quiz/internal/quiz/worker"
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

	var businesses []httpapi.Business
	var ready httpapi.Readiness
	if cfg.DatabaseURL != "" {
		platforms, checker, closeDB, err := startPlatform(ctx, cfg, log)
		if err != nil {
			log.Error("startup_failed", "error_code", "PLATFORM_START_FAILED", "message", err.Error())
			return 1
		}
		defer closeDB()
		businesses = platforms
		ready = checker
	} else {
		log.Info("platform_disabled", "message", "DATABASE_URL 未配置，仅启动骨架运维入口")
	}

	server := &http.Server{
		Addr:              net.JoinHostPort(cfg.ListenHost, strconv.Itoa(cfg.APIPort)),
		Handler:           newHandler(health.New(cfg.Name, cfg.Version), log, ready, businesses...),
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
	log.Info("server_starting", "port", cfg.APIPort, "platform", len(businesses) > 0)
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

func newHandler(service health.Service, log *slog.Logger, ready httpapi.Readiness, businesses ...httpapi.Business) http.Handler {
	return httpapi.New(service, log, ready, businesses...)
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

// startPlatform 打开数据库、校验迁移阶段已完成，并组装基础平台与组卷路由。
func startPlatform(ctx context.Context, cfg config.Config, log *slog.Logger) ([]httpapi.Business, *readiness.Checker, func(), error) {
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
	// 预置组卷提示词的不变版本：提交时必须能引用到一个真实存在的版本。
	promptStore := prompt.NewStore(db)
	var adminID sql.NullString
	if err = db.QueryRowContext(ctx, `SELECT id FROM users WHERE role='admin' ORDER BY created_at LIMIT 1`).Scan(&adminID); err != nil {
		closeDB()
		return nil, nil, nil, err
	}
	if adminID.Valid {
		if _, err = promptStore.EnsureDefault(ctx, adminID.String); err != nil {
			closeDB()
			return nil, nil, nil, err
		}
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
	// 就绪契约不接收知识库开关：基础平台配置后 Qdrant 始终是就绪依赖。
	checker := readiness.New(db, cfg.QdrantURL, cfg.QdrantAPIKey)
	// 组卷路由独立装配：复用基础平台的会话与班级关系，不复制认证。
	quiz := quizhttp.New(app, quizhttp.Options{
		Origin:      cfg.AppOrigin,
		Sources:     provenance.NewStore(db),
		Runs:        plan.NewStore(db),
		Catalog:     sources.NewStore(db),
		Prompts:     promptStore,
		Eval:        quizhttp.NewEvalStore(db),
		Items:       quizhttp.NewItemStore(db),
		Papers:      quizhttp.NewPaperStore(db),
		Outcomes:    runner.NewStore(db),
		Regenerator: quizRegenerator(db),
		Campaign:    quizCampaign(db, app),
		Importer:    evalimport.NewStore(db),
		Annotations: evalannotation.NewStore(db),
	})
	return []httpapi.Business{app, quiz}, checker, closeDB, nil
}

// quizRegenerator 组装逐题替换所需的生成通道；缺少网关配置时返回 nil，
// 接口会返回 503 而不是静默失败。
func quizRegenerator(db *sql.DB) *worker.Worker {
	chatURL := strings.TrimRight(os.Getenv("CHAT_BASE_URL"), "/")
	if chatURL == "" {
		chatURL = strings.TrimRight(os.Getenv("GATEWAY_BASE_URL"), "/")
	}
	if chatURL == "" {
		return nil
	}
	apiKey := os.Getenv("CHAT_API_KEY")
	if apiKey == "" {
		apiKey = os.Getenv("GATEWAY_API_KEY")
	}
	timeout := 60 * time.Second
	if raw := os.Getenv("GATEWAY_TIMEOUT"); raw != "" {
		if parsed, err := time.ParseDuration(raw); err == nil && parsed > 0 {
			timeout = parsed
		}
	}
	client, err := gateway.New(gateway.Config{
		BaseURL: chatURL, APIKey: apiKey, Model: os.Getenv("CHAT_MODEL"), Timeout: timeout,
	})
	if err != nil {
		return nil
	}
	return &worker.Worker{
		Jobs: jobs.NewStore(db), Attempts: attempts.NewStore(db), Runs: plan.NewStore(db),
		Catalog: sources.NewStore(db), Prompts: prompt.NewStore(db),
		Gen: &generate.Generator{Gateway: client}, Outcomes: runner.NewStore(db), DB: db,
	}
}

// quizCampaign 组装评测执行器：需要生成通道、任务存储与尝试存储；
// 缺少网关配置时返回 nil，创建评测返回 503 而不是静默失败。
func quizCampaign(db *sql.DB, app *legacyapp.App) *evalcampaign.Campaign {
	workerInstance := quizRegenerator(db)
	if workerInstance == nil {
		return nil
	}
	return evalcampaign.NewCampaign(evalcampaign.NewStore(db), evalcampaign.Deps{
		Runs:               plan.NewStore(db),
		Attempts:           attempts.NewStore(db),
		Worker:             workerInstance,
		QA:                 qaBridge{app: app},
		PromptVersion:      quizPromptVersion(),
		ModelConfigVersion: os.Getenv("APP_VERSION"),
	})
}

// quizPromptVersion 允许用环境变量覆盖评测使用的提示词版本，默认取平台内置版本。
func quizPromptVersion() string {
	if value := strings.TrimSpace(os.Getenv("QUIZ_PROMPT_VERSION")); value != "" {
		return value
	}
	return prompt.DefaultGenerationVersion
}

// qaBridge 把基础平台的知识库问答适配成评测执行器需要的接口。
type qaBridge struct{ app *legacyapp.App }

// AnswerForEval 以直答场景执行一次问答；评测不需要引导式回答。
func (b qaBridge) AnswerForEval(ctx context.Context, classID, actorID, question string) (evalcampaign.QAResult, error) {
	if b.app == nil {
		return evalcampaign.QAResult{}, errors.New("知识库问答未启用")
	}
	user := &legacyapp.User{ID: actorID, Role: "teacher"}
	outcome, err := b.app.AnswerKnowledge(ctx, classID, user, question, legacyapp.AnswerModeDirect, nil)
	if err != nil {
		return evalcampaign.QAResult{}, err
	}
	return evalcampaign.QAResult{Status: outcome.Status, Answer: outcome.Answer, Citations: outcome.Citations}, nil
}
