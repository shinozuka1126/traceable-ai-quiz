// Package attempts 管理题位的生成预算。
//
// 约束（design.md D3）：每个题位最多 3 次生成；attempt 序号必须在发起网关请求
// **之前**持久化；崩溃时那次调用记为 unknown，同样占预算；任务被重新领取不重置预算。
package attempts

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"time"
)

// MaxAttemptsPerSlot 是每个题位的生成上限。
const MaxAttemptsPerSlot = 3

// 尝试状态。
const (
	StatusStarted   = "started"
	StatusSucceeded = "succeeded"
	StatusFailed    = "failed"
	StatusUnknown   = "unknown"
)

var (
	// ErrBudgetExhausted 表示题位已用完 3 次生成预算。
	ErrBudgetExhausted = errors.New("题位生成预算已耗尽")
	// ErrSlotNotFound 表示题位不存在或不属于该班级。
	ErrSlotNotFound = errors.New("题位不存在")
	// ErrAttemptGone 表示尝试记录不在 started 状态（已被判定为 unknown 或已完成）。
	ErrAttemptGone = errors.New("尝试记录不再是进行中")
)

// Attempt 是一次已持久化的生成尝试。
type Attempt struct {
	ID        string
	ClassID   string
	SlotID    string
	Number    int
	Status    string
	StartedAt time.Time
}

// Store 读写 generation_slots 与 generation_attempts。
type Store struct{ db *sql.DB }

func NewStore(db *sql.DB) *Store { return &Store{db: db} }

// Begin 为一次生成占用预算：锁题位行、递增 attempts、写入 started 尝试。
// 预算耗尽时返回 ErrBudgetExhausted，且不写任何记录。
func (s *Store) Begin(ctx context.Context, classID, slotID string, now time.Time) (Attempt, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Attempt{}, err
	}
	defer tx.Rollback()

	var used int
	err = tx.QueryRowContext(ctx, `SELECT attempts FROM generation_slots
		WHERE id=? AND class_id=? FOR UPDATE`, slotID, classID).Scan(&used)
	if errors.Is(err, sql.ErrNoRows) {
		return Attempt{}, ErrSlotNotFound
	}
	if err != nil {
		return Attempt{}, err
	}
	if used >= MaxAttemptsPerSlot {
		return Attempt{}, ErrBudgetExhausted
	}

	number := used + 1
	if _, err = tx.ExecContext(ctx, `UPDATE generation_slots SET attempts=? WHERE id=?`, number, slotID); err != nil {
		return Attempt{}, err
	}
	attempt := Attempt{ID: newID(), ClassID: classID, SlotID: slotID, Number: number, Status: StatusStarted, StartedAt: now}
	if _, err = tx.ExecContext(ctx, `INSERT INTO generation_attempts(id,class_id,slot_id,attempt_no,status,started_at)
		VALUES(?,?,?,?,?,?)`, attempt.ID, classID, slotID, number, StatusStarted, now); err != nil {
		return Attempt{}, err
	}
	if err = tx.Commit(); err != nil {
		return Attempt{}, err
	}
	return attempt, nil
}

// Finish 把一次进行中的尝试改为终态。只有 started 可以结束，重复结束返回 ErrAttemptGone。
func (s *Store) Finish(ctx context.Context, attempt Attempt, status, code string, now time.Time) error {
	if status != StatusSucceeded && status != StatusFailed && status != StatusUnknown {
		return fmt.Errorf("非法的尝试终态 %q", status)
	}
	var reason any
	if code != "" {
		reason = `["` + code + `"]`
	}
	result, err := s.db.ExecContext(ctx, `UPDATE generation_attempts
		SET status=?,reason_codes_json=?,finished_at=? WHERE id=? AND status='started'`,
		status, reason, now, attempt.ID)
	if err != nil {
		return err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected != 1 {
		return ErrAttemptGone
	}
	return nil
}

// ResolveStale 把题位下仍处于 started 的尝试标记为 unknown。
// worker 崩溃后重新领取时必须先调用，使那次调用同样占用预算。
func (s *Store) ResolveStale(ctx context.Context, classID, slotID string, now time.Time) (int, error) {
	result, err := s.db.ExecContext(ctx, `UPDATE generation_attempts SET status='unknown',finished_at=?
		WHERE class_id=? AND slot_id=? AND status='started'`, now, classID, slotID)
	if err != nil {
		return 0, err
	}
	affected, err := result.RowsAffected()
	return int(affected), err
}

// Remaining 返回题位剩余预算。
func (s *Store) Remaining(ctx context.Context, classID, slotID string) (int, error) {
	var used int
	err := s.db.QueryRowContext(ctx, `SELECT attempts FROM generation_slots WHERE id=? AND class_id=?`, slotID, classID).Scan(&used)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, ErrSlotNotFound
	}
	if err != nil {
		return 0, err
	}
	return MaxAttemptsPerSlot - used, nil
}

