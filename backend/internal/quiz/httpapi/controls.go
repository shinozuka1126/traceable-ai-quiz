package httpapi

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"traceable-ai-quiz/internal/quiz/authz"
	"traceable-ai-quiz/internal/quiz/focus"
	"traceable-ai-quiz/internal/quiz/plan"
	"traceable-ai-quiz/internal/quiz/runner"
	"traceable-ai-quiz/internal/quiz/sources"
)

// sourceQueryKeys 是选材列表允许的查询参数；未知参数直接 422。
var sourceQueryKeys = map[string]bool{"handout_id": true, "cursor": true, "limit": true}

// rejectUnknownQuery 拒绝详情/动作端点上的任何查询参数，避免“忽略筛选后返回全量”。
func rejectUnknownQuery(w http.ResponseWriter, r *http.Request) bool {
	if len(r.URL.Query()) == 0 {
		return false
	}
	writeAPIError(w, r, http.StatusUnprocessableEntity, "VALIDATION_ERROR", "该端点不接受查询参数")
	return true
}

// listSources 返回本班已发布、可立即选材的讲义摘要。
func (h *Handler) listSources(w http.ResponseWriter, r *http.Request) {
	access, ok := authz.FromContext(r.Context())
	if !ok {
		writeAPIError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "授权上下文缺失")
		return
	}
	if h.catalog == nil {
		writeAPIError(w, r, http.StatusServiceUnavailable, "DEPENDENCY_UNAVAILABLE", "选材服务暂不可用")
		return
	}
	query := r.URL.Query()
	for key := range query {
		if !sourceQueryKeys[key] {
			writeAPIError(w, r, http.StatusUnprocessableEntity, "VALIDATION_ERROR", "不支持的查询参数 "+key)
			return
		}
	}
	limit := 20
	if raw := query.Get("limit"); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed < 1 || parsed > 100 {
			writeAPIError(w, r, http.StatusUnprocessableEntity, "VALIDATION_ERROR", "limit 须为 1–100 的整数")
			return
		}
		limit = parsed
	}
	cursor, err := decodeCursor(query.Get("cursor"))
	if err != nil {
		writeAPIError(w, r, http.StatusUnprocessableEntity, "VALIDATION_ERROR", "cursor 非法")
		return
	}
	var sourceCursor *sources.ListCursor
	if cursor != nil {
		sourceCursor = &sources.ListCursor{UploadedAt: cursor.CreatedAt, ID: cursor.ID}
	}
	page, err := h.catalog.List(r.Context(), access.ClassID, strings.TrimSpace(query.Get("handout_id")), limit, sourceCursor)
	if err != nil {
		writeAPIError(w, r, http.StatusServiceUnavailable, "DEPENDENCY_UNAVAILABLE", "依赖服务暂不可用，请稍后重试")
		return
	}
	items := make([]map[string]any, 0, len(page.Items))
	for _, item := range page.Items {
		items = append(items, map[string]any{
			"handout_id":    item.HandoutID,
			"title":         item.Title,
			"generation_id": item.GenerationID,
			"locator_types": sources.SupportedKinds(item.Filename),
			"max_ordinal":   item.MaxOrdinal,
			"updated_at":    item.UploadedAt.UTC().Format(time.RFC3339),
		})
	}
	var next any
	if page.Next != nil {
		next = encodeCursor(plan.Cursor{CreatedAt: page.Next.UploadedAt, ID: page.Next.ID})
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "next_cursor": next})
}

// loadRun 读取本班生产任务；评测任务与不存在任务同样按 404 处理，避免暴露评测内部数据。
func (h *Handler) loadRun(ctx context.Context, classID, runID string) (plan.Run, error) {
	if h.runs == nil {
		return plan.Run{}, errors.New("任务存储未配置")
	}
	run, err := h.runs.LoadRun(ctx, classID, runID)
	if err != nil {
		return plan.Run{}, err
	}
	if run.Mode == "evaluation" {
		return plan.Run{}, plan.ErrRunNotFound
	}
	return run, nil
}

// getRun 返回冻结的参数快照、计数与时间线。
func (h *Handler) getRun(w http.ResponseWriter, r *http.Request) {
	if rejectUnknownQuery(w, r) {
		return
	}
	access, ok := authz.FromContext(r.Context())
	if !ok {
		writeAPIError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "授权上下文缺失")
		return
	}
	run, err := h.loadRun(r.Context(), access.ClassID, r.PathValue("run_id"))
	if errors.Is(err, plan.ErrRunNotFound) {
		writeAPIError(w, r, http.StatusNotFound, "NOT_FOUND", "组卷任务不存在")
		return
	}
	if err != nil {
		writeAPIError(w, r, http.StatusServiceUnavailable, "DEPENDENCY_UNAVAILABLE", "依赖服务暂不可用，请稍后重试")
		return
	}
	writeJSON(w, http.StatusOK, runViewPayload(run))
}

