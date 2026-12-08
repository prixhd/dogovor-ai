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
	// Count reads the current window's count without adding to it.
	Count(ctx context.Context, key string, window time.Duration) (int, error)
}

// limiter is the server's Limiter: Limits if set, else Postgres
// (rate_buckets, shared by all instances).
func (s *Server) limiter() Limiter {
	if s.Limits != nil {
		return s.Limits
	}
	return s.Store
}

// claimTimeout bounds the shared notice check, so a slow database delays a
// notice by at most this much.
var claimTimeout = 2 * time.Second

// claimNotice is errtrack's shared check: through the Limiter, one server of
// the group takes each notice, so the alert group gets it once, not once per
// server. The group is the email queue name ("main" in production; test
// servers have their own, so their counts do not mix). A broken or hung
// database lets the notice go: it is how the owner learns about trouble.
func (s *Server) claimNotice(key string, limit int, window time.Duration) bool {
	ctx, cancel := context.WithTimeout(context.Background(), claimTimeout)
	defer cancel()
	ok, err := s.limiter().Hit(ctx, "errtrack:"+s.mailQueue+":"+key, limit, window)
	if err != nil {
		s.Log.Warn("notice claim failed; posting anyway", "err", err)
		return true
	}
	return ok
}
