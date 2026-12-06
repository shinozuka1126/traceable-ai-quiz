package httpapi

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"

	"traceable-ai-quiz/internal/quiz/focus"
)

// itemRunFocusPoints 读取某道题所属运行声明的重点。
func (h *Handler) itemRunFocusPoints(ctx context.Context, classID, itemID string) ([]string, error) {
	var parameters sql.NullString
	err := h.items.db.QueryRowContext(ctx, `SELECT r.parameters_json
		FROM question_items i JOIN generation_runs r ON r.id=i.run_id AND r.class_id=i.class_id
		WHERE i.id=? AND i.class_id=?`, itemID, classID).Scan(&parameters)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return decodeFocusPoints(parameters), nil
}

// paperFocusPoints 读取某份试卷对应运行声明的重点。
func (s *PaperStore) paperFocusPoints(ctx context.Context, classID, paperID string) ([]string, error) {
	var parameters sql.NullString
	err := s.db.QueryRowContext(ctx, `SELECT parameters_json FROM generation_runs
		WHERE paper_id=? AND class_id=? ORDER BY created_at DESC,id DESC LIMIT 1`, paperID, classID).Scan(&parameters)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return decodeFocusPoints(parameters), nil
}

// decodeFocusPoints 从运行参数快照里取 focus_points；解析失败按无重点处理。
func decodeFocusPoints(parameters sql.NullString) []string {
	if !parameters.Valid || parameters.String == "" {
		return nil
	}
	var parsed struct {
		FocusPoints []string `json:"focus_points"`
	}
	if err := json.Unmarshal([]byte(parameters.String), &parsed); err != nil {
		return nil
	}
	return parsed.FocusPoints
}

// paperCoverage 返回试卷的重点覆盖，题目知识点从 question_items 读取。
func (s *PaperStore) paperCoverage(ctx context.Context, classID, paperID string, points []string) ([]focus.CoverageEntry, error) {
	if len(points) == 0 {
		return []focus.CoverageEntry{}, nil
	}
	rows, err := s.db.QueryContext(ctx, `SELECT i.id,i.knowledge_points_json
		FROM question_paper_items pi
		JOIN question_items i ON i.id=pi.item_id AND i.class_id=pi.class_id
		WHERE pi.paper_id=? AND pi.class_id=?`, paperID, classID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := map[string][]string{}
	for rows.Next() {
		var itemID string
		var raw []byte
		if err = rows.Scan(&itemID, &raw); err != nil {
			return nil, err
		}
		var knowledge []string
		_ = json.Unmarshal(raw, &knowledge)
		items[itemID] = knowledge
	}
	if err = rows.Err(); err != nil {
		return nil, err
	}
	return focus.Coverage(points, items), nil
}
