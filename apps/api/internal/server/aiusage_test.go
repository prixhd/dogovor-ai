package server

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/dogovor-ai/api/internal/ai"
	"github.com/dogovor-ai/api/internal/store"
	"github.com/google/uuid"
)

func monthUsage(t *testing.T, s *Server) store.AIUsage {
	t.Helper()
	u, err := s.Store.AIUsageSince(context.Background(), store.MonthStart(time.Now()))
	if err != nil {
		t.Fatal(err)
	}
	return u
}

func TestAIUsageIsRecordedWithCost(t *testing.T) {
	p := &scripted{chunks: []string{"Ответ по ст. 70 ТК РФ."}}
	ts, s := newTestServer(t, func(s *Server) { s.AI.Provider = p; s.Cfg.AIPriceRubPer1K = 50 })
	c := newClient(t, ts)
	before := monthUsage(t, s)
	chat(c, "вопрос про отпуск", nil)
	after := monthUsage(t, s)
	// scripted reports 10 + 2 tokens: 12 × 50 ₽ / 1000 = 0.6 ₽ → 60 kopecks.
	if after.Requests-before.Requests < 1 || after.Tokens()-before.Tokens() < 12 || after.CostKopecks-before.CostKopecks < 60 {
		t.Fatalf("usage not recorded: %+v → %+v", before, after)
	}
}

func TestAIStopsAtTheMonthlyCeilings(t *testing.T) {
	ts, s := newTestServer(t)
	c := newClient(t, ts)
	// Other packages add spending to the shared test database at any time:
	// the "under" check uses a ceiling far away, the "over" check a ceiling
	// at the current total (which can only grow).
	s.Cfg.AIMonthlyTokenLimit = monthUsage(t, s).Tokens() + 1_000_000_000
	if r := chat(c, "вопрос про отпуск", nil); r.Code != 200 {
		t.Fatalf("under the ceiling: %d %s", r.Code, r.Body)
	}
	if err := s.Store.RecordAIUsage(context.Background(), "chat", "test", "ceiling", 1, 0, 100); err != nil {
		t.Fatal(err)
	}
	s.Cfg.AIMonthlyTokenLimit = monthUsage(t, s).Tokens()
	r := chat(c, "вопрос про отпуск", nil)
	if r.Code != 503 || !strings.Contains(r.Body, "ai_budget") {
		t.Fatalf("token ceiling: %d %s", r.Code, r.Body)
	}
	// The constructor keeps working when the AI pauses.
	if r := c.do("GET", "/templates", nil); r.Code != 200 {
		t.Fatalf("catalog: %d", r.Code)
	}
	s.Cfg.AIMonthlyTokenLimit = 0
	s.Cfg.AIMonthlyBudgetRub = int(monthUsage(t, s).CostKopecks / 100) // already reached
	if r := chat(c, "вопрос про отпуск", nil); r.Code != 503 {
		t.Fatalf("money ceiling: %d %s", r.Code, r.Body)
	}
}

func TestAICostRounding(t *testing.T) {
	s := &Server{}
	for _, c := range []struct {
		price  float64
		tokens int
		want   int64
	}{{1.1, 100, 11}, {0.2, 780, 16}, {0.2, 1, 1}, {0, 5000, 0}} {
		s.Cfg.AIPriceRubPer1K = c.price
		if got := s.aiCost(ai.Usage{PromptTokens: c.tokens}); got != c.want {
			t.Errorf("price %v × %d tokens = %d kopecks, want %d", c.price, c.tokens, got, c.want)
		}
	}
}

func TestAdminSeesMonthlyAISpending(t *testing.T) {
	ts, s := newTestServer(t, func(s *Server) { s.Cfg.AIMonthlyBudgetRub = 3000 })
	admin := newClient(t, ts)
	asRole(t, s, admin, store.RoleAdmin)
	var st struct {
		AIMonth struct {
			Requests  int64
			BudgetRub int
			Provider  string
		}
	}
	admin.do("GET", "/admin/stats", nil).JSON(t, &st)
	if st.AIMonth.BudgetRub != 3000 || st.AIMonth.Provider == "" {
		t.Fatalf("ai month: %+v", st.AIMonth)
	}
}

type budgetTestProvider struct {
	ai.Stub
	started chan struct{}
	release chan struct{}
}

func (p budgetTestProvider) Stream(ctx context.Context, _ ai.Request, _ func(string) error) (ai.Usage, error) {
	p.started <- struct{}{}
	select {
	case <-p.release:
		return ai.Usage{PromptTokens: 10, CompletionTokens: 2}, nil
	case <-ctx.Done():
		return ai.Usage{}, ctx.Err()
	}
}

