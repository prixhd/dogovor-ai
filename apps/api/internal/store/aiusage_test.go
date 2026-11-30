package store

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestAIUsageTotals(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	model := "m-" + uuid.NewString()[:8] // isolates this test's rows
	before, _ := s.AIUsageSince(ctx, MonthStart(time.Now()))
	if err := s.RecordAIUsage(ctx, "chat", "gigachat", model, 700, 80, 16); err != nil {
		t.Fatal(err)
	}
	if err := s.RecordAIUsage(ctx, "chat", "gigachat", model, 300, 20, 7); err != nil {
		t.Fatal(err)
	}
	after, err := s.AIUsageSince(ctx, MonthStart(time.Now()))
	if err != nil {
		t.Fatal(err)
	}
	d := AIUsage{after.Requests - before.Requests, after.PromptTokens - before.PromptTokens, after.CompletionTokens - before.CompletionTokens, after.CostKopecks - before.CostKopecks}
	if d.Requests < 2 || d.PromptTokens < 1000 || d.CompletionTokens < 100 || d.CostKopecks < 23 {
		t.Fatalf("totals: %+v", d)
	}
	if got := MonthStart(time.Date(2026, 11, 30, 23, 0, 0, 0, time.UTC)); got.Day() != 1 || got.Month() != 11 {
		t.Fatalf("month start: %v", got)
	}
}
