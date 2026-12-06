package plan

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

// ErrRunNotFound 表示任务不存在或不属于该班级。
var ErrRunNotFound = errors.New("组卷任务不存在")

// ErrIdempotencyConflict 表示同一幂等键被用于不同请求体。
var ErrIdempotencyConflict = errors.New("幂等键已用于不同请求")

// ErrRunLimit 表示班级未终结的组卷任务已达上限。
var ErrRunLimit = errors.New("班级进行中的组卷任务已达上限")

// 每班最多 2 个未终结（queued/running）的组卷任务。
const MaxActiveRuns = 2

// Store 持久化运行记录与题位计划。所有写入在同一事务内完成，
// 因此不会出现“有任务却没有题位”或反之的中间态。
type Store struct{ db *sql.DB }

func NewStore(db *sql.DB) *Store { return &Store{db: db} }

// CreateInput 是一次组卷任务的创建参数。两份 JSON 由调用方决定内容，
// 本包原样写入，不做任何范围扩展。
type CreateInput struct {
	ClassID            string
	CreatedBy          string
	Title              string
	QuestionCount      int
	ParametersJSON     json.RawMessage
	SourceSnapshotJSON json.RawMessage
	PromptVersion      string
	ModelConfigVersion string
	// Mode 区分正式产出与评测实验；空值按 production 处理。
	Mode  string
	Slots []Slot
}

// Run 是已持久化的任务。
type Run struct {
	ID                 string
	ClassID            string
	CreatedBy          string
	PaperID            string
	Title              string
	Status             string
	Mode               string
	RequestedCount     int
	SettledSlots       int
	AcceptedCount      int
	RejectedAttempts   int
	ParametersJSON     json.RawMessage
	SourceSnapshotJSON json.RawMessage
	PromptVersion      string
	ModelConfigVersion string
	ErrorCode          string
	CreatedAt          time.Time
	StartedAt          sql.NullTime
	FinishedAt         sql.NullTime
	Slots              []Slot
}

func newID() string {
	var buf [16]byte
	if _, err := rand.Read(buf[:]); err != nil {
		panic("crypto/rand unavailable: " + err.Error())
	}
	return hex.EncodeToString(buf[:])
}

// checkPlan 确认题位序号连续、数量与题量一致，且题型/难度都在固定枚举内。
func checkPlan(slots []Slot, questionCount int) error {
	if len(slots) != questionCount {
		return invalid("question_count", fmt.Sprintf("题位数量 %d 与题量 %d 不一致", len(slots), questionCount))
	}
	for index, slot := range slots {
		if slot.Ordinal != index {
			return invalid("question_count", "题位序号必须从 0 连续递增")
		}
		if !contains(typeOrder, slot.Type) {
			return invalid("type_counts", "未知题型 "+slot.Type)
		}
		if !contains(difficultyOrder, slot.Difficulty) {
			return invalid("difficulty_counts", "未知难度 "+slot.Difficulty)
		}
	}
	return nil
}

