package jobs

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// Store 读写 quiz_jobs。所有调用都显式传入 now，便于测试控制时钟。
type Store struct{ db *sql.DB }

func NewStore(db *sql.DB) *Store { return &Store{db: db} }

// Claim 领取一条到期的任务并写入租约。多 worker 并发时由行锁与 SKIP LOCKED 去重。
// 领取次数达到上限的任务不再被领取。
func (s *Store) Claim(ctx context.Context, kind string, now time.Time) (Job, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Job{}, err
	}
	defer tx.Rollback()

	var job Job
	err = tx.QueryRowContext(ctx, `SELECT j.id,j.class_id,j.kind,j.business_id,j.attempts
		FROM quiz_jobs j
		WHERE j.kind=? AND j.next_attempt_at<=?
		  AND (j.status='queued' OR (j.status='running' AND j.lease_until<?))
		  AND j.attempts<?
		ORDER BY j.created_at
		LIMIT 1
		FOR UPDATE SKIP LOCKED`, kind, now, now, MaxClaims).
		Scan(&job.ID, &job.ClassID, &job.Kind, &job.BusinessID, &job.Attempts)
	if errors.Is(err, sql.ErrNoRows) {
		return Job{}, ErrNoJob
	}
	if err != nil {
		return Job{}, err
	}

	job.Token = newToken()
	job.LeaseUntil = now.Add(LeaseDuration)
	job.Status = StatusRunning
	job.Attempts++
	if _, err = tx.ExecContext(ctx, `UPDATE quiz_jobs SET status='running',attempts=attempts+1,
		lease_token=?,lease_until=?,updated_at=? WHERE id=?`,
		job.Token, job.LeaseUntil, now, job.ID); err != nil {
		return Job{}, err
	}
	if err = tx.Commit(); err != nil {
		return Job{}, err
	}
	return job, nil
}

// Renew 延长租约。令牌不匹配、任务已终结或被接管时返回 ErrLeaseLost。
func (s *Store) Renew(ctx context.Context, job Job, now time.Time) (time.Time, error) {
	until := now.Add(LeaseDuration)
	result, err := s.db.ExecContext(ctx, `UPDATE quiz_jobs SET lease_until=?,updated_at=?
		WHERE id=? AND lease_token=? AND status='running'`, until, now, job.ID, job.Token)
	if err != nil {
		return time.Time{}, err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return time.Time{}, err
	}
	if affected != 1 {
		return time.Time{}, ErrLeaseLost
	}
	return until, nil
}

// Complete 把任务标记为成功。失去租约的任务不得被提交为成功。
func (s *Store) Complete(ctx context.Context, job Job, now time.Time) error {
	result, err := s.db.ExecContext(ctx, `UPDATE quiz_jobs SET status='succeeded',
		lease_token=NULL,lease_until=NULL,last_error='',updated_at=?
		WHERE id=? AND lease_token=? AND status='running'`, now, job.ID, job.Token)
	if err != nil {
		return err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected != 1 {
		return ErrLeaseLost
	}
	return nil
}

// Fail 记录失败。永久错误或领取次数耗尽时终结，否则按退避重新排队。
// 返回写入后的状态（queued 或 failed）。
func (s *Store) Fail(ctx context.Context, job Job, code string, permanent bool, now time.Time) (string, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return "", err
	}
	defer tx.Rollback()

	var attempts int
	err = tx.QueryRowContext(ctx, `SELECT attempts FROM quiz_jobs
		WHERE id=? AND lease_token=? AND status='running' FOR UPDATE`, job.ID, job.Token).Scan(&attempts)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrLeaseLost
	}
	if err != nil {
		return "", err
	}

	if permanent || attempts >= MaxClaims {
		if _, err = tx.ExecContext(ctx, `UPDATE quiz_jobs SET status='failed',last_error=?,
			lease_token=NULL,lease_until=NULL,updated_at=? WHERE id=?`, code, now, job.ID); err != nil {
			return "", err
		}
		if err = tx.Commit(); err != nil {
			return "", err
		}
		return StatusFailed, nil
	}

	next := now.Add(Backoff(attempts))
	if _, err = tx.ExecContext(ctx, `UPDATE quiz_jobs SET status='queued',last_error=?,
		lease_token=NULL,lease_until=NULL,next_attempt_at=?,updated_at=? WHERE id=?`,
		code, next, now, job.ID); err != nil {
		return "", err
	}
	if err = tx.Commit(); err != nil {
		return "", err
	}
	return StatusQueued, nil
}

// Cancel 取消任务。已终结的任务保持不变，返回当前状态。
func (s *Store) Cancel(ctx context.Context, jobID string, now time.Time) (string, error) {
	if _, err := s.db.ExecContext(ctx, `UPDATE quiz_jobs SET status='cancelled',
		lease_token=NULL,lease_until=NULL,updated_at=?
		WHERE id=? AND status IN ('queued','running','paused')`, now, jobID); err != nil {
		return "", err
	}
	var status string
	if err := s.db.QueryRowContext(ctx, `SELECT status FROM quiz_jobs WHERE id=?`, jobID).Scan(&status); err != nil {
		return "", err
	}
	return status, nil
}

// Lookup 读取任务当前状态，供测试与诊断使用。
func (s *Store) Lookup(ctx context.Context, jobID string) (Job, error) {
	var job Job
	var token sql.NullString
	var lease sql.NullTime
	err := s.db.QueryRowContext(ctx, `SELECT id,class_id,kind,business_id,status,attempts,lease_token,lease_until
		FROM quiz_jobs WHERE id=?`, jobID).
		Scan(&job.ID, &job.ClassID, &job.Kind, &job.BusinessID, &job.Status, &job.Attempts, &token, &lease)
	if err != nil {
		return Job{}, err
	}
	if token.Valid {
		job.Token = token.String
	}
	if lease.Valid {
		job.LeaseUntil = lease.Time
	}
	return job, nil
}
