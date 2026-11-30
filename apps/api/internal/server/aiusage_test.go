package server

import (
	"context"
	"strings"
	"testing"
	"time"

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
	cur := monthUsage(t, s)
	s.Cfg.AIMonthlyTokenLimit = cur.Tokens() + 50
	if r := chat(c, "вопрос про отпуск", nil); r.Code != 200 {
		t.Fatalf("under the ceiling: %d %s", r.Code, r.Body)
	}
	if err := s.Store.RecordAIUsage(context.Background(), "chat", "test", "ceiling", 60, 0, 0); err != nil {
		t.Fatal(err)
	}
	r := chat(c, "вопрос про отпуск", nil)
	if r.Code != 503 || !strings.Contains(r.Body, "ai_budget") {
		t.Fatalf("token ceiling: %d %s", r.Code, r.Body)
	}
	// The constructor keeps working when the AI pauses.
	if r := c.do("GET", "/templates", nil); r.Code != 200 {
		t.Fatalf("catalog: %d", r.Code)
	}

	s.Cfg.AIMonthlyTokenLimit = 0
	cur = monthUsage(t, s)
	s.Cfg.AIMonthlyBudgetRub = int(cur.CostKopecks/100) + 1
	if err := s.Store.RecordAIUsage(context.Background(), "chat", "test", "ceiling", 0, 0, 100); err != nil {
		t.Fatal(err)
	}
	if r := chat(c, "вопрос про отпуск", nil); r.Code != 503 {
		t.Fatalf("money ceiling: %d %s", r.Code, r.Body)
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
