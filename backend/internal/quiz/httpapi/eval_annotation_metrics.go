package httpapi

import (
	"context"
	"database/sql"
	"encoding/json"
	"time"

	"traceable-ai-quiz/internal/quiz/evalannotation"
)

// annotationLabel 是一条标注的最终判定（来自裁定或一致的双人标注）。
type annotationLabel struct {
	ResultID        string
	Adjudicated     bool
	AnswerCorrect   bool
	SourceCorrect   bool
	Unambiguous     bool
	DifficultyMatch bool
}

// annotationSummary 是一次运行的人工标注汇总。
type annotationSummary struct {
	Results     int
	Labeled     int
	Adjudicated int
	Unresolved  int
	AnswerOK    int
	SourceOK    int
	Unambiguous int
	Difficulty  int
}

// metricValue 组装与契约 MetricValue 对齐的指标对象；分母为 0 时 value 为 null。
func metricValue(numerator, denominator int) map[string]any {
	var value any
	if denominator > 0 {
		value = float64(numerator) / float64(denominator)
	}
	return map[string]any{
		"numerator": numerator, "denominator": denominator, "sample_count": denominator,
		"value": value, "missing_reason": nil,
	}
}

// RefreshAnnotationMetrics 把人工标注聚合成指标并写回运行。
//
// 最终标签的取法：有裁定则用裁定标签；否则两份独立标注一致时用其中之一；
// 有分歧且未裁定的一律不计入分母（未裁定就是缺失，不按通过处理）。
func (s *EvalStore) RefreshAnnotationMetrics(ctx context.Context, classID, runID string) error {
	rows, err := s.db.QueryContext(ctx, `SELECT r.id, a.id, a.adjudicated, a.labels_json
		FROM eval_results r
		LEFT JOIN eval_annotations a ON a.result_id=r.id
		WHERE r.eval_run_id=? AND r.class_id=?
		ORDER BY r.id`, runID, classID)
	if err != nil {
		return err
	}
	defer rows.Close()

	type perResult struct {
		adjudicated *evalannotation.Labels
		independent []evalannotation.Labels
	}
	collected := map[string]*perResult{}
	order := []string{}
	for rows.Next() {
		var resultID string
		var annotationID sql.NullString
		var adjudicated sql.NullBool
		var raw sql.NullString
		if err = rows.Scan(&resultID, &annotationID, &adjudicated, &raw); err != nil {
			return err
		}
		if _, ok := collected[resultID]; !ok {
			collected[resultID] = &perResult{}
			order = append(order, resultID)
		}
		if !annotationID.Valid || !raw.Valid {
			continue
		}
		var labels evalannotation.Labels
		if err = json.Unmarshal([]byte(raw.String), &labels); err != nil {
			continue
		}
		if adjudicated.Valid && adjudicated.Bool {
			copied := labels
			collected[resultID].adjudicated = &copied
			continue
		}
		collected[resultID].independent = append(collected[resultID].independent, labels)
	}
	if err = rows.Err(); err != nil {
		return err
	}

	summary := annotationSummary{Results: len(order)}
	final := make([]annotationLabel, 0, len(order))
	for _, resultID := range order {
		entry := collected[resultID]
		var chosen *evalannotation.Labels
		switch {
		case entry.adjudicated != nil:
			chosen = entry.adjudicated
			summary.Adjudicated++
		case len(entry.independent) >= 2 && entry.independent[0].Key() == entry.independent[1].Key():
			copied := entry.independent[0]
			chosen = &copied
		case len(entry.independent) >= 2:
			summary.Unresolved++
			continue
		default:
			continue
		}
		if chosen.AnswerCorrect == nil || chosen.SourceCorrect == nil ||
			chosen.Unambiguous == nil || chosen.DifficultyMatch == nil {
			continue
		}
		summary.Labeled++
		if *chosen.AnswerCorrect {
			summary.AnswerOK++
		}
		if *chosen.SourceCorrect {
			summary.SourceOK++
		}
		if *chosen.Unambiguous {
			summary.Unambiguous++
		}
		if *chosen.DifficultyMatch {
			summary.Difficulty++
		}
		final = append(final, annotationLabel{
			ResultID: resultID, Adjudicated: chosen == entry.adjudicated,
			AnswerCorrect: *chosen.AnswerCorrect, SourceCorrect: *chosen.SourceCorrect,
			Unambiguous: *chosen.Unambiguous, DifficultyMatch: *chosen.DifficultyMatch,
		})
	}
	if summary.Labeled == 0 {
		return nil
	}

	// 合并进既有指标，保留检索与拒答等自动指标。
	var current sql.NullString
	if err = s.db.QueryRowContext(ctx, `SELECT metrics_json FROM eval_runs WHERE id=? AND class_id=?`,
		runID, classID).Scan(&current); err != nil {
		return err
	}
	metrics := map[string]any{}
	if current.Valid && current.String != "" {
		if err = json.Unmarshal([]byte(current.String), &metrics); err != nil {
			metrics = map[string]any{}
		}
	}
	metrics["answer_accuracy"] = metricValue(summary.AnswerOK, summary.Labeled)
	metrics["source_accuracy"] = metricValue(summary.SourceOK, summary.Labeled)
	metrics["unambiguous_rate"] = metricValue(summary.Unambiguous, summary.Labeled)
	metrics["difficulty_match_rate"] = metricValue(summary.Difficulty, summary.Labeled)
	metrics["labeled_coverage"] = metricValue(summary.Labeled, summary.Results)
	metrics["annotation_sample_size"] = metricValue(summary.Labeled, summary.Results)
	encoded, err := json.Marshal(metrics)
	if err != nil {
		return err
	}
	report, err := json.Marshal(map[string]any{
		"generated_at": time.Now().UTC().Format(time.RFC3339),
		"annotation": map[string]any{
			"results": summary.Results, "labeled": summary.Labeled,
			"adjudicated": summary.Adjudicated, "unresolved": summary.Unresolved,
		},
		"final_labels": final,
	})
	if err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx, `UPDATE eval_runs SET metrics_json=?, report_json=? WHERE id=? AND class_id=?`,
		string(encoded), string(report), runID, classID)
	return err
}
