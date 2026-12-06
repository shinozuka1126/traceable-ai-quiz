package httpapi

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"traceable-ai-quiz/internal/quiz/authz"
)

// 导出限制（契约：单卷最多 30 题、UTF-8 结果最多 5 MiB）。
const (
	maxExportItems = 30
	maxExportBytes = 5 << 20
)

var (
	errExportNotPublished = errors.New("只有已发布的题卷可以导出")
	errExportStale        = errors.New("题卷来源已失效，不能导出")
	errExportLimit        = errors.New("导出内容超过限制")
	errExportParam        = errors.New("导出参数不合法")
)

// exportItem 是导出用的一道题。
type exportItem struct {
	Position        int             `json:"position"`
	Type            string          `json:"type"`
	Stem            string          `json:"stem"`
	Options         json.RawMessage `json:"options,omitempty"`
	Answer          json.RawMessage `json:"answer,omitempty"`
	Explanation     *string         `json:"explanation,omitempty"`
	Difficulty      string          `json:"difficulty,omitempty"`
	KnowledgePoints json.RawMessage `json:"knowledge_points,omitempty"`
	Sources         []exportSource  `json:"sources,omitempty"`
}

type exportSource struct {
	HandoutID string `json:"handout_id"`
	ChunkID   string `json:"chunk_id"`
	CharStart int    `json:"char_start"`
	CharEnd   int    `json:"char_end"`
	Quote     string `json:"quote"`
}

// exportPayload 是 JSON 导出的结构。
type exportPayload struct {
	PaperID string       `json:"paper_id"`
	Title   string       `json:"title"`
	Variant string       `json:"variant"`
	Items   []exportItem `json:"items"`
}

