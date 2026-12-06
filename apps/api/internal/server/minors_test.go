package server

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	"github.com/dogovor-ai/api/internal/store"
	"github.com/google/uuid"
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

// A request cut because the server is stopping (a deploy) is not «the
// client left»: it is logged as a warning and answered 503.
func TestFailOnShutdownIsNotAClientLeaving(t *testing.T) {
	_, s := newTestServer(t)
	var buf bytes.Buffer
	s.Log = slog.New(slog.NewTextHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug}))
	s.Stopping()
	w := httptest.NewRecorder()
	s.fail(w, fmt.Errorf("query: %w", context.Canceled))
	if w.Code != 503 || !strings.Contains(buf.String(), "level=WARN") || !strings.Contains(buf.String(), "server stopping") {
		t.Fatalf("code %d log %q", w.Code, buf.String())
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

// The reply email reads the request's topic: a request deleted meanwhile
// needs no email (and a lookup that failed is retried, never sent as
// "Юрист ответил" by default).
func TestReplyMailForDeletedRequest(t *testing.T) {
	_, s := newTestServer(t)
	u, err := s.Store.CreateUser(context.Background(), uniqueEmail(), "Тест", "hash")
	if err != nil {
		t.Fatal(err)
	}
	gone := uuid.New()
	if _, ok, err := s.buildMail(context.Background(), store.MailJob{Kind: store.MailLawyerReply, UserID: &u.ID, RequestID: &gone}); ok || err != nil {
		t.Fatalf("deleted request: ok=%v err=%v", ok, err)
	}
}

// The slip requisites are public and the same for everyone: like the other
// public lists they skip the session lookup (a database query per request).
func TestDutyRequisitesSkipsSession(t *testing.T) {
	mws := map[string]int{}
	err := chi.Walk((&Server{}).Router().(chi.Routes), func(method, route string, _ http.Handler, m ...func(http.Handler) http.Handler) error {
		mws[method+" "+route] = len(m)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if mws["GET /duty/requisites"] >= mws["GET /auth/me"] {
		t.Fatalf("duty requisites go through the session middlewares (%d, /auth/me %d)", mws["GET /duty/requisites"], mws["GET /auth/me"])
	}
	if mws["GET /duty/requisites"] != mws["GET /calc/rates"] {
		t.Fatalf("duty requisites go through %d middlewares, public lists %d", mws["GET /duty/requisites"], mws["GET /calc/rates"])
	}
}

// The citation warning points at the line: a 152-ФЗ article is written out
// in full in the policy («статья 9 Федерального закона № 152-ФЗ»), not as
// the short reference the warning is built from.
func TestLineContainingLongCitation(t *testing.T) {
	src := "slug: x\nbody:\n  - text: Согласие даётся по статье 9 Федерального закона № 152-ФЗ.\n"
	if got := lineContaining(src, "9 152-ФЗ"); got != 3 {
		t.Fatalf("line %d, want 3", got)
	}
	if got := lineContaining("a: статья 19 закона № 152-ФЗ\n", "9 152-ФЗ"); got != 0 {
		t.Fatalf("article 19 matched article 9: line %d", got)
	}
	if got := lineContaining("a\nb: ст. 999 ГК РФ\n", "999 ГК"); got != 2 {
		t.Fatalf("short form: line %d, want 2", got)
	}
	// The number must be the article's, and the law come after it: a point
	// 9 of article 6 is not article 9.
	src = "a: по статье 6, пункт 9 закона № 152-ФЗ\nb: в силу статьи 9 Федерального закона № 152-ФЗ\n"
	if got := lineContaining(src, "9 152-ФЗ"); got != 2 {
		t.Fatalf("point 9 of article 6 matched: line %d, want 2", got)
	}
	if got := lineContaining("a: стоимость 9 по закону № 152-ФЗ\nb: ст 9 закона № 152-ФЗ\n", "9 152-ФЗ"); got != 2 {
		t.Fatalf("«стоимость 9» taken for an article: line %d, want 2", got)
	}
	if got := lineContaining("a: закон № 152-ФЗ, статья 9\n", "9 152-ФЗ"); got != 0 {
		t.Fatalf("the law before the article matched: line %d", got)
	}
}
