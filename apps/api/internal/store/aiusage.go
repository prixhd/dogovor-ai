package store

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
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

// ReserveAIBudget checks recorded and reserved usage under the same lock used
// to settle requests. A rejected request creates no reservation.
func (s *Store) ReserveAIBudget(ctx context.Context, id uuid.UUID, day time.Time, tokens, cost, tokenLimit, costLimit int64, task, provider, model string) (allowed bool, err error) {
	err = pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock($1)`, aiUsageLock); err != nil {
			return err
		}
		month := MonthStart(day).Format("2006-01-02")
		var usedTokens, usedCost int64
		if err := tx.QueryRow(ctx, `SELECT coalesce(sum(tokens),0), coalesce(sum(cost),0) FROM (
     SELECT sum(prompt_tokens + completion_tokens) AS tokens, sum(cost_kopecks) AS cost FROM ai_usage_daily WHERE day >= $1::date AND day < $1::date + interval '1 month'
     UNION ALL
     SELECT sum(tokens), sum(cost_kopecks) FROM ai_budget_reservations WHERE day >= $1::date AND day < $1::date + interval '1 month'
   ) usage`, month).Scan(&usedTokens, &usedCost); err != nil {
			return err
		}
		if (tokenLimit > 0 && tokens > tokenLimit-usedTokens) || (costLimit > 0 && cost > costLimit-usedCost) {
			return nil
		}
		_, err := tx.Exec(ctx, `INSERT INTO ai_budget_reservations (id, day, tokens, cost_kopecks,task,provider,model) VALUES ($1,$2::date,$3,$4,$5,$6,$7)`,
			id, day.UTC().Format("2006-01-02"), tokens, cost, task, provider, model)
		allowed = err == nil
		return err
	})
	return allowed, err
}

// RecordAIUsage adds one request to the day's totals (UTC day).
func (s *Store) RecordAIUsage(ctx context.Context, task, provider, model string, prompt, completion int, costKopecks int64) error {
	_, _, err := s.RecordAIUsageMonth(ctx, task, provider, model, prompt, completion, costKopecks, MonthStart(time.Now()))
	return err
}

// RecordAIUsageMonth records one request and returns the totals since `from`
// just before and just after it. Records take turns, so concurrent requests
// get back-to-back totals: a step of the budget is crossed by exactly one.
func (s *Store) RecordAIUsageMonth(ctx context.Context, task, provider, model string, prompt, completion int, costKopecks int64, from time.Time) (before, after AIUsage, err error) {
	return s.SettleAIUsage(ctx, task, provider, model, prompt, completion, costKopecks, time.Now(), from, uuid.Nil)
}

// SettleAIUsage replaces a reservation with usage in one transaction. If the
// write fails, the reservation continues to count for its admission month.
func (s *Store) SettleAIUsage(ctx context.Context, task, provider, model string, prompt, completion int, costKopecks int64, day, from time.Time, id uuid.UUID) (before, after AIUsage, err error) {
	err = pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock($1)`, aiUsageLock); err != nil {
			return err
		}
		if id != uuid.Nil {
			tag, err := tx.Exec(ctx, `DELETE FROM ai_budget_reservations WHERE id = $1`, id)
			if err != nil {
				return err
			}
			if tag.RowsAffected() == 0 {
				return pgx.ErrNoRows
			}
		}
		if err := tx.QueryRow(ctx, `SELECT COALESCE(sum(requests), 0), COALESCE(sum(prompt_tokens), 0), COALESCE(sum(completion_tokens), 0), COALESCE(sum(cost_kopecks), 0)
			FROM ai_usage_daily WHERE day >= $1::date`, from.UTC().Format("2006-01-02")).
			Scan(&before.Requests, &before.PromptTokens, &before.CompletionTokens, &before.CostKopecks); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `INSERT INTO ai_usage_daily (day, task, provider, model, requests, prompt_tokens, completion_tokens, cost_kopecks)
			VALUES ($7::date, $1, $2, $3, 1, $4, $5, $6)
			ON CONFLICT (day, task, provider, model) DO UPDATE SET
				requests = ai_usage_daily.requests + 1,
				prompt_tokens = ai_usage_daily.prompt_tokens + EXCLUDED.prompt_tokens,
				completion_tokens = ai_usage_daily.completion_tokens + EXCLUDED.completion_tokens,
				cost_kopecks = ai_usage_daily.cost_kopecks + EXCLUDED.cost_kopecks`,
			task, provider, model, prompt, completion, costKopecks, day.UTC().Format("2006-01-02"))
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

type BudgetMonth struct {
	AIUsage
	ActiveTokens, ActiveCost, PendingTokens, PendingCost, PendingCount int64
}

// BudgetMonth uses a single snapshot so a settling request cannot be
// counted in both totals. Review does not release the reserved amount.
func (s *Store) BudgetMonth(ctx context.Context, day time.Time) (BudgetMonth, error) {
	var m BudgetMonth
	start := MonthStart(day)
	err := s.DB.QueryRow(ctx, `SELECT * FROM
 (SELECT coalesce(sum(requests),0),coalesce(sum(prompt_tokens),0),coalesce(sum(completion_tokens),0),coalesce(sum(cost_kopecks),0)
 FROM ai_usage_daily WHERE day >= $1 AND day < $2) u CROSS JOIN
 (SELECT coalesce(sum(tokens) FILTER(WHERE NOT pending),0),coalesce(sum(cost_kopecks) FILTER(WHERE NOT pending),0),
 coalesce(sum(tokens) FILTER(WHERE pending),0),coalesce(sum(cost_kopecks) FILTER(WHERE pending),0),count(*) FILTER(WHERE pending)
 FROM (SELECT tokens,cost_kopecks,started_at<=now()-interval '15 minutes' AS pending
 FROM ai_budget_reservations WHERE day >= $1 AND day < $2) r) totals`, start, start.AddDate(0, 1, 0)).Scan(&m.Requests, &m.PromptTokens, &m.CompletionTokens, &m.CostKopecks, &m.ActiveTokens, &m.ActiveCost, &m.PendingTokens, &m.PendingCost, &m.PendingCount)
	return m, err
}
