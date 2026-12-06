package evalcampaign

import (
	"context"
	"encoding/json"
	"fmt"
)

// qaInput 是问答用例的输入结构。
type qaInput struct {
	Question   string   `json:"question"`
	HandoutIDs []string `json:"handout_ids"`
}

// qaExpected 是问答用例的期望结构。
type qaExpected struct {
	Answerable       bool     `json:"answerable"`
	RelevantChunkIDs []string `json:"relevant_chunk_ids"`
}

// qaObservation 是一次问答执行的可观测结果，用于自动指标。
type qaObservation struct {
	Executed bool
	Refused  bool
	ChunkIDs []string
}

// runQACase 执行一条问答用例并落结果。
// 不配置 QA 执行器时保持旧行为：标记 invalid 并写明原因，绝不伪装成已执行。
func (c *Campaign) runQACase(ctx context.Context, classID, runID, actorID string, item Case) (qaObservation, error) {
	if c.Deps.QA == nil {
		marker := json.RawMessage(fmt.Sprintf(`{"reason":%q}`, ResultQANotExecuted))
		return qaObservation{}, c.Store.SaveResult(ctx, classID, runID, Result{
			CaseID: item.ID, RepeatNo: 1, Status: "invalid", MetricsJSON: marker,
		})
	}
	var input qaInput
	if err := json.Unmarshal(item.InputJSON, &input); err != nil || input.Question == "" {
		return qaObservation{}, c.Store.SaveResult(ctx, classID, runID, Result{
			CaseID: item.ID, RepeatNo: 1, Status: "invalid",
			MetricsJSON: json.RawMessage(`{"reason":"invalid_case_input"}`),
		})
	}
	result, err := c.Deps.QA.AnswerForEval(ctx, classID, actorID, input.Question)
	if err != nil {
		payload, _ := json.Marshal(map[string]any{"error": err.Error()})
		return qaObservation{}, c.Store.SaveResult(ctx, classID, runID, Result{
			CaseID: item.ID, RepeatNo: 1, Status: "failed", MetricsJSON: payload,
		})
	}
	chunkIDs := make([]string, 0, len(result.Citations))
	for _, citation := range result.Citations {
		if id, ok := citation["chunk_id"].(string); ok && id != "" {
			chunkIDs = append(chunkIDs, id)
		}
	}
	payload, err := json.Marshal(map[string]any{
		"status": result.Status, "answer": result.Answer,
		"citations": result.Citations, "chunk_ids": chunkIDs,
	})
	if err != nil {
		return qaObservation{}, err
	}
	if err := c.Store.SaveResult(ctx, classID, runID, Result{
		CaseID: item.ID, RepeatNo: 1, Status: "succeeded", MetricsJSON: payload,
	}); err != nil {
		return qaObservation{}, err
	}
	// 引用为空且状态不是 ok 视为拒答；no_matches / no_ready_documents 都是拒绝回答的形态。
	return qaObservation{Executed: true, Refused: result.Status != "ok", ChunkIDs: chunkIDs}, nil
}
