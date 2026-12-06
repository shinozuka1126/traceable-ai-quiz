// Package httpapi 是组卷领域的 HTTP 适配层。它只负责路由、鉴权入口与错误映射，
// 业务规则在 sources / plan / provenance 等包里；两者的依赖方向是单向的。
package httpapi

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"traceable-ai-quiz/internal/quiz/authz"
	"traceable-ai-quiz/internal/quiz/evalannotation"
	"traceable-ai-quiz/internal/quiz/evalcampaign"
	"traceable-ai-quiz/internal/quiz/evalimport"
	"traceable-ai-quiz/internal/quiz/focus"
	"traceable-ai-quiz/internal/quiz/plan"
	"traceable-ai-quiz/internal/quiz/prompt"
	"traceable-ai-quiz/internal/quiz/provenance"
	"traceable-ai-quiz/internal/quiz/runner"
	"traceable-ai-quiz/internal/quiz/sources"
	"traceable-ai-quiz/internal/quiz/worker"
)

// maxSubmitBytes 是提交请求体上限（契约：单请求最大 256 KiB）。
const maxSubmitBytes = 256 << 10

// 首期固定的模型配置版本；提示词版本改为从 quiz_prompt_versions 读取（任务 4.3）。
const defaultModelConfigVersion = "gateway-default"

// Handler 实现骨架的 httpapi.Business 约定：Match 判断是否命中，ServeHTTP 处理。
type Handler struct {
	guard              *authz.Guard
	sources            *provenance.Store
	runs               *plan.Store
	catalog            *sources.Store
	prompts            *prompt.Store
	eval               *EvalStore
	campaign           *evalcampaign.Campaign
	importer           *evalimport.Store
	annotations        *evalannotation.Store
	items              *ItemStore
	papers             *PaperStore
	outcomes           *runner.Store
	regenerator        *worker.Worker
	promptVersion      string
	modelConfigVersion string
	mux                *http.ServeMux
}

