package legacyapp

import "net/http"

// routes 是受控导入后保留的基础平台操作清单。上游的工具桥、Swagger UI 与出题预设
// 不在任务 1.3 范围，已从本清单删除；/api/health 与 /api/openapi.json 由骨架
// httpapi 统一提供，避免重复路由。新增业务路由必须同步 docs/openapi.json。
func (a *App) routes() []routeSpec {
	return []routeSpec{
		{"POST", "/api/auth/register", false, a.register},
		{"POST", "/api/auth/login", false, a.login},
		{"POST", "/api/auth/token", false, a.token},
		{"POST", "/api/auth/logout", false, func(w http.ResponseWriter, r *http.Request, _ *User) error {
			// 撤销请求实际使用的凭证：Cookie 会话或 Bearer 令牌都是 sessions 表的一行。
			if value, _ := requestToken(r); value != "" {
				if _, err := a.db.ExecContext(r.Context(), `DELETE FROM sessions WHERE token_hash=?`, tokenHash(value)); err != nil {
					return err
				}
			}
			http.SetCookie(w, &http.Cookie{Name: "teaching_session", Value: "", Path: "/", HttpOnly: true, Secure: a.secure, SameSite: http.SameSiteLaxMode, MaxAge: -1})
			writeJSON(w, 200, map[string]bool{"ok": true})
			return nil
		}},
		{"GET", "/api/auth/me", true, func(w http.ResponseWriter, r *http.Request, u *User) error { writeJSON(w, 200, u); return nil }},
		{"GET", "/api/admin/teachers", true, a.teachers},
		{"POST", "/api/admin/teachers", true, a.createTeacher},
		{"GET", "/api/admin/prompts", true, a.adminPrompts},
		{"PUT", "/api/admin/prompts", true, a.updateAdminPrompt},
		{"PUT", "/api/admin/skills/{name}", true, a.updateAdminSkill},
		{"DELETE", "/api/admin/skills/{name}", true, a.deleteAdminSkill},
		{"GET", "/api/classes", true, a.classes},
		{"POST", "/api/classes", true, a.createClass},
		{"POST", "/api/classes/join", true, a.joinClass},
		{"GET", "/api/classes/{id}", true, a.classDetail},
		{"PATCH", "/api/classes/{id}", true, a.updateClass},
		{"POST", "/api/classes/{id}/archive", true, a.archiveClass},
		{"DELETE", "/api/classes/{id}/members/{userID}", true, a.removeMember},
		{"POST", "/api/classes/{id}/handouts", true, a.upload},
		{"GET", "/api/handouts/{id}/file", true, a.download},
		{"DELETE", "/api/handouts/{id}", true, a.deleteHandout},
		{"GET", "/api/classes/{id}/knowledge/documents", true, a.knowledgeDocuments},
		{"POST", "/api/classes/{id}/knowledge/documents/{handoutID}/index", true, a.indexKnowledgeDocument},
		{"POST", "/api/classes/{id}/knowledge/search", true, a.searchKnowledge},
		{"POST", "/api/classes/{id}/knowledge/ask", true, a.askKnowledge},
		{"GET", "/api/classes/{id}/knowledge/chunks/{chunkID}/source", true, a.knowledgeSource},
		{"GET", "/api/classes/{id}/prompts", true, a.classPrompts},
		{"PUT", "/api/classes/{id}/prompts", true, a.updateClassPrompt},
		{"DELETE", "/api/classes/{id}/prompts", true, a.deleteClassPrompt},
		{"PUT", "/api/classes/{id}/skills/{name}", true, a.updateClassSkill},
		{"DELETE", "/api/classes/{id}/skills/{name}", true, a.deleteClassSkill},
		{"POST", "/api/classes/{id}/skills/import", true, a.importClassSkill},
		{"GET", "/api/classes/{id}/apps", true, a.listApps},
		{"POST", "/api/classes/{id}/sessions", true, a.createChatSession},
		{"GET", "/api/classes/{id}/sessions", true, a.listChatSessions},
		{"GET", "/api/classes/{id}/sessions/{sid}", true, a.chatSessionMessages},
		{"POST", "/api/classes/{id}/sessions/{sid}/messages", true, a.sendChatMessage},
	}
}
