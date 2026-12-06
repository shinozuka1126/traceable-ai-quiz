package httpapi

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"traceable-ai-quiz/internal/quiz/authz"
	"traceable-ai-quiz/internal/quiz/evalannotation"
)

var (
	errExperimentNotFound = errors.New("实验不存在")
	errReportNotReady     = errors.New("报告尚未生成")
)

// evalDataset 是评测集条目。
type evalDataset struct {
	ID            string
	Version       int
	Split         string
	ManifestHash  string
	CaseCount     int
	RubricVersion string
	CreatedAt     time.Time
}

// evalRun 是评测运行条目。
type evalRun struct {
	ID         string
	DatasetID  string
	Status     string
	GateStatus string
	BaselineID string
	Config     json.RawMessage
	Metrics    json.RawMessage
	Report     json.RawMessage
	CreatedAt  time.Time
	FinishedAt sql.NullTime
}

// evalProgress 是一条运行的标注进度。
type evalProgress struct {
	Results   int
	Annotated int
	Ready     int
}

// annotationStatus 把进度映射成契约枚举。
func (p evalProgress) status() string {
	switch {
	case p.Results == 0:
		return "not_required"
	case p.Ready == p.Results:
		return "complete"
	case p.Annotated == 0:
		return "pending"
	default:
		return "partial"
	}
}

// EvalStore 读取评测集、运行与标注进度。
type EvalStore struct{ db *sql.DB }

func NewEvalStore(db *sql.DB) *EvalStore { return &EvalStore{db: db} }

// ListDatasets 返回该班级导入的评测集，按创建时间倒序。
func (s *EvalStore) ListDatasets(ctx context.Context, classID string) ([]evalDataset, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT d.id,d.version,d.split,d.manifest_hash,
		(SELECT COUNT(*) FROM eval_cases c WHERE c.dataset_id=d.id),d.rubric_version,d.created_at
		FROM eval_datasets d WHERE d.class_id=? ORDER BY d.created_at DESC,d.id DESC`, classID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []evalDataset{}
	for rows.Next() {
		var item evalDataset
		if err = rows.Scan(&item.ID, &item.Version, &item.Split, &item.ManifestHash,
			&item.CaseCount, &item.RubricVersion, &item.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

// ListRuns 返回该班级的评测运行。
func (s *EvalStore) ListRuns(ctx context.Context, classID string) ([]evalRun, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id,dataset_id,status,COALESCE(gate_status,''),
		COALESCE(baseline_id,''),config_json,metrics_json,report_json,created_at,finished_at
		FROM eval_runs WHERE class_id=? ORDER BY created_at DESC,id DESC`, classID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []evalRun{}
	for rows.Next() {
		var item evalRun
		var metrics, report []byte
		if err = rows.Scan(&item.ID, &item.DatasetID, &item.Status, &item.GateStatus,
			&item.BaselineID, &item.Config, &metrics, &report, &item.CreatedAt, &item.FinishedAt); err != nil {
			return nil, err
		}
		item.Metrics = metrics
		item.Report = report
		out = append(out, item)
	}
	return out, rows.Err()
}

// LoadRun 读取单条运行。
func (s *EvalStore) LoadRun(ctx context.Context, classID, runID string) (evalRun, error) {
	var item evalRun
	var metrics, report []byte
	err := s.db.QueryRowContext(ctx, `SELECT id,dataset_id,status,COALESCE(gate_status,''),
		COALESCE(baseline_id,''),config_json,metrics_json,report_json,created_at,finished_at
		FROM eval_runs WHERE id=? AND class_id=?`, runID, classID).
		Scan(&item.ID, &item.DatasetID, &item.Status, &item.GateStatus, &item.BaselineID,
			&item.Config, &metrics, &report, &item.CreatedAt, &item.FinishedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return evalRun{}, errExperimentNotFound
	}
	if err != nil {
		return evalRun{}, err
	}
	item.Metrics = metrics
	item.Report = report
	return item, nil
}

