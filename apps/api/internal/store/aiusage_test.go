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

func TestStaleAIReservation(t *testing.T) {
	s := newStore(t)
	ctx := t.Context()
	id := uuid.New()
	day := time.Date(2001, 12, 31, 0, 0, 0, 0, time.UTC)
	if ok, err := s.ReserveAIBudget(ctx, id, day, 100, 200, 0, 0, "test", id.String(), "model"); err != nil || !ok {
		t.Fatalf("reserve: %v", err)
	}
	read := func() BudgetMonth {
		m, err := s.BudgetMonth(ctx, day)
		if err != nil {
			t.Fatal(err)
		}
		return m
	}
	if m := read(); m.ActiveTokens != 100 || m.PendingTokens != 0 {
		t.Fatal(m)
	}
	resolve := func() bool {
		var ok bool
		if err := s.DB.QueryRow(ctx, "SELECT reconcile_ai_reservation($1,20,10,75)", id).Scan(&ok); err != nil {
			t.Fatal(err)
		}
		return ok
	}
	if resolve() {
		t.Fatal("settled live request")
	}
	if _, err := s.DB.Exec(ctx, "UPDATE ai_budget_reservations SET started_at=now()-interval '16 minutes' WHERE id=$1", id); err != nil {
		t.Fatal(err)
	}
	if m := read(); m.PendingTokens != 100 || m.PendingCost != 200 || m.ActiveTokens != 0 {
		t.Fatal(m)
	}
	if ok, err := s.ReserveAIBudget(ctx, uuid.New(), day, 1, 1, 100, 200, "test", "test", "test"); err != nil || ok {
		t.Fatal("pending funds released early", err)
	}
	next, err := s.BudgetMonth(ctx, day.AddDate(0, 0, 1))
	if err != nil || next.PendingCount != 0 {
		t.Fatal("reservation crossed month boundary", err)
	}
	if !resolve() || resolve() {
		t.Fatal("expected exactly one settlement")
	}
	if _, _, err := s.SettleAIUsage(ctx, "test", "test", "test", 1, 1, 1, day, MonthStart(day), id); err == nil {
		t.Fatal("late settlement counted twice")
	}
	if m := read(); m.PendingTokens != 0 {
		t.Fatal(m)
	}
	var cost, tokens int
	if err := s.DB.QueryRow(ctx, "SELECT reserved_cost_kopecks,cost_kopecks FROM ai_budget_reviews WHERE reservation_id=$1", id).Scan(&cost, &tokens); err != nil || cost != 200 || tokens != 75 {
		t.Fatal("missing reconciliation record", err)
	}
	if err := s.DB.QueryRow(ctx, "SELECT cost_kopecks,prompt_tokens+completion_tokens FROM ai_usage_daily WHERE provider=$1", id.String()).Scan(&cost, &tokens); err != nil || cost != 75 || tokens != 30 {
		t.Fatal(cost, tokens, err)
	}
}
