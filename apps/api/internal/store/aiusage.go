package store

import (
	"context"
	"github.com/jackc/pgx/v5"
	"time"
)

// AIUsage sums AI spending over a period.
type AIUsage struct {
	Requests         int64 `json:"requests"`
	PromptTokens     int64 `json:"promptTokens"`
	CompletionTokens int64 `json:"completionTokens"`
	CostKopecks      int64 `json:"costKopecks"`
}

// Tokens is the total billed tokens.
func (u AIUsage) Tokens() int64 { return u.PromptTokens + u.CompletionTokens }

// aiUsageLock serialises AI spending records (pg_advisory_xact_lock), so each
// request sees the month total right before it (budget notices, review 08.12).
const aiUsageLock = 7302101

// RecordAIUsage adds one request to the day's totals (UTC day).
func (s *Store) RecordAIUsage(ctx context.Context, task, provider, model string, prompt, completion int, costKopecks int64) error {
	_, _, err := s.RecordAIUsageMonth(ctx, task, provider, model, prompt, completion, costKopecks, MonthStart(time.Now()))
	return err
}

// RecordAIUsageMonth records one request and returns the totals since `from`
// just before and just after it. Records take turns, so concurrent requests
// get back-to-back totals: a step of the budget is crossed by exactly one.
func (s *Store) RecordAIUsageMonth(ctx context.Context, task, provider, model string, prompt, completion int, costKopecks int64, from time.Time) (before, after AIUsage, err error) {
	err = pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock($1)`, aiUsageLock); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `SELECT COALESCE(sum(requests), 0), COALESCE(sum(prompt_tokens), 0), COALESCE(sum(completion_tokens), 0), COALESCE(sum(cost_kopecks), 0)
			FROM ai_usage_daily WHERE day >= $1::date`, from.UTC().Format("2006-01-02")).
			Scan(&before.Requests, &before.PromptTokens, &before.CompletionTokens, &before.CostKopecks); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `INSERT INTO ai_usage_daily (day, task, provider, model, requests, prompt_tokens, completion_tokens, cost_kopecks)
			VALUES ((now() AT TIME ZONE 'utc')::date, $1, $2, $3, 1, $4, $5, $6)
			ON CONFLICT (day, task, provider, model) DO UPDATE SET
				requests = ai_usage_daily.requests + 1,
				prompt_tokens = ai_usage_daily.prompt_tokens + EXCLUDED.prompt_tokens,
				completion_tokens = ai_usage_daily.completion_tokens + EXCLUDED.completion_tokens,
				cost_kopecks = ai_usage_daily.cost_kopecks + EXCLUDED.cost_kopecks`,
			task, provider, model, prompt, completion, costKopecks)
		return err
	})
	after = before
	after.Requests++
	after.PromptTokens += int64(prompt)
	after.CompletionTokens += int64(completion)
	after.CostKopecks += costKopecks
	return before, after, err
}

// AIUsageSince sums spending from the given UTC day on.
func (s *Store) AIUsageSince(ctx context.Context, from time.Time) (AIUsage, error) {
	var u AIUsage
	err := s.DB.QueryRow(ctx, `SELECT COALESCE(sum(requests), 0), COALESCE(sum(prompt_tokens), 0), COALESCE(sum(completion_tokens), 0), COALESCE(sum(cost_kopecks), 0)
		FROM ai_usage_daily WHERE day >= $1::date`, from.UTC().Format("2006-01-02")).
		Scan(&u.Requests, &u.PromptTokens, &u.CompletionTokens, &u.CostKopecks)
	return u, err
}

// MonthStart is the first day of the current UTC month.
func MonthStart(now time.Time) time.Time {
	n := now.UTC()
	return time.Date(n.Year(), n.Month(), 1, 0, 0, 0, 0, time.UTC)
}
