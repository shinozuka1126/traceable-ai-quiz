package legacyapp

import (
	"bytes"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// doMultipart 用同源 handler 直接发一次 multipart 请求（无需真实服务器）。
func (h *authHarness) doMultipart(t *testing.T, path, filename, content string, headers map[string]string) (int, string) {
	t.Helper()
	var buffer bytes.Buffer
	writer := multipart.NewWriter(&buffer)
	part, err := writer.CreateFormFile("file", filename)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = part.Write([]byte(content)); err != nil {
		t.Fatal(err)
	}
	if err = writer.Close(); err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(http.MethodPost, path, &buffer)
	request.Header.Set("Content-Type", writer.FormDataContentType())
	for key, value := range headers {
		request.Header.Set(key, value)
	}
	recorder := httptest.NewRecorder()
	h.app.Handler().ServeHTTP(recorder, request)
	return recorder.Code, recorder.Body.String()
}

// 应用清单只保留问答；未知应用 400；默认任务不带出题预设。
func TestAppsListAndQATemplate(t *testing.T) {
	h := newAuthHarness(t)
	owner := promptClient{h: h, headers: map[string]string{"Authorization": "Bearer " + h.issueToken(t)}, user: h.user}
	base := "/api/classes/" + h.f.classID

	resp, body := owner.request(t, http.MethodGet, base+"/apps", "")
	if resp.StatusCode != 200 || !strings.Contains(body, "\"qa\"") || strings.Contains(body, "\"quiz\"") {
		t.Fatalf("应用清单应只包含 qa：%d %s", resp.StatusCode, body)
	}
	if resp, body = owner.request(t, http.MethodPost, base+"/knowledge/ask", `{"query":"考核方式","app":"nope"}`); resp.StatusCode != 400 {
		t.Fatalf("未知应用应 400，实际 %d %s", resp.StatusCode, body)
	}
}

// 提示词变量渲染：认识的替换、不认识的保留、无变量原样返回。
func TestRenderTemplateVariables(t *testing.T) {
	vars := map[string]string{"question": "考核占比", "class_name": "示例班", "skill_names": "解题引导", "date": "2026-10-27"}
	out := renderTemplate("班：{{class_name}}；技能：{{skill_names}}；问：{{question}}；日期：{{date}}；未知：{{nope}}", vars)
	for _, want := range []string{"示例班", "解题引导", "考核占比", "2026-10-27", "{{nope}}"} {
		if !strings.Contains(out, want) {
			t.Fatalf("渲染结果缺少 %q：%s", want, out)
		}
	}
	if renderTemplate("无变量", vars) != "无变量" {
		t.Fatal("没有变量时应原样返回")
	}
}

// 技能文件上传：.md（front-matter）与 .json 成功，异常类型/未闭合被拒。
func TestSkillImport(t *testing.T) {
	h := newAuthHarness(t)
	headers := map[string]string{"Authorization": "Bearer " + h.issueToken(t)}
	path := "/api/classes/" + h.f.classID + "/skills/import"

	markdown := "---\nname: 上传技能甲\nenabled: true\n---\n先给结论，再给出处。\n"
	status, body := h.doMultipart(t, path, "skill.md", markdown, headers)
	if status != 201 || !strings.Contains(body, "上传技能甲") {
		t.Fatalf("md 上传应 201 并解析名称：%d %s", status, body)
	}
	jsonSkill := `{"name":"上传技能乙","body":"用要点作答。","enabled":false}`
	if status, body = h.doMultipart(t, path, "skill.json", jsonSkill, headers); status != 201 || !strings.Contains(body, "上传技能乙") {
		t.Fatalf("json 上传应 201：%d %s", status, body)
	}
	if status, _ = h.doMultipart(t, path, "skill.exe", "x", headers); status != 400 {
		t.Fatalf("不支持的类型应 400，实际 %d", status)
	}
	if status, _ = h.doMultipart(t, path, "skill.md", "---\nname: 坏技能\n", headers); status != 400 {
		t.Fatalf("front-matter 未闭合应 400，实际 %d", status)
	}
}
