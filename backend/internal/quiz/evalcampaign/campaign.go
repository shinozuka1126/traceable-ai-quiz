package evalcampaign

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"

	"traceable-ai-quiz/internal/quiz/attempts"
	"traceable-ai-quiz/internal/quiz/evaldriver"
	"traceable-ai-quiz/internal/quiz/evalmetrics"
	"traceable-ai-quiz/internal/quiz/plan"
	"traceable-ai-quiz/internal/quiz/worker"
)

// ResultQANotExecuted 标记尚未接入检索类执行的问答用例。
const ResultQANotExecuted = "qa_execution_not_implemented"

// QAResult 是一次检索式问答的评测结果。
type QAResult struct {
	Status    string           `json:"status"`
	Answer    string           `json:"answer"`
	Citations []map[string]any `json:"citations"`
}

// QARunner 执行题库问答；由基础平台适配实现，评测执行器不直接依赖检索实现。
type QARunner interface {
	AnswerForEval(ctx context.Context, classID, actorID, question string) (QAResult, error)
}

// Deps 是执行一次评测所需的依赖。
type Deps struct {
	Runs               *plan.Store
	Attempts           *attempts.Store
	Worker             *worker.Worker
	QA                 QARunner
	PromptVersion      string
	ModelConfigVersion string
}

// Campaign 把「读取用例 → 逐例生成 → 落库结果 → 汇总指标」串起来。
type Campaign struct {
	Store *Store
	Deps  Deps
}

// NewCampaign 构造评测执行器。
func NewCampaign(store *Store, deps Deps) *Campaign {
	return &Campaign{Store: store, Deps: deps}
}

// generationInput 是出题用例的输入结构。
type generationInput struct {
	HandoutIDs       []string       `json:"handout_ids"`
	QuestionCount    int            `json:"question_count"`
	TypeCounts       map[string]int `json:"type_counts"`
	DifficultyCounts map[string]int `json:"difficulty_counts"`
}

// Execute 同步执行一次评测运行：写结果、汇总指标并落终态。
// 任何单例失败都记录为该结果失败，不隐藏；只有基建错误才整体中止。
func (c *Campaign) Execute(ctx context.Context, classID, runID, actorID string, dataset Dataset, cases []Case, repeat int, semanticCheck bool) error {
	if repeat < 1 || repeat > 3 {
		repeat = 1
	}
	if err := c.Store.StartRun(ctx, classID, runID); err != nil {
		return err
	}
	summary := map[string]int{"succeeded": 0, "failed": 0, "invalid": 0}
	retrievalSamples := []evalmetrics.RetrievalSample{}
	refusalSamples := []evalmetrics.RefusalSample{}
	accepted, requested := 0, 0
	for _, item := range cases {
		if item.TaskKind == "qa" {
			observation, err := c.runQACase(ctx, classID, runID, actorID, item)
			if err != nil {
				return err
			}
			if observation.Executed {
				summary["succeeded"]++
				var expected qaExpected
				_ = json.Unmarshal(item.ExpectedJSON, &expected)
				retrievalSamples = append(retrievalSamples, evalmetrics.RetrievalSample{
					Relevant: expected.RelevantChunkIDs, Top4: observation.ChunkIDs,
				})
				refusalSamples = append(refusalSamples, evalmetrics.RefusalSample{
					Answerable: expected.Answerable, Refused: observation.Refused,
				})
			} else {
				summary["invalid"]++
			}
			continue
		}
		if item.TaskKind != "generation" {
			marker := json.RawMessage(fmt.Sprintf(`{"reason":%q}`, ResultQANotExecuted))
			if err := c.Store.SaveResult(ctx, classID, runID, Result{
				CaseID: item.ID, RepeatNo: 1, Status: "invalid", MetricsJSON: marker,
			}); err != nil {
				return err
			}
			summary["invalid"]++
			continue
		}
		var input generationInput
		if err := json.Unmarshal(item.InputJSON, &input); err != nil || len(input.HandoutIDs) == 0 {
			if err := c.Store.SaveResult(ctx, classID, runID, Result{
				CaseID: item.ID, RepeatNo: 1, Status: "invalid",
				MetricsJSON: json.RawMessage(`{"reason":"invalid_case_input"}`),
			}); err != nil {
				return err
			}
			summary["invalid"]++
			continue
		}
		for round := 1; round <= repeat; round++ {
			report, err := evaldriver.Run(ctx, evaldriver.Deps{
				Runs: c.Deps.Runs, Attempts: c.Deps.Attempts, Worker: c.Deps.Worker,
			}, []evaldriver.Case{{
				ID: item.ID, HandoutID: input.HandoutIDs[0], QuestionCount: input.QuestionCount,
				TypeCounts: input.TypeCounts, DifficultyCounts: input.DifficultyCounts,
			}}, evaldriver.Options{
				DatasetID: dataset.ID, ClassID: classID, ActorID: actorID, PromptVersion: c.Deps.PromptVersion,
				ModelConfigVersion: c.Deps.ModelConfigVersion,
				KeySuffix:          fmt.Sprintf(":r%d", round),
			})
			if err != nil {
				return fmt.Errorf("用例 %s 第 %d 次执行失败: %w", item.ID, round, err)
			}
			caseResult := report.Cases[0]
			status := "failed"
			if caseResult.Status == "succeeded" && caseResult.Accepted == input.QuestionCount {
				status = "succeeded"
			}
			accepted += caseResult.Accepted
			requested += input.QuestionCount
			items, itemsErr := c.runItems(ctx, classID, caseResult.RunID)
			if itemsErr != nil {
				return itemsErr
			}
			payload, err := json.Marshal(map[string]any{
				"accepted": caseResult.Accepted, "requested": input.QuestionCount,
				"rejected": caseResult.Rejected, "run_status": caseResult.Status,
				"attempts": caseResult.Attempts, "items": items,
			})
			if err != nil {
				return err
			}
			if err := c.Store.SaveResult(ctx, classID, runID, Result{
				CaseID: item.ID, RepeatNo: round, OutputRef: "run:" + caseResult.RunID,
				MetricsJSON: payload, Status: status,
			}); err != nil {
				return err
			}
			summary[status]++
		}
	}

	// 检索与拒答类指标不依赖人工标注：只要问答用例执行过就能算。
	refusal := evalmetrics.RefusalAccuracy(refusalSamples)
	metrics, err := json.Marshal(map[string]any{
		"delivery_completion":    metric(accepted, requested),
		"results_succeeded":      metric(summary["succeeded"], summary["succeeded"]+summary["failed"]+summary["invalid"]),
		"annotation_sample_size": metric(0, 0),
		"recall_at_4":            evalmetrics.RecallAt4(retrievalSamples),
		"mrr_at_4":               evalmetrics.MRRAt4(retrievalSamples),
		"refusal_accuracy":       refusal.Accuracy,
		"false_refuse_rate":      refusal.FalseRefuse,
		"missed_refuse_rate":     refusal.MissedRefuse,
	})
	if err != nil {
		return err
	}
	report, err := json.Marshal(map[string]any{
		"dataset_id": dataset.ID, "dataset_version": dataset.Version, "repeat_count": repeat,
		"semantic_check": semanticCheck, "results": summary,
		"accepted": accepted, "requested": requested,
	})
	if err != nil {
		return err
	}
	// 仍有待标注结果时门禁是 blocked，绝不因为“跑完了”就标 passed。
	return c.Store.FinishRun(ctx, classID, runID, "completed", metrics, report, "blocked")
}

