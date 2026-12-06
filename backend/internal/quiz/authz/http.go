package authz

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
)

// Failure 是领域错误映射后的 HTTP 结果。
type Failure struct {
	Status  int
	Code    string
	Message string
}

// MapError 按 api-contract.md 的错误码映射。
// 归档班级只读用 403 FORBIDDEN：契约没有单独的“已归档”错误码，且每个操作都已声明 403。
func MapError(err error) Failure {
	switch {
	case errors.Is(err, ErrUnauthenticated):
		return Failure{Status: http.StatusUnauthorized, Code: "UNAUTHENTICATED", Message: ErrUnauthenticated.Error()}
	case errors.Is(err, ErrCrossOrigin):
		return Failure{Status: http.StatusForbidden, Code: "ORIGIN_REJECTED", Message: ErrCrossOrigin.Error()}
	case errors.Is(err, ErrForbidden):
		return Failure{Status: http.StatusForbidden, Code: "FORBIDDEN", Message: ErrForbidden.Error()}
	case errors.Is(err, ErrArchived):
		return Failure{Status: http.StatusForbidden, Code: "FORBIDDEN", Message: ErrArchived.Error()}
	case errors.Is(err, ErrNotFound):
		return Failure{Status: http.StatusNotFound, Code: "NOT_FOUND", Message: ErrNotFound.Error()}
	default:
		return Failure{Status: http.StatusInternalServerError, Code: "INTERNAL_ERROR", Message: "服务暂时不可用"}
	}
}

type accessKey struct{}

// WithAccess 把授权结果放进请求上下文。
func WithAccess(ctx context.Context, access Access) context.Context {
	return context.WithValue(ctx, accessKey{}, access)
}

// FromContext 取出授权结果；只有经过 Middleware 的处理器才能拿到。
func FromContext(ctx context.Context) (Access, bool) {
	access, ok := ctx.Value(accessKey{}).(Access)
	return access, ok
}

// Middleware 包装需要教师权限的处理器。classParam 为空时取 "class_id"。
// 授权失败时直接写出 ApiError 并停止，业务处理器不会被调用。
func Middleware(guard *Guard, write bool, classParam string, next http.Handler) http.Handler {
	if classParam == "" {
		classParam = "class_id"
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		classID := r.PathValue(classParam)
		var access Access
		var err error
		if write {
			access, err = guard.Write(r.Context(), r, classID)
		} else {
			access, err = guard.Read(r.Context(), r, classID)
		}
		if err != nil {
			writeFailure(w, r, MapError(err))
			return
		}
		next.ServeHTTP(w, r.WithContext(WithAccess(r.Context(), access)))
	})
}

// writeFailure 输出与骨架一致的 ApiError 结构；请求号沿用外层路由写入的响应头。
func writeFailure(w http.ResponseWriter, r *http.Request, failure Failure) {
	requestID := w.Header().Get("X-Request-ID")
	if requestID == "" {
		requestID = r.Header.Get("X-Request-ID")
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(failure.Status)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"code":       failure.Code,
		"message":    failure.Message,
		"request_id": requestID,
	})
}

// MemberWriteMiddleware 允许班级成员写入：用于评测标注这类只需成员身份的写操作。
func MemberWriteMiddleware(guard *Guard, classParam string, next http.Handler) http.Handler {
	if classParam == "" {
		classParam = "class_id"
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		access, err := guard.MemberWrite(r.Context(), r, r.PathValue(classParam))
		if err != nil {
			writeFailure(w, r, MapError(err))
			return
		}
		next.ServeHTTP(w, r.WithContext(WithAccess(r.Context(), access)))
	})
}

// MemberReadMiddleware 允许班级成员读取：标注者需要看到待标材料。
func MemberReadMiddleware(guard *Guard, classParam string, next http.Handler) http.Handler {
	if classParam == "" {
		classParam = "class_id"
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		access, err := guard.MemberRead(r.Context(), r, r.PathValue(classParam))
		if err != nil {
			writeFailure(w, r, MapError(err))
			return
		}
		next.ServeHTTP(w, r.WithContext(WithAccess(r.Context(), access)))
	})
}

// PracticeMiddleware 供学生做题入口使用：非成员返回 403。
func PracticeMiddleware(guard *Guard, write bool, classParam string, next http.Handler) http.Handler {
	if classParam == "" {
		classParam = "class_id"
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		access, err := guard.Practice(r.Context(), r, r.PathValue(classParam), write)
		if err != nil {
			writeFailure(w, r, MapError(err))
			return
		}
		next.ServeHTTP(w, r.WithContext(WithAccess(r.Context(), access)))
	})
}
