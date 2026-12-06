// Package evalcampaign 负责创建并执行评测运行：读取数据集用例、逐例驱动生成、
// 落库每条结果，并支持冻结基线。
//
// 边界：本包不做检索类（问答）用例的执行——那需要知识库检索与问答网关，
// 属于基础平台。问答用例会被标记为 invalid 并写明原因，绝不计入指标分母。
package evalcampaign

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

// 领域错误。
var (
	ErrDatasetNotFound = errors.New("评测集不存在或版本不匹配")
	ErrRunNotFound     = errors.New("评测运行不存在")
	ErrRunNotCompleted = errors.New("评测运行尚未完成")
	ErrNoMetrics       = errors.New("评测运行没有可用指标")
)

// Dataset 是评测集的一条版本记录。
type Dataset struct {
	ID           string
	Version      int
	Split        string
	Rubric       string
	ManifestHash string
}

// Case 是一条评测用例。
type Case struct {
	ID           string
	TaskKind     string
	InputJSON    json.RawMessage
	ExpectedJSON json.RawMessage
}

// Run 是评测运行的快照。
type Run struct {
	ID         string
	ClassID    string
	DatasetID  string
	Status     string
	GateStatus sql.NullString
	BaselineID sql.NullString
	Metrics    json.RawMessage
	Config     json.RawMessage
	CreatedAt  time.Time
	FinishedAt sql.NullTime
}

// Result 是一条评测结果，附带用例输入，供标注者看到题目上下文。
type Result struct {
	ID           string
	CaseID       string
	RepeatNo     int
	OutputRef    string
	MetricsJSON  json.RawMessage
	Status       string
	TaskKind     string
	InputJSON    json.RawMessage
	ExpectedJSON json.RawMessage
}

// Store 是评测活动的关系库访问层。
type Store struct{ DB *sql.DB }

// NewStore 构造存储层。
func NewStore(db *sql.DB) *Store { return &Store{DB: db} }

// LoadDataset 读取指定版本的数据集。
func (s *Store) LoadDataset(ctx context.Context, classID, datasetID string, version int) (Dataset, error) {
	var item Dataset
	err := s.DB.QueryRowContext(ctx, `SELECT id,version,split,rubric_version,manifest_hash
		FROM eval_datasets WHERE class_id=? AND id=? AND version=?`, classID, datasetID, version).
		Scan(&item.ID, &item.Version, &item.Split, &item.Rubric, &item.ManifestHash)
	if errors.Is(err, sql.ErrNoRows) {
		return Dataset{}, ErrDatasetNotFound
	}
	return item, err
}

