// Package evalimport 把评测集 JSONL 整批装载为版本化数据集。
//
// 约束（evaluation.md / data-model.md）：
//   - 单批最多 500 行、5 MiB；超过即整批拒绝；
//   - 任一行不合法则整批 0 写入（单事务）；
//   - 行级错误最多返回 100 条，其余折叠为计数；
//   - 同一 manifest 哈希重复导入是幂等的，不产生第二个版本。
package evalimport

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

const (
	// MaxLines 是单批最大行数。
	MaxLines = 500
	// MaxBytes 是单批最大字节数。
	MaxBytes = 5 << 20
	// MaxRowErrors 是返回给调用方的行级错误上限。
	MaxRowErrors = 100
)

var (
	// ErrTooLarge 表示批次超过 5 MiB。
	ErrTooLarge = errors.New("批次超过 5 MiB")
	// ErrTooManyLines 表示行数超过 500。
	ErrTooManyLines = errors.New("批次超过 500 行")
	// ErrInvalidBatch 表示存在行级错误，整批未写入。
	ErrInvalidBatch = errors.New("批次存在行级错误，未写入任何数据")
)

// 行级错误码。
const (
	CodeInvalidJSON   = "INVALID_JSON"
	CodeMissingField  = "MISSING_FIELD"
	CodeInvalidKind   = "INVALID_TASK_KIND"
	CodeInvalidSplit  = "INVALID_SPLIT"
	CodeDuplicateID   = "DUPLICATE_CASE_ID"
	CodeSplitMismatch = "CASE_SPLIT_MISMATCH"
	CodeLineLimit     = "LINE_LIMIT_EXCEEDED"
)

// RowError 是一行的错误详情。行号从 1 开始。
type RowError struct {
	Line    int    `json:"line"`
	Code    string `json:"code"`
	Message string `json:"message"`
}

// Request 是一次导入请求。
type Request struct {
	ClassID        string
	ActorID        string
	DatasetKey     string
	Version        int
	Split          string
	RubricVersion  string
	SourceVersions json.RawMessage
	Raw            []byte
}

// Result 是导入结果。
type Result struct {
	DatasetID string `json:"dataset_id"`
	Version   int    `json:"version"`
	CaseCount int    `json:"case_count"`
	Hash      string `json:"manifest_hash"`
	Replayed  bool   `json:"replayed"`
}

// BatchError 汇总行级错误，便于接口返回 400。
type BatchError struct {
	Errors    []RowError
	Truncated bool
	Total     int
}

func (e *BatchError) Error() string {
	return fmt.Sprintf("%v：%d 条错误（返回 %d 条）", ErrInvalidBatch, e.Total, len(e.Errors))
}

// Is 让调用方可以用 errors.Is 判断为整批拒绝。
func (e *BatchError) Is(target error) bool { return target == ErrInvalidBatch }

// caseRow 是一行合法用例。
type caseRow struct {
	ID       string          `json:"id"`
	Split    string          `json:"split"`
	TaskKind string          `json:"task_kind"`
	Input    json.RawMessage `json:"input"`
	Expected json.RawMessage `json:"expected"`
	Topics   json.RawMessage `json:"topic_labels"`
	Sources  json.RawMessage `json:"source_refs"`
}

// Store 负责写入 eval_datasets 与 eval_cases。
type Store struct{ db *sql.DB }

func NewStore(db *sql.DB) *Store { return &Store{db: db} }

// Parse 校验整批内容，返回合法行与行级错误；不做任何数据库操作。
func Parse(raw []byte, split string) ([]caseRow, []RowError, int) {
	lines := splitLines(raw)
	rows := make([]caseRow, 0, len(lines))
	errs := []RowError{}
	if len(lines) > MaxLines {
		errs = append(errs, RowError{Line: MaxLines + 1, Code: CodeLineLimit,
			Message: fmt.Sprintf("单批最多 %d 行，本批 %d 行", MaxLines, len(lines))})
		return nil, errs, len(lines)
	}
	seen := map[string]bool{}
	for index, line := range lines {
		lineNo := index + 1
		var row caseRow
		if err := json.Unmarshal([]byte(line), &row); err != nil {
			errs = append(errs, RowError{Line: lineNo, Code: CodeInvalidJSON, Message: "不是合法 JSON"})
			continue
		}
		switch {
		case row.ID == "" || row.TaskKind == "" || len(row.Input) == 0 || len(row.Expected) == 0:
			errs = append(errs, RowError{Line: lineNo, Code: CodeMissingField, Message: "缺少 id/task_kind/input/expected"})
			continue
		case row.TaskKind != "qa" && row.TaskKind != "generation":
			errs = append(errs, RowError{Line: lineNo, Code: CodeInvalidKind, Message: "task_kind 必须是 qa 或 generation"})
			continue
		case row.Split != "" && row.Split != split:
			errs = append(errs, RowError{Line: lineNo, Code: CodeSplitMismatch,
				Message: fmt.Sprintf("数据集 split 为 %s，本行为 %s", split, row.Split)})
			continue
		}
		if seen[row.ID] {
			errs = append(errs, RowError{Line: lineNo, Code: CodeDuplicateID, Message: "id 重复：" + row.ID})
			continue
		}
		seen[row.ID] = true
		rows = append(rows, row)
	}
	return rows, errs, len(lines)
}

