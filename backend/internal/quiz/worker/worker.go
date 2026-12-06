// Package worker 把领取、预算、生成与结算串成一次任务处理。
//
// 它不决定质量规则，只负责编排与失败恢复：每个题位先判定遗留尝试、再占用预算、
// 再调用生成、最后在单事务内结算。任何一步失败都不会让计数失真。
package worker

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"traceable-ai-quiz/internal/quiz/attempts"
	"traceable-ai-quiz/internal/quiz/focus"
	"traceable-ai-quiz/internal/quiz/generate"
	"traceable-ai-quiz/internal/quiz/jobs"
	"traceable-ai-quiz/internal/quiz/plan"
	"traceable-ai-quiz/internal/quiz/prompt"
	"traceable-ai-quiz/internal/quiz/provenance"
	"traceable-ai-quiz/internal/quiz/quality"
	"traceable-ai-quiz/internal/quiz/runner"
	"traceable-ai-quiz/internal/quiz/sources"
)

// 结构自检的规则版本；语义判定属质量线（任务 5.3）。
const structureRuleVersion = "structure-v1"

// Worker 执行组卷任务。
type Worker struct {
	Jobs     *jobs.Store
	Attempts *attempts.Store
	Runs     *plan.Store
	Catalog  *sources.Store
	Prompts  *prompt.Store
	Gen      *generate.Generator
	Outcomes *runner.Store
	// Judge 是语义评审通道；SemanticCheck 关闭时只跳过语义层，结构层与来源层始终执行。
	Judge         *quality.Judge
	SemanticCheck bool
	// DB 供逐题替换等需要直接读写题目的操作使用。
	DB    *sql.DB
	Clock func() time.Time
}

// Result 描述一次处理的结果。
type Result struct {
	Processed bool
	RunID     string
	Status    string
	Accepted  int
	Rejected  int
	Pending   int
}

func (w *Worker) clock() time.Time {
	if w.Clock != nil {
		return w.Clock()
	}
	return time.Now().UTC()
}

// Once 领取并处理一个任务；没有可领取的任务时返回 Processed=false。
func (w *Worker) Once(ctx context.Context) (Result, error) {
	now := w.clock()
	job, err := w.Jobs.Claim(ctx, jobs.KindGeneration, now)
	if errors.Is(err, jobs.ErrNoJob) {
		return Result{}, nil
	}
	if err != nil {
		return Result{}, err
	}

	result := Result{Processed: true, RunID: job.BusinessID}
	run, err := w.Runs.LoadRun(ctx, job.ClassID, job.BusinessID)
	if err != nil {
		// 运行不存在：任务无法完成，按永久失败终结。
		_, _ = w.Jobs.Fail(ctx, job, "RUN_NOT_FOUND", true, now)
		result.Status = jobs.StatusFailed
		return result, nil
	}
	if run.Status == "cancelled" {
		_, _ = w.Jobs.Cancel(ctx, job.ID, now)
		result.Status = jobs.StatusCancelled
		return result, nil
	}
	if err := w.Runs.MarkRunning(ctx, job.ClassID, run.ID, now); err != nil {
		return result, err
	}

	version, err := w.Prompts.Get(ctx, prompt.KindGeneration, run.PromptVersion)
	if err != nil {
		// 提示词版本缺失可重试（可能正在预置），不消耗题位预算。
		_, _ = w.Jobs.Fail(ctx, job, "PROMPT_MISSING", false, now)
		return result, nil
	}

	selections, err := decodeSnapshot(run.SourceSnapshotJSON)
	if err != nil {
		_, _ = w.Jobs.Fail(ctx, job, "SCHEMA_INVALID", true, now)
		_ = w.Runs.MarkFailed(ctx, run.ClassID, run.ID, now)
		return result, nil
	}
	sourcePlan, err := sources.Parse(selections)
	if err != nil {
		_, _ = w.Jobs.Fail(ctx, job, "SCHEMA_INVALID", true, now)
		_ = w.Runs.MarkFailed(ctx, run.ClassID, run.ID, now)
		return result, nil
	}
	candidates, err := w.Catalog.Candidates(ctx, job.ClassID, sourcePlan)
	if err != nil {
		code := "SOURCE_EMPTY"
		var validation *sources.ValidationError
		if errors.As(err, &validation) && validation.Code == "NOT_FOUND" {
			code = "SOURCE_INVALID"
		}
		_, _ = w.Jobs.Fail(ctx, job, code, true, now)
		// 来源不可用时运行无法继续，必须终结，否则会永远停在排队态。
		_ = w.Runs.MarkFailed(ctx, run.ClassID, run.ID, now)
		return result, nil
	}

	slots, err := w.Runs.LoadSlots(ctx, job.ClassID, run.ID)
	if err != nil {
		return result, err
	}
	for _, slot := range slots {
		if slot.Status == runner.SlotAccepted || slot.Status == runner.SlotExhausted {
			continue
		}
		if err = w.processSlot(ctx, run, version, candidates, slot, now); err != nil {
			return result, err
		}
	}

	settled, err := w.Outcomes.FinalizeRun(ctx, job.ClassID, run.ID, now)
	if err != nil && !errors.Is(err, runner.ErrRunCancelled) {
		return result, err
	}
	result.Accepted, result.Rejected, result.Status = settled.Accepted, settled.Rejected, settled.RunStatus

	remaining, err := w.Runs.LoadSlots(ctx, job.ClassID, run.ID)
	if err != nil {
		return result, err
	}
	pending := 0
	for _, slot := range remaining {
		if slot.Status != runner.SlotAccepted && slot.Status != runner.SlotExhausted {
			pending++
		}
	}
	result.Pending = pending

	if pending == 0 && settled.RunStatus != "" {
		if err := w.Jobs.Complete(ctx, job, now); err != nil && !errors.Is(err, jobs.ErrLeaseLost) {
			return result, err
		}
	} else {
		// 还有题位没结算：按可重试失败退回队列，预算由题位自己记账。
		_, _ = w.Jobs.Fail(ctx, job, "INCOMPLETE", false, now)
	}
	return result, nil
}

