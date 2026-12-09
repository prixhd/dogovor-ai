package store

import (
	"context"
	"time"
)

// FeedbackTTL: ratings of AI answers are kept this long.
const FeedbackTTL = "365 days"

// AIFeedback is one rating of an AI answer. It holds no person and no text.
type AIFeedback struct {
	Task   string
	Rating int
	Reason string
	Norms  []string
}

// AddAIFeedback stores a rating; the caller validates the fields.
func (s *Store) AddAIFeedback(ctx context.Context, f AIFeedback) error {
	if f.Norms == nil {
		f.Norms = []string{}
	}
	_, err := s.DB.Exec(ctx, `INSERT INTO ai_feedback (task, rating, reason, norms) VALUES ($1, $2, $3, $4)`,
		f.Task, f.Rating, f.Reason, f.Norms)
	return err
}

// NormDown is an article and how many negative ratings cited it.
type NormDown struct {
	Ref  string `json:"ref"`
	Down int    `json:"down"`
}

// FeedbackStats sums the ratings of the last days for the admin overview.
type FeedbackStats struct {
	Up      int            `json:"up"`
	Down    int            `json:"down"`
	Reasons map[string]int `json:"reasons"`
	Norms   []NormDown     `json:"norms"`
}

// AIFeedbackStats counts ratings since the given time: totals, reasons of
// the negative ones and the articles they cited most (top 10).
func (s *Store) AIFeedbackStats(ctx context.Context, since time.Time) (FeedbackStats, error) {
	st := FeedbackStats{Reasons: map[string]int{}, Norms: []NormDown{}}
	err := s.DB.QueryRow(ctx, `SELECT count(*) FILTER (WHERE rating = 1), count(*) FILTER (WHERE rating = -1)
		FROM ai_feedback WHERE created_at >= $1`, since).Scan(&st.Up, &st.Down)
	if err != nil {
		return st, err
	}
	rows, err := s.DB.Query(ctx, `SELECT reason, count(*) FROM ai_feedback
		WHERE created_at >= $1 AND rating = -1 AND reason <> '' GROUP BY reason`, since)
	if err != nil {
		return st, err
	}
	for rows.Next() {
		var reason string
		var n int
		if err := rows.Scan(&reason, &n); err != nil {
			rows.Close()
			return st, err
		}
		st.Reasons[reason] = n
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return st, err
	}
	rows, err = s.DB.Query(ctx, `SELECT ref, count(*) AS n FROM ai_feedback, unnest(norms) AS ref
		WHERE created_at >= $1 AND rating = -1 GROUP BY ref ORDER BY n DESC, ref LIMIT 10`, since)
	if err != nil {
		return st, err
	}
	defer rows.Close()
	for rows.Next() {
		var d NormDown
		if err := rows.Scan(&d.Ref, &d.Down); err != nil {
			return st, err
		}
		st.Norms = append(st.Norms, d)
	}
	return st, rows.Err()
}