// LoadCases 读取数据集全部用例，按 ID 排序保证可复现。
func (s *Store) LoadCases(ctx context.Context, classID, datasetID string) ([]Case, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT id,task_kind,input_json,expected_json
		FROM eval_cases WHERE class_id=? AND dataset_id=? ORDER BY id`, classID, datasetID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Case{}
	for rows.Next() {
		var item Case
		if err = rows.Scan(&item.ID, &item.TaskKind, &item.InputJSON, &item.ExpectedJSON); err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

// CreateRun 写入 queued 状态的评测运行。
func (s *Store) CreateRun(ctx context.Context, classID, datasetID string, config json.RawMessage) (Run, error) {
	sum := sha256.Sum256(config)
	id, err := newID()
	if err != nil {
		return Run{}, err
	}
	_, err = s.DB.ExecContext(ctx, `INSERT INTO eval_runs(id,class_id,dataset_id,config_json,config_hash,status)
		VALUES(?,?,?,?,?,'queued')`, id, classID, datasetID, config, hex.EncodeToString(sum[:]))
	if err != nil {
		return Run{}, err
	}
	return Run{ID: id, ClassID: classID, DatasetID: datasetID, Status: "queued", Config: config}, nil
}

// StartRun 把运行置为 running；只有 queued 能进入 running。
func (s *Store) StartRun(ctx context.Context, classID, runID string) error {
	tag, err := s.DB.ExecContext(ctx, `UPDATE eval_runs SET status='running',started_at=NOW(6)
		WHERE id=? AND class_id=? AND status='queued'`, runID, classID)
	if err != nil {
		return err
	}
	affected, _ := tag.RowsAffected()
	if affected == 0 {
		return ErrRunNotFound
	}
	return nil
}

// SaveResult 幂等写入一条结果：同一 (run,case,repeat) 只保留一行。
func (s *Store) SaveResult(ctx context.Context, classID, runID string, item Result) error {
	id, err := newID()
	if err != nil {
		return err
	}
	if item.ID != "" {
		id = item.ID
	}
	metrics := item.MetricsJSON
	if len(metrics) == 0 {
		metrics = json.RawMessage(`{}`)
	}
	_, err = s.DB.ExecContext(ctx, `INSERT INTO eval_results(id,class_id,eval_run_id,case_id,repeat_no,output_ref,metrics_json,status)
		VALUES(?,?,?,?,?,?,?,?)
		ON DUPLICATE KEY UPDATE output_ref=VALUES(output_ref),metrics_json=VALUES(metrics_json),status=VALUES(status)`,
		id, classID, runID, item.CaseID, item.RepeatNo, item.OutputRef, []byte(metrics), item.Status)
	return err
}

// FinishRun 写入终态、指标与门禁状态。
func (s *Store) FinishRun(ctx context.Context, classID, runID, status string, metrics, report json.RawMessage, gate string) error {
	var gateValue any
	if gate != "" {
		gateValue = gate
	}
	_, err := s.DB.ExecContext(ctx, `UPDATE eval_runs
		SET status=?,metrics_json=?,report_json=?,gate_status=?,finished_at=NOW(6)
		WHERE id=? AND class_id=?`, status, []byte(metrics), []byte(report), gateValue, runID, classID)
	return err
}

// LoadRun 读取运行快照。
func (s *Store) LoadRun(ctx context.Context, classID, runID string) (Run, error) {
	var item Run
	err := s.DB.QueryRowContext(ctx, `SELECT id,class_id,dataset_id,status,gate_status,baseline_id,metrics_json,config_json,created_at,finished_at
		FROM eval_runs WHERE id=? AND class_id=?`, runID, classID).
		Scan(&item.ID, &item.ClassID, &item.DatasetID, &item.Status, &item.GateStatus, &item.BaselineID,
			&item.Metrics, &item.Config, &item.CreatedAt, &item.FinishedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return Run{}, ErrRunNotFound
	}
	return item, err
}

// ListResults 返回一次运行的全部结果，并带上用例输入供标注使用。
func (s *Store) ListResults(ctx context.Context, classID, runID string) ([]Result, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT r.id,r.case_id,r.repeat_no,r.output_ref,r.metrics_json,r.status,
		c.task_kind,c.input_json,c.expected_json
		FROM eval_results r
		JOIN eval_cases c ON c.id=r.case_id AND c.class_id=r.class_id
		WHERE r.class_id=? AND r.eval_run_id=? ORDER BY r.case_id,r.repeat_no`, classID, runID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Result{}
	for rows.Next() {
		var item Result
		if err = rows.Scan(&item.ID, &item.CaseID, &item.RepeatNo, &item.OutputRef, &item.MetricsJSON,
			&item.Status, &item.TaskKind, &item.InputJSON, &item.ExpectedJSON); err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

// FreezeBaseline 在同一事务内校验运行、写入基线版本并回填运行的 baseline_id 与门禁状态。
func (s *Store) FreezeBaseline(ctx context.Context, classID, runID string, thresholds json.RawMessage, gate string, approvals json.RawMessage) (string, int, error) {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return "", 0, err
	}
	defer tx.Rollback()

	var status, datasetID string
	var metrics sql.NullString
	err = tx.QueryRowContext(ctx, `SELECT status,dataset_id,metrics_json FROM eval_runs
		WHERE id=? AND class_id=? FOR UPDATE`, runID, classID).Scan(&status, &datasetID, &metrics)
	if errors.Is(err, sql.ErrNoRows) {
		return "", 0, ErrRunNotFound
	}
	if err != nil {
		return "", 0, err
	}
	if status != "completed" {
		return "", 0, ErrRunNotCompleted
	}
	if !metrics.Valid {
		return "", 0, ErrNoMetrics
	}

	var manifestHash string
	if err = tx.QueryRowContext(ctx, `SELECT manifest_hash FROM eval_datasets
		WHERE class_id=? AND id=? ORDER BY version DESC LIMIT 1`, classID, datasetID).Scan(&manifestHash); err != nil {
		return "", 0, err
	}
	var version int
	if err = tx.QueryRowContext(ctx, `SELECT COALESCE(MAX(version),0)+1 FROM eval_baselines WHERE class_id=?`,
		classID).Scan(&version); err != nil {
		return "", 0, err
	}
	id, err := newID()
	if err != nil {
		return "", 0, err
	}
	if approvals == nil {
		approvals = json.RawMessage(`[]`)
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO eval_baselines(id,class_id,source_eval_run_id,version,dataset_hash,thresholds_json,approvals_json)
		VALUES(?,?,?,?,?,?,?)`, id, classID, runID, version, manifestHash, []byte(thresholds), []byte(approvals)); err != nil {
		return "", 0, err
	}
	if _, err = tx.ExecContext(ctx, `UPDATE eval_runs SET baseline_id=?,gate_status=? WHERE id=? AND class_id=?`,
		id, gate, runID, classID); err != nil {
		return "", 0, err
	}
	if err = tx.Commit(); err != nil {
		return "", 0, err
	}
	return id, version, nil
}

// newID 生成 16 字节随机十六进制 ID。
func newID() (string, error) {
	buffer := make([]byte, 16)
	if _, err := rand.Read(buffer); err != nil {
		return "", fmt.Errorf("生成 ID 失败: %w", err)
	}
	return hex.EncodeToString(buffer), nil
}