// processSlot 处理单个题位：判定遗留尝试、占用预算、生成、结算。
func (w *Worker) processSlot(ctx context.Context, run plan.Run, version prompt.Version, candidates []sources.Candidate, slot plan.SlotState, now time.Time) error {
	if _, err := w.Attempts.ResolveStale(ctx, run.ClassID, slot.ID, now); err != nil {
		return err
	}
	attempt, err := w.Attempts.Begin(ctx, run.ClassID, slot.ID, now)
	if errors.Is(err, attempts.ErrBudgetExhausted) {
		// 预算已耗尽：显式结算为 exhausted，避免题位永远悬着。
		_, commitErr := w.Outcomes.Commit(ctx, runner.Outcome{
			ClassID: run.ClassID, RunID: run.ID, SlotID: slot.ID,
			Report: failedReport("LOW_QUALITY", "题位生成预算已耗尽"), Status: runner.SlotExhausted,
		}, now)
		if errors.Is(commitErr, runner.ErrSlotSettled) {
			return nil
		}
		return commitErr
	}
	if err != nil {
		return err
	}

	chosen := pickCandidates(candidates, slot.Ordinal)
	minQuoteChars, forcedChunks := parseConstraints(run.ParametersJSON)
	focusPoints := parseFocusPoints(run.ParametersJSON)
	targetFocus := focus.PointForSlot(focusPoints, slot.Ordinal)
	request := generate.Request{
		Version: version, SlotType: slot.Type, Difficulty: slot.Difficulty,
		Explanation: true, Candidates: promptOf(chosen), FocusPoint: targetFocus,
	}
	applyToPrompt(&request, minQuoteChars, forcedChunks)
	candidate, raw, genErr := w.Gen.Slot(ctx, request)
	// 先落库原始输出再判定：崩溃或解析失败时仍可用于审计与回放。
	if raw != "" {
		if recordErr := w.Attempts.RecordOutput(ctx, attempt.ID, raw); recordErr != nil {
			return recordErr
		}
	}
	if genErr != nil {
		return w.reject(ctx, run, slot, attempt, codeOf(genErr), "生成未通过结构校验", now)
	}

	// 确定性结构校验：题型契约、长度、选项、空标记、知识点与证据数量。
	structured := toQuality(candidate)
	structure := quality.CheckStructure(structured, quality.Options{ExplanationRequested: true})
	if structure.Failed() {
		code, reason := firstFailure(structure, quality.CodeSchemaInvalid)
		return w.reject(ctx, run, slot, attempt, code, reason, now)
	}
	// 本次重点约束：候选的知识点必须命中该题位绑定的重点。
	if targetFocus != "" && !focus.Matches(candidate.KnowledgePoints, targetFocus) {
		return w.reject(ctx, run, slot, attempt, CodeFocusPointMissed, "候选未覆盖本次重点："+targetFocus, now)
	}
	// 来源校验：白名单、码点偏移、逐字引用，并派生全局区间。
	sourceReport, evidence := quality.CheckSource(structured, provenance.NewWhitelist(chunksOf(chosen)))
	if sourceReport.Failed() {
		code, reason := firstFailure(sourceReport, quality.CodeSourceInvalid)
		return w.reject(ctx, run, slot, attempt, code, reason, now)
	}
	// 提交时声明的约束在这里复核：引用太短或未落在指定切片都按不合格处理。
	if code, reason, violated := checkEvidenceConstraints(evidence, minQuoteChars, forcedChunks); violated {
		return w.reject(ctx, run, slot, attempt, code, reason, now)
	}

	// 语义评审可关闭（对比实验用），但关闭它不影响结构与来源两层。
	if w.Judge != nil && w.SemanticCheck {
		quotes := make([]string, 0, len(evidence))
		for _, item := range evidence {
			quotes = append(quotes, item.Quote)
		}
		verdict, judgeErr := w.Judge.Review(ctx, structured, quotes, slot.Difficulty)
		if judgeErr != nil {
			return judgeErr
		}
		if verdict.Overall != quality.VerdictPass {
			code, reason := firstFailure(verdict, quality.CodeJudgeInconclusive)
			if verdict.Overall == quality.VerdictInconclusive {
				code, reason = quality.CodeJudgeInconclusive, "语义评审无法判定"
			}
			return w.reject(ctx, run, slot, attempt, code, reason, now)
		}
	}

	outcome := runner.Outcome{
		ClassID: run.ClassID, RunID: run.ID, SlotID: slot.ID, AttemptID: attempt.ID,
		Report: toRunnerReport(sourceReport), Item: itemOf(candidate, evidence), Status: runner.SlotAccepted,
	}
	if _, err = w.Outcomes.Commit(ctx, outcome, now); err != nil {
		if errors.Is(err, runner.ErrSlotSettled) {
			return nil
		}
		return err
	}
	if err = w.Attempts.Finish(ctx, attempt, attempts.StatusSucceeded, "", now); err != nil && !errors.Is(err, attempts.ErrAttemptGone) {
		return err
	}
	return nil
}

