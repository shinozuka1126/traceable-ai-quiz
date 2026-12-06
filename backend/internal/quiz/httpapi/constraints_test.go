package httpapi

import (
	"context"
	"errors"
	"testing"
)

// 请求「生成材料之外的内容」必须被直接拒绝。
func TestValidateConstraintsRejectsOutsideMaterial(t *testing.T) {
	handler := &Handler{}
	flag := true
	err := handler.validateConstraints(context.Background(), "class-a", nil, &constraintsInput{AllowOutsideMaterial: &flag})
	if !errors.Is(err, errConstraintForbidden) {
		t.Fatalf("应拒绝编造请求，实际 %v", err)
	}
	if code := errorCodeOf(err); code != "UNSUPPORTED_CONSTRAINT" {
		t.Fatalf("错误码 = %s", code)
	}
}

func TestValidateConstraintsQuoteRange(t *testing.T) {
	handler := &Handler{}
	negative := -1
	if err := handler.validateConstraints(context.Background(), "class-a", nil,
		&constraintsInput{MinSourceQuoteChars: &negative}); !errors.Is(err, errConstraintQuote) {
		t.Fatalf("负数应被拒绝，实际 %v", err)
	}
	tooLarge := 1001
	if err := handler.validateConstraints(context.Background(), "class-a", nil,
		&constraintsInput{MinSourceQuoteChars: &tooLarge}); !errors.Is(err, errConstraintQuote) {
		t.Fatalf("超上限应被拒绝，实际 %v", err)
	}
	ok := 40
	if err := handler.validateConstraints(context.Background(), "class-a", nil,
		&constraintsInput{MinSourceQuoteChars: &ok}); err != nil {
		t.Fatalf("合法值应通过: %v", err)
	}
}

// 未知切片在没有候选来源时必须拒绝，不能放行到生成阶段。
func TestValidateConstraintsUnknownChunk(t *testing.T) {
	handler := &Handler{}
	err := handler.validateConstraints(context.Background(), "class-a", nil,
		&constraintsInput{ForcedChunkIDs: []string{"chunk-x"}})
	if !errors.Is(err, errConstraintChunk) {
		t.Fatalf("未知切片应被拒绝，实际 %v", err)
	}
}
