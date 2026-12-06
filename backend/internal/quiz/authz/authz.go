// Package authz 是组卷与评测领域的服务端授权守卫。
//
// 约定（与 docs/api-contract.md 一致）：
//   - 全部操作要求当前班级教师；
//   - 未登录 401，本班学生 403；
//   - 班级不存在、跨班或非成员一律 404，避免泄露资源是否存在；
//   - 归档班级只读，写操作拒绝；
//   - Cookie 写请求校验同源，只带 Bearer 的脚本请求不做同源校验。
//
// 本包不查库，也不认识基础平台的类型：会话与班级关系由 Platform 端口提供，
// 由平台适配层实现，从而复用已有认证而不再建一套账号体系。
package authz

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"
)

// 领域错误。传输层负责把它们映射成 HTTP 状态与 ApiError.code。
var (
	ErrUnauthenticated = errors.New("请先登录")
	ErrNotFound        = errors.New("班级不存在")
	ErrForbidden       = errors.New("需要班级教师权限")
	ErrArchived        = errors.New("班级已归档，不能修改")
	ErrCrossOrigin     = errors.New("不允许跨站请求")
)

// User 是守卫需要的最小用户信息。
type User struct {
	ID   string
	Role string
}

// Membership 是平台给出的班级关系；只含授权判断需要的字段。
type Membership struct {
	Owner    bool
	Member   bool
	Archived bool
}

// Platform 由平台适配层实现。
type Platform interface {
	// Session 从请求解析登录用户；没有有效会话时返回 ErrUnauthenticated。
	Session(ctx context.Context, r *http.Request) (User, error)
	// Membership 返回用户在班级中的关系；班级不存在时返回 ErrNotFound。
	Membership(ctx context.Context, classID, userID string) (Membership, error)
}

// Access 是通过守卫后交给业务处理器的上下文。
type Access struct {
	User     User
	ClassID  string
	Archived bool
}

type Guard struct {
	platform Platform
	origins  map[string]bool
}

// New 创建守卫。origins 是允许的来源列表（对应 APP_ORIGIN，可多于一个）；
// 空列表表示只接受与请求 Host 一致的来源。
func New(platform Platform, origins []string) *Guard {
	allowed := make(map[string]bool, len(origins))
	for _, origin := range origins {
		if trimmed := strings.TrimSpace(origin); trimmed != "" {
			allowed[trimmed] = true
		}
	}
	return &Guard{platform: platform, origins: allowed}
}

// Read 要求当前班级教师，允许读取归档班级。
func (g *Guard) Read(ctx context.Context, r *http.Request, classID string) (Access, error) {
	return g.authorize(ctx, r, classID, levelRead)
}

// Write 在 Read 基础上要求班级所有者，拒绝归档班级，并对 Cookie 写请求做同源校验。
func (g *Guard) Write(ctx context.Context, r *http.Request, classID string) (Access, error) {
	return g.authorize(ctx, r, classID, levelOwnerWrite)
}

// writeLevel 区分三种授权强度：读、班级所有者写、成员写。
type writeLevel int

const (
	levelRead writeLevel = iota
	levelOwnerWrite
	levelMemberWrite
	// levelMemberRead 允许班级成员读取（评测标注需要看到待标材料）。
	levelMemberRead
)

func (g *Guard) authorize(ctx context.Context, r *http.Request, classID string, level writeLevel) (Access, error) {
	if level != levelRead && !g.originAllowed(r) {
		return Access{}, ErrCrossOrigin
	}
	user, err := g.platform.Session(ctx, r)
	if err != nil {
		return Access{}, err
	}
	if user.ID == "" {
		return Access{}, ErrUnauthenticated
	}
	membership, err := g.platform.Membership(ctx, classID, user.ID)
	if err != nil {
		return Access{}, err
	}
	// 非成员与非所有者一律按不存在处理，避免用 403 泄露班级是否存在。
	if !membership.Owner && !membership.Member {
		return Access{}, ErrNotFound
	}
	// 成员写（标注）与成员读（取待标材料）允许非所有者；其余操作仍限班级所有者。
	if level != levelMemberWrite && level != levelMemberRead && !membership.Owner {
		return Access{}, ErrForbidden
	}
	if (level == levelOwnerWrite || level == levelMemberWrite) && membership.Archived {
		return Access{}, ErrArchived
	}
	return Access{User: user, ClassID: classID, Archived: membership.Archived}, nil
}

// originAllowed 与基础平台同一套判定：
//   - 只带 Bearer 的请求由脚本发出，浏览器不会自动携带，不做同源校验；
//   - 浏览器标注 cross-site 的直接拒绝；
//   - 没有 Origin 的请求（curl、同源表单）按同源处理；
//   - Origin 与请求 Host 一致，或命中允许列表，才算同源。
func (g *Guard) originAllowed(r *http.Request) bool {
	if r.Method == http.MethodGet || r.Method == http.MethodHead {
		return true
	}
	if bearerOnly(r) {
		return true
	}
	if r.Header.Get("Sec-Fetch-Site") == "cross-site" {
		return false
	}
	origin := r.Header.Get("Origin")
	if origin == "" {
		return true
	}
	if parsed, err := url.Parse(origin); err == nil {
		if strings.EqualFold(parsed.Host, r.Host) {
			return true
		}
		if name := parsed.Hostname(); name != "" && strings.EqualFold(name, hostname(r.Host)) {
			return true
		}
	}
	return g.origins[origin]
}

// bearerOnly 判断请求是否只带 Bearer 令牌。同时带 Cookie 的请求仍按 Cookie 规则校验，防 CSRF。
func bearerOnly(r *http.Request) bool {
	header := r.Header.Get("Authorization")
	if len(header) <= 7 || !strings.EqualFold(header[:7], "bearer ") || strings.TrimSpace(header[7:]) == "" {
		return false
	}
	_, err := r.Cookie("teaching_session")
	return err != nil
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

// MemberWrite 允许任何班级成员写入（评测标注用），同样做同源校验与归档拒绝。
// 用于“标注”这类不改动教学内容、但需要留下作者身份的写操作。
func (g *Guard) MemberWrite(ctx context.Context, r *http.Request, classID string) (Access, error) {
	return g.authorize(ctx, r, classID, levelMemberWrite)
}

// MemberRead 允许班级成员读取；用于标注者获取待标材料。
func (g *Guard) MemberRead(ctx context.Context, r *http.Request, classID string) (Access, error) {
	return g.authorize(ctx, r, classID, levelMemberRead)
}

// Practice 是学生做题入口的授权：成员不足时返回 403（而不是按不存在处理），
// 因为学生做题需要在被移出班级后得到明确的拒绝，而不是 "班级不存在" 的歧义。
func (g *Guard) Practice(ctx context.Context, r *http.Request, classID string, write bool) (Access, error) {
	if write && !g.originAllowed(r) {
		return Access{}, ErrCrossOrigin
	}
	user, err := g.platform.Session(ctx, r)
	if err != nil {
		return Access{}, err
	}
	if user.ID == "" {
		return Access{}, ErrUnauthenticated
	}
	membership, err := g.platform.Membership(ctx, classID, user.ID)
	if err != nil {
		return Access{}, err
	}
	if !membership.Owner && !membership.Member {
		return Access{}, ErrForbidden
	}
	if write && membership.Archived {
		return Access{}, ErrArchived
	}
	return Access{User: user, ClassID: classID, Archived: membership.Archived}, nil
}
