package legacyapp

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"database/sql/driver"

	"github.com/go-sql-driver/mysql"

	"golang.org/x/crypto/bcrypt"
	"traceable-ai-quiz/migrations"
)

type User struct {
	ID       string `json:"id"`
	Username string `json:"username"`
	Name     string `json:"name"`
	Role     string `json:"role"`
}
type attempt struct {
	count int
	until time.Time
}
type App struct {
	db              *sql.DB
	uploads, origin string
	secure          bool
	knowledge       bool
	vectors         *vectorStore
	gateway         *gatewayClient
	// embedBatchSize 是单次嵌入请求的最大行数；百炼等 OpenAI 兼容接口上限为 10。
	embedBatchSize int
	// answerMinScore 是问答的拒答阈值：最高向量相似度低于它就直接拒答，不调用模型。
	answerMinScore float64
	seedEnabled    bool
	seedDir        string
	seedClassName  string
	profileID      string
	mu             sync.Mutex
	attempts       map[string]attempt
	mux            http.Handler
	handlerOnce    sync.Once
}
type apiError struct {
	status  int
	message string
}

// rowScanner 同时适配 *sql.Row 与 *sql.Rows，便于共用一个扫描函数。
type rowScanner interface {
	Scan(dest ...any) error
}

func (e *apiError) Error() string           { return e.message }
func fail(status int, message string) error { return &apiError{status, message} }
func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// writeError 保留兼容的 error 字段，并回传外层路由生成的请求号，便于页面和日志关联。
func writeError(w http.ResponseWriter, status int, message string) {
	body := map[string]string{"error": message}
	if requestID := w.Header().Get("X-Request-ID"); requestID != "" {
		body["request_id"] = requestID
	}
	writeJSON(w, status, body)
}
func decode(w http.ResponseWriter, r *http.Request, v any) error {
	r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
	d := json.NewDecoder(r.Body)
	d.DisallowUnknownFields()
	if err := d.Decode(v); err != nil {
		return fail(400, "请求内容不正确")
	}
	if err := d.Decode(&struct{}{}); err != io.EOF {
		return fail(400, "请求只能包含一个 JSON 对象")
	}
	return nil
}
func randomID(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b)
}

// randomUUID 生成带连字符的 UUID 文本；切片标识要同时用作 Qdrant 点标识。
func randomUUID() string {
	raw := randomID(16)
	return raw[0:8] + "-" + raw[8:12] + "-" + raw[12:16] + "-" + raw[16:20] + "-" + raw[20:32]
}
func tokenHash(s string) string { h := sha256.Sum256([]byte(s)); return hex.EncodeToString(h[:]) }
func env(key, fallback string) string {
	if s := os.Getenv(key); s != "" {
		return s
	}
	return fallback
}

// conflict 识别唯一键冲突（MySQL 1062）。
func conflict(err error) bool {
	var me *mysql.MySQLError
	return errors.As(err, &me) && me.Number == 1062
}

// isAlreadyApplied 把重复对象错误视为「迁移已应用」。
// MySQL 的 DDL 会隐式提交，无法像 PostgreSQL 那样整体回滚，因此迁移脚本写成可重复执行的形式。
func isAlreadyApplied(err error) bool {
	var me *mysql.MySQLError
	if !errors.As(err, &me) {
		return false
	}
	switch me.Number {
	case 1050, // 表已存在
		1060, // 列已存在
		1061, // 索引已存在
		1826: // 外键名已存在
		return true
	}
	return false
}

// unavailable 识别数据库连接类错误。SQL 业务错误仍按 500 处理，避免把 schema 缺陷伪装成依赖故障。
func unavailable(err error) bool {
	if errors.Is(err, sql.ErrConnDone) || errors.Is(err, driver.ErrBadConn) || errors.Is(err, context.DeadlineExceeded) {
		return true
	}
	var netErr *net.OpError
	return errors.As(err, &netErr)
}

type endpoint func(http.ResponseWriter, *http.Request, *User) error

