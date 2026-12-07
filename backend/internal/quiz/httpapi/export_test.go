package httpapi

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

func exportPath(format, variant string) string {
	return "/api/classes/" + paperClass + "/quiz/papers/" + paperID + "/export?format=" + format + "&variant=" + variant
}

// 学生版不含答案、解析与来源；教师版都有。
func TestExportVariants(t *testing.T) {
	handler, _, _ := papersDB(t, 1)
	if code, payload := publish(handler, 1, 1); code != http.StatusOK {
		t.Fatalf("发布失败: %d %+v", code, payload)
	}

	student := itemRequest(handler, http.MethodGet, exportPath("json", "student"), nil)
	if student.Code != http.StatusOK {
		t.Fatalf("学生版导出应成功: %d %s", student.Code, student.Body.String())
	}
	if disposition := student.Header().Get("Content-Disposition"); !strings.Contains(disposition, "student") {
		t.Fatalf("附件名应标注 variant: %q", disposition)
	}
	var studentPayload struct {
		Variant string `json:"variant"`
		Items   []struct {
			Stem    string          `json:"stem"`
			Options json.RawMessage `json:"options"`
			Answer  json.RawMessage `json:"answer"`
		} `json:"items"`
	}
	if err := json.Unmarshal(student.Body.Bytes(), &studentPayload); err != nil {
		t.Fatalf("学生版不是合法 JSON: %v", err)
	}
	if studentPayload.Variant != "student" || len(studentPayload.Items) != 1 {
		t.Fatalf("学生版结构不正确: %+v", studentPayload)
	}
	if len(studentPayload.Items[0].Answer) > 0 {
		t.Fatalf("学生版不得包含答案: %s", studentPayload.Items[0].Answer)
	}
	if strings.Contains(student.Body.String(), "解析") || strings.Contains(student.Body.String(), "answer") {
		t.Fatalf("学生版不得出现答案或解析字段: %s", student.Body.String())
	}

	teacher := itemRequest(handler, http.MethodGet, exportPath("json", "teacher"), nil)
	if teacher.Code != http.StatusOK {
		t.Fatalf("教师版导出应成功: %d", teacher.Code)
	}
	var teacherPayload struct {
		Items []struct {
			Answer      json.RawMessage `json:"answer"`
			Explanation *string         `json:"explanation"`
			Sources     []struct {
				Quote string `json:"quote"`
			} `json:"sources"`
		} `json:"items"`
	}
	if err := json.Unmarshal(teacher.Body.Bytes(), &teacherPayload); err != nil {
		t.Fatalf("教师版不是合法 JSON: %v", err)
	}
	if string(teacherPayload.Items[0].Answer) != `"B"` {
		t.Fatalf("教师版应包含答案: %s", teacherPayload.Items[0].Answer)
	}
	if teacherPayload.Items[0].Explanation == nil || *teacherPayload.Items[0].Explanation == "" {
		t.Fatal("教师版应包含解析")
	}
	if len(teacherPayload.Items[0].Sources) != 1 || teacherPayload.Items[0].Sources[0].Quote != "负责路由" {
		t.Fatalf("教师版应包含来源: %+v", teacherPayload.Items[0].Sources)
	}
}

// Markdown 两种版本：教师版有答案行，学生版没有。
func TestExportMarkdown(t *testing.T) {
	handler, _, _ := papersDB(t, 1)
	if code, _ := publish(handler, 1, 1); code != http.StatusOK {
		t.Fatal("发布失败")
	}
	student := itemRequest(handler, http.MethodGet, exportPath("markdown", "student"), nil)
	if student.Code != http.StatusOK || !strings.Contains(student.Header().Get("Content-Type"), "markdown") {
		t.Fatalf("Markdown 学生版应返回 text/markdown: %d %s", student.Code, student.Header().Get("Content-Type"))
	}
	if strings.Contains(student.Body.String(), "**答案**") {
		t.Fatal("学生版 Markdown 不得包含答案")
	}
	teacher := itemRequest(handler, http.MethodGet, exportPath("markdown", "teacher"), nil)
	if !strings.Contains(teacher.Body.String(), "**答案**") || !strings.Contains(teacher.Body.String(), "负责路由") {
		t.Fatalf("教师版 Markdown 应包含答案与来源: %s", teacher.Body.String())
	}
}

