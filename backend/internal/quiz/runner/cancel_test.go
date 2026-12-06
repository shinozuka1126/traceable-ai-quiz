package runner

import (
	"context"
	"errors"
	"testing"
	"time"
)

// 取消后已接受的草稿保留，未结算的题位不再接受结果。
func TestCancelKeepsAcceptedDraftsAndDropsLateResults(t *testing.T) {
	store, ctx, db := runnerDB(t)
	slots := seedSlots(t, db, ctx, 2)
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	if _, err := db.ExecContext(ctx, `INSERT INTO quiz_jobs(id,class_id,kind,business_id,status)
		VALUES('job-1',?,'generation',?,'queued')`, testClass, testRun); err != nil {
		t.Fatal(err)
	}

	// 第一个题位在取消前已通过。
	if _, err := store.Commit(ctx, Outcome{ClassID: testClass, RunID: testRun, SlotID: slots[0].slotID,
		AttemptID: slots[0].attemptID, Report: passedReport(), Item: testItem("a"), Status: SlotAccepted}, now); err != nil {
		t.Fatalf("取消前结算失败: %v", err)
	}

	status, err := store.Cancel(ctx, testClass, testRun, now.Add(time.Minute))
	if err != nil {
		t.Fatalf("取消失败: %v", err)
	}
	if status != "cancelled" {
		t.Fatalf("取消后运行状态 = %s", status)
	}
	var jobStatus string
	if err := db.QueryRowContext(ctx, `SELECT status FROM quiz_jobs WHERE id='job-1'`).Scan(&jobStatus); err != nil {
		t.Fatal(err)
	}
	if jobStatus != "cancelled" {
		t.Fatalf("任务状态 = %s，期望 cancelled", jobStatus)
	}

	// 迟到结果必须被丢弃。
	_, err = store.Commit(ctx, Outcome{ClassID: testClass, RunID: testRun, SlotID: slots[1].slotID,
		AttemptID: slots[1].attemptID, Report: passedReport(), Item: testItem("b"), Status: SlotAccepted}, now.Add(2*time.Minute))
	if !errors.Is(err, ErrRunCancelled) {
		t.Fatalf("取消后的迟到结果应被拒绝，实际 %v", err)
	}
	if count(t, db, ctx, `SELECT COUNT(*) FROM question_items WHERE slot_id=?`, slots[1].slotID) != 0 {
		t.Fatal("迟到结果不得落库")
	}
	// 已接受的草稿保留。
	if count(t, db, ctx, `SELECT COUNT(*) FROM question_items WHERE slot_id=?`, slots[0].slotID) != 1 {
		t.Fatal("已接受的草稿必须保留")
	}
	var accepted, settled int
	if err := db.QueryRowContext(ctx, `SELECT accepted_count,settled_slots FROM generation_runs WHERE id=?`, testRun).Scan(&accepted, &settled); err != nil {
		t.Fatal(err)
	}
	if accepted != 1 || settled != 1 {
		t.Fatalf("计数不应被迟到结果改变: accepted=%d settled=%d", accepted, settled)
	}
}

// 归档班级停止生成：结算被拒绝，也不落库。
func TestArchivedClassStopsGeneration(t *testing.T) {
	store, ctx, db := runnerDB(t)
	slots := seedSlots(t, db, ctx, 1)
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	if _, err := db.ExecContext(ctx, `UPDATE classrooms SET archived=1 WHERE id=?`, testClass); err != nil {
		t.Fatal(err)
	}
	_, err := store.Commit(ctx, Outcome{ClassID: testClass, RunID: testRun, SlotID: slots[0].slotID,
		AttemptID: slots[0].attemptID, Report: passedReport(), Item: testItem("a"), Status: SlotAccepted}, now)
	if !errors.Is(err, ErrClassArchived) {
		t.Fatalf("归档班级应拒绝结算，实际 %v", err)
	}
	if count(t, db, ctx, `SELECT COUNT(*) FROM question_items`) != 0 {
		t.Fatal("归档后不得落库任何题目")
	}
}

// 取消是幂等的：重复取消返回当前状态，已终结的运行不会被改写。
func TestCancelIsIdempotent(t *testing.T) {
	store, ctx, db := runnerDB(t)
	seedSlots(t, db, ctx, 1)
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

	if status, err := store.Cancel(ctx, testClass, testRun, now); err != nil || status != "cancelled" {
		t.Fatalf("首次取消: status=%s err=%v", status, err)
	}
	if status, err := store.Cancel(ctx, testClass, testRun, now.Add(time.Minute)); err != nil || status != "cancelled" {
		t.Fatalf("重复取消: status=%s err=%v", status, err)
	}
	if _, err := store.Cancel(ctx, testClass, "missing-run", now); !errors.Is(err, ErrRunNotFound) {
		t.Fatalf("不存在的运行应返回 ErrRunNotFound，实际 %v", err)
	}
}

// 跨班取消不得生效。
func TestCancelRejectsForeignClass(t *testing.T) {
	store, ctx, db := runnerDB(t)
	seedSlots(t, db, ctx, 1)
	if _, err := db.ExecContext(ctx, `INSERT INTO classrooms(id,name,owner_id,invite_code) VALUES('class-b','班级 B','u1','invite-b')`); err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	if _, err := store.Cancel(ctx, "class-b", testRun, now); !errors.Is(err, ErrRunNotFound) {
		t.Fatalf("跨班取消应返回 ErrRunNotFound，实际 %v", err)
	}
	var status string
	if err := db.QueryRowContext(ctx, `SELECT status FROM generation_runs WHERE id=?`, testRun).Scan(&status); err != nil {
		t.Fatal(err)
	}
	if status != "queued" {
		t.Fatalf("跨班取消不得改变状态，实际 %s", status)
	}
}

var _ = context.Background