// List 返回题位的全部尝试，按序号升序，供质量线与诊断使用。
func (s *Store) List(ctx context.Context, classID, slotID string) ([]Attempt, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id,class_id,slot_id,attempt_no,status,started_at
		FROM generation_attempts WHERE class_id=? AND slot_id=? ORDER BY attempt_no`, classID, slotID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Attempt{}
	for rows.Next() {
		var attempt Attempt
		if err = rows.Scan(&attempt.ID, &attempt.ClassID, &attempt.SlotID, &attempt.Number, &attempt.Status, &attempt.StartedAt); err != nil {
			return nil, err
		}
		out = append(out, attempt)
	}
	return out, rows.Err()
}

// AuditSummary 是不含正文的尝试摘要，供审计与诊断查询。
type AuditSummary struct {
	ID          string
	ClassID     string
	SlotID      string
	Number      int
	Status      string
	ReasonCodes string
	OutputHash  string
	HasOutput   bool
	StartedAt   time.Time
	FinishedAt  sql.NullTime
}

// RecordOutput 把模型原始输出写到受限字段，并记录 SHA-256。
// 原始输出不进入普通日志，保留期由 PurgeRestricted 控制。
func (s *Store) RecordOutput(ctx context.Context, attemptID, raw string) error {
	sum := sha256.Sum256([]byte(raw))
	_, err := s.db.ExecContext(ctx, `UPDATE generation_attempts SET restricted_output=?,output_hash=?
		WHERE id=?`, raw, hex.EncodeToString(sum[:]), attemptID)
	return err
}

// PurgeRestricted 清理超过保留期的原始输出，只清正文，保留状态、原因与哈希。
// 返回受影响的记录数。
func (s *Store) PurgeRestricted(ctx context.Context, now time.Time, retention time.Duration) (int, error) {
	cutoff := now.Add(-retention)
	result, err := s.db.ExecContext(ctx, `UPDATE generation_attempts SET restricted_output=NULL
		WHERE restricted_output IS NOT NULL AND started_at < ?`, cutoff)
	if err != nil {
		return 0, err
	}
	affected, err := result.RowsAffected()
	return int(affected), err
}

// Summary 返回不含正文的尝试摘要，用于审计查询。
func (s *Store) Summary(ctx context.Context, attemptID string) (AuditSummary, error) {
	var summary AuditSummary
	var reason sql.NullString
	var restricted sql.NullString
	err := s.db.QueryRowContext(ctx, `SELECT id,class_id,slot_id,attempt_no,status,reason_codes_json,
		output_hash,restricted_output,started_at,finished_at FROM generation_attempts WHERE id=?`, attemptID).
		Scan(&summary.ID, &summary.ClassID, &summary.SlotID, &summary.Number, &summary.Status,
			&reason, &summary.OutputHash, &restricted, &summary.StartedAt, &summary.FinishedAt)
	if err != nil {
		return AuditSummary{}, err
	}
	if reason.Valid {
		summary.ReasonCodes = reason.String
	}
	summary.HasOutput = restricted.Valid && restricted.String != ""
	return summary, nil
}

func newID() string {
	var buf [16]byte
	if _, err := rand.Read(buf[:]); err != nil {
		panic("crypto/rand unavailable: " + err.Error())
	}
	return hex.EncodeToString(buf[:])
}