// routes 返回本处理器已实现的操作。路由注册与契约一致性检查共用同一份声明，
// 因此不会出现“实现了但文档没有”或反之的漂移。零值 Handler 只用于枚举键。
// 只登记已实现的操作；未实现的端点不注册，保持“未实现功能不提供入口”。
func (h *Handler) routes() map[string]http.Handler {
	return map[string]http.Handler{
		"GET /api/classes/{class_id}/quiz/items/{item_id}/sources/{source_id}":                     authz.Middleware(h.guard, false, "class_id", http.HandlerFunc(h.itemSource)),
		"GET /api/classes/{class_id}/quiz/sources":                                                 authz.Middleware(h.guard, false, "class_id", http.HandlerFunc(h.listSources)),
		"GET /api/classes/{class_id}/quiz/runs":                                                    authz.Middleware(h.guard, false, "class_id", http.HandlerFunc(h.listRuns)),
		"POST /api/classes/{class_id}/quiz/runs":                                                   authz.Middleware(h.guard, true, "class_id", http.HandlerFunc(h.submitRun)),
		"GET /api/classes/{class_id}/quiz/runs/{run_id}":                                           authz.Middleware(h.guard, false, "class_id", http.HandlerFunc(h.getRun)),
		"POST /api/classes/{class_id}/quiz/runs/{run_id}/cancel":                                   authz.Middleware(h.guard, true, "class_id", http.HandlerFunc(h.cancelRun)),
		"GET /api/classes/{class_id}/quiz/items/{item_id}":                                         authz.Middleware(h.guard, false, "class_id", http.HandlerFunc(h.getItem)),
		"PATCH /api/classes/{class_id}/quiz/items/{item_id}":                                       authz.Middleware(h.guard, true, "class_id", http.HandlerFunc(h.patchItem)),
		"POST /api/classes/{class_id}/quiz/items/{item_id}/review":                                 authz.Middleware(h.guard, true, "class_id", http.HandlerFunc(h.reviewItem)),
		"POST /api/classes/{class_id}/quiz/items/{item_id}/recheck":                                authz.Middleware(h.guard, true, "class_id", http.HandlerFunc(h.recheckItem)),
		"GET /api/classes/{class_id}/practice/papers":                                              authz.PracticeMiddleware(h.guard, false, "class_id", http.HandlerFunc(h.listPracticePapers)),
		"GET /api/classes/{class_id}/practice/papers/{paper_id}":                                   authz.PracticeMiddleware(h.guard, false, "class_id", http.HandlerFunc(h.getPracticePaper)),
		"PUT /api/classes/{class_id}/practice/papers/{paper_id}/my-submission":                     authz.PracticeMiddleware(h.guard, true, "class_id", http.HandlerFunc(h.submitPractice)),
		"GET /api/classes/{class_id}/quiz/papers":                                                  authz.Middleware(h.guard, false, "class_id", http.HandlerFunc(h.listPapers)),
		"GET /api/classes/{class_id}/quiz/papers/{paper_id}":                                       authz.Middleware(h.guard, false, "class_id", http.HandlerFunc(h.getPaper)),
		"POST /api/classes/{class_id}/quiz/papers/{paper_id}/publish":                              authz.Middleware(h.guard, true, "class_id", http.HandlerFunc(h.publishPaper)),
		"POST /api/classes/{class_id}/quiz/papers/{paper_id}/regenerate":                           authz.Middleware(h.guard, true, "class_id", http.HandlerFunc(h.regeneratePaper)),
		"GET /api/classes/{class_id}/quiz/papers/{paper_id}/export":                                authz.Middleware(h.guard, false, "class_id", http.HandlerFunc(h.exportPaper)),
		"POST /api/classes/{class_id}/quiz/papers/{paper_id}/items/{item_id}/regenerate":           authz.Middleware(h.guard, true, "class_id", http.HandlerFunc(h.regenerateItem)),
		"POST /api/classes/{class_id}/quiz/papers/{paper_id}/items/{item_id}/replacement-previews": authz.Middleware(h.guard, true, "class_id", http.HandlerFunc(h.previewReplacement)),
		"POST /api/classes/{class_id}/quiz/papers/{paper_id}/items/{item_id}/replacement":          authz.Middleware(h.guard, true, "class_id", http.HandlerFunc(h.applyReplacement)),
		"GET /api/classes/{class_id}/quiz/eval/datasets":                                           authz.Middleware(h.guard, false, "class_id", http.HandlerFunc(h.listEvalDatasets)),
		"POST /api/classes/{class_id}/quiz/eval/datasets":                                          authz.Middleware(h.guard, true, "class_id", http.HandlerFunc(h.importEvalDataset)),
		"GET /api/classes/{class_id}/quiz/eval/runs":                                               authz.Middleware(h.guard, false, "class_id", http.HandlerFunc(h.listEvalRuns)),
		"POST /api/classes/{class_id}/quiz/eval/runs":                                              authz.Middleware(h.guard, true, "class_id", http.HandlerFunc(h.createEvalRun)),
		"GET /api/classes/{class_id}/quiz/eval/runs/{eval_run_id}/results":                         authz.MemberReadMiddleware(h.guard, "class_id", http.HandlerFunc(h.listEvalResults)),
		"POST /api/classes/{class_id}/quiz/eval/baselines":                                         authz.Middleware(h.guard, true, "class_id", http.HandlerFunc(h.createEvalBaseline)),
		"GET /api/classes/{class_id}/quiz/eval/runs/{eval_run_id}":                                 authz.Middleware(h.guard, false, "class_id", http.HandlerFunc(h.getEvalRun)),
		"GET /api/classes/{class_id}/quiz/eval/runs/{eval_run_id}/report":                          authz.Middleware(h.guard, false, "class_id", http.HandlerFunc(h.downloadEvalReport)),
		"POST /api/classes/{class_id}/quiz/eval/runs/{eval_run_id}/annotations":                    authz.MemberWriteMiddleware(h.guard, "class_id", http.HandlerFunc(h.submitEvalAnnotation)),
		"POST /api/classes/{class_id}/quiz/eval/runs/{eval_run_id}/adjudications":                  authz.Middleware(h.guard, true, "class_id", http.HandlerFunc(h.submitEvalAdjudication)),
	}
}

