package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"time"

	"traceable-ai-quiz/internal/quiz/authz"
	"traceable-ai-quiz/internal/quiz/evalcampaign"
)

// evalRunRequest 是 POST /quiz/eval/runs 的请求体，字段与契约 EvalRunRequest 一致。
type evalRunRequest struct {
	DatasetID      string  `json:"dataset_id"`
	DatasetVersion int     `json:"dataset_version"`
	PromptVersion  string  `json:"prompt_version"`
	SemanticCheck  bool    `json:"semantic_check"`
	RepeatCount    *int    `json:"repeat_count"`
	BaselineID     *string `json:"baseline_id"`
}

// baselineRequest 是 POST /quiz/eval/baselines 的请求体。
type baselineRequest struct {
	CompletedEvalRunID string                     `json:"completed_eval_run_id"`
	Thresholds         map[string]json.RawMessage `json:"thresholds"`
	Reason             string                     `json:"reason"`
}

const evalExecutionTimeout = 30 * time.Minute

// POST /api/classes/{class_id}/quiz/eval/runs：创建并异步执行评测。
func (h *Handler) createEvalRun(w http.ResponseWriter, r *http.Request) {
	access, ok := authz.FromContext(r.Context())
	if !ok {
		writeAPIError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "授权上下文缺失")
		return
	}
	if h.campaign == nil {
		writeAPIError(w, r, http.StatusServiceUnavailable, "PLATFORM_DISABLED", "评测执行未启用")
		return
	}
	var input evalRunRequest
	if !decodeEvalBody(w, r, &input, 64<<10) {
		return
	}
	repeat := 1
	if input.RepeatCount != nil {
		repeat = *input.RepeatCount
	}
	if repeat < 1 || repeat > 3 {
		writeAPIError(w, r, http.StatusUnprocessableEntity, "VALIDATION_ERROR", "repeat_count 须为 1–3")
		return
	}
	if input.DatasetVersion < 1 {
		writeAPIError(w, r, http.StatusUnprocessableEntity, "VALIDATION_ERROR", "dataset_version 须 ≥ 1")
		return
	}
	if _, err := h.prompts.Get(r.Context(), "generation", input.PromptVersion); err != nil {
		writeAPIError(w, r, http.StatusUnprocessableEntity, "VALIDATION_ERROR", "提示词版本不存在")
		return
	}
	dataset, err := h.campaign.Store.LoadDataset(r.Context(), access.ClassID, input.DatasetID, input.DatasetVersion)
	if errors.Is(err, evalcampaign.ErrDatasetNotFound) {
		writeAPIError(w, r, http.StatusNotFound, "NOT_FOUND", "评测集不存在或版本不匹配")
		return
	}
	if err != nil {
		writeAPIError(w, r, http.StatusServiceUnavailable, "DEPENDENCY_UNAVAILABLE", "读取评测集失败")
		return
	}
	cases, err := h.campaign.Store.LoadCases(r.Context(), access.ClassID, dataset.ID)
	if err != nil {
		writeAPIError(w, r, http.StatusServiceUnavailable, "DEPENDENCY_UNAVAILABLE", "读取评测用例失败")
		return
	}
	if len(cases) == 0 {
		writeAPIError(w, r, http.StatusUnprocessableEntity, "VALIDATION_ERROR", "评测集没有可用用例")
		return
	}
	config, err := json.Marshal(map[string]any{
		"dataset_id": input.DatasetID, "dataset_version": input.DatasetVersion,
		"prompt_version": input.PromptVersion, "semantic_check": input.SemanticCheck,
		"repeat_count": repeat, "baseline_id": input.BaselineID,
	})
	if err != nil {
		writeAPIError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "参数序列化失败")
		return
	}
	run, err := h.campaign.Store.CreateRun(r.Context(), access.ClassID, dataset.ID, config)
	if err != nil {
		writeAPIError(w, r, http.StatusServiceUnavailable, "DEPENDENCY_UNAVAILABLE", "创建评测运行失败")
		return
	}
	// 执行放在后台：契约返回 202，且单次评测可能持续数分钟。
	go func(classID, runID, actorID string) {
		ctx, cancel := context.WithTimeout(context.Background(), evalExecutionTimeout)
		defer cancel()
		if err := h.campaign.Execute(ctx, classID, runID, actorID, dataset, cases, repeat, input.SemanticCheck); err != nil {
			// 不允许静默失败：记录日志并把运行落为 failed，避免永远停在 running。
			log.Printf("评测运行 %s 执行失败: %v", runID, err)
			payload, _ := json.Marshal(map[string]any{"error": err.Error()})
			_ = h.campaign.Store.FinishRun(context.Background(), classID, runID, "failed",
				json.RawMessage(`{}`), payload, "")
		}
	}(access.ClassID, run.ID, access.User.ID)

	writeJSON(w, http.StatusAccepted, map[string]any{
		"id": run.ID, "class_id": run.ClassID, "status": run.Status,
		"config": json.RawMessage(config), "created_at": time.Now().UTC(),
	})
}