// CreateRun 在单一事务内创建题卷、运行记录与全部题位。
func (s *Store) CreateRun(ctx context.Context, in CreateInput) (Run, error) {
	if err := checkPlan(in.Slots, in.QuestionCount); err != nil {
		return Run{}, err
	}
	if !json.Valid(in.ParametersJSON) || !json.Valid(in.SourceSnapshotJSON) {
		return Run{}, invalid("sources", "参数快照不是合法 JSON")
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Run{}, err
	}
	defer tx.Rollback()

	paperID, runID := newID(), newID()
	if _, err = tx.ExecContext(ctx, `INSERT INTO question_papers(id,class_id,title,status,version,requested_count)
		VALUES(?,?,?,?,?,?)`, paperID, in.ClassID, in.Title, "draft", 1, in.QuestionCount); err != nil {
		return Run{}, err
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO generation_runs(
		id,class_id,created_by,paper_id,mode,status,parameters_json,source_snapshot_json,
		prompt_version,model_config_version,requested_count)
		VALUES(?,?,?,?,?,?,?,?,?,?,?)`,
		runID, in.ClassID, in.CreatedBy, paperID, submitMode(in.Mode), "queued",
		string(in.ParametersJSON), string(in.SourceSnapshotJSON),
		in.PromptVersion, in.ModelConfigVersion, in.QuestionCount); err != nil {
		return Run{}, err
	}
	for _, slot := range in.Slots {
		if _, err = tx.ExecContext(ctx, `INSERT INTO generation_slots(id,class_id,run_id,ordinal,type,difficulty,status)
			VALUES(?,?,?,?,?,?,?)`, newID(), in.ClassID, runID, slot.Ordinal, slot.Type, slot.Difficulty, "pending"); err != nil {
			return Run{}, err
		}
	}
	if err = tx.Commit(); err != nil {
		return Run{}, err
	}
	return Run{
		ID: runID, ClassID: in.ClassID, CreatedBy: in.CreatedBy, PaperID: paperID,
		Title: in.Title, Status: "queued", RequestedCount: in.QuestionCount,
		ParametersJSON: in.ParametersJSON, SourceSnapshotJSON: in.SourceSnapshotJSON,
		PromptVersion: in.PromptVersion, ModelConfigVersion: in.ModelConfigVersion,
		Slots: in.Slots,
	}, nil
}

// RunSummary 是任务列表项。
type RunSummary struct {
	ID               string
	Title            string
	PaperID          string
	Status           string
	RequestedCount   int
	SettledSlots     int
	AcceptedCount    int
	RejectedAttempts int
	CreatedAt        time.Time
}

// Cursor 是稳定分页游标：按 (created_at, id) 降序，两者都参与比较。
type Cursor struct {
	CreatedAt time.Time
	ID        string
}

// RunPage 是一页任务。
type RunPage struct {
	Items []RunSummary
	Next  *Cursor
}

// ListRuns 按 created_at DESC,id DESC 稳定分页。status 为空表示不过滤。
// 多取一条用于判断是否还有下一页，避免用总数掩盖并发写入。
func (s *Store) ListRuns(ctx context.Context, classID, status string, limit int, cursor *Cursor) (RunPage, error) {
	if limit < 1 || limit > 100 {
		return RunPage{}, invalid("limit", "页大小须为 1–100")
	}
	if status != "" && !ValidRunStatus(status) {
		return RunPage{}, invalid("status", "未知的任务状态")
	}
	query := `SELECT r.id,COALESCE(p.title,''),COALESCE(r.paper_id,''),r.status,r.requested_count,
			r.settled_slots,r.accepted_count,r.rejected_attempts,r.created_at
		FROM generation_runs r
		LEFT JOIN question_papers p ON p.id=r.paper_id AND p.class_id=r.class_id
		WHERE r.class_id=? AND r.mode<>'evaluation'`
	args := []any{classID}
	if status != "" {
		query += ` AND r.status=?`
		args = append(args, status)
	}
	if cursor != nil {
		query += ` AND (r.created_at<? OR (r.created_at=? AND r.id<?))`
		args = append(args, cursor.CreatedAt, cursor.CreatedAt, cursor.ID)
	}
	query += ` ORDER BY r.created_at DESC,r.id DESC LIMIT ?`
	args = append(args, limit+1)

	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return RunPage{}, err
	}
	defer rows.Close()
	items := []RunSummary{}
	for rows.Next() {
		var item RunSummary
		if err = rows.Scan(&item.ID, &item.Title, &item.PaperID, &item.Status, &item.RequestedCount,
			&item.SettledSlots, &item.AcceptedCount, &item.RejectedAttempts, &item.CreatedAt); err != nil {
			return RunPage{}, err
		}
		items = append(items, item)
	}
	if err = rows.Err(); err != nil {
		return RunPage{}, err
	}
	page := RunPage{Items: items}
	if len(items) > limit {
		page.Items = items[:limit]
		last := page.Items[len(page.Items)-1]
		page.Next = &Cursor{CreatedAt: last.CreatedAt, ID: last.ID}
	}
	return page, nil
}

// SubmitInput 是一次提交的参数。RequestHash 由调用方按规范化 JSON 计算。
type SubmitInput struct {
	ClassID            string
	ActorID            string
	IdempotencyKey     string
	RequestHash        string
	Title              string
	QuestionCount      int
	ParametersJSON     json.RawMessage
	SourceSnapshotJSON json.RawMessage
	PromptVersion      string
	ModelConfigVersion string
	// Operation 区分普通提交与整卷重生成；空值按 submit_run 处理。
	Operation string
	// Mode 区分正式产出与评测实验；空值按 production 处理。
	Mode  string
	Slots []Slot
}

// submitMode 归一化运行模式，避免评测数据被当成正式产出。
func submitMode(mode string) string {
	if mode == "evaluation" {
		return "evaluation"
	}
	return "production"
}

// SubmitResult 是提交结果；Replayed 表示命中已有幂等记录。
type SubmitResult struct {
	RunID    string
	PaperID  string
	Status   string
	Replayed bool
}

// Submit 在一个事务内完成幂等判定、班级限流与任务落库。
// 先锁班级行，使同一班级的并发提交串行化，限流计数与幂等插入因此可靠。
func (s *Store) Submit(ctx context.Context, in SubmitInput) (SubmitResult, error) {
	if err := checkPlan(in.Slots, in.QuestionCount); err != nil {
		return SubmitResult{}, err
	}
	if !json.Valid(in.ParametersJSON) || !json.Valid(in.SourceSnapshotJSON) {
		return SubmitResult{}, invalid("sources", "参数快照不是合法 JSON")
	}
	if in.IdempotencyKey == "" || len(in.IdempotencyKey) > 128 {
		return SubmitResult{}, invalid("Idempotency-Key", "幂等键须为 1–128 个字符")
	}
	operation := in.Operation
	if operation == "" {
		operation = "submit_run"
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return SubmitResult{}, err
	}
	defer tx.Rollback()

	// 1. 锁班级，串行化同班提交。
	var exists int
	if err = tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM classrooms WHERE id=? FOR UPDATE`, in.ClassID).Scan(&exists); err != nil {
		return SubmitResult{}, err
	}
	if exists == 0 {
		return SubmitResult{}, ErrRunNotFound
	}

	// 2. 幂等判定：命中且请求哈希一致时重放原结果，不一致即冲突。
	var recordedHash string
	var resultJSON []byte
	err = tx.QueryRowContext(ctx, `SELECT request_hash,COALESCE(result_json,'null')
		FROM request_idempotency WHERE class_id=? AND actor_id=? AND operation=? AND idempotency_key=?`,
		in.ClassID, in.ActorID, operation, in.IdempotencyKey).Scan(&recordedHash, &resultJSON)
	switch {
	case err == nil:
		if recordedHash != in.RequestHash {
			return SubmitResult{}, ErrIdempotencyConflict
		}
		var stored SubmitResult
		if err = json.Unmarshal(resultJSON, &stored); err != nil {
			return SubmitResult{}, err
		}
		stored.Replayed = true
		return stored, nil
	case !errors.Is(err, sql.ErrNoRows):
		return SubmitResult{}, err
	}

	// 3. 班级限流：未终结任务达上限即拒绝。
	var active int
	if err = tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM generation_runs
		WHERE class_id=? AND status IN ('queued','running')`, in.ClassID).Scan(&active); err != nil {
		return SubmitResult{}, err
	}
	if active >= MaxActiveRuns {
		return SubmitResult{}, ErrRunLimit
	}

	// 4. 原子创建题卷、运行记录、题位与任务。
	paperID, runID, jobID := newID(), newID(), newID()
	if _, err = tx.ExecContext(ctx, `INSERT INTO question_papers(id,class_id,title,status,version,requested_count)
		VALUES(?,?,?,?,?,?)`, paperID, in.ClassID, in.Title, "draft", 1, in.QuestionCount); err != nil {
		return SubmitResult{}, err
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO generation_runs(
		id,class_id,created_by,paper_id,mode,status,parameters_json,source_snapshot_json,
		prompt_version,model_config_version,requested_count)
		VALUES(?,?,?,?,?,?,?,?,?,?,?)`,
		runID, in.ClassID, in.ActorID, paperID, submitMode(in.Mode), "queued",
		string(in.ParametersJSON), string(in.SourceSnapshotJSON),
		in.PromptVersion, in.ModelConfigVersion, in.QuestionCount); err != nil {
		return SubmitResult{}, err
	}
	for _, slot := range in.Slots {
		if _, err = tx.ExecContext(ctx, `INSERT INTO generation_slots(id,class_id,run_id,ordinal,type,difficulty,status)
			VALUES(?,?,?,?,?,?,?)`, newID(), in.ClassID, runID, slot.Ordinal, slot.Type, slot.Difficulty, "pending"); err != nil {
			return SubmitResult{}, err
		}
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO quiz_jobs(id,class_id,kind,business_id,status)
		VALUES(?,?,?,?,?)`, jobID, in.ClassID, "generation", runID, "queued"); err != nil {
		return SubmitResult{}, err
	}

	result := SubmitResult{RunID: runID, PaperID: paperID, Status: "queued"}
	encoded, err := json.Marshal(result)
	if err != nil {
		return SubmitResult{}, err
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO request_idempotency(
		class_id,actor_id,operation,idempotency_key,request_hash,status_code,result_json,business_id)
		VALUES(?,?,?,?,?,202,?,?)`,
		in.ClassID, in.ActorID, operation, in.IdempotencyKey, in.RequestHash, string(encoded), runID); err != nil {
		return SubmitResult{}, err
	}
	if err = tx.Commit(); err != nil {
		return SubmitResult{}, err
	}
	return result, nil
}

