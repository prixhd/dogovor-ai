package ai

import (
	"context"
	"errors"
	"testing"
)

type silent struct {
	chunks []string
	err    error
}

func (silent) Name() string { return "silent" }
func (s silent) Stream(_ context.Context, _ Request, on func(string) error) (Usage, error) {
	for _, c := range s.chunks {
		if err := on(c); err != nil {
			return Usage{}, err
		}
	}
	return Usage{}, s.err
}

func TestWithEstimates(t *testing.T) {
	req := Request{System: "абвгдежзий", Messages: []Message{{Role: "user", Content: "абв"}}} // 10 + 3 runes
	u, err := WithEstimates(silent{chunks: []string{"абвгде"}}).Stream(context.Background(), req, func(string) error { return nil })
	if err != nil || u.PromptTokens != 5 || u.CompletionTokens != 2 {
		t.Fatalf("estimate: %+v %v", u, err)
	}
	// A stream cut after some output is still charged.
	u, _ = WithEstimates(silent{chunks: []string{"абв"}, err: errors.New("cut")}).Stream(context.Background(), req, func(string) error { return nil })
	if u.CompletionTokens != 1 || u.PromptTokens == 0 {
		t.Fatalf("cut stream: %+v", u)
	}
	// Failing before any output costs nothing.
	u, _ = WithEstimates(silent{err: errors.New("down")}).Stream(context.Background(), req, func(string) error { return nil })
	if u.PromptTokens+u.CompletionTokens != 0 {
		t.Fatalf("no output must not be charged: %+v", u)
	}
	// Reported usage is kept, and wrapping twice changes nothing.
	p := WithEstimates(WithEstimates(Stub{}))
	if _, ok := p.(estimating).LLMProvider.(estimating); ok {
		t.Fatal("wrapped twice")
	}
}
