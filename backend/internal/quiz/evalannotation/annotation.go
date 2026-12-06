// Package evalannotation 实现评测结果的双人独立标注与裁定。
//
// 约束（evaluation.md / api-contract.md）：
//   - 标注者身份来自会话，请求体不能指定标注者（防冒用）；
//   - 同一标注者对同一结果只有一条记录，更新需带 expected_annotation_version（乐观并发）；
//   - 裁定必须建立在两份存在分歧的独立标注之上，裁定人不能是其中任何一位；
//   - 分歧不丢弃：原始两份标注始终保留，裁定是第三条记录，并记录引用的标注与原因。
package evalannotation

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

var (
	// ErrAlreadyAnnotated 保留给旧调用方；新流程用 ErrVersionConflict。
	ErrAlreadyAnnotated = errors.New("该标注者已标注过这条结果")
	// ErrInvalidLabels 表示标签不完整或不合法。
	ErrInvalidLabels = errors.New("标签不完整")
	// ErrVersionConflict 表示 expected_annotation_version 与当前版本不一致。
	ErrVersionConflict = errors.New("标注版本冲突")
	// ErrNotReady 表示还不能裁定（独立标注不足两份）。
	ErrNotReady = errors.New("独立标注不足两份，不能裁定")
	// ErrNoDivergence 表示两份标注一致，无需裁定。
	ErrNoDivergence = errors.New("两份标注一致，无需裁定")
	// ErrAdjudicatorConflict 表示裁定人参与了独立标注。
	ErrAdjudicatorConflict = errors.New("裁定人不能是独立标注者")
	// ErrUnknownAnnotation 表示裁定引用了不属于该结果的标注。
	ErrUnknownAnnotation = errors.New("引用的标注不属于该结果")
	// ErrReasonRequired 表示裁定缺少原因。
	ErrReasonRequired = errors.New("裁定必须给出原因")
)

// Labels 是一份完整标注。
type Labels struct {
	AnswerCorrect   *bool    `json:"answer_correct"`
	SourceCorrect   *bool    `json:"source_correct"`
	Unambiguous     *bool    `json:"unambiguous"`
	DifficultyMatch *bool    `json:"difficulty_match"`
	DuplicateGroup  *string  `json:"duplicate_group"`
	TopicLabels     []string `json:"topic_labels"`
}

// Validate 要求四个判定字段齐全，知识点 1–5 个。
func (l Labels) Validate() error {
	if l.AnswerCorrect == nil || l.SourceCorrect == nil || l.Unambiguous == nil || l.DifficultyMatch == nil {
		return fmt.Errorf("%w：answer_correct/source_correct/unambiguous/difficulty_match 都必须给出", ErrInvalidLabels)
	}
	if len(l.TopicLabels) == 0 || len(l.TopicLabels) > 5 {
		return fmt.Errorf("%w：知识点须为 1–5 个", ErrInvalidLabels)
	}
	return nil
}

// Key 是分歧比较用的规范化键：只看判定字段，不看知识点措辞与重复组标识。
func (l Labels) Key() string {
	format := func(value *bool) string {
		if value == nil {
			return "?"
		}
		if *value {
			return "1"
		}
		return "0"
	}
	return strings.Join([]string{
		format(l.AnswerCorrect), format(l.SourceCorrect), format(l.Unambiguous), format(l.DifficultyMatch),
	}, "|")
}

// Annotation 是一条已保存的标注或裁定。
type Annotation struct {
	ID            string
	ResultID      string
	AnnotatorID   string
	Labels        Labels
	Adjudicated   bool
	Version       int
	AnnotationIDs []string
	Reason        string
	CreatedAt     time.Time
}

// Divergence 描述一条结果的标注状态。
type Divergence struct {
	Ready       bool
	Divergent   bool
	Annotations []Annotation
}

// Store 读写 eval_annotations。
type Store struct{ db *sql.DB }

func NewStore(db *sql.DB) *Store { return &Store{db: db} }

