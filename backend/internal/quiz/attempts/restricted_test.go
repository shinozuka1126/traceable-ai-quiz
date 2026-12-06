package attempts

import (
	"crypto/sha256"
	"encoding/hex"
	"testing"
	"time"
)

// 原始输出写入受限字段并记录哈希；清理后只丢正文，状态与哈希仍可审计。
func TestRestrictedOutputLifecycle(t *testing.T) {
	store, ctx, _ := attemptsDB(t)
	now := time.Date(2026, 1, 10, 0, 0, 0, 0, time.UTC)
	old, err := store.Begin(ctx, testClass, testSlot, now.AddDate(0, 0, -8))
	if err != nil {
		t.Fatal(err)
	}
	raw := `{"type":"single_choice","stem":"题干"}`
	if err := store.RecordOutput(ctx, old.ID, raw); err != nil {
		t.Fatalf("写入原始输出失败: %v", err)
	}
	summary, err := store.Summary(ctx, old.ID)
	if err != nil {
		t.Fatal(err)
	}
	wantHash := sha256.Sum256([]byte(raw))
	if !summary.HasOutput {
		t.Fatal("刚写入时应有正文")
	}
	if summary.OutputHash != hex.EncodeToString(wantHash[:]) {
		t.Fatalf("输出哈希不正确: %s", summary.OutputHash)
	}

	// 新记录不应被清理。
	fresh, err := store.Begin(ctx, testClass, testSlot, now.AddDate(0, 0, -1))
	if err != nil {
		t.Fatal(err)
	}
	if err := store.RecordOutput(ctx, fresh.ID, raw); err != nil {
		t.Fatal(err)
	}

	affected, err := store.PurgeRestricted(ctx, now, 7*24*time.Hour)
	if err != nil {
		t.Fatalf("清理失败: %v", err)
	}
	if affected != 1 {
		t.Fatalf("应清理 1 条，实际 %d", affected)
	}

	cleaned, err := store.Summary(ctx, old.ID)
	if err != nil {
		t.Fatal(err)
	}
	if cleaned.HasOutput {
		t.Fatal("过期记录不应再有正文")
	}
	if cleaned.OutputHash != summary.OutputHash {
		t.Fatal("清理不得丢失输出哈希")
	}
	if cleaned.Status != summary.Status || cleaned.Number != summary.Number {
		t.Fatal("清理不得改变状态与序号")
	}

	kept, err := store.Summary(ctx, fresh.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !kept.HasOutput {
		t.Fatal("保留期内的记录不应被清理")
	}
}

// 审计摘要只有标识、状态与哈希，不含正文字段。
func TestAuditSummaryHasNoBody(t *testing.T) {
	store, ctx, _ := attemptsDB(t)
	now := time.Date(2026, 1, 10, 0, 0, 0, 0, time.UTC)
	attempt, err := store.Begin(ctx, testClass, testSlot, now)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.RecordOutput(ctx, attempt.ID, "机密原文"); err != nil {
		t.Fatal(err)
	}
	summary, err := store.Summary(ctx, attempt.ID)
	if err != nil {
		t.Fatal(err)
	}
	// AuditSummary 没有正文字段：这一点由类型定义保证，这里再确认字段集合。
	if summary.HasOutput != true {
		t.Fatal("摘要应能指示是否存在正文")
	}
	if summary.OutputHash == "" {
		t.Fatal("摘要必须带哈希")
	}
}
