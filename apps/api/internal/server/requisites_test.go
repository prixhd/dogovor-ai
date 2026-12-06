package server

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/dogovor-ai/api/internal/store"
)

type requisitesAnswer struct {
	Available       bool              `json:"available"`
	Requisites      *store.Requisites `json:"requisites"`
	CheckedAt       *time.Time        `json:"checkedAt"`
	Site            string            `json:"site"`
	CourtInvoiceURL string            `json:"courtInvoiceUrl"`
}

// markMskChanged puts msk into "mismatch" with OKTMO 1 read from the court.
func markMskChanged(t *testing.T, s *Server) {
	t.Helper()
	st, err := s.Store.GetRequisites(context.Background(), "msk")
	if err != nil {
		t.Fatal(err)
	}
	seen := st.Ours
	seen.OKTMO = "1"
	now := time.Now()
	st.Seen, st.Status, st.CheckedAt, st.SeenAt = &seen, store.RequisitesMismatch, &now, &now
	if err := s.Store.SaveRequisitesCheck(context.Background(), st); err != nil {
		t.Fatal(err)
	}
}

func TestDutyRequisitesAvailable(t *testing.T) {
	ts, s := newTestServer(t)
	restoreMsk(t, s)
	c := newClient(t, ts)
	r := c.do("GET", "/duty/requisites?court=msk", nil)
	if r.Code != 200 || !strings.Contains(r.Header.Get("Cache-Control"), "max-age=300") {
		t.Fatalf("%d %s %v", r.Code, r.Body, r.Header)
	}
	var a requisitesAnswer
	r.JSON(t, &a)
	if !a.Available || a.Requisites == nil || a.Requisites.OKTMO != "45914000" || a.CheckedAt == nil || a.Site != "msk.arbitr.ru" ||
		a.CourtInvoiceURL != "https://msk.arbitr.ru/process/duty/invoice" {
		t.Fatalf("got %+v", a)
	}
	if r := c.do("GET", "/duty/requisites?court=spb", nil); r.Code != 400 {
		t.Fatalf("unknown court: %d", r.Code)
	}
}

// A failed check (the slip still works) does not move the date the slip
// shows: it says when the requisites last matched the court's.
func TestDutyRequisitesShowTheLastMatch(t *testing.T) {
	ts, s := newTestServer(t)
	restoreMsk(t, s)
	st, _ := s.Store.GetRequisites(context.Background(), "msk")
	matched, failed := time.Date(2026, 12, 6, 3, 0, 0, 0, time.UTC), time.Date(2026, 12, 7, 3, 0, 0, 0, time.UTC)
	st.MatchedAt, st.CheckedAt, st.Status, st.FailCount = &matched, &failed, store.RequisitesCheckFailed, 1
	if err := s.Store.SaveRequisitesCheck(context.Background(), st); err != nil {
		t.Fatal(err)
	}
	var a requisitesAnswer
	newClient(t, ts).do("GET", "/duty/requisites?court=msk", nil).JSON(t, &a)
	if !a.Available || a.CheckedAt == nil || !a.CheckedAt.Equal(matched) {
		t.Fatalf("got %+v", a)
	}
}

func TestDutyRequisitesUnavailableGivesCourtLink(t *testing.T) {
	ts, s := newTestServer(t)
	restoreMsk(t, s)
	markMskChanged(t, s)
	var a requisitesAnswer
	newClient(t, ts).do("GET", "/duty/requisites?court=msk", nil).JSON(t, &a)
	if a.Available || a.Requisites != nil || !strings.HasPrefix(a.CourtInvoiceURL, "https://msk.arbitr.ru/process/duty/invoice") {
		t.Fatalf("got %+v", a)
	}
}

func TestAdminConfirmRequisites(t *testing.T) {
	ts, s := newTestServer(t)
	restoreMsk(t, s)
	editor := newClient(t, ts)
	asRole(t, s, editor, store.RoleEditor)
	if r := editor.do("POST", "/admin/duty-requisites/msk/confirm", nil); r.Code != 403 && r.Code != 404 {
		t.Fatalf("editor: %d", r.Code)
	}
	admin := newClient(t, ts)
	_, adminID := asRole(t, s, admin, store.RoleAdmin)
	if r := admin.do("POST", "/admin/duty-requisites/msk/confirm", map[string]any{"seenAt": time.Now()}); r.Code != 409 || !strings.Contains(r.Body, "nothing_seen") {
		t.Fatalf("nothing read: %d %s", r.Code, r.Body)
	}
	markMskChanged(t, s)
	var list struct {
		Courts []struct {
			store.RequisitesState
			Available bool   `json:"available"`
			Site      string `json:"site"`
		} `json:"courts"`
	}
	admin.do("GET", "/admin/duty-requisites", nil).JSON(t, &list)
	if len(list.Courts) != 2 || list.Courts[1].Court != "msk" || list.Courts[1].Available || list.Courts[1].Seen == nil || list.Courts[1].Seen.OKTMO != "1" {
		t.Fatalf("list %+v", list)
	}
	// Without the read the admin saw: a plain error; with an older one: stale.
	if r := admin.do("POST", "/admin/duty-requisites/msk/confirm", nil); r.Code != 400 || !strings.Contains(r.Body, "Не указано, какую проверку вы подтверждаете") {
		t.Fatalf("no seenAt: %d %s", r.Code, r.Body)
	}
	if r := admin.do("POST", "/admin/duty-requisites/msk/confirm", map[string]any{"seenAt": list.Courts[1].SeenAt.Add(-time.Hour)}); r.Code != 409 || !strings.Contains(r.Body, "requisites_stale") {
		t.Fatalf("an older read: %d %s", r.Code, r.Body)
	}
	r := admin.do("POST", "/admin/duty-requisites/msk/confirm", map[string]any{"seenAt": list.Courts[1].SeenAt})
	if r.Code != 200 {
		t.Fatalf("confirm: %d %s", r.Code, r.Body)
	}
	st, _ := s.Store.GetRequisites(context.Background(), "msk")
	if st.Status != store.RequisitesOK || st.Ours.OKTMO != "1" {
		t.Fatalf("state %+v", st)
	}
	var n int
	_ = s.DB.QueryRow(context.Background(), `SELECT count(*) FROM admin_audit WHERE action = 'duty_requisites.confirm' AND target = 'msk' AND actor_id::text = $1`, adminID).Scan(&n)
	if n != 1 {
		t.Fatalf("audit rows: %d", n)
	}
	if r := admin.do("POST", "/admin/duty-requisites/spb/confirm", nil); r.Code != 404 {
		t.Fatalf("unknown court: %d", r.Code)
	}
}
