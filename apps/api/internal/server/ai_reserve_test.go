package server

import (
	"context"
	"strings"
	"testing"
)

// markVerified confirms the client's address directly in the database.
func markVerified(t *testing.T, s *Server, email string) {
	t.Helper()
	u, err := s.Store.UserByEmail(context.Background(), email)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.DB.Exec(context.Background(), `UPDATE users SET email_verified_at = now() WHERE id = $1`, u.ID); err != nil {
		t.Fatal(err)
	}
}

// Owner, 08.12: when the shared daily limit runs low, the last share is kept
// for signed-in users with a confirmed address; guests and unconfirmed users
// stop first, so bots cannot switch the AI off for real clients.
func TestAIGlobalReserveIsForVerifiedUsers(t *testing.T) {
	ts, s := newTestServer(t)
	used, err := s.Store.UsedDaily(context.Background(), "global", "ai")
	if err != nil {
		t.Fatal(err)
	}
	// Everything is reserve (100 %): guests and unconfirmed users have no open
	// share at all, and the wide margin survives other tests' requests to the
	// shared counter (review 08.12).
	s.Cfg.AIGlobalLimit, s.Cfg.AIGlobalReservePct = used+1000, 100

	guest := newClient(t, ts)
	// The quota shows no questions left instead of the guest's own five.
	var q struct{ Remaining int }
	guest.do("GET", "/ai/quota", nil).JSON(t, &q)
	if q.Remaining != 0 {
		t.Fatalf("guest quota past the open share: %+v", q)
	}
	if r := chat(guest, "вопрос про отпуск", nil); r.Code != 503 || !strings.Contains(r.Body, "подтверждённой почтой") {
		t.Fatalf("guest past the open share: %d %s", r.Code, r.Body)
	}
	unverified := newClient(t, ts)
	unverified.registerUnverified()
	if r := chat(unverified, "вопрос про отпуск", nil); r.Code != 503 || !strings.Contains(r.Body, "Подтвердите почту") {
		t.Fatalf("unverified past the open share: %d %s", r.Code, r.Body)
	}
	verified := newClient(t, ts)
	verified.register() // confirms the address
	if r := chat(verified, "вопрос про отпуск", nil); r.Code != 200 {
		t.Fatalf("verified user uses the reserve: %d %s", r.Code, r.Body)
	}
}

func TestAIUnverifiedUserHasSmallerLimit(t *testing.T) {
	ts, s := newTestServer(t, func(s *Server) { s.Cfg.AIUserLimit, s.Cfg.AIUnverifiedLimit = 5, 2 })
	c := newClient(t, ts)
	email := c.registerUnverified()
	var q struct{ Remaining, Limit int }
	c.do("GET", "/ai/quota", nil).JSON(t, &q)
	if q.Limit != 2 {
		t.Fatalf("unverified limit: %+v", q)
	}
	for i := 0; i < 2; i++ {
		if r := chat(c, "вопрос про отпуск", nil); r.Code != 200 {
			t.Fatalf("chat %d: %d", i, r.Code)
		}
	}
	if r := chat(c, "ещё вопрос", nil); r.Code != 429 || !strings.Contains(r.Body, "Подтвердите почту") {
		t.Fatalf("unverified limit not enforced: %d %s", r.Code, r.Body)
	}
	markVerified(t, s, email)
	c.do("GET", "/ai/quota", nil).JSON(t, &q)
	if q.Limit != 5 || q.Remaining != 3 {
		t.Fatalf("after confirming: %+v", q)
	}
}

func TestAILimitsPublishUnverified(t *testing.T) {
	ts, _ := newTestServer(t, func(s *Server) { s.Cfg.AIUnverifiedLimit = 2 })
	var l struct{ Guest, User, Unverified, CheckCost int }
	newClient(t, ts).do("GET", "/ai/limits", nil).JSON(t, &l)
	if l.Unverified != 2 || l.User != 5 {
		t.Fatalf("limits: %+v", l)
	}
}
