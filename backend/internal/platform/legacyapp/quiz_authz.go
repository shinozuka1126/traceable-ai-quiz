package legacyapp

import (
	"context"
	"database/sql"
	"errors"
	"net/http"

	"traceable-ai-quiz/internal/quiz/authz"
)

// 本文件只把基础平台已有的会话解析与班级关系暴露给组卷领域的授权守卫。
// 它不新增组卷业务，也不复制认证逻辑：会话仍由 currentUser 校验，班级关系仍查原表。

// Session 实现 authz.Platform.Session。未登录或会话失效统一返回 authz.ErrUnauthenticated，
// 避免把基础平台的 401 错误体语义泄漏到新领域。
func (a *App) Session(ctx context.Context, r *http.Request) (authz.User, error) {
	u, err := a.currentUser(r)
	if err != nil {
		var apiErr *apiError
		if errors.As(err, &apiErr) && apiErr.status == http.StatusUnauthorized {
			return authz.User{}, authz.ErrUnauthenticated
		}
		return authz.User{}, err
	}
	return authz.User{ID: u.ID, Role: u.Role}, nil
}

// Membership 实现 authz.Platform.Membership。班级不存在返回 authz.ErrNotFound；
// 所有者天然是成员；其他用户按 memberships 表判定，撤权后即时生效。
func (a *App) Membership(ctx context.Context, classID, userID string) (authz.Membership, error) {
	var ownerID string
	var archived bool
	err := a.db.QueryRowContext(ctx, `SELECT owner_id, archived FROM classrooms WHERE id=?`, classID).Scan(&ownerID, &archived)
	if errors.Is(err, sql.ErrNoRows) {
		return authz.Membership{}, authz.ErrNotFound
	}
	if err != nil {
		return authz.Membership{}, err
	}
	if ownerID == userID {
		return authz.Membership{Owner: true, Member: true, Archived: archived}, nil
	}
	var member bool
	if err = a.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM memberships WHERE class_id=? AND user_id=?)`, classID, userID).Scan(&member); err != nil {
		return authz.Membership{}, err
	}
	return authz.Membership{Member: member, Archived: archived}, nil
}