// Routes 返回已实现的操作键，供契约一致性检查使用。
func Routes() []string {
	entries := (&Handler{}).routes()
	keys := make([]string, 0, len(entries))
	for key := range entries {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

// Options 是组卷处理器的装配参数。
type Options struct {
	Origin             string
	Sources            *provenance.Store
	Runs               *plan.Store
	Catalog            *sources.Store
	Prompts            *prompt.Store
	Eval               *EvalStore
	Campaign           *evalcampaign.Campaign
	Importer           *evalimport.Store
	Annotations        *evalannotation.Store
	Items              *ItemStore
	Papers             *PaperStore
	Outcomes           *runner.Store
	Regenerator        *worker.Worker
	PromptVersion      string
	ModelConfigVersion string
}

// New 组装组卷路由。Origin 是允许的来源列表（APP_ORIGIN，逗号分隔）。
func New(platform authz.Platform, options Options) *Handler {
	handler := &Handler{
		guard:              authz.New(platform, splitOrigins(options.Origin)),
		sources:            options.Sources,
		runs:               options.Runs,
		catalog:            options.Catalog,
		prompts:            options.Prompts,
		eval:               options.Eval,
		campaign:           options.Campaign,
		importer:           options.Importer,
		annotations:        options.Annotations,
		items:              options.Items,
		papers:             options.Papers,
		outcomes:           options.Outcomes,
		regenerator:        options.Regenerator,
		promptVersion:      orDefault(options.PromptVersion, prompt.DefaultGenerationVersion),
		modelConfigVersion: orDefault(options.ModelConfigVersion, defaultModelConfigVersion),
	}
	mux := http.NewServeMux()
	for key, child := range handler.routes() {
		mux.Handle(key, child)
	}
	handler.mux = mux
	return handler
}

// Match 判断请求是否命中组卷路由。
func (h *Handler) Match(r *http.Request) bool {
	_, pattern := h.mux.Handler(r)
	return pattern != ""
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-Content-Type-Options", "nosniff")
	h.mux.ServeHTTP(w, r)
}

// scopeInput 是请求里的范围。用指针区分“未提供”与“显式 0”，
// 否则整份讲义带 start=0 会被误当成合法。
type scopeInput struct {
	Kind  string `json:"kind"`
	Start *int   `json:"start"`
	End   *int   `json:"end"`
}

type selectionInput struct {
	HandoutID string     `json:"handout_id"`
	Scope     scopeInput `json:"scope"`
}

// constraintsInput 是可选的生成约束。
//   - MinSourceQuoteChars>0 时，引用原文少于该码点数的候选会被判不合格；
//   - ForcedChunkIDs 限定可引用的切片，必须落在本次来源范围内；
//   - AllowOutsideMaterial 是显式禁止项：请求「编造材料外内容」会被直接拒绝。
type constraintsInput struct {
	MinSourceQuoteChars  *int     `json:"min_source_quote_chars"`
	ForcedChunkIDs       []string `json:"forced_chunk_ids"`
	AllowOutsideMaterial *bool    `json:"allow_outside_material"`
}

// generationRequest 是 POST /runs 的请求体。字段顺序固定，序列化即为规范化 JSON。
type generationRequest struct {
	Title              string            `json:"title"`
	Sources            []selectionInput  `json:"sources"`
	QuestionCount      int               `json:"question_count"`
	TypeCounts         map[string]int    `json:"type_counts"`
	DifficultyCounts   map[string]int    `json:"difficulty_counts"`
	IncludeExplanation *bool             `json:"include_explanation"`
	Constraints        *constraintsInput `json:"constraints,omitempty"`
	// FocusPoints 是本次练习的重点考点；每个题位按序号轮流绑定其中一个。
	FocusPoints []string `json:"focus_points,omitempty"`
}

// submitRun 受理组卷任务：幂等判定、班级限流、原子创建并返回 202。
func (h *Handler) submitRun(w http.ResponseWriter, r *http.Request) {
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

	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxSubmitBytes))
	decoder.DisallowUnknownFields()
	var input generationRequest
	if err := decoder.Decode(&input); err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			writeAPIError(w, r, http.StatusRequestEntityTooLarge, "PAYLOAD_TOO_LARGE", "请求体超过 256 KiB")
			return
		}
		// 语法错误归 400；未知字段与类型不符归 422，便于前端定位字段。
		var syntax *json.SyntaxError
		if errors.As(err, &syntax) || errors.Is(err, io.ErrUnexpectedEOF) {
			writeAPIError(w, r, http.StatusBadRequest, "MALFORMED_JSON", "请求体不是合法 JSON")
			return
		}
		writeAPIError(w, r, http.StatusUnprocessableEntity, "VALIDATION_ERROR", "请求体字段非法："+err.Error())
		return
	}
	if decoder.More() {
		writeAPIError(w, r, http.StatusBadRequest, "MALFORMED_JSON", "请求体只能包含一个 JSON 对象")
		return
	}

	title := strings.TrimSpace(input.Title)
	if len([]rune(title)) < 1 || len([]rune(title)) > 100 {
		writeAPIError(w, r, http.StatusUnprocessableEntity, "VALIDATION_ERROR", "标题须为 1–100 个字符")
		return
	}
	selections := make([]sources.Selection, 0, len(input.Sources))
	for index, item := range input.Sources {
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
	// 提交时就校验讲义存在且已发布，避免排进一个必然失败的任务。
	if h.catalog != nil {
		if _, err = h.catalog.Validate(r.Context(), access.ClassID, sourcePlan); err != nil {
			writeDomainError(w, r, err)
			return
		}
	}
	if points, message := focus.ValidatePoints(input.FocusPoints); message != "" {
		writeAPIError(w, r, http.StatusUnprocessableEntity, "VALIDATION_ERROR", message)
		return
	} else {
		input.FocusPoints = points
	}
	if err = h.validateConstraints(r.Context(), access.ClassID, sourcePlan, input.Constraints); err != nil {
		writeAPIError(w, r, http.StatusUnprocessableEntity, errorCodeOf(err), err.Error())
		return
	}
	slots, err := plan.Expand(plan.Quotas{
		QuestionCount:    input.QuestionCount,
		TypeCounts:       input.TypeCounts,
		DifficultyCounts: input.DifficultyCounts,
	})
	if err != nil {
		writeDomainError(w, r, err)
		return
	}

	parameters, err := json.Marshal(input)
	if err != nil {
		writeAPIError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "参数序列化失败")
		return
	}
	snapshot, err := json.Marshal(input.Sources)
	if err != nil {
		writeAPIError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "来源序列化失败")
		return
	}
	sum := sha256.Sum256(parameters)

	version, err := h.resolvePromptVersion(r.Context())
	if err != nil {
		writeAPIError(w, r, http.StatusServiceUnavailable, "DEPENDENCY_UNAVAILABLE", "提示词版本不可用，请稍后重试")
		return
	}

	result, err := h.runs.Submit(r.Context(), plan.SubmitInput{
		ClassID:            access.ClassID,
		ActorID:            access.User.ID,
		IdempotencyKey:     key,
		RequestHash:        hex.EncodeToString(sum[:]),
		Title:              title,
		QuestionCount:      input.QuestionCount,
		ParametersJSON:     parameters,
		SourceSnapshotJSON: snapshot,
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

// writeDomainError 把领域错误映射成契约里的状态与错误码。
func writeDomainError(w http.ResponseWriter, r *http.Request, err error) {
	var planErr *plan.Error
	if errors.As(err, &planErr) {
		writeAPIError(w, r, http.StatusUnprocessableEntity, planErr.Code, planErr.Reason)
		return
	}
	var sourcesErr *sources.ValidationError
	if errors.As(err, &sourcesErr) {
		status := http.StatusUnprocessableEntity
		if sourcesErr.Code == "NOT_FOUND" {
			status = http.StatusNotFound
		}
		writeAPIError(w, r, status, sourcesErr.Code, sourcesErr.Reason)
		return
	}
	switch {
	case errors.Is(err, plan.ErrIdempotencyConflict):
		writeAPIError(w, r, http.StatusConflict, "IDEMPOTENCY_CONFLICT", "该幂等键已用于不同请求")
	case errors.Is(err, plan.ErrRunLimit):
		writeAPIError(w, r, http.StatusTooManyRequests, "RUN_LIMIT", "班级进行中的组卷任务已达上限")
	case errors.Is(err, plan.ErrRunNotFound):
		writeAPIError(w, r, http.StatusNotFound, "NOT_FOUND", "组卷任务不存在")
	default:
		writeAPIError(w, r, http.StatusServiceUnavailable, "DEPENDENCY_UNAVAILABLE", "依赖服务暂不可用，请稍后重试")
	}
}

// runQueryKeys 是任务列表允许的查询参数。未知参数直接 422，
// 不允许“忽略筛选后返回全量”。
var runQueryKeys = map[string]bool{"status": true, "cursor": true, "limit": true}

// listRuns 返回本班任务列表。排序固定为 created_at DESC,id DESC，游标包含两个排序键。
func (h *Handler) listRuns(w http.ResponseWriter, r *http.Request) {
	access, ok := authz.FromContext(r.Context())
	if !ok {
		writeAPIError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "授权上下文缺失")
		return
	}
	query := r.URL.Query()
	for key := range query {
		if !runQueryKeys[key] {
			writeAPIError(w, r, http.StatusUnprocessableEntity, "VALIDATION_ERROR", "不支持的查询参数 "+key)
			return
		}
	}
	status := query.Get("status")
	if status != "" && !plan.ValidRunStatus(status) {
		writeAPIError(w, r, http.StatusUnprocessableEntity, "VALIDATION_ERROR", "status 取值非法")
		return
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
	page, err := h.runs.ListRuns(r.Context(), access.ClassID, status, limit, cursor)
	if err != nil {
		writeAPIError(w, r, http.StatusServiceUnavailable, "DEPENDENCY_UNAVAILABLE", "依赖服务暂不可用，请稍后重试")
		return
	}
	items := make([]map[string]any, 0, len(page.Items))
	for _, item := range page.Items {
		items = append(items, map[string]any{
			"id":                item.ID,
			"title":             item.Title,
			"paper_id":          nullable(item.PaperID),
			"status":            item.Status,
			"requested_count":   item.RequestedCount,
			"settled_slots":     item.SettledSlots,
			"accepted_count":    item.AcceptedCount,
			"rejected_attempts": item.RejectedAttempts,
			"created_at":        item.CreatedAt.UTC().Format(time.RFC3339),
		})
	}
	var next any
	if page.Next != nil {
		next = encodeCursor(*page.Next)
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "next_cursor": next})
}

func nullable(value string) any {
	if value == "" {
		return nil
	}
	return value
}

func orDefault(value, fallback string) string {
	if value == "" {
		return fallback
	}
	return value
}

// resolvePromptVersion 读取不可变提示词版本。未预置时提交应 503，
// 而不是写入一条引用不存在版本的运行记录。
func (h *Handler) resolvePromptVersion(ctx context.Context) (string, error) {
	if h.prompts == nil {
		return h.promptVersion, nil
	}
	version, err := h.prompts.Get(ctx, prompt.KindGeneration, h.promptVersion)
	if err != nil {
		return "", err
	}
	return version.Version, nil
}

// encodeCursor 把 (created_at, id) 编码成不透明游标。
func encodeCursor(cursor plan.Cursor) string {
	raw := cursor.CreatedAt.UTC().Format(time.RFC3339Nano) + "|" + cursor.ID
	return base64.RawURLEncoding.EncodeToString([]byte(raw))
}

// decodeCursor 解析游标；空串表示从第一页开始，格式错误返回 error 供调用方转 422。
func decodeCursor(raw string) (*plan.Cursor, error) {
	if raw == "" {
		return nil, nil
	}
	decoded, err := base64.RawURLEncoding.DecodeString(raw)
	if err != nil {
		return nil, err
	}
	parts := strings.SplitN(string(decoded), "|", 2)
	if len(parts) != 2 || parts[1] == "" {
		return nil, errors.New("游标缺少排序键")
	}
	createdAt, err := time.Parse(time.RFC3339Nano, parts[0])
	if err != nil {
		return nil, err
	}
	return &plan.Cursor{CreatedAt: createdAt, ID: parts[1]}, nil
}

// itemSource 返回经鉴权的来源原文定位。来源失效返回 410，题目或来源不存在返回 404。
func (h *Handler) itemSource(w http.ResponseWriter, r *http.Request) {
	access, ok := authz.FromContext(r.Context())
	if !ok {
		writeAPIError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "授权上下文缺失")
		return
	}
	source, err := h.sources.Load(r.Context(), access.ClassID, r.PathValue("item_id"), r.PathValue("source_id"))
	if errors.Is(err, provenance.ErrNotFound) {
		writeAPIError(w, r, http.StatusNotFound, "NOT_FOUND", "题目或来源不存在")
		return
	}
	if err != nil {
		writeAPIError(w, r, http.StatusServiceUnavailable, "DEPENDENCY_UNAVAILABLE", "依赖服务暂不可用，请稍后重试")
		return
	}
	if source.Validity != "valid" {
		writeAPIError(w, r, http.StatusGone, "SOURCE_INVALID", "来源已失效，讲义可能被删除或重建")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"source_id":     source.SourceID,
		"item_id":       source.ItemID,
		"handout_id":    source.HandoutID,
		"generation_id": source.GenerationID,
		"chunk_id":      source.ChunkID,
		"ordinal":       source.Ordinal,
		"char_start":    source.CharStart,
		"char_end":      source.CharEnd,
		"quote":         source.Quote,
		"locator":       source.Locator,
		"validity":      source.Validity,
		"content_url":   "/api/handouts/" + source.HandoutID + "/file",
	})
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

// writeAPIError 输出契约里的 ApiError 结构；请求号沿用外层路由写入的响应头。
func writeAPIError(w http.ResponseWriter, r *http.Request, status int, code, message string) {
	requestID := w.Header().Get("X-Request-ID")
	if requestID == "" {
		requestID = r.Header.Get("X-Request-ID")
	}
	writeJSON(w, status, map[string]any{"code": code, "message": message, "request_id": requestID})
}

// splitOrigins 把逗号分隔的来源列表拆成切片。
func splitOrigins(raw string) []string {
	origins := []string{}
	for _, part := range strings.Split(raw, ",") {
		if trimmed := strings.TrimSpace(part); trimmed != "" {
			origins = append(origins, trimmed)
		}
	}
	return origins
}