// Progress 统计一条运行的标注进度。
func (s *EvalStore) Progress(ctx context.Context, classID, runID string) (evalProgress, error) {
	var progress evalProgress
	rows, err := s.db.QueryContext(ctx, `SELECT r.id,
		(SELECT COUNT(*) FROM eval_annotations a WHERE a.result_id=r.id AND a.adjudicated=0)
		FROM eval_results r WHERE r.eval_run_id=? AND r.class_id=?`, runID, classID)
	if err != nil {
		return progress, err
	}
	defer rows.Close()
	for rows.Next() {
		var resultID string
		var annotations int
		if err = rows.Scan(&resultID, &annotations); err != nil {
			return progress, err
		}
		progress.Results++
		if annotations > 0 {
			progress.Annotated++
		}
		if annotations >= 2 {
			progress.Ready++
		}
	}
	return progress, rows.Err()
}

// evalRunPayload 组装契约 EvalRun 对象；metrics 缺失时省略该字段而不是填 0。
func evalRunPayload(item evalRun, progress evalProgress) map[string]any {
	status := item.Status
	if status == "completed" && progress.status() != "complete" && progress.status() != "not_required" {
		status = "awaiting_annotation"
	}
	payload := map[string]any{
		"id": item.ID, "class_id": "", "status": status,
		"config":            json.RawMessage(item.Config),
		"annotation_status": progress.status(),
		"created_at":        item.CreatedAt.UTC().Format(time.RFC3339Nano),
	}
	if item.GateStatus != "" {
		payload["gate_status"] = item.GateStatus
	}
	if item.BaselineID != "" {
		payload["baseline_id"] = item.BaselineID
	}
	if len(item.Metrics) > 0 {
		payload["metrics"] = json.RawMessage(item.Metrics)
	}
	if item.FinishedAt.Valid {
		payload["finished_at"] = item.FinishedAt.Time.UTC().Format(time.RFC3339Nano)
	}
	return payload
}