// cancelRun 幂等取消任务：已终结任务返回当前状态，迟到结果不再写入。
func (h *Handler) cancelRun(w http.ResponseWriter, r *http.Request) {
	if rejectUnknownQuery(w, r) {
		return
	}
	access, ok := authz.FromContext(r.Context())
	if !ok {
		writeAPIError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "授权上下文缺失")
		return
	}
	run, err := h.loadRun(r.Context(), access.ClassID, r.PathValue("run_id"))
	if errors.Is(err, plan.ErrRunNotFound) {
		writeAPIError(w, r, http.StatusNotFound, "NOT_FOUND", "组卷任务不存在")
		return
	}
	if err != nil {
		writeAPIError(w, r, http.StatusServiceUnavailable, "DEPENDENCY_UNAVAILABLE", "依赖服务暂不可用，请稍后重试")
		return
	}
	if h.outcomes == nil {
		writeAPIError(w, r, http.StatusServiceUnavailable, "DEPENDENCY_UNAVAILABLE", "任务取消服务暂不可用")
		return
	}
	if _, err = h.outcomes.Cancel(r.Context(), access.ClassID, run.ID, time.Now().UTC()); err != nil {
		if errors.Is(err, runner.ErrRunNotFound) {
			writeAPIError(w, r, http.StatusNotFound, "NOT_FOUND", "组卷任务不存在")
			return
		}
		writeAPIError(w, r, http.StatusServiceUnavailable, "DEPENDENCY_UNAVAILABLE", "依赖服务暂不可用，请稍后重试")
		return
	}
	updated, err := h.loadRun(r.Context(), access.ClassID, run.ID)
	if err != nil {
		writeAPIError(w, r, http.StatusServiceUnavailable, "DEPENDENCY_UNAVAILABLE", "依赖服务暂不可用，请稍后重试")
		return
	}
	writeJSON(w, http.StatusOK, runViewPayload(updated))
}

// regenerateRequest 是整卷重生成请求体。
type regenerateRequest struct {
	ExpectedVersion int     `json:"expected_version"`
	Reason          *string `json:"reason"`
}

