package server

import (
	"context"
	"time"
)

// Limiter counts hits per key in fixed windows and says whether one more is
// allowed. Every rate limit of the API goes through it, so the store behind
// it can change (Postgres now; Redis if it ever comes) in one place.
// Daily quotas are not here: they are records (admin statistics, kept 90
// days, deleted with the account) and stay in Postgres.
type Limiter interface {
	Hit(ctx context.Context, key string, limit int, window time.Duration) (bool, error)
}

// limiter is the server's Limiter: Limits if set, else Postgres
// (rate_buckets, shared by all instances).
func (s *Server) limiter() Limiter {
	if s.Limits != nil {
		return s.Limits
	}
	return s.Store
}