// Submit 保存或更新一份独立标注。
// 首次提交 expectedVersion 必须为 0；更新时必须是当前版本，否则返回 ErrVersionConflict。
func (s *Store) Submit(ctx context.Context, classID, actorID, resultID, rubricVersion string, labels Labels, expectedVersion int) (Annotation, error) {
	if actorID == "" {
		return Annotation{}, errors.New("缺少标注者身份")
	}
	if err := labels.Validate(); err != nil {
		return Annotation{}, err
	}
	encoded, err := json.Marshal(labels)
	if err != nil {
		return Annotation{}, err
	}

	var currentID string
	var currentVersion int
	err = s.db.QueryRowContext(ctx, `SELECT id,version FROM eval_annotations
		WHERE class_id=? AND result_id=? AND annotator_id=? AND adjudicated=0`, classID, resultID, actorID).
		Scan(&currentID, &currentVersion)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		if expectedVersion != 0 {
			return Annotation{}, ErrVersionConflict
		}
		annotation := Annotation{ID: newID(), ResultID: resultID, AnnotatorID: actorID, Labels: labels, Version: 1}
		if _, err = s.db.ExecContext(ctx, `INSERT INTO eval_annotations(
			id,class_id,result_id,annotator_id,rubric_version,labels_json,version,adjudicated) VALUES(?,?,?,?,?,?,1,0)`,
			annotation.ID, classID, resultID, actorID, rubricVersion, string(encoded)); err != nil {
			if isDuplicate(err) {
				return Annotation{}, ErrVersionConflict
			}
			return Annotation{}, err
		}
		return s.load(ctx, annotation.ID)
	case err != nil:
		return Annotation{}, err
	}

	if expectedVersion != currentVersion {
		return Annotation{}, ErrVersionConflict
	}
	if _, err = s.db.ExecContext(ctx, `UPDATE eval_annotations SET labels_json=?,rubric_version=?,version=version+1,
		updated_at=CURRENT_TIMESTAMP(6) WHERE id=? AND version=?`, string(encoded), rubricVersion, currentID, currentVersion); err != nil {
		return Annotation{}, err
	}
	return s.load(ctx, currentID)
}

