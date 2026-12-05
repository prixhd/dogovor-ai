package server

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/dogovor-ai/api/internal/store"
)

// A browser that left the page cancels its request: that is not a server
// error, so nothing is logged as one and nothing goes to GlitchTip.
func TestFailOnCanceledIsQuiet(t *testing.T) {
	_, s := newTestServer(t)
	var buf bytes.Buffer
	s.Log = slog.New(slog.NewTextHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug}))
	w := httptest.NewRecorder()
	s.fail(w, fmt.Errorf("query: %w", context.Canceled))
	if strings.Contains(buf.String(), "level=ERROR") || w.Code != 499 {
		t.Fatalf("code %d log %q", w.Code, buf.String())
	}
	w = httptest.NewRecorder()
	s.fail(w, errors.New("boom"))
	if !strings.Contains(buf.String(), "level=ERROR") || w.Code != 500 {
		t.Fatalf("a real error: code %d", w.Code)
	}
}

// Deleting a request is audited like every other action on it (ids only).
func TestLawyerDeleteAudited(t *testing.T) {
	c, s, _ := lawyerServer(t)
	var out lawyerCreated
	c.do("POST", "/lawyer/requests", map[string]any{"templateSlug": lawyerSlug, "partial": true, "message": "Секретный вопрос"}).JSON(t, &out)
	if r := c.do("DELETE", "/lawyer/requests/"+out.Request.ID, nil); r.Code != 204 {
		t.Fatalf("%d %s", r.Code, r.Body)
	}
	entries, err := s.Store.ListAudit(context.Background(), 50, 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if e.Action == "lawyer_request.delete" && e.Target == out.Request.ID {
			if strings.Contains(strings.ToLower(fmt.Sprint(e.Details)), "секрет") {
				t.Fatalf("audit holds data: %v", e.Details)
			}
			return
		}
	}
	t.Fatal("delete not audited")
}

// With no channel to notify the staff, a request to the lawyer is refused
// instead of waiting for nobody.
func TestLawyerCreateRefusedWhenSupportOff(t *testing.T) {
	ts, _ := newTestServer(t)
	c := newClient(t, ts)
	c.register()
	r := c.do("POST", "/lawyer/requests", map[string]any{"templateSlug": lawyerSlug, "partial": true})
	if r.Code != 503 || !strings.Contains(r.Body, "support_off") {
		t.Fatalf("%d %s", r.Code, r.Body)
	}
}

// A signed-in user's request about the site is answered by support: the
// email does not say the lawyer answered.
func TestSiteRequestReplyMailHasNoLawyer(t *testing.T) {
	_, s, _, ts := lawyerServerTS(t)
	user := newClient(t, ts)
	email := user.register()
	var out struct {
		Request struct{ ID string } `json:"request"`
	}
	r := user.do("POST", "/support/requests", map[string]any{"topic": "support", "category": "login", "message": "Не приходит письмо для входа уже час"})
	r.JSON(t, &out)
	if r.Code != 201 || out.Request.ID == "" {
		t.Fatalf("%d %s", r.Code, r.Body)
	}
	admin := newClient(t, ts)
	asRole(t, s, admin, store.RoleAdmin)
	if r := admin.do("POST", "/admin/lawyer-requests/"+out.Request.ID+"/messages", map[string]any{"text": "Проверьте папку «Спам»"}); r.Code != 201 {
		t.Fatalf("%d %s", r.Code, r.Body)
	}
	m := waitMailSubject(t, user, email, "Ответ на ваше обращение")
	if strings.Contains(m.Subject+m.Text, "Юрист") || strings.Contains(m.Text, "Спам") || !strings.Contains(m.Text, "/account/lawyer") {
		t.Fatalf("email: %s / %s", m.Subject, m.Text)
	}
}
