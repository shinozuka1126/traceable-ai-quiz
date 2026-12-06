package provenance

import (
	"errors"
	"testing"
)

func codeOf(t *testing.T, err error) string {
	t.Helper()
	var target *Error
	if !errors.As(err, &target) {
		t.Fatalf("期望 *Error，实际 %v", err)
	}
	return target.Code
}

func fixture() Whitelist {
	return NewWhitelist([]Chunk{
		{ChunkID: "chunk-1", HandoutID: "h1", Ordinal: 1, CharStart: 100, CharEnd: 109, Content: "网络层负责路由与转发", ContentHash: "hash-1"},
		{ChunkID: "chunk-2", HandoutID: "h1", Ordinal: 2, CharStart: 200, CharEnd: 203, Content: "😀😁😂", ContentHash: "hash-2"},
	})
}

// 中文引用：偏移按 Unicode 码点计算，全局区间 = 切片起点 + 相对偏移。
func TestDeriveChineseOffsets(t *testing.T) {
	evidence, err := Derive(fixture(), []Claim{
		{ChunkID: "chunk-1", QuoteStart: 3, QuoteEnd: 7, Quote: "负责路由"},
	})
	if err != nil {
		t.Fatalf("合法引用应通过: %v", err)
	}
	if evidence[0].CharStart != 103 || evidence[0].CharEnd != 107 {
		t.Fatalf("全局区间 = %d–%d，期望 103–107", evidence[0].CharStart, evidence[0].CharEnd)
	}
	if evidence[0].HandoutID != "h1" || evidence[0].Ordinal != 1 || evidence[0].ContentHash != "hash-1" {
		t.Fatalf("身份信息必须来自白名单: %+v", evidence[0])
	}
}

// emoji：按码点计数。若误用 UTF-16 下标，"😀" 会占两个单位，偏移会错位。
func TestDeriveEmojiOffsets(t *testing.T) {
	evidence, err := Derive(fixture(), []Claim{
		{ChunkID: "chunk-2", QuoteStart: 1, QuoteEnd: 2, Quote: "😁"},
	})
	if err != nil {
		t.Fatalf("emoji 引用应通过: %v", err)
	}
	if evidence[0].CharStart != 201 || evidence[0].CharEnd != 202 {
		t.Fatalf("全局区间 = %d–%d，期望 201–202", evidence[0].CharStart, evidence[0].CharEnd)
	}
}

func TestDeriveRejectsForgedChunk(t *testing.T) {
	_, err := Derive(fixture(), []Claim{
		{ChunkID: "chunk-其他班", QuoteStart: 0, QuoteEnd: 1, Quote: "网"},
	})
	if got := codeOf(t, err); got != CodeOutOfScope {
		t.Fatalf("错误码 = %s，期望 %s", got, CodeOutOfScope)
	}
}

func TestDeriveRejectsOutOfRange(t *testing.T) {
	cases := []struct {
		name  string
		claim Claim
	}{
		{"负起点", Claim{ChunkID: "chunk-1", QuoteStart: -1, QuoteEnd: 2, Quote: "网络"}},
		{"终点越界", Claim{ChunkID: "chunk-1", QuoteStart: 0, QuoteEnd: 11, Quote: "网络层负责路由与转发"}},
		{"起止相等", Claim{ChunkID: "chunk-1", QuoteStart: 2, QuoteEnd: 2, Quote: ""}},
		{"终点小于起点", Claim{ChunkID: "chunk-1", QuoteStart: 5, QuoteEnd: 2, Quote: "负"}},
		{"按字节偏移误解", Claim{ChunkID: "chunk-1", QuoteStart: 9, QuoteEnd: 15, Quote: "转发"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := Derive(fixture(), []Claim{tc.claim})
			if got := codeOf(t, err); got != CodeOutOfScope {
				t.Fatalf("错误码 = %s，期望 %s", got, CodeOutOfScope)
			}
		})
	}
}

func TestDeriveRejectsQuoteMismatch(t *testing.T) {
	_, err := Derive(fixture(), []Claim{
		{ChunkID: "chunk-1", QuoteStart: 0, QuoteEnd: 2, Quote: "传输"},
	})
	if got := codeOf(t, err); got != CodeQuoteMismatch {
		t.Fatalf("错误码 = %s，期望 %s", got, CodeQuoteMismatch)
	}
}

func TestDeriveEnforcesClaimCount(t *testing.T) {
	if _, err := Derive(fixture(), nil); err == nil {
		t.Fatal("空证据必须拒绝")
	} else if codeOf(t, err) != CodeInvalidClaim {
		t.Fatalf("错误码 = %s", codeOf(t, err))
	}
	tooMany := []Claim{
		{ChunkID: "chunk-1", QuoteStart: 0, QuoteEnd: 1, Quote: "网"},
		{ChunkID: "chunk-1", QuoteStart: 1, QuoteEnd: 2, Quote: "络"},
		{ChunkID: "chunk-1", QuoteStart: 2, QuoteEnd: 3, Quote: "层"},
		{ChunkID: "chunk-1", QuoteStart: 3, QuoteEnd: 4, Quote: "负"},
	}
	if _, err := Derive(fixture(), tooMany); err == nil {
		t.Fatal("超过 3 条证据必须拒绝")
	} else if codeOf(t, err) != CodeInvalidClaim {
		t.Fatalf("错误码 = %s", codeOf(t, err))
	}
}

func TestDeriveRejectsChunkWithoutHash(t *testing.T) {
	allowed := NewWhitelist([]Chunk{{ChunkID: "c", HandoutID: "h", Ordinal: 1, Content: "正文"}})
	_, err := Derive(allowed, []Claim{{ChunkID: "c", QuoteStart: 0, QuoteEnd: 2, Quote: "正文"}})
	if got := codeOf(t, err); got != CodeSourceInvalid {
		t.Fatalf("错误码 = %s，期望 %s", got, CodeSourceInvalid)
	}
}

// 任一条不合法即整体失败：不能把部分证据当成通过。
func TestDeriveIsAllOrNothing(t *testing.T) {
	claims := []Claim{
		{ChunkID: "chunk-1", QuoteStart: 0, QuoteEnd: 3, Quote: "网络层"},
		{ChunkID: "chunk-1", QuoteStart: 0, QuoteEnd: 3, Quote: "伪造的文本"},
	}
	evidence, err := Derive(fixture(), claims)
	if err == nil {
		t.Fatal("含非法证据时必须整体失败")
	}
	if evidence != nil {
		t.Fatalf("失败时不得返回部分证据: %+v", evidence)
	}
	if got := codeOf(t, err); got != CodeQuoteMismatch {
		t.Fatalf("错误码 = %s", got)
	}
}