// sameOrigin 判定写请求是否来自本站：
//   - 浏览器明确标注 cross-site 的直接拒绝；
//   - 没带 Origin（curl、同源表单）按同源处理；
//   - Origin 与请求自身的 Host 一致（localhost、127.0.0.1、局域网地址都算）通过；
//   - 否则必须命中 APP_ORIGIN（支持逗号分隔多个来源，用于反向代理或自定义域名）。
func (a *App) sameOrigin(r *http.Request) bool {
	if r.Header.Get("Sec-Fetch-Site") == "cross-site" {
		return false
	}
	origin := r.Header.Get("Origin")
	if origin == "" {
		return true
	}
	if parsed, err := url.Parse(origin); err == nil {
		host := r.Host
		// 有些反向代理会去掉端口，因此主机名一致也算同源（端口再由 APP_ORIGIN 兜底）。
		if strings.EqualFold(parsed.Host, host) ||
			(strings.EqualFold(parsed.Hostname(), hostname(host)) && parsed.Hostname() != "") {
			return true
		}
	}
	for _, allowed := range strings.Split(a.origin, ",") {
		if strings.TrimSpace(allowed) == origin {
			return true
		}
	}
	return false
}

// hostname 去掉 Host 里的端口，兼容 IPv6 字面量写法。
func hostname(host string) string {
	if strings.HasPrefix(host, "[") {
		if end := strings.Index(host, "]"); end > 0 {
			return host[1:end]
		}
	}
	if index := strings.LastIndex(host, ":"); index > 0 {
		return host[:index]
	}
	return host
}

// routeSpec 描述一个对外操作。路由注册与 `docs/openapi.json` 的一致性检查共用这一份数据，
// 因此新增接口时不会出现「实现了但文档没有」或反之的漂移。
type routeSpec struct {
	Method  string
	Pattern string
	Auth    bool
	Handler endpoint
}

func (a *App) mount(mux *http.ServeMux, spec routeSpec) {
	mux.HandleFunc(spec.Method+" "+spec.Pattern, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Cache-Control", "no-store")
		if r.Method != "GET" && r.Method != "HEAD" {
			if !bearerOnly(r) && !a.sameOrigin(r) {
				writeError(w, 403, "不允许跨站请求")
				return
			}
		}
		var u *User
		var err error
		if spec.Auth {
			u, err = a.currentUser(r)
		}
		if err == nil {
			err = spec.Handler(w, r, u)
		}
		if err != nil {
			var e *apiError
			if errors.As(err, &e) {
				writeError(w, e.status, e.message)
			} else if unavailable(err) {
				// 数据库/向量库连接失败不能误报成 401 或普通 500；请求级 5 秒预算内明确 503。
				log.Printf("%s %s: dependency unavailable: %v", r.Method, r.URL.Path, err)
				writeError(w, 503, "依赖服务暂不可用，请稍后重试")
			} else {
				log.Printf("%s %s: %v", r.Method, r.URL.Path, err)
				writeError(w, 500, "服务暂时不可用，请稍后重试")
			}
		}
	})
}

// requestToken 取出请求携带的凭证：优先 Authorization: Bearer，其次浏览器 Cookie。
func requestToken(r *http.Request) (string, string) {
	if header := r.Header.Get("Authorization"); len(header) > 7 && strings.EqualFold(header[:7], "bearer ") {
		return strings.TrimSpace(header[7:]), "bearer"
	}
	if c, err := r.Cookie("teaching_session"); err == nil {
		return c.Value, "cookie"
	}
	return "", ""
}

// bearerOnly 判断请求是否「只带 Bearer 令牌」。令牌不会被浏览器自动携带，
// 因此这类请求不做同源校验；同时带 Cookie 的请求仍按 Cookie 规则校验，防 CSRF。
func bearerOnly(r *http.Request) bool {
	value, kind := requestToken(r)
	if kind != "bearer" || value == "" {
		return false
	}
	_, err := r.Cookie("teaching_session")
	return err != nil
}

