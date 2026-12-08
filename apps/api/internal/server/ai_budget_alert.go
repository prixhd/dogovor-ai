package server

import (
	"fmt"
	"strconv"
	"time"

	"github.com/dogovor-ai/api/internal/store"
)

// aiBudgetSteps are the shares of the monthly AI ceiling the admins hear about
// (owner, 08.12: 50 % and 80 %; 100 % is when the AI pauses).
var aiBudgetSteps = []int{50, 80, 100}

// aiBudgetShare is how much of the monthly ceiling u has used: the nearer of
// the money and token ceilings; 0 when neither is set.
func (s *Server) aiBudgetShare(u store.AIUsage) float64 {
	share := 0.0
	if s.Cfg.AIMonthlyBudgetRub > 0 {
		share = float64(u.CostKopecks) / float64(int64(s.Cfg.AIMonthlyBudgetRub)*100)
	}
	if s.Cfg.AIMonthlyTokenLimit > 0 {
		share = max(share, float64(u.Tokens())/float64(s.Cfg.AIMonthlyTokenLimit))
	}
	return share
}

// aiBudgetThresholdsCrossed lists the steps passed between two shares. Only
// the request that crosses a step reports it, so a step is not repeated
// every request after it.
func aiBudgetThresholdsCrossed(before, after float64) []int {
	var out []int
	for _, p := range aiBudgetSteps {
		if t := float64(p) / 100; before < t && after >= t {
			out = append(out, p)
		}
	}
	return out
}

// alertAIBudget tells the admins when a request carries the month's AI
// spending past a step. before/after come from RecordAIUsageMonth, which
// records requests in turn, so one request crosses each step; the shared
// claim is a second guard (a retried request, a clock at the month edge).
func (s *Server) alertAIBudget(before, after store.AIUsage) {
	steps := aiBudgetThresholdsCrossed(s.aiBudgetShare(before), s.aiBudgetShare(after))
	if len(steps) == 0 || s.NotifyAdmins == nil {
		return
	}
	step := steps[len(steps)-1] // one notice: the highest step reached
	month := time.Now().Format("2006-01")
	if !s.claimNotice("ai-budget:"+month+":"+strconv.Itoa(step), 1, 24*time.Hour) {
		return
	}
	text := fmt.Sprintf("ИИ: израсходовано %d %% месячного лимита", step)
	if s.Cfg.AIMonthlyBudgetRub > 0 {
		text += fmt.Sprintf(" (%d из %d ₽)", after.CostKopecks/100, s.Cfg.AIMonthlyBudgetRub)
	}
	if s.Cfg.AIMonthlyTokenLimit > 0 {
		text += fmt.Sprintf(", токенов %d из %d", after.Tokens(), s.Cfg.AIMonthlyTokenLimit)
	}
	if step >= 100 {
		text += ". ИИ остановлен до конца месяца; конструктор работает"
	}
	s.NotifyAdmins(text, func() { s.Log.Error("ai budget: notice not sent", "step", step) })
}