// reject 记录失败尝试；预算耗尽时才把题位结算为 exhausted。
func (w *Worker) reject(ctx context.Context, run plan.Run, slot plan.SlotState, attempt attempts.Attempt, code, reason string, now time.Time) error {
	if err := w.Attempts.Finish(ctx, attempt, attempts.StatusFailed, code, now); err != nil && !errors.Is(err, attempts.ErrAttemptGone) {
		return err
	}
	remaining, err := w.Attempts.Remaining(ctx, run.ClassID, slot.ID)
	if err != nil {
		return err
	}
	if remaining > 0 {
		// 还有预算：题位保持 pending，等下一次领取重试。
		return nil
	}
	_, err = w.Outcomes.Commit(ctx, runner.Outcome{
		ClassID: run.ClassID, RunID: run.ID, SlotID: slot.ID, AttemptID: attempt.ID,
		Report: failedReport(code, reason), Status: runner.SlotExhausted,
	}, now)
	if errors.Is(err, runner.ErrSlotSettled) {
		return nil
	}
	return err
}

// decodeSnapshot 把提交时保存的来源快照还原成选材输入。
func decodeSnapshot(raw json.RawMessage) ([]sources.Selection, error) {
	type scope struct {
		Kind  string `json:"kind"`
		Start *int   `json:"start"`
		End   *int   `json:"end"`
	}
	type selection struct {
		HandoutID string `json:"handout_id"`
		Scope     scope  `json:"scope"`
	}
	var decoded []selection
	if err := json.Unmarshal(raw, &decoded); err != nil {
		return nil, err
	}
	out := make([]sources.Selection, 0, len(decoded))
	for _, item := range decoded {
		value := sources.Scope{Kind: item.Scope.Kind}
		if item.Scope.Start != nil {
			value.Start = *item.Scope.Start
		}
		if item.Scope.End != nil {
			value.End = *item.Scope.End
		}
		out = append(out, sources.Selection{HandoutID: item.HandoutID, Scopes: []sources.Scope{value}})
	}
	return out, nil
}

// pickCandidates 按题位序号轮转取最多 3 条候选，保证不同题位看到不同材料。
// 返回原始候选，保留内容哈希与定位，避免落到 question_sources 时丢失可信信息。
func pickCandidates(all []sources.Candidate, ordinal int) []sources.Candidate {
	if len(all) == 0 {
		return nil
	}
	count := len(all)
	limit := 3
	if count < limit {
		limit = count
	}
	out := make([]sources.Candidate, 0, limit)
	for i := 0; i < limit; i++ {
		out = append(out, all[(ordinal+i)%count])
	}
	return out
}