// GET /api/classes/{class_id}/quiz/eval/datasets
func (h *Handler) listEvalDatasets(w http.ResponseWriter, r *http.Request) {
	access, ok := authz.FromContext(r.Context())
	if !ok {
		writeAPIError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "授权上下文缺失")
		return
	}
	items, err := h.eval.ListDatasets(r.Context(), access.ClassID)
	if err != nil {
		writeAPIError(w, r, http.StatusServiceUnavailable, "DEPENDENCY_UNAVAILABLE", "读取评测集失败")
		return
	}
	payload := make([]map[string]any, 0, len(items))
	for _, item := range items {
		payload = append(payload, map[string]any{
			"id": item.ID, "version": item.Version, "split": item.Split,
			"manifest_hash": item.ManifestHash, "case_count": item.CaseCount,
			"rubric_version": item.RubricVersion,
			"created_at":     item.CreatedAt.UTC().Format(time.RFC3339Nano),
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": payload})
}

// GET /api/classes/{class_id}/quiz/eval/runs
func (h *Handler) listEvalRuns(w http.ResponseWriter, r *http.Request) {
	access, ok := authz.FromContext(r.Context())
	if !ok {
		writeAPIError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "授权上下文缺失")
		return
	}
	items, err := h.eval.ListRuns(r.Context(), access.ClassID)
	if err != nil {
		writeAPIError(w, r, http.StatusServiceUnavailable, "DEPENDENCY_UNAVAILABLE", "读取评测运行失败")
		return
	}
	payload := make([]map[string]any, 0, len(items))
	for _, item := range items {
		progress, progressErr := h.eval.Progress(r.Context(), access.ClassID, item.ID)
		if progressErr != nil {
			writeAPIError(w, r, http.StatusServiceUnavailable, "DEPENDENCY_UNAVAILABLE", "读取标注进度失败")
			return
		}
		entry := evalRunPayload(item, progress)
		entry["class_id"] = access.ClassID
		payload = append(payload, entry)
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": payload})
}

// GET /api/classes/{class_id}/quiz/eval/runs/{eval_run_id}
func (h *Handler) getEvalRun(w http.ResponseWriter, r *http.Request) {
	access, ok := authz.FromContext(r.Context())
	if !ok {
		writeAPIError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "授权上下文缺失")
		return
	}
	// 标注可能刚提交或刚裁定；先把人工标签聚合成指标再读运行。
	_ = h.eval.RefreshAnnotationMetrics(r.Context(), access.ClassID, r.PathValue("eval_run_id"))
	item, err := h.eval.LoadRun(r.Context(), access.ClassID, r.PathValue("eval_run_id"))
	if errors.Is(err, errExperimentNotFound) {
		writeAPIError(w, r, http.StatusNotFound, "NOT_FOUND", "实验不存在")
		return
	}
	if err != nil {
		writeAPIError(w, r, http.StatusServiceUnavailable, "DEPENDENCY_UNAVAILABLE", "读取实验失败")
		return
	}
	progress, err := h.eval.Progress(r.Context(), access.ClassID, item.ID)
	if err != nil {
		writeAPIError(w, r, http.StatusServiceUnavailable, "DEPENDENCY_UNAVAILABLE", "读取标注进度失败")
		return
	}
	payload := evalRunPayload(item, progress)
	payload["class_id"] = access.ClassID
	writeJSON(w, http.StatusOK, payload)
}

// GET /api/classes/{class_id}/quiz/eval/runs/{eval_run_id}/report
func (h *Handler) downloadEvalReport(w http.ResponseWriter, r *http.Request) {
	access, ok := authz.FromContext(r.Context())
	if !ok {
		writeAPIError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "授权上下文缺失")
		return
	}
	// 标注可能刚提交或刚裁定；先把人工标签聚合成指标再读运行。
	_ = h.eval.RefreshAnnotationMetrics(r.Context(), access.ClassID, r.PathValue("eval_run_id"))
	item, err := h.eval.LoadRun(r.Context(), access.ClassID, r.PathValue("eval_run_id"))
	if errors.Is(err, errExperimentNotFound) {
		writeAPIError(w, r, http.StatusNotFound, "NOT_FOUND", "实验不存在")
		return
	}
	if err != nil {
		writeAPIError(w, r, http.StatusServiceUnavailable, "DEPENDENCY_UNAVAILABLE", "读取实验失败")
		return
	}
	if len(item.Report) == 0 {
		writeAPIError(w, r, http.StatusConflict, "REPORT_NOT_READY", "报告尚未生成")
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", sanitizeFilename(item.ID)+".json"))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(item.Report)
}

// POST /api/classes/{class_id}/quiz/eval/runs/{eval_run_id}/annotations
func (h *Handler) submitEvalAnnotation(w http.ResponseWriter, r *http.Request) {
	access, ok := authz.FromContext(r.Context())
	if !ok {
		writeAPIError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "授权上下文缺失")
		return
	}
	var body struct {
		ResultID                  string          `json:"result_id"`
		RubricVersion             string          `json:"rubric_version"`
		Labels                    json.RawMessage `json:"labels"`
		ExpectedAnnotationVersion int             `json:"expected_annotation_version"`
	}
	if !decodeEvalBody(w, r, &body, 64<<10) {
		return
	}
	if body.ResultID == "" {
		writeAPIError(w, r, http.StatusUnprocessableEntity, "VALIDATION_ERROR", "缺少 result_id")
		return
	}
	var labels evalannotation.Labels
	if err := json.Unmarshal(body.Labels, &labels); err != nil {
		writeAPIError(w, r, http.StatusUnprocessableEntity, "VALIDATION_ERROR", "labels 结构非法")
		return
	}
	if body.RubricVersion == "" {
		body.RubricVersion = "rules-v1"
	}
	// 标注者身份只取自会话，请求体无法指定。
	annotation, err := h.annotations.Submit(r.Context(), access.ClassID, access.User.ID,
		body.ResultID, body.RubricVersion, labels, body.ExpectedAnnotationVersion)
	switch {
	case errors.Is(err, evalannotation.ErrVersionConflict):
		writeAPIError(w, r, http.StatusConflict, "VERSION_CONFLICT", "标注版本与当前不一致")
		return
	case errors.Is(err, evalannotation.ErrInvalidLabels):
		writeAPIError(w, r, http.StatusUnprocessableEntity, "VALIDATION_ERROR", err.Error())
		return
	case err != nil:
		writeAPIError(w, r, http.StatusServiceUnavailable, "DEPENDENCY_UNAVAILABLE", "写入标注失败")
		return
	}
	writeJSON(w, http.StatusOK, annotationView(annotation))
}