// SlotState 是题位的当前状态，供 worker 编排使用。
type SlotState struct {
	ID         string
	Ordinal    int
	Type       string
	Difficulty string
	Status     string
	Attempts   int
}

// LoadSlots 读取运行下的全部题位，按序号升序。
func (s *Store) LoadSlots(ctx context.Context, classID, runID string) ([]SlotState, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id,ordinal,type,difficulty,status,attempts
		FROM generation_slots WHERE class_id=? AND run_id=? ORDER BY ordinal`, classID, runID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []SlotState{}
	for rows.Next() {
		var slot SlotState
		if err = rows.Scan(&slot.ID, &slot.Ordinal, &slot.Type, &slot.Difficulty, &slot.Status, &slot.Attempts); err != nil {
			return nil, err
		}
		out = append(out, slot)
	}
	return out, rows.Err()
}

// MarkFailed 终止一个无法继续的运行（来源不可用、提示词缺失等），避免它永远停在排队态。
func (s *Store) MarkFailed(ctx context.Context, classID, runID string, now time.Time) error {
	_, err := s.db.ExecContext(ctx, `UPDATE generation_runs SET status='failed',finished_at=?
		WHERE id=? AND class_id=? AND status IN ('queued','running')`, now, runID, classID)
	return err
}

// MarkRunning 把排队的运行置为 running；已经是 running 时不改变。
func (s *Store) MarkRunning(ctx context.Context, classID, runID string, now time.Time) error {
	_, err := s.db.ExecContext(ctx, `UPDATE generation_runs SET status='running',started_at=COALESCE(started_at,?)
		WHERE id=? AND class_id=? AND status='queued'`, now, runID, classID)
	return err
}

// LoadRun 读取任务及其题位，按序号升序。跨班或不存在的任务返回 ErrRunNotFound。
func (s *Store) LoadRun(ctx context.Context, classID, runID string) (Run, error) {
	var run Run
	err := s.db.QueryRowContext(ctx, `SELECT r.id,r.class_id,r.created_by,COALESCE(r.paper_id,''),COALESCE(p.title,''),
			r.status,r.mode,r.requested_count,r.settled_slots,r.accepted_count,r.rejected_attempts,
			r.parameters_json,r.source_snapshot_json,r.prompt_version,r.model_config_version,
			r.error_code,r.created_at,r.started_at,r.finished_at
		FROM generation_runs r
		LEFT JOIN question_papers p ON p.id=r.paper_id AND p.class_id=r.class_id
		WHERE r.id=? AND r.class_id=?`, runID, classID).
		Scan(&run.ID, &run.ClassID, &run.CreatedBy, &run.PaperID, &run.Title, &run.Status, &run.Mode,
			&run.RequestedCount, &run.SettledSlots, &run.AcceptedCount, &run.RejectedAttempts,
			&run.ParametersJSON, &run.SourceSnapshotJSON, &run.PromptVersion, &run.ModelConfigVersion,
			&run.ErrorCode, &run.CreatedAt, &run.StartedAt, &run.FinishedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return Run{}, ErrRunNotFound
	}
	if err != nil {
		return Run{}, err
	}
	rows, err := s.db.QueryContext(ctx, `SELECT ordinal,type,difficulty FROM generation_slots
		WHERE run_id=? AND class_id=? ORDER BY ordinal`, runID, classID)
	if err != nil {
		return Run{}, err
	}
	defer rows.Close()
	run.Slots = []Slot{}
	for rows.Next() {
		var slot Slot
		if err = rows.Scan(&slot.Ordinal, &slot.Type, &slot.Difficulty); err != nil {
			return Run{}, err
		}
		run.Slots = append(run.Slots, slot)
	}
	return run, rows.Err()
}
