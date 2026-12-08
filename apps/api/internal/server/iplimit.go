package server

import (
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/dogovor-ai/api/internal/httpx"
)

// ipWindow counts requests per address in fixed windows, in memory. It is the
// first, cheap line against floods (owner, 08.12): no database query per
// request, and the map is dropped each window, so memory stays bounded by the
// addresses of one window. One API instance runs per server; with several,
// each would count its own share, which is fine for this purpose.
type ipWindow struct {
	mu     sync.Mutex
	limit  int
	window time.Duration
	start  time.Time
	counts map[string]int
}

func newIPWindow(limit int, window time.Duration) *ipWindow {
	return &ipWindow{limit: limit, window: window, counts: map[string]int{}}
}

func (l *ipWindow) allow(ip string, now time.Time) bool {
	start := now.Truncate(l.window)
	l.mu.Lock()
	defer l.mu.Unlock()
	if !start.Equal(l.start) {
		l.start, l.counts = start, map[string]int{}
	}
	l.counts[ip]++
	return l.counts[ip] <= l.limit
}

// ipLimit applies APIPerMinuteIP to requests that came through the proxy.
// Requests without X-Forwarded-For are the web server rendering pages: many
// visitors behind one address, so they are left alone. Health checks too.
func (s *Server) ipLimit(next http.Handler) http.Handler {
	if s.Cfg.APIPerMinuteIP <= 0 || s.Cfg.ProxyHops <= 0 {
		return next
	}
	l := newIPWindow(s.Cfg.APIPerMinuteIP, time.Minute)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Forwarded-For") == "" || r.URL.Path == "/healthz" || r.URL.Path == "/readyz" {
			next.ServeHTTP(w, r)
			return
		}
		now := time.Now()
		if !l.allow(httpx.ClientIP(r, s.Cfg.ProxyHops), now) {
			wait := int(now.Truncate(time.Minute).Add(time.Minute).Sub(now).Seconds()) + 1
			w.Header().Set("Retry-After", strconv.Itoa(wait))
			httpx.Error(w, http.StatusTooManyRequests, "rate_limited", "Слишком много запросов. Подождите минуту")
			return
		}
		next.ServeHTTP(w, r)
	})
}