func TestAIBudgetReservesAcrossConcurrentCalls(t *testing.T) {
	p := budgetTestProvider{started: make(chan struct{}, 2), release: make(chan struct{})}
	_, s := newTestServer(t, func(s *Server) { s.AI.Provider = p })
	req := ai.Request{Task: ai.TaskChat, System: "Тест лимита", MaxTokens: 500}
	estimate := s.budgetEstimate(req)
	s.Cfg.AIMonthlyTokenLimit = monthUsage(t, s).Tokens() + int64(estimate.PromptTokens+estimate.CompletionTokens) + 12
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	run := func() error {
		_, err := s.aiProvider().Stream(ctx, req, func(string) error { return nil })
		return err
	}
	first := make(chan error, 1)
	go func() { first <- run() }()
	select {
	case <-p.started:
	case err := <-first:
		t.Fatalf("first request failed: %v", err)
	case <-ctx.Done():
		t.Fatal("first request did not reach the provider")
	}
	// A separate store-backed admission sees the pending cost before the first
	// provider call completes. The currently committed usage alone still fits.
	second := make(chan error, 1)
	go func() { second <- run() }()
	select {
	case <-p.started:
		t.Fatal("second request reached the provider")
	case err := <-second:
		if !errors.Is(err, errAIBudget) {
			t.Fatalf("second request: %v", err)
		}
	case <-ctx.Done():
		t.Fatal("second request did not return")
	}
	close(p.release)
	if err := <-first; err != nil {
		t.Fatal(err)
	}
	if err := run(); err != nil {
		t.Fatalf("reservation was not replaced by actual usage: %v", err)
	}
}

func TestAIBudgetRejectsRequestLargerThanRemainingRubles(t *testing.T) {
	p := budgetTestProvider{started: make(chan struct{}, 1), release: make(chan struct{})}
	close(p.release)
	_, s := newTestServer(t, func(s *Server) {
		s.AI.Provider = p
		s.Cfg.AIPriceRubPer1K = 100
	})
	// Leave between 100 and 199 kopecks, less than the upcoming reservation.
	s.Cfg.AIMonthlyBudgetRub = int(monthUsage(t, s).CostKopecks/100) + 2
	_, err := s.aiProvider().Stream(context.Background(), ai.Request{Task: ai.TaskChat, MaxTokens: 500}, func(string) error { return nil })
	if !errors.Is(err, errAIBudget) || len(p.started) != 0 {
		t.Fatalf("request should be rejected before reaching the provider: %v", err)
	}
}

func TestAIBudgetRequiresPriceForRubleCeiling(t *testing.T) {
	ts, _ := newTestServer(t, func(s *Server) { s.Cfg.AIMonthlyBudgetRub = 1000 })
	if r := chat(newClient(t, ts), "вопрос про отпуск", nil); r.Code != 503 || !strings.Contains(r.Body, "ai_budget") {
		t.Fatalf("unpriced ruble ceiling: %d %s", r.Code, r.Body)
	}
}

type settlementProvider struct {
	ai.Stub
	name  string
	usage ai.Usage
	err   error
}

func (p settlementProvider) Name() string { return p.name }
func (p settlementProvider) Stream(_ context.Context, _ ai.Request, _ func(string) error) (ai.Usage, error) {
	return p.usage, p.err
}

func TestAIBudgetProviderSettlement(t *testing.T) {
	for _, tc := range []struct {
		name  string
		usage ai.Usage
		err   error
	}{
		{"lost response", ai.Usage{}, context.DeadlineExceeded},
		{"missing counters", ai.Usage{}, nil},
		{"partial response", ai.Usage{PromptTokens: 10, CompletionTokens: 3}, context.Canceled},
		{"reported usage", ai.Usage{PromptTokens: 4, CompletionTokens: 1}, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := settlementProvider{name: uuid.NewString(), usage: tc.usage, err: tc.err}
			_, s := newTestServer(t, func(s *Server) { s.AI.Provider = p; s.Cfg.AIPriceRubPer1K = 10 })
			req := ai.Request{Task: ai.TaskChat, MaxTokens: 42}
			s.Cfg.AIMonthlyTokenLimit = monthUsage(t, s).Tokens() + 1000000
			got, err := s.aiProvider().Stream(t.Context(), req, func(string) error { return nil })
			if got != tc.usage || !errors.Is(err, tc.err) {
				t.Fatalf("provider result changed: %+v %v", got, err)
			}
			want := tc.usage
			if want == (ai.Usage{}) {
				want = s.budgetEstimate(req)
			}
			var n, cost int64
			var recorded ai.Usage
			err = s.DB.QueryRow(t.Context(), "SELECT requests,prompt_tokens,completion_tokens,cost_kopecks FROM ai_usage_daily WHERE provider=$1", p.name).Scan(&n, &recorded.PromptTokens, &recorded.CompletionTokens, &cost)
			if err != nil || n != 1 || recorded != want || cost != s.aiCost(want) {
				t.Fatalf("requests=%d usage=%+v want=%+v cost=%d err=%v", n, recorded, want, cost, err)
			}
		})
	}
}

func TestInvalidBudgetBlocksProviderWithoutCeilings(t *testing.T) {
	p := budgetTestProvider{started: make(chan struct{}, 1), release: make(chan struct{})}
	close(p.release)
	_, s := newTestServer(t, func(s *Server) { s.AI.Provider = p; s.Cfg.AIBudgetInvalid = "AI_MONTHLY_TOKEN_LIMIT" })
	_, err := s.aiProvider().Stream(t.Context(), ai.Request{}, func(string) error { return nil })
	if s.aiBudgetLeft(t.Context()) || !errors.Is(err, errAIBudget) || len(p.started) != 0 {
		t.Fatal("invalid budget allowed a call")
	}
}
