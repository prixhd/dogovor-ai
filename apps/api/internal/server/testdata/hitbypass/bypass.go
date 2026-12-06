// Package hitbypass calls Store.Hit through another variable: the limiter
// check in TestNoDirectStoreHit must catch it.
package hitbypass

import (
	"context"
	"time"

	"github.com/dogovor-ai/api/internal/store"
)

type server struct{ Store *store.Store }

func (s *server) limit(ctx context.Context) (bool, error) {
	st := s.Store
	return st.Hit(ctx, "k", 1, time.Minute)
}

func (s *server) value() func(context.Context, string, int, time.Duration) (bool, error) {
	return s.Store.Hit
}

// wrapped embeds the store: w.Hit is the store's method too.
type wrapped struct{ *store.Store }

func embedded(ctx context.Context, w wrapped) (bool, error) {
	return w.Hit(ctx, "k", 1, time.Minute)
}
