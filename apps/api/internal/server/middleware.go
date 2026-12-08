package server

import (
	"context"
	"crypto/subtle"
	"net/http"
	"net/url"
	"time"

	"github.com/dogovor-ai/api/internal/httpx"
	"github.com/dogovor-ai/api/internal/store"
)

type ctxKey int

const sessionKey ctxKey = 1

// Base cookie names; the name on the wire comes from cookieName.
const (
	sessionCookie = "sid"
	csrfCookie    = "csrf_token"
)

// cookieName adds the __Host- prefix when cookies are Secure. Browsers then
// refuse to accept such a cookie from a subdomain, over plain HTTP, or with a
// Domain attribute, so it cannot be planted or overwritten from outside.
// Without Secure (local dev, e2e) browsers reject the prefix, so the plain
// name is kept.
func (s *Server) cookieName(base string) string {
	if s.Cfg.CookieSecure {
		return "__Host-" + base
	}
	return base
}

// withSession resolves the session cookie (if any) into the request context.
func (s *Server) withSession(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if c, err := r.Cookie(s.cookieName(sessionCookie)); err == nil && c.Value != "" && s.Store != nil {
			if sess, err := s.Store.SessionByToken(r.Context(), c.Value); err == nil {
				r = r.WithContext(context.WithValue(r.Context(), sessionKey, &sess))
			}
		}
		next.ServeHTTP(w, r)
	})
}

func sessionFrom(r *http.Request) *store.Session {
	s, _ := r.Context().Value(sessionKey).(*store.Session)
	return s
}

// csrfProtect rejects cross-site state-changing requests: the Origin must
// match APP_URL, and authenticated requests must echo the session CSRF token
// (double submit: cookie readable by our JS, header set by our JS).
func (s *Server) csrfProtect(next http.Handler) http.Handler {
	appOrigin := ""
	if u, err := url.Parse(s.Cfg.AppURL); err == nil {
		appOrigin = u.Scheme + "://" + u.Host
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet, http.MethodHead, http.MethodOptions:
			next.ServeHTTP(w, r)
			return
		}
		if o := r.Header.Get("Origin"); o != "" && appOrigin != "" && o != appOrigin {
			httpx.Error(w, http.StatusForbidden, "bad_origin", "Запрос отклонён")
			return
		}
		if sess := sessionFrom(r); sess != nil {
			got := r.Header.Get("X-CSRF-Token")
			if subtle.ConstantTimeCompare([]byte(got), []byte(sess.CSRF)) != 1 {
				httpx.Error(w, http.StatusForbidden, "csrf", "Сессия устарела, обновите страницу")
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

// requireUser returns 401 for anonymous requests.
func requireUser(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if sessionFrom(r) == nil {
			httpx.Error(w, http.StatusUnauthorized, "unauthorized", "Войдите в аккаунт")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) setSessionCookies(w http.ResponseWriter, token, csrf string) {
	exp := time.Now().Add(store.SessionTTL)
	http.SetCookie(w, &http.Cookie{Name: s.cookieName(sessionCookie), Value: token, Path: "/", Expires: exp, HttpOnly: true, Secure: s.Cfg.CookieSecure, SameSite: http.SameSiteLaxMode})
	http.SetCookie(w, &http.Cookie{Name: s.cookieName(csrfCookie), Value: csrf, Path: "/", Expires: exp, HttpOnly: false, Secure: s.Cfg.CookieSecure, SameSite: http.SameSiteLaxMode})
}

// clearSessionCookies deletes the session cookies. With Secure cookies it also
// deletes the old unprefixed names, so browsers drop stale ones after the
// switch to __Host-.
func (s *Server) clearSessionCookies(w http.ResponseWriter) {
	names := []string{s.cookieName(sessionCookie), s.cookieName(csrfCookie)}
	if s.Cfg.CookieSecure {
		names = append(names, sessionCookie, csrfCookie)
	}
	for _, n := range names {
		http.SetCookie(w, &http.Cookie{Name: n, Value: "", Path: "/", MaxAge: -1, HttpOnly: n == sessionCookie || n == s.cookieName(sessionCookie), Secure: s.Cfg.CookieSecure, SameSite: http.SameSiteLaxMode})
	}
}