// regeneratePaper 依据旧题卷的冻结参数创建新任务与新草稿卷，旧卷保持不变。
func (h *Handler) regeneratePaper(w http.ResponseWriter, r *http.Request) {
	if rejectUnknownQuery(w, r) {
		return
	}
	access, ok := authz.FromContext(r.Context())
	if !ok {
		writeAPIError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "授权上下文缺失")
		return
	}
	key := strings.TrimSpace(r.Header.Get("Idempotency-Key"))
	if key == "" || len(key) > 128 {
		writeAPIError(w, r, http.StatusUnprocessableEntity, "VALIDATION_ERROR", "需要 1–128 字符的 Idempotency-Key")
		return
	}
	if h.papers == nil {
		writeAPIError(w, r, http.StatusServiceUnavailable, "DEPENDENCY_UNAVAILABLE", "题卷服务暂不可用")
		return
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxSubmitBytes))
	decoder.DisallowUnknownFields()
	var input regenerateRequest
	if err := decoder.Decode(&input); err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			writeAPIError(w, r, http.StatusRequestEntityTooLarge, "PAYLOAD_TOO_LARGE", "请求体超过 256 KiB")
			return
		}
		if errors.Is(err, io.EOF) {
			writeAPIError(w, r, http.StatusUnprocessableEntity, "VALIDATION_ERROR", "expected_version 必填")
			return
		}
		var syntax *json.SyntaxError
		if errors.As(err, &syntax) || errors.Is(err, io.ErrUnexpectedEOF) {
			writeAPIError(w, r, http.StatusBadRequest, "MALFORMED_JSON", "请求体不是合法 JSON")
			return
		}
		writeAPIError(w, r, http.StatusUnprocessableEntity, "VALIDATION_ERROR", "请求体字段非法："+err.Error())
		return
	}
	if input.ExpectedVersion < 1 {
		writeAPIError(w, r, http.StatusUnprocessableEntity, "VALIDATION_ERROR", "expected_version 须为正整数")
		return
	}
	reason := ""
	if input.Reason != nil {
		reason = strings.TrimSpace(*input.Reason)
		if len([]rune(reason)) > 200 {
			writeAPIError(w, r, http.StatusUnprocessableEntity, "VALIDATION_ERROR", "reason 最多 200 字")
			return
		}
	}

	classID := access.ClassID
	paperID := r.PathValue("paper_id")
	paper, err := h.papers.LoadPaper(r.Context(), classID, paperID)
	if errors.Is(err, errPaperNotFound) {
		writeAPIError(w, r, http.StatusNotFound, "NOT_FOUND", "题卷不存在")
		return
	}
	if err != nil {
		writeAPIError(w, r, http.StatusServiceUnavailable, "DEPENDENCY_UNAVAILABLE", "依赖服务暂不可用，请稍后重试")
		return
	}
	if paper.Version != input.ExpectedVersion {
		writeAPIError(w, r, http.StatusConflict, "PAPER_LOCKED", "题卷版本已变化，请刷新后重试")
		return
	}
	sourceRun, err := h.papers.LoadSourceRun(r.Context(), classID, paperID)
	if errors.Is(err, errPaperNotFound) {
		writeAPIError(w, r, http.StatusNotFound, "NOT_FOUND", "题卷生成参数不存在")
		return
	}
	if err != nil {
		writeAPIError(w, r, http.StatusServiceUnavailable, "DEPENDENCY_UNAVAILABLE", "依赖服务暂不可用，请稍后重试")
		return
	}
	if sourceRun.Mode == "evaluation" {
		writeAPIError(w, r, http.StatusNotFound, "NOT_FOUND", "题卷不存在")
		return
	}

	var template generationRequest
	if err = json.Unmarshal(sourceRun.ParametersJSON, &template); err != nil {
		writeAPIError(w, r, http.StatusServiceUnavailable, "DEPENDENCY_UNAVAILABLE", "题卷参数快照不可用")
		return
	}
	selections := make([]sources.Selection, 0, len(template.Sources))
	for index, item := range template.Sources {
		scope := sources.Scope{Kind: item.Scope.Kind}
		if item.Scope.Start != nil {
			scope.Start = *item.Scope.Start
		}
		if item.Scope.End != nil {
			scope.End = *item.Scope.End
		}
		if scope.Kind == sources.KindAll && (item.Scope.Start != nil || item.Scope.End != nil) {
			writeAPIError(w, r, http.StatusUnprocessableEntity, "VALIDATION_ERROR",
				fmt.Sprintf("sources[%d].scope：整份讲义范围不接受 start/end", index))
			return
		}
		selections = append(selections, sources.Selection{HandoutID: item.HandoutID, Scopes: []sources.Scope{scope}})
	}
	sourcePlan, err := sources.Parse(selections)
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	if h.catalog != nil {
		if _, err = h.catalog.Validate(r.Context(), classID, sourcePlan); err != nil {
			writeDomainError(w, r, err)
			return
		}
	}
	if points, message := focus.ValidatePoints(template.FocusPoints); message != "" {
		writeAPIError(w, r, http.StatusUnprocessableEntity, "VALIDATION_ERROR", message)
		return
	} else {
		template.FocusPoints = points
	}
	if err = h.validateConstraints(r.Context(), classID, sourcePlan, template.Constraints); err != nil {
		writeAPIError(w, r, http.StatusUnprocessableEntity, errorCodeOf(err), err.Error())
		return
	}
	slots, err := plan.Expand(plan.Quotas{
		QuestionCount:    template.QuestionCount,
		TypeCounts:       template.TypeCounts,
		DifficultyCounts: template.DifficultyCounts,
	})
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	version, err := h.resolvePromptVersion(r.Context())
	if err != nil {
		writeAPIError(w, r, http.StatusServiceUnavailable, "DEPENDENCY_UNAVAILABLE", "提示词版本不可用，请稍后重试")
		return
	}
	hashInput := append([]byte{}, sourceRun.ParametersJSON...)
	hashInput = append(hashInput, []byte(fmt.Sprintf("|%d|%s", input.ExpectedVersion, reason))...)
	sum := sha256.Sum256(hashInput)
	result, err := h.runs.Submit(r.Context(), plan.SubmitInput{
		ClassID:            classID,
		ActorID:            access.User.ID,
		IdempotencyKey:     key,
		RequestHash:        hex.EncodeToString(sum[:]),
		Operation:          "regenerate_paper",
		Title:              paper.Title,
		QuestionCount:      template.QuestionCount,
		ParametersJSON:     sourceRun.ParametersJSON,
		SourceSnapshotJSON: sourceRun.SourceSnapshotJSON,
		PromptVersion:      version,
		ModelConfigVersion: h.modelConfigVersion,
		Slots:              slots,
	})
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]any{
		"run_id":   result.RunID,
		"paper_id": result.PaperID,
		"status":   result.Status,
	})
}

// runViewPayload 是任务详情的契约结构。
func runViewPayload(run plan.Run) map[string]any {
	mode := run.Mode
	if mode == "" {
		mode = "production"
	}
	parameters := json.RawMessage(run.ParametersJSON)
	if !json.Valid(parameters) {
		parameters = json.RawMessage(`{}`)
	}
	return map[string]any{
		"id":                   run.ID,
		"class_id":             run.ClassID,
		"paper_id":             nullable(run.PaperID),
		"mode":                 mode,
		"status":               run.Status,
		"parameters":           parameters,
		"requested_count":      run.RequestedCount,
		"settled_slots":        run.SettledSlots,
		"accepted_count":       run.AcceptedCount,
		"rejected_attempts":    run.RejectedAttempts,
		"prompt_version":       run.PromptVersion,
		"model_config_version": run.ModelConfigVersion,
		"error_code":           nullable(run.ErrorCode),
		"created_at":           run.CreatedAt.UTC().Format(time.RFC3339),
		"started_at":           nullableTime(run.StartedAt),
		"finished_at":          nullableTime(run.FinishedAt),
	}
}

func nullableTime(value sql.NullTime) any {
	if !value.Valid {
		return nil
	}
	return value.Time.UTC().Format(time.RFC3339)
}
