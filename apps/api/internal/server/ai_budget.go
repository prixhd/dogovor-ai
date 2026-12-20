package server

import (
	"context"
	"errors"
	"math"
	"time"

	"github.com/google/uuid"

	"github.com/dogovor-ai/api/internal/ai"
	"github.com/dogovor-ai/api/internal/store"
)

var errAIBudget = errors.New("ai monthly budget unavailable")

const aiBudgetMessage = "ИИ временно недоступен: месячного лимита может не хватить на этот запрос. Конструктор документов работает как обычно"

type budgetProvider struct {
	ai.LLMProvider
	server *Server
}

// aiProvider accounts for individual provider calls, including draft retries.
func (s *Server) aiProvider() budgetProvider {
	return budgetProvider{LLMProvider: s.AI.Provider, server: s}
}

func (s *Server) validAIBudgetPrice() bool {
	if s.Cfg.AIBudgetInvalid != "" || s.Cfg.AIMonthlyBudgetRub < 0 || s.Cfg.AIMonthlyTokenLimit < 0 {
		return false
	}
	price := s.Cfg.AIPriceRubPer1K
	return s.Cfg.AIMonthlyBudgetRub <= 0 || price > 0 && !math.IsInf(price, 0)
}

// budgetEstimate uses UTF-8 bytes as a conservative prompt estimate, with
// headroom for the provider's message framing, and reserves the full output cap.
func (s *Server) budgetEstimate(req ai.Request) ai.Usage {
	prompt := len(req.System) + 128
	for _, msg := range req.Messages {
		prompt += len(msg.Content) + len(msg.Role) + 32
	}
	output := req.MaxTokens
	if output == 0 {
		output = 800
	}
	if s.AI.Provider.Name() == "cloudru" {
		output += max(s.Cfg.CloudRuExtraTokens, 0)
	}
	return ai.Usage{PromptTokens: prompt, CompletionTokens: output}
}

func (p budgetProvider) Stream(ctx context.Context, req ai.Request, onDelta func(string) error) (ai.Usage, error) {
	s := p.server
	if !s.validAIBudgetPrice() {
		return ai.Usage{}, errAIBudget
	}
	day := time.Now().UTC()
	id := uuid.Nil
	var reserve ai.Usage
	if s.Cfg.AIMonthlyBudgetRub > 0 || s.Cfg.AIMonthlyTokenLimit > 0 {
		id = uuid.New()
		reserve = s.budgetEstimate(req)
		allowed, err := s.Store.ReserveAIBudget(ctx, id, day, int64(reserve.PromptTokens)+int64(reserve.CompletionTokens),
			s.aiCost(reserve), s.Cfg.AIMonthlyTokenLimit, int64(s.Cfg.AIMonthlyBudgetRub)*100, string(req.Task), p.Name(), ai.ModelOf(p.LLMProvider))
		if err != nil {
			s.Log.Error("reserve ai budget", "err", err)
		}
		if err != nil || !allowed {
			return ai.Usage{}, errAIBudget
		}
	}

	usage, err := p.LLMProvider.Stream(ctx, req, onDelta)
	charged := usage
	if err != nil && charged == (ai.Usage{}) && id == uuid.Nil {
		return usage, err
	}
	// A completed stream can also lack counters. With a configured ceiling
	// keep the estimate instead of releasing the entire reservation for free.
	if id != uuid.Nil && charged == (ai.Usage{}) {
		charged = reserve
	}

	saveCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	before, after, saveErr := s.Store.SettleAIUsage(saveCtx, string(req.Task), p.Name(), ai.ModelOf(p.LLMProvider),
		charged.PromptTokens, charged.CompletionTokens, s.aiCost(charged), day, store.MonthStart(day), id)
	if saveErr != nil {
		s.Log.Error("record ai usage", "reservation", id, "err", saveErr)
	} else if store.MonthStart(day).Equal(store.MonthStart(time.Now())) {
		s.alertAIBudget(before, after)
	}
	return usage, err
}
