// Package evalbaseline 冻结评测基线。
//
// 约束（evaluation.md）：基线是追加式版本，冻结后不可改写；重新冻结产生新版本，
// 绝不静默覆盖当前运行；冻结必须记录审批人与来源运行，且标注必须足额。
package evalbaseline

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

var (
	// ErrNotEnoughAnnotations 表示标注不足，不能冻结基线。
	ErrNotEnoughAnnotations = errors.New("标注不足，不能冻结基线")
	// ErrNoRun 表示来源运行不存在或不属于该班级。
	ErrNoRun = errors.New("来源运行不存在")
	// ErrApprovalRequired 表示缺少审批记录。
	ErrApprovalRequired = errors.New("冻结基线需要审批记录")
)

// Approval 是一条审批记录。
type Approval struct {
	ActorID    string    `json:"actor_id"`
	ApprovedAt time.Time `json:"approved_at"`
	Note       string    `json:"note,omitempty"`
}

// FreezeInput 是一次冻结请求。
type FreezeInput struct {
	ClassID         string
	SourceEvalRunID string
	DatasetHash     string
	Thresholds      json.RawMessage
	AnnotationsDone int
	AnnotationsNeed int
	Approvals       []Approval
}

// Baseline 是一个已冻结的基线版本。
type Baseline struct {
	ID              string          `json:"id"`
	Version         int             `json:"version"`
	SourceEvalRunID string          `json:"source_eval_run_id"`
	DatasetHash     string          `json:"dataset_hash"`
	Thresholds      json.RawMessage `json:"thresholds"`
	Approvals       []Approval      `json:"approvals"`
	CreatedAt       time.Time       `json:"created_at"`
}

// Store 读写 eval_baselines。
type Store struct{ db *sql.DB }

func NewStore(db *sql.DB) *Store { return &Store{db: db} }

// Freeze 在标注足额且审批齐全时新建一个基线版本。旧版本保持不变。
func (s *Store) Freeze(ctx context.Context, input FreezeInput) (Baseline, error) {
	if input.AnnotationsNeed <= 0 || input.AnnotationsDone < input.AnnotationsNeed {
		return Baseline{}, fmt.Errorf("%w：已标注 %d 条，要求 %d 条",
			ErrNotEnoughAnnotations, input.AnnotationsDone, input.AnnotationsNeed)
	}
	if len(input.Approvals) == 0 {
		return Baseline{}, ErrApprovalRequired
	}
	if len(input.Thresholds) == 0 {
		return Baseline{}, fmt.Errorf("缺少阈值定义")
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Baseline{}, err
	}
	defer tx.Rollback()

	var exists string
	err = tx.QueryRowContext(ctx, `SELECT id FROM eval_runs WHERE id=? AND class_id=?`, input.SourceEvalRunID, input.ClassID).Scan(&exists)
	if errors.Is(err, sql.ErrNoRows) {
		return Baseline{}, ErrNoRun
	}
	if err != nil {
		return Baseline{}, err
	}

	// 版本号在事务内取最大值 +1，并由 (class_id, version) 唯一键兜底。
	var next int
	if err = tx.QueryRowContext(ctx, `SELECT COALESCE(MAX(version),0)+1 FROM eval_baselines WHERE class_id=? FOR UPDATE`, input.ClassID).Scan(&next); err != nil {
		return Baseline{}, err
	}
	encoded, err := json.Marshal(input.Approvals)
	if err != nil {
		return Baseline{}, err
	}
	baseline := Baseline{
		ID: newID(), Version: next, SourceEvalRunID: input.SourceEvalRunID,
		DatasetHash: input.DatasetHash, Thresholds: input.Thresholds, Approvals: input.Approvals,
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO eval_baselines(
		id,class_id,source_eval_run_id,version,dataset_hash,thresholds_json,approvals_json)
		VALUES(?,?,?,?,?,?,?)`,
		baseline.ID, input.ClassID, input.SourceEvalRunID, next, input.DatasetHash,
		string(input.Thresholds), string(encoded)); err != nil {
		return Baseline{}, err
	}
	if err = tx.Commit(); err != nil {
		return Baseline{}, err
	}
	return baseline, nil
}

// Current 返回某班级的最新基线版本；没有基线时返回 ErrNoBaseline。
func (s *Store) Current(ctx context.Context, classID string) (Baseline, error) {
	var baseline Baseline
	var thresholds, approvals []byte
	err := s.db.QueryRowContext(ctx, `SELECT id,version,source_eval_run_id,dataset_hash,thresholds_json,approvals_json,created_at
		FROM eval_baselines WHERE class_id=? ORDER BY version DESC LIMIT 1`, classID).
		Scan(&baseline.ID, &baseline.Version, &baseline.SourceEvalRunID, &baseline.DatasetHash,
			&thresholds, &approvals, &baseline.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return Baseline{}, ErrNoBaseline
	}
	if err != nil {
		return Baseline{}, err
	}
	baseline.Thresholds = thresholds
	if err := json.Unmarshal(approvals, &baseline.Approvals); err != nil {
		return Baseline{}, err
	}
	return baseline, nil
}

// ErrNoBaseline 表示该班级还没有冻结过基线。
var ErrNoBaseline = errors.New("尚未冻结基线")

func newID() string {
	var buf [16]byte
	if _, err := rand.Read(buf[:]); err != nil {
		panic("crypto/rand unavailable: " + err.Error())
	}
	return hex.EncodeToString(buf[:])
}
