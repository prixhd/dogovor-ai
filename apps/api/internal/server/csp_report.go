package server

import (
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"time"

	"github.com/dogovor-ai/api/internal/httpx"
)

// cspReport receives Content Security Policy violation reports from
// browsers (report-uri). Only the directive and the blocked origin are
// logged: page addresses and query strings may carry personal data.
func (s *Server) cspReport(w http.ResponseWriter, r *http.Request) {
	if !s.limit(w, r, "csp:"+httpx.ClientIP(r, s.Cfg.TrustProxy), 30, time.Minute) {
		return
	}
	var body struct {
		Report struct {
			Directive string `json:"effective-directive"`
			Violated  string `json:"violated-directive"`
			Blocked   string `json:"blocked-uri"`
		} `json:"csp-report"`
	}
	raw, err := io.ReadAll(io.LimitReader(r.Body, 8<<10))
	if err != nil || json.Unmarshal(raw, &body) != nil {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	directive := body.Report.Directive
	if directive == "" {
		directive = body.Report.Violated
	}
	s.Log.Warn("csp violation", "directive", truncate(directive, 80), "blocked", blockedOrigin(body.Report.Blocked))
	w.WriteHeader(http.StatusNoContent)
}

// blockedOrigin keeps the scheme and host of a blocked URL, or the keyword
// browsers send ("inline", "eval", "data").
func blockedOrigin(v string) string {
	u, err := url.Parse(v)
	switch {
	case err != nil:
		return "unparsable"
	case u.Host != "":
		return truncate(u.Scheme+"://"+u.Host, 100)
	case u.Scheme != "":
		return truncate(u.Scheme, 20)
	}
	return truncate(u.Path, 20)
}

func truncate(s string, n int) string {
	if len(s) > n {
		return s[:n]
	}
	return s
}
