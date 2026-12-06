package httpapi

import (
	"context"
	"crypto/rand"
	"embed"
	"encoding/hex"
	"encoding/json"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"traceable-ai-quiz/internal/application/health"
)

//go:embed openapi.json
var contract embed.FS

var PublicRoutes = map[string]string{
	"/health": "get", "/api/health": "get", "/api/healthz": "get", "/api/readyz": "get", "/api/openapi.json": "get",
}

// Readiness 返回各依赖检查项与整体就绪状态；nil 表示未配置基础平台。
type Readiness interface {
	Ready(context.Context) (map[string]string, bool)
}

type apiError struct {
	Code      string `json:"code"`
	Message   string `json:"message"`
	RequestID string `json:"request_id"`
}

// Business 是受控导入的基础平台 HTTP 路由。骨架负责请求号、日志与公开入口；
// 命中基础平台路由的请求交给它处理，未命中仍按骨架语义返回 401/404。
type Business interface {
	Match(*http.Request) bool
	http.Handler
}

type statusWriter struct {
	http.ResponseWriter
	status int
}

func (w *statusWriter) WriteHeader(code int) { w.status = code; w.ResponseWriter.WriteHeader(code) }

// Flush 把 SSE 的刷新能力透传给底层 ResponseWriter，业务层才能逐事件下发。
func (w *statusWriter) Flush() {
	if flusher, ok := w.ResponseWriter.(http.Flusher); ok {
		flusher.Flush()
	}
}

// Unwrap 支持 http.ResponseController 访问底层连接。
func (w *statusWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

func New(service health.Service, log *slog.Logger, ready Readiness, businesses ...Business) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		started := time.Now()
		var id [16]byte
		_, _ = rand.Read(id[:])
		requestID := hex.EncodeToString(id[:])
		out := &statusWriter{ResponseWriter: w, status: http.StatusOK}
		out.Header().Set("Content-Type", "application/json; charset=utf-8")
		out.Header().Set("Cache-Control", "no-store")
		out.Header().Set("X-Request-ID", requestID)
		defer func() {
			log.Info("http_request", "request_id", requestID, "method", r.Method, "path", r.URL.Path, "status", out.status, "duration_ms", time.Since(started).Milliseconds())
		}()
		fail := func(status int, code, message string) {
			out.WriteHeader(status)
			_ = json.NewEncoder(out).Encode(apiError{code, message, requestID})
		}
		if _, ok := PublicRoutes[r.URL.Path]; !ok {
			// 按装配顺序依次询问各业务处理器；基础平台与组卷各自的 mux 互不覆盖。
			for _, business := range businesses {
				if business != nil && business.Match(r) {
					business.ServeHTTP(out, r)
					return
				}
			}
			if r.URL.Path == "/api" || strings.HasPrefix(r.URL.Path, "/api/") {
				fail(401, "UNAUTHENTICATED", "此业务入口尚未启用")
			} else {
				fail(404, "NOT_FOUND", "资源不存在")
			}
			return
		}
		if r.Method != http.MethodGet {
			out.Header().Set("Allow", "GET")
			fail(405, "METHOD_NOT_ALLOWED", "仅支持 GET")
			return
		}
		if r.URL.RawQuery != "" {
			fail(422, "VALIDATION_ERROR", "此接口不接受查询参数")
			return
		}
		if r.URL.Path == "/api/openapi.json" {
			data, _ := contract.ReadFile("openapi.json")
			_, _ = out.Write(data)
			return
		}
		if r.URL.Path == "/api/readyz" {
			if ready == nil {
				out.WriteHeader(http.StatusServiceUnavailable)
				_ = json.NewEncoder(out).Encode(map[string]any{
					"code": "PLATFORM_DISABLED", "message": "基础平台未配置", "request_id": requestID,
					"checks": map[string]string{"mysql": "not_configured", "migrations": "not_configured", "qdrant": "not_configured"},
				})
				return
			}
			checks, ok := ready.Ready(r.Context())
			if !ok {
				out.WriteHeader(http.StatusServiceUnavailable)
				_ = json.NewEncoder(out).Encode(map[string]any{
					"code": "DEPENDENCY_UNAVAILABLE", "message": "依赖服务未就绪", "request_id": requestID, "checks": checks,
				})
				return
			}
			_ = json.NewEncoder(out).Encode(map[string]any{"status": "ready", "checks": checks})
			return
		}
		_ = json.NewEncoder(out).Encode(service.Status())
	})
}