func (a *App) currentUser(r *http.Request) (*User, error) {
	value, kind := requestToken(r)
	if value == "" {
		return nil, fail(401, "请先登录")
	}
	u := &User{}
	err := a.db.QueryRowContext(r.Context(), `SELECT u.id,u.username,u.name,u.role FROM sessions s JOIN users u ON u.id=s.user_id WHERE s.token_hash=? AND s.expires_at>NOW(6)`, tokenHash(value)).Scan(&u.ID, &u.Username, &u.Name, &u.Role)
	if errors.Is(err, sql.ErrNoRows) {
		if kind == "bearer" {
			return nil, fail(401, "令牌无效或已过期")
		}
		return nil, fail(401, "登录已过期，请重新登录")
	}
	return u, err
}
func (a *App) session(w http.ResponseWriter, r *http.Request, u User) error {
	token := randomID(32)
	_, err := a.db.ExecContext(r.Context(), `INSERT INTO sessions(token_hash,user_id,expires_at) VALUES(?,?,?)`, tokenHash(token), u.ID, time.Now().UTC().Add(sessionLifetime))
	if err != nil {
		return err
	}
	http.SetCookie(w, &http.Cookie{Name: "teaching_session", Value: token, Path: "/", HttpOnly: true, Secure: a.secure, SameSite: http.SameSiteLaxMode, MaxAge: int(sessionLifetime.Seconds())})
	writeJSON(w, 200, u)
	return nil
}
func (a *App) limited(r *http.Request) bool {
	ip, _, _ := net.SplitHostPort(r.RemoteAddr)
	a.mu.Lock()
	defer a.mu.Unlock()
	now := time.Now()
	for k, v := range a.attempts {
		if now.After(v.until) {
			delete(a.attempts, k)
		}
	}
	v := a.attempts[ip]
	if v.until.IsZero() {
		v.until = now.Add(10 * time.Minute)
	}
	v.count++
	a.attempts[ip] = v
	return v.count > 40
}

// Options 是受控适配后的基础平台运行参数。数据库与上传目录由骨架入口注入，
// 业务代码不自行读取部署路径；网关与 Qdrant 仍只从服务端环境读取。
type Options struct {
	DB            *sql.DB
	Uploads       string
	Origin        string
	Secure        bool
	Knowledge     bool
	Dimensions    int
	ProfileID     string
	SeedEnabled   bool
	SeedDir       string
	SeedClassName string
}

// New 组装基础平台应用。它不启动 HTTP 服务，也不执行数据库迁移；
// 迁移由独立 migrations 包在入口处调用。
func New(ctx context.Context, options Options) (*App, error) {
	if options.DB == nil {
		return nil, errors.New("database is required")
	}
	if options.Dimensions <= 0 {
		options.Dimensions = 1024
	}
	if options.ProfileID == "" {
		options.ProfileID = "gateway-embedding-v1"
	}
	a := &App{
		db: options.DB, uploads: options.Uploads, origin: options.Origin,
		secure: options.Secure, knowledge: options.Knowledge,
		seedEnabled: options.SeedEnabled, seedDir: options.SeedDir,
		seedClassName: options.SeedClassName, profileID: options.ProfileID,
		attempts: map[string]attempt{},
	}
	if a.knowledge {
		a.embedBatchSize = embedBatchSizeFromEnv()
		a.answerMinScore = answerMinScoreFromEnv()
		a.gateway = newGatewayClient(options.Dimensions)
		a.vectors = newVectorStore(options.Dimensions)
		if err := a.vectors.ensureCollection(ctx); err != nil {
			return nil, err
		}
	}
	a.mux = a.buildHandler()
	return a, nil
}

func (a *App) buildHandler() http.Handler {
	mux := http.NewServeMux()
	for _, spec := range a.routes() {
		a.mount(mux, spec)
	}
	return mux
}

// Handler 返回基础平台路由；骨架在外层统一记录请求日志与请求号。
func (a *App) Handler() http.Handler {
	a.handlerOnce.Do(func() {
		if a.mux == nil {
			a.mux = a.buildHandler()
		}
	})
	return a.mux
}

// ServeHTTP 让 App 直接作为骨架的业务处理器。
func (a *App) ServeHTTP(w http.ResponseWriter, r *http.Request) { a.Handler().ServeHTTP(w, r) }