// Export 生成题卷导出内容。学生版不含答案与解析。
func (s *PaperStore) Export(ctx context.Context, classID, paperID, format, variant string) ([]byte, string, error) {
	if format != "json" && format != "markdown" {
		return nil, "", fmt.Errorf("%w：format 只能是 json 或 markdown", errExportParam)
	}
	if variant != "student" && variant != "teacher" {
		return nil, "", fmt.Errorf("%w：variant 只能是 student 或 teacher", errExportParam)
	}

	var status, title string
	err := s.db.QueryRowContext(ctx, `SELECT status,title FROM question_papers WHERE id=? AND class_id=?`, paperID, classID).
		Scan(&status, &title)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, "", errPaperNotFound
	}
	if err != nil {
		return nil, "", err
	}
	if status != "published" {
		return nil, "", errExportNotPublished
	}

	// 导出时重新复核来源代次，避免用失效引用产出题卷。
	var stale int
	if err = s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM question_paper_items pi
		JOIN question_sources qs ON qs.item_id=pi.item_id AND qs.class_id=pi.class_id
		JOIN knowledge_documents d ON d.handout_id=qs.handout_id AND d.class_id=qs.class_id
		WHERE pi.paper_id=? AND pi.class_id=? AND qs.generation_id <> '' AND d.active_generation_id <> qs.generation_id`,
		paperID, classID).Scan(&stale); err != nil {
		return nil, "", err
	}
	if stale > 0 {
		return nil, "", errExportStale
	}

	items, err := s.loadExportItems(ctx, classID, paperID)
	if err != nil {
		return nil, "", err
	}
	if len(items) > maxExportItems {
		return nil, "", fmt.Errorf("%w：单卷最多 %d 题", errExportLimit, maxExportItems)
	}

	var content []byte
	var extension string
	if format == "json" {
		payload := exportPayload{PaperID: paperID, Title: title, Variant: variant, Items: items}
		if variant == "student" {
			payload.Items = studentItems(items)
		}
		content, err = json.MarshalIndent(payload, "", "  ")
		extension = "json"
	} else {
		exported := items
		if variant == "student" {
			exported = studentItems(items)
		}
		content = []byte(renderMarkdown(title, exported, variant))
		extension = "md"
	}
	if err != nil {
		return nil, "", err
	}
	if len(content) > maxExportBytes {
		return nil, "", fmt.Errorf("%w：导出结果超过 5 MiB", errExportLimit)
	}
	filename := sanitizeFilename(paperID) + "-" + variant + "." + extension
	return content, filename, nil
}

func (s *PaperStore) loadExportItems(ctx context.Context, classID, paperID string) ([]exportItem, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT pi.position,i.type,i.stem,i.options_json,i.answer_json,
		i.explanation,i.difficulty,i.knowledge_points_json
		FROM question_paper_items pi
		JOIN question_items i ON i.id=pi.item_id AND i.class_id=pi.class_id
		WHERE pi.paper_id=? AND pi.class_id=? ORDER BY pi.position`, paperID, classID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []exportItem{}
	for rows.Next() {
		var item exportItem
		var explanation sql.NullString
		if err = rows.Scan(&item.Position, &item.Type, &item.Stem, &item.Options, &item.Answer,
			&explanation, &item.Difficulty, &item.KnowledgePoints); err != nil {
			return nil, err
		}
		if explanation.Valid {
			value := explanation.String
			item.Explanation = &value
		}
		if item.Sources, err = s.loadExportSources(ctx, classID, paperID, item.Position); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *PaperStore) loadExportSources(ctx context.Context, classID, paperID string, position int) ([]exportSource, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT qs.handout_id,qs.chunk_id,qs.char_start,qs.char_end,qs.quote
		FROM question_paper_items pi
		JOIN question_sources qs ON qs.item_id=pi.item_id AND qs.class_id=pi.class_id
		WHERE pi.paper_id=? AND pi.class_id=? AND pi.position=? ORDER BY qs.ordinal`, paperID, classID, position)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []exportSource{}
	for rows.Next() {
		var source exportSource
		if err = rows.Scan(&source.HandoutID, &source.ChunkID, &source.CharStart, &source.CharEnd, &source.Quote); err != nil {
			return nil, err
		}
		out = append(out, source)
	}
	return out, rows.Err()
}

// studentItems 去掉答案、解析、难度、知识点与来源。
func studentItems(items []exportItem) []exportItem {
	out := make([]exportItem, 0, len(items))
	for _, item := range items {
		out = append(out, exportItem{Position: item.Position, Type: item.Type, Stem: item.Stem, Options: item.Options})
	}
	return out
}

// renderMarkdown 生成 Markdown 题卷；教师版在每题后附答案、解析与来源。
func renderMarkdown(title string, items []exportItem, variant string) string {
	var builder strings.Builder
	builder.WriteString("# " + title + "\n\n")
	for _, item := range items {
		fmt.Fprintf(&builder, "## %d. %s\n\n", item.Position, item.Stem)
		if len(item.Options) > 0 {
			var options []struct {
				ID   string `json:"id"`
				Text string `json:"text"`
			}
			if err := json.Unmarshal(item.Options, &options); err == nil {
				for _, option := range options {
					fmt.Fprintf(&builder, "- %s. %s\n", option.ID, option.Text)
				}
				builder.WriteString("\n")
			}
		}
		if variant == "teacher" {
			fmt.Fprintf(&builder, "**答案**：%s\n\n", string(item.Answer))
			if item.Explanation != nil {
				fmt.Fprintf(&builder, "**解析**：%s\n\n", *item.Explanation)
			}
			for _, source := range item.Sources {
				fmt.Fprintf(&builder, "> 来源 %s#%s（%d–%d）：%s\n\n",
					source.HandoutID, source.ChunkID, source.CharStart, source.CharEnd, source.Quote)
			}
		}
	}
	return builder.String()
}

// GET /api/classes/{class_id}/quiz/papers/{paper_id}/export
func (h *Handler) exportPaper(w http.ResponseWriter, r *http.Request) {
	access, ok := authz.FromContext(r.Context())
	if !ok {
		writeAPIError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "授权上下文缺失")
		return
	}
	query := r.URL.Query()
	for key := range query {
		if key != "format" && key != "variant" {
			writeAPIError(w, r, http.StatusUnprocessableEntity, "VALIDATION_ERROR", "不支持的查询参数 "+key)
			return
		}
	}
	format := query.Get("format")
	variant := query.Get("variant")
	if format == "" || variant == "" {
		writeAPIError(w, r, http.StatusUnprocessableEntity, "VALIDATION_ERROR", "format 与 variant 必填")
		return
	}

	content, filename, err := h.papers.Export(r.Context(), access.ClassID, r.PathValue("paper_id"), format, variant)
	switch {
	case errors.Is(err, errPaperNotFound):
		writeAPIError(w, r, http.StatusNotFound, "NOT_FOUND", "试卷不存在")
		return
	case errors.Is(err, errExportNotPublished):
		writeAPIError(w, r, http.StatusConflict, "NOT_PUBLISHED", "只有已发布的题卷可以导出")
		return
	case errors.Is(err, errExportStale):
		writeAPIError(w, r, http.StatusGone, "SOURCE_INVALID", "题卷来源已失效，不能导出")
		return
	case errors.Is(err, errExportLimit):
		writeAPIError(w, r, http.StatusUnprocessableEntity, "EXPORT_LIMIT", err.Error())
		return
	case errors.Is(err, errExportParam):
		writeAPIError(w, r, http.StatusUnprocessableEntity, "VALIDATION_ERROR", err.Error())
		return
	case err != nil:
		writeAPIError(w, r, http.StatusServiceUnavailable, "DEPENDENCY_UNAVAILABLE", "导出失败")
		return
	}

	contentType := "application/json; charset=utf-8"
	if format == "markdown" {
		contentType = "text/markdown; charset=utf-8"
	}
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", filename))
	w.Header().Set("Content-Length", strconv.Itoa(len(content)))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(content)
}
