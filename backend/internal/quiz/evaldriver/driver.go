// Package evaldriver 是受控的出题基线驱动，只用于评测实验。
//
// 它按评测数据集逐例创建 mode=evaluation 的运行、驱动 worker 到终态，并收集
// 每个题位的尝试摘要（状态、错误码、原始输出哈希）。它不发布试卷，也不经过
// 任何会跳过的分支：结构校验、来源校验与题位预算始终生效。
package evaldriver

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"time"

	"traceable-ai-quiz/internal/quiz/attempts"
	"traceable-ai-quiz/internal/quiz/plan"
	"traceable-ai-quiz/internal/quiz/worker"
)

// ModeEvaluation 标记评测运行，避免与正式产出混淆。
const ModeEvaluation = "evaluation"

// Case 是一条出题评测样本。
type Case struct {
	ID               string
	HandoutID        string
	QuestionCount    int
	TypeCounts       map[string]int
	DifficultyCounts map[string]int
}

// Options 是驱动参数。
type Options struct {
	DatasetID          string
	ClassID            string
	ActorID            string
	PromptVersion      string
	ModelConfigVersion string
	// MaxRounds 限制单个用例最多驱动多少次 worker.Once。
	MaxRounds int
	// ClockStep 是每次驱动后时钟前进的步长，用于跨过退避窗口。
	ClockStep time.Duration
	// KeySuffix 追加到幂等键上，用于同一用例的重复运行（repeat_no>1）。
	KeySuffix string
}

// Deps 是驱动依赖。
type Deps struct {
	Runs     *plan.Store
	Attempts *attempts.Store
	Worker   *worker.Worker
}

// AttemptDigest 是一次尝试的审计摘要，不含正文。
type AttemptDigest struct {
	SlotID     string `json:"slot_id"`
	Number     int    `json:"number"`
	Status     string `json:"status"`
	Reason     string `json:"reason,omitempty"`
	OutputHash string `json:"output_hash,omitempty"`
	HasOutput  bool   `json:"has_output"`
}

// CaseResult 是一条用例的结果。
type CaseResult struct {
	ID       string          `json:"id"`
	RunID    string          `json:"run_id"`
	Mode     string          `json:"mode"`
	Status   string          `json:"status"`
	Accepted int             `json:"accepted"`
	Rejected int             `json:"rejected"`
	Attempts []AttemptDigest `json:"attempts"`
}

// Report 是一次基线运行的结果。
type Report struct {
	DatasetID string       `json:"dataset_id"`
	Mode      string       `json:"mode"`
	Prompt    string       `json:"prompt_version"`
	Model     string       `json:"model_config_version"`
	Cases     []CaseResult `json:"cases"`
}

// Run 逐例执行数据集并返回报告。任一用例驱动失败即返回错误，不隐藏失败。
func Run(ctx context.Context, deps Deps, cases []Case, options Options) (Report, error) {
	if options.MaxRounds <= 0 {
		options.MaxRounds = 30
	}
	if options.ClockStep <= 0 {
		options.ClockStep = 10 * time.Second
	}
	report := Report{
		DatasetID: options.DatasetID, Mode: ModeEvaluation,
		Prompt: options.PromptVersion, Model: options.ModelConfigVersion,
		Cases: []CaseResult{},
	}
	for _, item := range cases {
		result, err := runCase(ctx, deps, item, options)
		if err != nil {
			return report, fmt.Errorf("用例 %s 驱动失败: %w", item.ID, err)
		}
		report.Cases = append(report.Cases, result)
	}
	return report, nil
}

func runCase(ctx context.Context, deps Deps, item Case, options Options) (CaseResult, error) {
	slots, err := plan.Expand(plan.Quotas{
		QuestionCount:    item.QuestionCount,
		TypeCounts:       item.TypeCounts,
		DifficultyCounts: item.DifficultyCounts,
	})
	if err != nil {
		return CaseResult{}, err
	}
	snapshot, err := json.Marshal([]map[string]any{
		{"handout_id": item.HandoutID, "scope": map[string]any{"kind": "all"}},
	})
	if err != nil {
		return CaseResult{}, err
	}
	parameters, err := json.Marshal(map[string]any{"question_count": item.QuestionCount, "evaluation": true})
	if err != nil {
		return CaseResult{}, err
	}

	submitted, err := deps.Runs.Submit(ctx, plan.SubmitInput{
		ClassID: options.ClassID, ActorID: options.ActorID,
		IdempotencyKey: "eval:" + item.ID + options.KeySuffix, RequestHash: caseHash(item),
		Title: "评测 " + item.ID, QuestionCount: item.QuestionCount,
		ParametersJSON: parameters, SourceSnapshotJSON: snapshot,
		PromptVersion: options.PromptVersion, ModelConfigVersion: options.ModelConfigVersion,
		Mode: ModeEvaluation, Slots: slots,
	})
	if err != nil {
		return CaseResult{}, err
	}

	now := time.Now().UTC()
	deps.Worker.Clock = func() time.Time { return now }
	for round := 0; round < options.MaxRounds; round++ {
		once, runErr := deps.Worker.Once(ctx)
		if runErr != nil {
			return CaseResult{}, runErr
		}
		if !once.Processed {
			break
		}
		now = now.Add(options.ClockStep)
		if once.RunID == submitted.RunID && once.Status != "" {
			break
		}
	}

	run, err := deps.Runs.LoadRun(ctx, options.ClassID, submitted.RunID)
	if err != nil {
		return CaseResult{}, err
	}
	result := CaseResult{
		ID: item.ID, RunID: submitted.RunID, Mode: run.Mode,
		Status: run.Status, Accepted: run.AcceptedCount, Rejected: run.RejectedAttempts,
	}
	slotStates, err := deps.Runs.LoadSlots(ctx, options.ClassID, submitted.RunID)
	if err != nil {
		return CaseResult{}, err
	}
	for _, slot := range slotStates {
		listed, listErr := deps.Attempts.List(ctx, options.ClassID, slot.ID)
		if listErr != nil {
			return CaseResult{}, listErr
		}
		for _, attempt := range listed {
			summary, summaryErr := deps.Attempts.Summary(ctx, attempt.ID)
			if summaryErr != nil {
				return CaseResult{}, summaryErr
			}
			result.Attempts = append(result.Attempts, AttemptDigest{
				SlotID: attempt.SlotID, Number: attempt.Number, Status: attempt.Status,
				Reason: summary.ReasonCodes, OutputHash: summary.OutputHash, HasOutput: summary.HasOutput,
			})
		}
	}
	return result, nil
}

// caseHash 给幂等键一个稳定的请求指纹，重复运行同一用例会命中同一记录。
func caseHash(item Case) string {
	encoded, _ := json.Marshal(item)
	sum := sha256.Sum256(encoded)
	return hex.EncodeToString(sum[:])
}
