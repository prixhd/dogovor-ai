package server

import (
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/dogovor-ai/api/internal/errtrack"
	"github.com/dogovor-ai/api/internal/httpx"
)

const (
	clientErrorsPerMinute = 30
	clientErrorMaxBody    = 8 << 10
)

// clientError takes an error report from the site (the browser or page
// rendering on the Next.js server) and forwards it, cleaned, to GlitchTip.
// It is outside the session group: it reads no cookies, and a broken page
// must still be able to report without a CSRF token. A foreign Origin is
// refused; the server-side renderer sends none.
func (s *Server) clientError(w http.ResponseWriter, r *http.Request) {
	if o := r.Header.Get("Origin"); o != "" {
		if u, err := url.Parse(s.Cfg.AppURL); err != nil || o != u.Scheme+"://"+u.Host {
			httpx.Error(w, http.StatusForbidden, "bad_origin", "Запрос отклонён")
			return
		}
	}
	if !s.limit(w, r, "client-errors:"+httpx.ClientIP(r, s.Cfg.ProxyHops), clientErrorsPerMinute, time.Minute) {
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, clientErrorMaxBody)
	var req struct {
		Source  string `json:"source"`
		Message string `json:"message"`
		Stack   string `json:"stack"`
		Path    string `json:"path"`
	}
	if err := httpx.Decode(w, r, &req); err != nil || strings.TrimSpace(req.Message) == "" {
		httpx.Error(w, http.StatusBadRequest, "bad_request", "Некорректный запрос")
		return
	}
	s.Errors.CaptureClient(errtrack.ClientEvent{Source: req.Source, Message: req.Message, Stack: req.Stack, Path: req.Path})
	w.WriteHeader(http.StatusNoContent)
}