// metric 组装一个与契约 MetricValue 对齐的指标对象；分母为 0 时 value 为 null。
func metric(numerator, denominator int) map[string]any {
	var value any
	if denominator > 0 {
		value = float64(numerator) / float64(denominator)
	}
	return map[string]any{
		"numerator": numerator, "denominator": denominator, "sample_count": denominator,
		"value": value, "missing_reason": nil,
	}
}

// ComputeGate 按阈值比较运行指标，返回 passed / failed / blocked。
// 指标缺失（value 为 null）按 blocked 处理，不能当作 0 或 100%。
func ComputeGate(metrics json.RawMessage, thresholds json.RawMessage) (string, error) {
	var values map[string]struct {
		Value *float64 `json:"value"`
	}
	if err := json.Unmarshal(metrics, &values); err != nil {
		return "blocked", fmt.Errorf("解析指标失败: %w", err)
	}
	var wanted map[string]struct {
		Value *float64 `json:"value"`
	}
	if err := json.Unmarshal(thresholds, &wanted); err != nil {
		return "blocked", fmt.Errorf("解析阈值失败: %w", err)
	}
	if len(wanted) == 0 {
		return "blocked", fmt.Errorf("阈值不能为空")
	}
	missing := false
	for name, threshold := range wanted {
		actual, ok := values[name]
		if !ok || actual.Value == nil || threshold.Value == nil {
			missing = true
			continue
		}
		if *actual.Value < *threshold.Value {
			return "failed", nil
		}
	}
	if missing {
		return "blocked", nil
	}
	return "passed", nil
}

// runItems 读回一次生成运行产出的题目，供标注者直接看到题干与答案。
// 评测结果必须自带题目内容，否则出题类样本无法人工标注。
func (c *Campaign) runItems(ctx context.Context, classID, runID string) ([]map[string]any, error) {
	rows, err := c.Store.DB.QueryContext(ctx, `SELECT id,type,stem,options_json,answer_json,explanation,difficulty,knowledge_points_json
		FROM question_items WHERE class_id=? AND run_id=? ORDER BY id`, classID, runID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []map[string]any{}
	for rows.Next() {
		var id, itemType, stem, difficulty string
		var options, answer, points []byte
		var explanation sql.NullString
		if err = rows.Scan(&id, &itemType, &stem, &options, &answer, &explanation, &difficulty, &points); err != nil {
			return nil, err
		}
		entry := map[string]any{
			"id": id, "type": itemType, "stem": stem, "difficulty": difficulty,
			"options": json.RawMessage(options), "answer": json.RawMessage(answer),
			"knowledge_points": json.RawMessage(points),
		}
		if explanation.Valid {
			entry["explanation"] = explanation.String
		}
		out = append(out, entry)
	}
	return out, rows.Err()
}