// List 返回一条结果的全部标注，按建立时间升序。
func (s *Store) List(ctx context.Context, classID, resultID string) ([]Annotation, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id,result_id,annotator_id,labels_json,adjudicated,version,
		annotation_ids_json,COALESCE(reason,''),created_at
		FROM eval_annotations WHERE class_id=? AND result_id=? ORDER BY created_at,id`, classID, resultID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Annotation{}
	for rows.Next() {
		item, scanErr := scanAnnotation(rows)
		if scanErr != nil {
			return nil, scanErr
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

// Divergence 计算独立标注是否齐备以及是否分歧。
func (s *Store) Divergence(ctx context.Context, classID, resultID string) (Divergence, error) {
	all, err := s.List(ctx, classID, resultID)
	if err != nil {
		return Divergence{}, err
	}
	independent := make([]Annotation, 0, len(all))
	for _, item := range all {
		if !item.Adjudicated {
			independent = append(independent, item)
		}
	}
	divergence := Divergence{Annotations: all, Ready: len(independent) >= 2}
	if divergence.Ready {
		base := independent[0].Labels.Key()
		for _, item := range independent[1:] {
			if item.Labels.Key() != base {
				divergence.Divergent = true
				break
			}
		}
	}
	return divergence, nil
}

// Adjudicate 写入裁定记录：需已有两份存在分歧的独立标注、引用合法且给出原因。
func (s *Store) Adjudicate(ctx context.Context, classID, actorID, resultID, rubricVersion string, labels Labels, annotationIDs []string, reason string) (Annotation, error) {
	if actorID == "" {
		return Annotation{}, errors.New("缺少裁定人身份")
	}
	if err := labels.Validate(); err != nil {
		return Annotation{}, err
	}
	reason = strings.TrimSpace(reason)
	if reason == "" || len([]rune(reason)) > 1000 {
		return Annotation{}, fmt.Errorf("%w：原因须为 1–1000 个字符", ErrReasonRequired)
	}
	if len(annotationIDs) == 0 || len(annotationIDs) > 10 {
		return Annotation{}, fmt.Errorf("%w：annotation_ids 须为 1–10 个", ErrUnknownAnnotation)
	}

	divergence, err := s.Divergence(ctx, classID, resultID)
	if err != nil {
		return Annotation{}, err
	}
	if !divergence.Ready {
		return Annotation{}, ErrNotReady
	}
	for _, item := range divergence.Annotations {
		if !item.Adjudicated && item.AnnotatorID == actorID {
			return Annotation{}, ErrAdjudicatorConflict
		}
	}
	if !divergence.Divergent {
		return Annotation{}, ErrNoDivergence
	}
	known := map[string]bool{}
	for _, item := range divergence.Annotations {
		if !item.Adjudicated {
			known[item.ID] = true
		}
	}
	for _, id := range annotationIDs {
		if !known[id] {
			return Annotation{}, fmt.Errorf("%w：%s", ErrUnknownAnnotation, id)
		}
	}

	encoded, err := json.Marshal(labels)
	if err != nil {
		return Annotation{}, err
	}
	ids, err := json.Marshal(annotationIDs)
	if err != nil {
		return Annotation{}, err
	}
	annotation := Annotation{ID: newID(), ResultID: resultID, AnnotatorID: actorID, Labels: labels,
		Adjudicated: true, Version: 1, AnnotationIDs: annotationIDs, Reason: reason}
	// 同一裁定人重复裁定按更新处理，保留一条裁定记录。
	_, err = s.db.ExecContext(ctx, `INSERT INTO eval_annotations(
		id,class_id,result_id,annotator_id,rubric_version,labels_json,version,adjudicated,annotation_ids_json,reason)
		VALUES(?,?,?,?,?,?,1,1,?,?)
		ON DUPLICATE KEY UPDATE labels_json=VALUES(labels_json),rubric_version=VALUES(rubric_version),
		annotation_ids_json=VALUES(annotation_ids_json),reason=VALUES(reason),updated_at=CURRENT_TIMESTAMP(6)`,
		annotation.ID, classID, resultID, actorID, rubricVersion, string(encoded), string(ids), reason)
	if err != nil {
		return Annotation{}, err
	}
	return s.load(ctx, annotation.ID)
}

// Strata 是按知识点分层的标注进度。
type Stratum struct {
	Topic     string `json:"topic"`
	Cases     int    `json:"cases"`
	Annotated int    `json:"annotated_cases"`
}

// Strata 按数据集首个知识点分层统计标注覆盖。
func (s *Store) Strata(ctx context.Context, classID, datasetID string) ([]Stratum, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT c.id, COALESCE(JSON_UNQUOTE(JSON_EXTRACT(c.topic_labels_json,'$[0]')), '未标注'),
		(SELECT COUNT(*) FROM eval_annotations a JOIN eval_results r ON r.id=a.result_id
			WHERE r.case_id=c.id AND r.class_id=c.class_id)
		FROM eval_cases c WHERE c.class_id=? AND c.dataset_id=?`, classID, datasetID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	index := map[string]*Stratum{}
	order := []string{}
	for rows.Next() {
		var caseID, topic string
		var annotations int
		if err = rows.Scan(&caseID, &topic, &annotations); err != nil {
			return nil, err
		}
		bucket, ok := index[topic]
		if !ok {
			bucket = &Stratum{Topic: topic}
			index[topic] = bucket
			order = append(order, topic)
		}
		bucket.Cases++
		if annotations > 0 {
			bucket.Annotated++
		}
	}
	out := make([]Stratum, 0, len(order))
	for _, topic := range order {
		out = append(out, *index[topic])
	}
	return out, nil
}

// load 读取单条标注。
func (s *Store) load(ctx context.Context, id string) (Annotation, error) {
	row := s.db.QueryRowContext(ctx, `SELECT id,result_id,annotator_id,labels_json,adjudicated,version,
		annotation_ids_json,COALESCE(reason,''),created_at FROM eval_annotations WHERE id=?`, id)
	return scanAnnotation(row)
}

type scanner interface {
	Scan(dest ...any) error
}

func scanAnnotation(row scanner) (Annotation, error) {
	var item Annotation
	var raw []byte
	var ids []byte
	if err := row.Scan(&item.ID, &item.ResultID, &item.AnnotatorID, &raw, &item.Adjudicated,
		&item.Version, &ids, &item.Reason, &item.CreatedAt); err != nil {
		return Annotation{}, err
	}
	if err := json.Unmarshal(raw, &item.Labels); err != nil {
		return Annotation{}, err
	}
	if len(ids) > 0 {
		if err := json.Unmarshal(ids, &item.AnnotationIDs); err != nil {
			return Annotation{}, err
		}
	}
	return item, nil
}

func isDuplicate(err error) bool {
	if err == nil {
		return false
	}
	message := err.Error()
	return strings.Contains(message, "Error 1062") || strings.Contains(message, "Duplicate entry")
}

func newID() string {
	var buf [16]byte
	if _, err := rand.Read(buf[:]); err != nil {
		panic("crypto/rand unavailable: " + err.Error())
	}
	return hex.EncodeToString(buf[:])
}