// promptOf 把候选转成提示词材料。
func promptOf(candidates []sources.Candidate) []prompt.Candidate {
	out := make([]prompt.Candidate, 0, len(candidates))
	for _, candidate := range candidates {
		out = append(out, prompt.Candidate{
			ChunkID: candidate.ChunkID, Ordinal: candidate.Ordinal,
			CharStart: candidate.CharStart, CharEnd: candidate.CharEnd, Content: candidate.Content,
		})
	}
	return out
}

// chunksOf 把候选转成来源白名单，保留内容哈希与定位。
func chunksOf(candidates []sources.Candidate) []provenance.Chunk {
	out := make([]provenance.Chunk, 0, len(candidates))
	for _, candidate := range candidates {
		out = append(out, provenance.Chunk{
			ChunkID: candidate.ChunkID, HandoutID: candidate.HandoutID, Ordinal: candidate.Ordinal,
			CharStart: candidate.CharStart, CharEnd: candidate.CharEnd, Content: candidate.Content,
			ContentHash: candidate.ContentHash, Locator: candidate.Locator,
		})
	}
	return out
}

func itemOf(candidate generate.Candidate, evidence []provenance.Evidence) *runner.Item {
	options, _ := json.Marshal(candidate.Options)
	points, _ := json.Marshal(candidate.KnowledgePoints)
	item := &runner.Item{
		Type: candidate.Type, Stem: candidate.Stem,
		OptionsJSON: options, AnswerJSON: candidate.Answer,
		Explanation: candidate.Explanation, Difficulty: candidate.Difficulty,
		KnowledgePoints: points, ContentHash: "item-" + candidate.Difficulty,
	}
	for _, evidenceItem := range evidence {
		item.Sources = append(item.Sources, runner.Source{
			HandoutID: evidenceItem.HandoutID, ChunkID: evidenceItem.ChunkID, Ordinal: evidenceItem.Ordinal,
			Locator: evidenceItem.Locator, CharStart: evidenceItem.CharStart, CharEnd: evidenceItem.CharEnd,
			Quote: evidenceItem.Quote, ContentHash: evidenceItem.ContentHash,
		})
	}
	return item
}

func failedReport(code, reason string) runner.QualityReport {
	return runner.QualityReport{
		Overall: "fail", RuleVersion: structureRuleVersion,
		Checks: []runner.Check{{Code: code, Status: "fail", Reason: reason}},
	}
}

// codeOf 取领域错误里的质量码，取不到时回退成 GENERATION_FAILED。
func codeOf(err error) string {
	var generateError *generate.Error
	if errors.As(err, &generateError) {
		return generateError.Code
	}
	var provenanceError *provenance.Error
	if errors.As(err, &provenanceError) {
		return provenanceError.Code
	}
	return "GENERATION_FAILED"
}

// toQuality 把生成结果转成质量线的候选类型。
func toQuality(candidate generate.Candidate) quality.Candidate {
	options := make([]quality.Option, 0, len(candidate.Options))
	for _, option := range candidate.Options {
		options = append(options, quality.Option{ID: option.ID, Text: option.Text})
	}
	claims := make([]quality.Claim, 0, len(candidate.Evidence))
	for _, item := range candidate.Evidence {
		claims = append(claims, quality.Claim{
			ChunkID: item.ChunkID, QuoteStart: item.QuoteStart, QuoteEnd: item.QuoteEnd, Quote: item.Quote,
		})
	}
	return quality.Candidate{
		Type: candidate.Type, Stem: candidate.Stem, Options: options, Answer: candidate.Answer,
		Explanation: candidate.Explanation, Difficulty: candidate.Difficulty,
		KnowledgePoints: candidate.KnowledgePoints, Evidence: claims,
	}
}

// toRunnerReport 把质量报告转成结算层使用的类型。
func toRunnerReport(report quality.Report) runner.QualityReport {
	checks := make([]runner.Check, 0, len(report.Checks))
	for _, check := range report.Checks {
		checks = append(checks, runner.Check{Code: check.Code, Status: check.Status, Reason: check.Reason})
	}
	return runner.QualityReport{
		Overall: report.Overall, Checks: checks, RuleVersion: report.RuleVersion,
		JudgeVersion: report.JudgeVersion, DuplicateOf: report.DuplicateOf,
	}
}

// firstFailure 取第一条失败检查的码与原因。
func firstFailure(report quality.Report, fallback string) (string, string) {
	for _, check := range report.Checks {
		if check.Status == quality.VerdictFail {
			return check.Code, check.Reason
		}
	}
	return fallback, "质量校验未通过"
}