// Match 判断请求是否命中基础平台路由。骨架用它区分业务路由与未知 /api 路径。
func (a *App) Match(r *http.Request) bool {
	mux, ok := a.Handler().(*http.ServeMux)
	if !ok {
		return false
	}
	_, pattern := mux.Handler(r)
	return pattern != ""
}

// Bootstrap 幂等写入管理员账号；已存在同名账号时不覆盖密码，但要求其角色为 admin。
func (a *App) Bootstrap(ctx context.Context, username, password string) error {
	username = strings.ToLower(strings.TrimSpace(username))
	if !usernamePattern.MatchString(username) {
		return fmt.Errorf("ADMIN_USERNAME must contain 3–32 lowercase letters, digits or underscores")
	}
	if len(password) < 8 || len(password) > 72 {
		return fmt.Errorf("ADMIN_PASSWORD must contain 8–72 bytes; configure .env before startup")
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	if _, err = a.db.ExecContext(ctx, `INSERT INTO users(id,username,name,password_hash,role) VALUES(?,?,?,?,'admin') ON DUPLICATE KEY UPDATE id=id`, randomID(16), username, "平台管理员", string(hash)); err != nil {
		return err
	}
	var role string
	if err = a.db.QueryRowContext(ctx, `SELECT role FROM users WHERE username=?`, username).Scan(&role); err != nil {
		return err
	}
	if role != "admin" {
		return fmt.Errorf("ADMIN_USERNAME conflicts with an existing non-administrator account")
	}
	return nil
}

// EnsurePlatformPrompts 写入平台默认提示词与内置技能，已存在行不改写。
func (a *App) EnsurePlatformPrompts(ctx context.Context) error { return a.ensurePlatformPrompts(ctx) }

// EnsureKnowledgeProfile 在网关已配置时注册活动嵌入配置；未配置时跳过，上传不会排队。
func (a *App) EnsureKnowledgeProfile(ctx context.Context) error {
	if !a.knowledge || a.gateway == nil || !a.gateway.configured() {
		return nil
	}
	return a.ensureKnowledgeProfile(ctx)
}

// RunWorker 运行知识库索引 worker；调用方负责数据库连接与迁移。
func (a *App) RunWorker(ctx context.Context) error {
	if !a.knowledge || a.gateway == nil || a.vectors == nil {
		return errors.New("KNOWLEDGE_ENABLED must be true for worker")
	}
	return a.runKnowledgeWorker(ctx)
}

// Seed 在显式开启时导入受控种子；默认关闭，且不导入课程材料。
func (a *App) Seed(ctx context.Context) error {
	if !a.seedEnabled {
		return nil
	}
	return a.importSeeds(ctx)
}

// CheckServerVariables 保留旧平台入口，实际委托给 migrations 包，避免两套判定。
func CheckServerVariables(ctx context.Context, db *sql.DB) error {
	return migrations.CheckServerVariables(ctx, db)
}

// embedBatchSizeFromEnv 读取 EMBEDDING_BATCH_SIZE，默认 10：
// 百炼 OpenAI 兼容接口单次最多 10 行，超过会直接 400。
func embedBatchSizeFromEnv() int {
	raw := strings.TrimSpace(os.Getenv("EMBEDDING_BATCH_SIZE"))
	if raw == "" {
		return 10
	}
	value, err := strconv.Atoi(raw)
	if err != nil || value < 1 || value > 100 {
		return 10
	}
	return value
}

// answerMinScoreFromEnv 读取 KNOWLEDGE_ANSWER_MIN_SCORE，默认 0.40。
// 阈值用 development 数据集标定：可答最低 0.413、不可答最高(可修复部分) 0.381，取两者之间。
func answerMinScoreFromEnv() float64 {
	raw := strings.TrimSpace(os.Getenv("KNOWLEDGE_ANSWER_MIN_SCORE"))
	if raw == "" {
		return 0.40
	}
	value, err := strconv.ParseFloat(raw, 64)
	if err != nil || value < 0 || value > 1 {
		return 0.40
	}
	return value
}
