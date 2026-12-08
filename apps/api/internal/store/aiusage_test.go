package store

import (
	"context"
	"sync"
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

// Review 08.12: the budget notices need the month total just before and just
// after each request. Concurrent requests must see back-to-back totals, so
// exactly one of them sees a step being crossed.
func TestRecordAIUsageMonthTotalsAreBackToBack(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	type pair struct{ before, after AIUsage }
	var mu sync.Mutex
	var got []pair
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			b, a, err := s.RecordAIUsageMonth(ctx, "chat", "test", "backtoback", 3, 2, 7, MonthStart(time.Now()))
			if err != nil {
				t.Error(err)
				return
			}
			mu.Lock()
			got = append(got, pair{b, a})
			mu.Unlock()
		}()
	}
	wg.Wait()
	for _, p := range got {
		if p.after.CostKopecks-p.before.CostKopecks != 7 || p.after.Tokens()-p.before.Tokens() != 5 || p.after.Requests-p.before.Requests != 1 {
			t.Fatalf("after is not before + this request: %+v", p)
		}
	}
	// No two requests share a «before»: each saw the other's spending or none of it.
	seen := map[int64]bool{}
	for _, p := range got {
		if seen[p.before.CostKopecks] {
			t.Fatalf("two requests saw the same total before them: %+v", got)
		}
		seen[p.before.CostKopecks] = true
	}
}