// POST /api/classes/{class_id}/quiz/eval/runs/{eval_run_id}/adjudications
func (h *Handler) submitEvalAdjudication(w http.ResponseWriter, r *http.Request) {
	access, ok := authz.FromContext(r.Context())
	if !ok {
		writeAPIError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "授权上下文缺失")
		return
	}
	var body struct {
		ResultID      string          `json:"result_id"`
		AnnotationIDs []string        `json:"annotation_ids"`
		FinalLabels   json.RawMessage `json:"final_labels"`
		Reason        string          `json:"reason"`
	}
	if !decodeEvalBody(w, r, &body, 64<<10) {
		return
	}
	var labels evalannotation.Labels
	if err := json.Unmarshal(body.FinalLabels, &labels); err != nil {
		writeAPIError(w, r, http.StatusUnprocessableEntity, "VALIDATION_ERROR", "final_labels 结构非法")
		return
	}
	annotation, err := h.annotations.Adjudicate(r.Context(), access.ClassID, access.User.ID,
		body.ResultID, "rules-v1", labels, body.AnnotationIDs, body.Reason)
	switch {
	case errors.Is(err, evalannotation.ErrNotReady):
		writeAPIError(w, r, http.StatusConflict, "NOT_READY", "独立标注不足两份，不能裁定")
		return
	case errors.Is(err, evalannotation.ErrNoDivergence):
		writeAPIError(w, r, http.StatusConflict, "NO_DIVERGENCE", "两份标注一致，无需裁定")
		return
	case errors.Is(err, evalannotation.ErrAdjudicatorConflict):
		writeAPIError(w, r, http.StatusForbidden, "FORBIDDEN", "裁定人不能是独立标注者")
		return
	case errors.Is(err, evalannotation.ErrUnknownAnnotation):
		writeAPIError(w, r, http.StatusUnprocessableEntity, "VALIDATION_ERROR", err.Error())
		return
	case errors.Is(err, evalannotation.ErrReasonRequired):
		writeAPIError(w, r, http.StatusUnprocessableEntity, "VALIDATION_ERROR", err.Error())
		return
	case errors.Is(err, evalannotation.ErrInvalidLabels):
		writeAPIError(w, r, http.StatusUnprocessableEntity, "VALIDATION_ERROR", err.Error())
		return
	case err != nil:
		writeAPIError(w, r, http.StatusServiceUnavailable, "DEPENDENCY_UNAVAILABLE", "写入裁定失败")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"id": annotation.ID, "result_id": annotation.ResultID,
		"annotation_ids": annotation.AnnotationIDs, "final_labels": annotation.Labels,
		"reason": annotation.Reason, "adjudicator_id": annotation.AnnotatorID,
		"created_at": annotation.CreatedAt.UTC().Format(time.RFC3339Nano),
	})
}

func annotationView(annotation evalannotation.Annotation) map[string]any {
	payload := map[string]any{
		"id":        annotation.ID,
		"result_id": annotation.ResultID, "annotator_id": annotation.AnnotatorID,
		"version": annotation.Version, "labels": annotation.Labels,
	}
	if annotation.Adjudicated {
		payload["adjudicated"] = true
	}
	if !annotation.CreatedAt.IsZero() {
		payload["created_at"] = annotation.CreatedAt.UTC().Format(time.RFC3339Nano)
	}
	return payload
}

// sanitizeFilename 去掉路径分隔符，避免下载头被注入。
func sanitizeFilename(value string) string {
	cleaned := strings.Map(func(r rune) rune {
		switch r {
		case '/', '\\', ':', '*', '?', '"', '<', '>', '|', 0:
			return '-'
		}
		return r
	}, value)
	if cleaned == "" || cleaned == "." || cleaned == ".." {
		cleaned = "report"
	}
	return cleaned
}

// decodeEvalBody 严格解析请求体：未知字段与超限都直接返回 422。
func decodeEvalBody(w http.ResponseWriter, r *http.Request, target any, limit int64) bool {
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, limit))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		writeAPIError(w, r, http.StatusUnprocessableEntity, "VALIDATION_ERROR", "请求体不是合法 JSON")
		return false
	}
	return true
}
