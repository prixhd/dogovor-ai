package server

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/dogovor-ai/api/internal/ai"
	"github.com/dogovor-ai/api/internal/store"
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
