package httpapi

import (
	"testing"

	"traceable-ai-quiz/internal/quiz/provenance"
	"traceable-ai-quiz/internal/quiz/sources"
)

// 端到端派生：候选切片从 MySQL 读出（含真实的 char_start 与内容哈希），
// 证据偏移由 provenance 派生，结果必须与接口返回的全局区间一致。
func TestDeriveAgainstPersistedChunk(t *testing.T) {
	_, ctx, db, _ := httpapiDB(t)
	candidateStore := sources.NewStore(db)
	selection, err := sources.Parse([]sources.Selection{
		{HandoutID: testHandout, Scopes: []sources.Scope{{Kind: sources.KindAll}}},
	})
	if err != nil {
		t.Fatalf("范围解析失败: %v", err)
	}
	candidates, err := candidateStore.Candidates(ctx, testClass, selection)
	if err != nil {
		t.Fatalf("候选查询失败: %v", err)
	}
	if len(candidates) != 1 {
		t.Fatalf("应有 1 条候选，实际 %d", len(candidates))
	}
	chunks := make([]provenance.Chunk, 0, len(candidates))
	for _, candidate := range candidates {
		if candidate.ContentHash == "" {
			t.Fatal("候选必须带内容哈希，否则来源不可信")
		}
		chunks = append(chunks, provenance.Chunk{
			ChunkID:     candidate.ChunkID,
			HandoutID:   candidate.HandoutID,
			Ordinal:     candidate.Ordinal,
			CharStart:   candidate.CharStart,
			CharEnd:     candidate.CharEnd,
			Content:     candidate.Content,
			ContentHash: candidate.ContentHash,
			Locator:     candidate.Locator,
		})
	}
	evidence, err := provenance.Derive(provenance.NewWhitelist(chunks), []provenance.Claim{
		{ChunkID: candidates[0].ChunkID, QuoteStart: 3, QuoteEnd: 7, Quote: "负责路由"},
	})
	if err != nil {
		t.Fatalf("派生失败: %v", err)
	}
	// 种子切片 char_start=100，相对偏移 3–7，因此全局区间应为 103–107。
	if evidence[0].CharStart != 103 || evidence[0].CharEnd != 107 {
		t.Fatalf("全局区间 = %d–%d，期望 103–107", evidence[0].CharStart, evidence[0].CharEnd)
	}
	if evidence[0].HandoutID != testHandout || evidence[0].ContentHash == "" {
		t.Fatalf("身份信息不完整: %+v", evidence[0])
	}
}