// GET /api/classes/{class_id}/quiz/eval/runs/{eval_run_id}/results：列出待标注结果。
func (h *Handler) listEvalResults(w http.ResponseWriter, r *http.Request) {
	access, ok := authz.FromContext(r.Context())
	if !ok {
		writeAPIError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "授权上下文缺失")
		return
	}
	if h.campaign == nil {
		writeAPIError(w, r, http.StatusServiceUnavailable, "PLATFORM_DISABLED", "评测执行未启用")
		return
	}
	if _, err := h.campaign.Store.LoadRun(r.Context(), access.ClassID, r.PathValue("eval_run_id")); err != nil {
		if errors.Is(err, evalcampaign.ErrRunNotFound) {
			writeAPIError(w, r, http.StatusNotFound, "NOT_FOUND", "实验不存在")
			return
		}
		writeAPIError(w, r, http.StatusServiceUnavailable, "DEPENDENCY_UNAVAILABLE", "读取实验失败")
		return
	}
	items, err := h.campaign.Store.ListResults(r.Context(), access.ClassID, r.PathValue("eval_run_id"))
	if err != nil {
		writeAPIError(w, r, http.StatusServiceUnavailable, "DEPENDENCY_UNAVAILABLE", "读取评测结果失败")
		return
	}
	payload := make([]map[string]any, 0, len(items))
	for _, item := range items {
		payload = append(payload, map[string]any{
			"id": item.ID, "case_id": item.CaseID, "repeat_no": item.RepeatNo,
			"output_ref": item.OutputRef, "metrics": json.RawMessage(item.MetricsJSON),
			"status": item.Status, "task_kind": item.TaskKind,
			"input": json.RawMessage(item.InputJSON), "expected": json.RawMessage(item.ExpectedJSON),
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": payload})
}

// POST /api/classes/{class_id}/quiz/eval/baselines：冻结基线并回填门禁状态。
func (h *Handler) createEvalBaseline(w http.ResponseWriter, r *http.Request) {
	access, ok := authz.FromContext(r.Context())
	if !ok {
		writeAPIError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "授权上下文缺失")
		return
	}
	if h.campaign == nil {
		writeAPIError(w, r, http.StatusServiceUnavailable, "PLATFORM_DISABLED", "评测执行未启用")
		return
	}
	var input baselineRequest
	if !decodeEvalBody(w, r, &input, 64<<10) {
		return
	}
	if len(input.Thresholds) == 0 {
		writeAPIError(w, r, http.StatusUnprocessableEntity, "VALIDATION_ERROR", "thresholds 不能为空")
		return
	}
	// 冻结前刷新人工标注指标，让阈值可以引用 answer_accuracy 等标注类指标。
	_ = h.eval.RefreshAnnotationMetrics(r.Context(), access.ClassID, input.CompletedEvalRunID)
	run, err := h.campaign.Store.LoadRun(r.Context(), access.ClassID, input.CompletedEvalRunID)
	if errors.Is(err, evalcampaign.ErrRunNotFound) {
		writeAPIError(w, r, http.StatusNotFound, "NOT_FOUND", "实验不存在")
		return
	}
	if err != nil {
		writeAPIError(w, r, http.StatusServiceUnavailable, "DEPENDENCY_UNAVAILABLE", "读取实验失败")
		return
	}
	if run.Status != "completed" {
		writeAPIError(w, r, http.StatusConflict, "CONFLICT", "只有已完成的实验才能冻结基线")
		return
	}
	thresholds, err := json.Marshal(input.Thresholds)
	if err != nil {
		writeAPIError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "阈值序列化失败")
		return
	}
	gate, err := evalcampaign.ComputeGate(run.Metrics, thresholds)
	if err != nil {
		writeAPIError(w, r, http.StatusUnprocessableEntity, "VALIDATION_ERROR", err.Error())
		return
	}
	// 表里没有独立 reason 列；把理由随审批信息一起落库，保证审计可追溯。
	approvals, err := json.Marshal(map[string]any{"reason": input.Reason, "approvals": []any{}})
	if err != nil {
		writeAPIError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "审批信息序列化失败")
		return
	}
	baselineID, version, err := h.campaign.Store.FreezeBaseline(r.Context(), access.ClassID, run.ID, thresholds, gate, approvals)
	if errors.Is(err, evalcampaign.ErrRunNotCompleted) {
		writeAPIError(w, r, http.StatusConflict, "CONFLICT", "只有已完成的实验才能冻结基线")
		return
	}
	if errors.Is(err, evalcampaign.ErrNoMetrics) {
		writeAPIError(w, r, http.StatusConflict, "CONFLICT", "实验缺少指标，无法冻结基线")
		return
	}
	if err != nil {
		writeAPIError(w, r, http.StatusServiceUnavailable, "DEPENDENCY_UNAVAILABLE", "冻结基线失败")
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"id": baselineID, "class_id": access.ClassID, "source_eval_run_id": run.ID,
		"version": version, "gate_status": gate, "reason": input.Reason,
		"thresholds": json.RawMessage(thresholds), "created_at": time.Now().UTC(),
	})
}
