package runner

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"time"
)

// Store 负责题位结算与运行计数。
type Store struct{ db *sql.DB }

func NewStore(db *sql.DB) *Store { return &Store{db: db} }

// Commit 在一个事务内落库来源、自检与题目，并归约运行计数。
// 重复消费已结算的题位返回 ErrSlotSettled，且不改变任何计数。
func (s *Store) Commit(ctx context.Context, outcome Outcome, now time.Time) (Settled, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Settled{}, err
	}
	defer tx.Rollback()

	var status, runID string
	var accepted *string
	err = tx.QueryRowContext(ctx, `SELECT status,run_id,accepted_item_id FROM generation_slots
		WHERE id=? AND class_id=? FOR UPDATE`, outcome.SlotID, outcome.ClassID).Scan(&status, &runID, &accepted)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && runID != outcome.RunID) {
		return Settled{}, ErrSlotNotFound
	}
	if err != nil {
		return Settled{}, err
	}
	if status == SlotAccepted || status == SlotExhausted {
		return Settled{}, ErrSlotSettled
	}

	// 结算前复核运行与班级状态：取消或归档后，迟到结果一律丢弃。
	var runStatus string
	var archived bool
	err = tx.QueryRowContext(ctx, `SELECT r.status,c.archived FROM generation_runs r
		JOIN classrooms c ON c.id=r.class_id WHERE r.id=? AND r.class_id=? FOR UPDATE`,
		outcome.RunID, outcome.ClassID).Scan(&runStatus, &archived)
	if errors.Is(err, sql.ErrNoRows) {
		return Settled{}, ErrRunNotFound
	}
	if err != nil {
		return Settled{}, err
	}
	if archived {
		return Settled{}, ErrClassArchived
	}
	switch runStatus {
	case "queued", "running":
	default:
		return Settled{}, ErrRunCancelled
	}

	acceptedFlag := outcome.Report.Passed() && outcome.Item != nil
	var itemID any
	if acceptedFlag {
		itemID = newID()
		if err = insertItem(ctx, tx, outcome, itemID.(string), now); err != nil {
			return Settled{}, err
		}
		if _, err = tx.ExecContext(ctx, `UPDATE generation_slots SET status=?,accepted_item_id=? WHERE id=?`,
			SlotAccepted, itemID, outcome.SlotID); err != nil {
			return Settled{}, err
		}
	} else {
		slotStatus := outcome.Status
		if slotStatus != SlotExhausted {
			slotStatus = SlotExhausted
		}
		if _, err = tx.ExecContext(ctx, `UPDATE generation_slots SET status=? WHERE id=?`, slotStatus, outcome.SlotID); err != nil {
			return Settled{}, err
		}
	}
	if err = insertCheck(ctx, tx, outcome, itemID, now); err != nil {
		return Settled{}, err
	}

	settled, err := recount(ctx, tx, outcome.RunID, outcome.Finalize, now)
	if err != nil {
		return Settled{}, err
	}
	if err = tx.Commit(); err != nil {
		return Settled{}, err
	}
	return settled, nil
}

func insertItem(ctx context.Context, tx *sql.Tx, outcome Outcome, itemID string, now time.Time) error {
	item := outcome.Item
	var explanation any
	if item.Explanation != nil {
		explanation = *item.Explanation
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO question_items(
		id,class_id,run_id,slot_id,revision,type,stem,options_json,answer_json,explanation,
		difficulty,knowledge_points_json,review_state,check_state,source_validity,content_hash,created_at,updated_at)
		VALUES(?,?,?,?,1,?,?,?,?,?,?,?,'draft','pass','valid',?,?,?)`,
		itemID, outcome.ClassID, outcome.RunID, outcome.SlotID, item.Type, item.Stem,
		string(item.OptionsJSON), string(item.AnswerJSON), explanation,
		item.Difficulty, string(item.KnowledgePoints), item.ContentHash, now, now); err != nil {
		return err
	}
	// 把题目登记进所属试卷：题位序号 +1 作为卷内位置，保证工作台与导出能看到它。
	if _, err := tx.ExecContext(ctx, `INSERT INTO question_paper_items(class_id,paper_id,item_id,item_revision,position)
		SELECT r.class_id,r.paper_id,?,1,s.ordinal+1
		FROM generation_runs r
		JOIN generation_slots s ON s.id=? AND s.class_id=r.class_id
		WHERE r.id=? AND r.class_id=? AND r.paper_id IS NOT NULL
		ON DUPLICATE KEY UPDATE item_revision=VALUES(item_revision)`,
		itemID, outcome.SlotID, outcome.RunID, outcome.ClassID); err != nil {
		return err
	}
	for _, source := range item.Sources {
		if _, err := tx.ExecContext(ctx, `INSERT INTO question_sources(
			id,class_id,item_id,item_revision,handout_id,generation_id,chunk_id,ordinal,
			locator_json,char_start,char_end,quote,content_hash)
			VALUES(?,?,?,1,?,?,?,?,?,?,?,?,?)`,
			newID(), outcome.ClassID, itemID, source.HandoutID, source.GenerationID, source.ChunkID, source.Ordinal,
			string(source.Locator), source.CharStart, source.CharEnd, source.Quote, source.ContentHash); err != nil {
			return err
		}
	}
	return nil
}

func insertCheck(ctx context.Context, tx *sql.Tx, outcome Outcome, itemID any, now time.Time) error {
	checks, err := json.Marshal(outcome.Report.Checks)
	if err != nil {
		return err
	}
	var judge, duplicate any
	if outcome.Report.JudgeVersion != "" {
		judge = outcome.Report.JudgeVersion
	}
	if outcome.Report.DuplicateOf != "" {
		duplicate = outcome.Report.DuplicateOf
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO question_checks(
		id,class_id,item_id,item_revision,attempt_id,overall,rule_version,judge_version,checks_json,duplicate_of,created_at)
		VALUES(?,?,?,1,?,?,?,?,?,?,?)`,
		newID(), outcome.ClassID, itemID, outcome.AttemptID, outcome.Report.Overall,
		outcome.Report.RuleVersion, judge, string(checks), duplicate, now)
	return err
}