// Import 校验并在单事务内写入。任一行不合法则整批 0 写入。
func (s *Store) Import(ctx context.Context, request Request) (Result, []RowError, error) {
	if len(request.Raw) > MaxBytes {
		return Result{}, nil, ErrTooLarge
	}
	if request.Split != "development" && request.Split != "holdout" {
		return Result{}, nil, fmt.Errorf("split 必须是 development 或 holdout")
	}
	if request.Version < 1 {
		return Result{}, nil, fmt.Errorf("version 必须为正整数")
	}
	if strings.TrimSpace(request.DatasetKey) == "" {
		return Result{}, nil, fmt.Errorf("缺少 dataset 标识")
	}

	rows, errs, total := Parse(request.Raw, request.Split)
	if len(errs) > 0 {
		return Result{}, capErrors(errs), &BatchError{Errors: capErrors(errs), Truncated: len(errs) > MaxRowErrors, Total: total}
	}

	sum := sha256.Sum256(request.Raw)
	hash := hex.EncodeToString(sum[:])
	datasetID := fmt.Sprintf("%s@v%d", request.DatasetKey, request.Version)

	// 幂等：同哈希已导入则直接返回原记录。
	if existing, err := s.lookup(ctx, request.ClassID, hash); err == nil {
		return existing, nil, nil
	} else if !errors.Is(err, sql.ErrNoRows) {
		return Result{}, nil, err
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Result{}, nil, err
	}
	defer tx.Rollback()

	sources := request.SourceVersions
	if len(sources) == 0 {
		sources = json.RawMessage(`{}`)
	}
	rubric := request.RubricVersion
	if rubric == "" {
		rubric = "rules-v1"
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO eval_datasets(
		id,class_id,version,split,manifest_hash,source_versions_json,rubric_version)
		VALUES(?,?,?,?,?,?,?)`, datasetID, request.ClassID, request.Version, request.Split, hash, string(sources), rubric); err != nil {
		return Result{}, nil, err
	}
	for index, row := range rows {
		caseID := fmt.Sprintf("%s/case-%d", datasetID, index+1)
		topics, srcs := row.Topics, row.Sources
		if len(topics) == 0 {
			topics = json.RawMessage(`[]`)
		}
		if len(srcs) == 0 {
			srcs = json.RawMessage(`{}`)
		}
		if _, err = tx.ExecContext(ctx, `INSERT INTO eval_cases(
			id,class_id,dataset_id,task_kind,input_json,expected_json,topic_labels_json,source_refs_json)
			VALUES(?,?,?,?,?,?,?,?)`,
			caseID, request.ClassID, datasetID, row.TaskKind,
			string(row.Input), string(row.Expected), string(topics), string(srcs)); err != nil {
			return Result{}, nil, err
		}
	}
	if err = tx.Commit(); err != nil {
		return Result{}, nil, err
	}
	return Result{DatasetID: datasetID, Version: request.Version, CaseCount: len(rows), Hash: hash}, nil, nil
}

// lookup 按哈希查找已导入的数据集，用于幂等重放。
func (s *Store) lookup(ctx context.Context, classID, hash string) (Result, error) {
	var result Result
	err := s.db.QueryRowContext(ctx, `SELECT d.id,d.version,
		(SELECT COUNT(*) FROM eval_cases c WHERE c.dataset_id=d.id)
		FROM eval_datasets d WHERE d.class_id=? AND d.manifest_hash=?`, classID, hash).
		Scan(&result.DatasetID, &result.Version, &result.CaseCount)
	if err != nil {
		return Result{}, err
	}
	result.Hash = hash
	result.Replayed = true
	return result, nil
}

func capErrors(errs []RowError) []RowError {
	if len(errs) <= MaxRowErrors {
		return errs
	}
	return errs[:MaxRowErrors]
}

// splitLines 去掉空行，保留有效行。
func splitLines(raw []byte) []string {
	out := []string{}
	for _, line := range strings.Split(string(raw), "\n") {
		if strings.TrimSpace(line) != "" {
			out = append(out, line)
		}
	}
	return out
}

func newID() string {
	var buf [16]byte
	if _, err := rand.Read(buf[:]); err != nil {
		panic("crypto/rand unavailable: " + err.Error())
	}
	return hex.EncodeToString(buf[:])
}
