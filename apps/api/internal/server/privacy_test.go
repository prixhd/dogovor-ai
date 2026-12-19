package server

import (
	"context"
	"strings"
	"testing"

	"github.com/google/uuid"
)

func TestPrivacyOwnership(t *testing.T) {
	ts, s := newTestServer(t)
	a, b := newClient(t, ts), newClient(t, ts)
	email, other := a.register(), b.register()
	var data struct {
		HistoryDays int
		Sessions    []struct {
			ID      string
			Current bool
		}
	}
	a.do("GET", "/privacy", nil).JSON(t, &data)
	if data.HistoryDays != 90 || len(data.Sessions) != 1 || !data.Sessions[0].Current || uuid.Validate(data.Sessions[0].ID) != nil {
		t.Fatalf("%+v", data)
	}
	path := "/privacy/sessions/" + data.Sessions[0].ID
	if b.do("DELETE", path, nil).Code != 404 || a.do("DELETE", path, nil).Code != 404 {
		t.Fatal("session ownership")
	}
	for days, status := range map[int]int{0: 204, 30: 204, 90: 204, 180: 204, 1: 400} {
		if r := a.do("PATCH", "/privacy", map[string]int{"historyDays": days}); r.Code != status {
			t.Fatal(r.Code, r.Body)
		}
	}
	ctx := context.Background()
	u, err := s.Store.UserByEmail(ctx, email)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := s.Store.CreateCheckDocument(ctx, u.ID, "test", []byte("[]"), []byte("[]"))
	if err != nil {
		t.Fatal(err)
	}
	path = "/documents/" + doc.ID.String()
	if b.do("POST", path+"/keep", nil).Code != 404 || a.do("POST", path+"/keep", nil).Code != 204 {
		t.Fatal("keep check")
	}
	if r := a.do("GET", "/privacy/export", nil); r.Code != 200 || !strings.Contains(r.Body, email) || strings.Contains(r.Body, other) || !strings.Contains(r.Body, doc.ID.String()) || strings.Contains(r.Body, "token") {
		t.Fatal("export", r.Code)
	}
	for _, path := range []string{"/privacy/drafts", "/privacy/history"} {
		if a.do("DELETE", path, nil).Code != 204 {
			t.Fatal(path)
		}
	}
}
