package server

import (
	"strings"
	"sync"
	"testing"

	"github.com/dogovor-ai/api/internal/store"
)

func TestAIBudgetShare(t *testing.T) {
	s := &Server{}
	u := store.AIUsage{PromptTokens: 600, CostKopecks: 25_000}
	if got := s.aiBudgetShare(u); got != 0 {
		t.Fatalf("no ceilings: %v", got)
	}
	s.Cfg.AIMonthlyBudgetRub = 1000 // 250 of 1000 ₽
	if got := s.aiBudgetShare(u); got != 0.25 {
		t.Fatalf("money: %v", got)
	}
	s.Cfg.AIMonthlyTokenLimit = 1000 // 600 of 1000 tokens: the nearer ceiling wins
	if got := s.aiBudgetShare(u); got != 0.6 {
		t.Fatalf("tokens: %v", got)
	}
}

func TestAIBudgetThresholdsCrossed(t *testing.T) {
	for _, c := range []struct {
		before, after float64
		want          []int
	}{
		{0.10, 0.20, nil},
		{0.49, 0.50, []int{50}},
		{0.50, 0.70, nil}, // 50 % was announced by an earlier request
		{0.45, 0.85, []int{50, 80}},
		{0.79, 1.02, []int{80, 100}},
		{1.00, 1.10, nil},
	} {
		got := aiBudgetThresholdsCrossed(c.before, c.after)
		if len(got) != len(c.want) || (len(got) > 0 && got[len(got)-1] != c.want[len(c.want)-1]) {
			t.Errorf("%v → %v: %v, want %v", c.before, c.after, got, c.want)
		}
	}
}

func TestAIBudgetAlertPostsOncePerThreshold(t *testing.T) {
	_, s := newTestServer(t, func(s *Server) { s.Cfg.AIMonthlyBudgetRub = 1000 })
	var mu sync.Mutex
	var notices []string
	s.NotifyAdmins = func(text string, _ func()) { mu.Lock(); notices = append(notices, text); mu.Unlock() }
	before := store.AIUsage{CostKopecks: 49_000}
	after := store.AIUsage{CostKopecks: 51_000}
	s.alertAIBudget(before, after)
	s.alertAIBudget(before, after) // a concurrent request saw the same crossing
	if len(notices) != 1 || !strings.Contains(notices[0], "50 %") || !strings.Contains(notices[0], "510 из 1000 ₽") {
		t.Fatalf("notices: %q", notices)
	}
}