// 未发布不能导出；来源失效返回 410。
func TestExportGuards(t *testing.T) {
	handler, ctx, db := papersDB(t, 1)
	if rec := itemRequest(handler, http.MethodGet, exportPath("json", "student"), nil); rec.Code != http.StatusConflict {
		t.Fatalf("未发布应 409，实际 %d", rec.Code)
	}
	if code, _ := publish(handler, 1, 1); code != http.StatusOK {
		t.Fatal("发布失败")
	}
	if _, err := db.ExecContext(ctx, `UPDATE knowledge_documents SET active_generation_id='gen-new' WHERE handout_id='handout-1'`); err != nil {
		t.Fatal(err)
	}
	if rec := itemRequest(handler, http.MethodGet, exportPath("json", "student"), nil); rec.Code != http.StatusGone {
		t.Fatalf("来源失效应 410，实际 %d %s", rec.Code, rec.Body.String())
	}
}

func TestExportRejectsBadParams(t *testing.T) {
	handler, _, _ := papersDB(t, 1)
	if code, _ := publish(handler, 1, 1); code != http.StatusOK {
		t.Fatal("发布失败")
	}
	for _, path := range []string{
		"/api/classes/" + paperClass + "/quiz/papers/" + paperID + "/export",
		exportPath("pdf", "student"),
		exportPath("json", "admin"),
	} {
		if rec := itemRequest(handler, http.MethodGet, path, nil); rec.Code != http.StatusUnprocessableEntity {
			t.Fatalf("%s 应 422，实际 %d", path, rec.Code)
		}
	}
}

// 导出内容不得包含本机路径或凭证片段。
func TestExportHasNoSecrets(t *testing.T) {
	handler, _, _ := papersDB(t, 1)
	if code, _ := publish(handler, 1, 1); code != http.StatusOK {
		t.Fatal("发布失败")
	}
	for _, variant := range []string{"student", "teacher"} {
		body := itemRequest(handler, http.MethodGet, exportPath("json", variant), nil).Body.String()
		for _, forbidden := range []string{"stored-1", "E:\\", "/home/", "password", "secret"} {
			if strings.Contains(body, forbidden) {
				t.Fatalf("%s 版导出包含敏感片段 %q", variant, forbidden)
			}
		}
	}
}

// 超过 5 MiB 时返回 422 EXPORT_LIMIT，且不返回截断的附件。
// 常规生成受题干/解析长度限制，无法自然构造该体量；这里直接写入大来源引文，
// 验证导出侧的最后一道防御检查。
func TestExportRejectsOver5MiBWithoutTruncation(t *testing.T) {
	handler, ctx, db := papersDB(t, 1)
	if code, payload := publish(handler, 1, 1); code != http.StatusOK {
		t.Fatalf("发布失败: %d %+v", code, payload)
	}
	// 2,000,000 个汉字约 6 MB UTF-8，超过 5 MiB 阈值。
	quote := strings.Repeat("测", 2_000_000)
	if _, err := db.ExecContext(ctx, `UPDATE question_sources SET quote=? WHERE id='src-1'`, quote); err != nil {
		t.Fatalf("写入大引文失败: %v", err)
	}
	rec := itemRequest(handler, http.MethodGet, exportPath("json", "teacher"), nil)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("超过 5 MiB 应 422，实际 %d（%d 字节）", rec.Code, rec.Body.Len())
	}
	var payload map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("错误响应不是 JSON: %v", err)
	}
	if payload["code"] != "EXPORT_LIMIT" {
		t.Fatalf("错误码应为 EXPORT_LIMIT，实际 %v", payload["code"])
	}
	if disposition := rec.Header().Get("Content-Disposition"); disposition != "" {
		t.Fatalf("失败时不得返回附件头: %q", disposition)
	}
	if rec.Body.Len() > 4096 {
		t.Fatalf("失败响应不应包含被截断的导出正文，实际 %d 字节", rec.Body.Len())
	}
}