// recount 从题位与尝试记录重新归约计数，避免调用方传入的计数漂移。
func recount(ctx context.Context, tx *sql.Tx, runID string, finalize bool, now time.Time) (Settled, error) {
	var settled Settled
	if err := tx.QueryRowContext(ctx, `SELECT requested_count FROM generation_runs WHERE id=?`, runID).Scan(&settled.Requested); err != nil {
		return settled, err
	}
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM generation_slots WHERE run_id=? AND status='accepted'`, runID).Scan(&settled.Accepted); err != nil {
		return settled, err
	}
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM generation_slots WHERE run_id=? AND status IN ('accepted','exhausted')`, runID).Scan(&settled.Finished); err != nil {
		return settled, err
	}
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM generation_attempts a
		JOIN generation_slots s ON s.id=a.slot_id
		WHERE s.run_id=? AND a.status IN ('failed','unknown')`, runID).Scan(&settled.Rejected); err != nil {
		return settled, err
	}

	settled.RunStatus = ""
	if finalize && settled.Finished >= settled.Requested {
		switch {
		case settled.Accepted >= settled.Requested:
			settled.RunStatus = RunSucceeded
		case settled.Accepted > 0:
			settled.RunStatus = RunPartial
		default:
			settled.RunStatus = RunFailed
		}
	}

	if settled.RunStatus != "" {
		_, err := tx.ExecContext(ctx, `UPDATE generation_runs SET settled_slots=?,accepted_count=?,rejected_attempts=?,
			status=?,finished_at=? WHERE id=?`,
			settled.Finished, settled.Accepted, settled.Rejected, settled.RunStatus, now, runID)
		return settled, err
	}
	_, err := tx.ExecContext(ctx, `UPDATE generation_runs SET settled_slots=?,accepted_count=?,rejected_attempts=? WHERE id=?`,
		settled.Finished, settled.Accepted, settled.Rejected, runID)
	return settled, err
}

// Cancel 终止运行并取消对应的生成任务。已结算的题目（草稿）保留不变；
// 已终结的运行再次取消返回当前状态，不报错。
func (s *Store) Cancel(ctx context.Context, classID, runID string, now time.Time) (string, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return "", err
	}
	defer tx.Rollback()

	var status string
	err = tx.QueryRowContext(ctx, `SELECT status FROM generation_runs WHERE id=? AND class_id=? FOR UPDATE`, runID, classID).Scan(&status)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrRunNotFound
	}
	if err != nil {
		return "", err
	}
	switch status {
	case RunSucceeded, RunPartial, RunFailed, "cancelled":
		return status, nil
	}
	if _, err = tx.ExecContext(ctx, `UPDATE generation_runs SET status='cancelled',finished_at=? WHERE id=?`, now, runID); err != nil {
		return "", err
	}
	if _, err = tx.ExecContext(ctx, `UPDATE quiz_jobs SET status='cancelled',lease_token=NULL,lease_until=NULL,updated_at=?
		WHERE kind='generation' AND business_id=? AND status IN ('queued','running','paused')`, now, runID); err != nil {
		return "", err
	}
	if err = tx.Commit(); err != nil {
		return "", err
	}
	return "cancelled", nil
}

// FinalizeRun 在所有题位结算后确定运行终态；未全部结算时保持原状态。
func (s *Store) FinalizeRun(ctx context.Context, classID, runID string, now time.Time) (Settled, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Settled{}, err
	}
	defer tx.Rollback()

	var status string
	err = tx.QueryRowContext(ctx, `SELECT status FROM generation_runs WHERE id=? AND class_id=? FOR UPDATE`, runID, classID).Scan(&status)
	if errors.Is(err, sql.ErrNoRows) {
		return Settled{}, ErrRunNotFound
	}
	if err != nil {
		return Settled{}, err
	}
	if status != "queued" && status != "running" {
		return Settled{}, ErrRunCancelled
	}
	settled, err := recount(ctx, tx, runID, true, now)
	if err != nil {
		return Settled{}, err
	}
	if err = tx.Commit(); err != nil {
		return Settled{}, err
	}
	return settled, nil
}

// FinishAttempt 把尝试记录标为终态，与结算同事务之外单独调用时使用。
func (s *Store) FinishAttempt(ctx context.Context, attemptID, status, code string, now time.Time) error {
	var reason any
	if code != "" {
		reason = `["` + code + `"]`
	}
	_, err := s.db.ExecContext(ctx, `UPDATE generation_attempts SET status=?,reason_codes_json=?,finished_at=?
		WHERE id=? AND status='started'`, status, reason, now, attemptID)
	return err
}

func newID() string {
	var buf [16]byte
	if _, err := rand.Read(buf[:]); err != nil {
		panic("crypto/rand unavailable: " + err.Error())
	}
	return hex.EncodeToString(buf[:])
}
