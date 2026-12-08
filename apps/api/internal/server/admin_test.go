package server

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/dogovor-ai/api/internal/store"
)

var adminRoutes = []struct{ method, path string }{
	{"GET", "/admin/users"},
	{"PATCH", "/admin/users/00000000-0000-0000-0000-000000000000"},
	{"GET", "/admin/stats"},
	{"GET", "/admin/audit"},
	{"GET", "/admin/duty-requisites"},
	{"POST", "/admin/duty-requisites/msk/confirm"},
}

// asRole registers a client and gives it the role; staff also enrol in 2FA
// and confirm it in this session. Returns email and user id.
func asRole(t *testing.T, s *Server, c *client, role store.Role) (string, string) {
	t.Helper()
	email, id := asRoleNoMFA(t, s, c, role)
	if role != store.RoleUser {
		enrolMFA(t, c)
	}
	return email, id
}

// asRoleNoMFA gives the role without enrolling the second factor.
func asRoleNoMFA(t *testing.T, s *Server, c *client, role store.Role) (string, string) {
	t.Helper()
	email := c.register()
	u, err := s.Store.UserByEmail(context.Background(), email)
	if err != nil {
		t.Fatal(err)
	}
	if role != store.RoleUser {
		if _, err := s.Store.SetRole(context.Background(), u.ID, role); err != nil {
			t.Fatal(err)
		}
	}
	return email, u.ID.String()
}

func TestAdminRoutesHiddenFromNonAdmins(t *testing.T) {
	ts, s := newTestServer(t)
	clients := map[string]*client{"anon": newClient(t, ts)}
	for _, role := range []store.Role{store.RoleUser, store.RoleEditor, store.RoleLawyer} {
		c := newClient(t, ts)
		asRole(t, s, c, role)
		clients[string(role)] = c
	}
	for name, c := range clients {
		for _, rt := range adminRoutes {
			if r := c.do(rt.method, rt.path, map[string]any{}); r.Code != 404 {
				t.Errorf("%s %s %s: %d", name, rt.method, rt.path, r.Code)
			}
		}
	}
}

func TestAdminListsAndSearchesUsers(t *testing.T) {
	ts, s := newTestServer(t)
	admin, other := newClient(t, ts), newClient(t, ts)
	adminEmail, _ := asRole(t, s, admin, store.RoleAdmin)
	otherEmail, _ := asRole(t, s, other, store.RoleUser)
	if r := admin.do("GET", "/admin/users?q="+adminEmail, nil); r.Code != 200 || !strings.Contains(r.Body, adminEmail) {
		t.Fatalf("list: %d %s", r.Code, r.Body)
	}
	var res struct {
		Users []struct{ Email string }
		Total int
	}
	admin.do("GET", "/admin/users?q="+otherEmail[:9], nil).JSON(t, &res)
	if res.Total != 1 || len(res.Users) != 1 || res.Users[0].Email != otherEmail {
		t.Fatalf("search: %+v", res)
	}
}

func TestAdminChangesRoleAndAudits(t *testing.T) {
	ts, s := newTestServer(t)
	admin, other := newClient(t, ts), newClient(t, ts)
	asRole(t, s, admin, store.RoleAdmin)
	_, otherID := asRole(t, s, other, store.RoleUser)
	if r := admin.do("PATCH", "/admin/users/"+otherID, map[string]any{"role": "lawyer"}); r.Code != 200 || !strings.Contains(r.Body, `"role":"lawyer"`) {
		t.Fatalf("patch: %d %s", r.Code, r.Body)
	}
	var a struct{ Entries []store.AuditEntry }
	admin.do("GET", "/admin/audit", nil).JSON(t, &a)
	e := a.Entries[0]
	if e.Action != "user.role" || e.Target != otherID || e.Details["from"] != "user" || e.Details["to"] != "lawyer" {
		t.Fatalf("audit: %+v", e)
	}
}

func TestAdminBlocksUserAndKillsSession(t *testing.T) {
	ts, s := newTestServer(t)
	admin, other := newClient(t, ts), newClient(t, ts)
	asRole(t, s, admin, store.RoleAdmin)
	_, otherID := asRole(t, s, other, store.RoleUser)
	if r := admin.do("PATCH", "/admin/users/"+otherID, map[string]any{"blocked": true}); r.Code != 200 {
		t.Fatalf("block: %d %s", r.Code, r.Body)
	}
	if r := other.do("GET", "/auth/me", nil); !strings.Contains(r.Body, `"user":null`) {
		t.Fatalf("blocked session alive: %s", r.Body)
	}
}

func TestAdminCannotChangeOwnRoleOrBlockSelf(t *testing.T) {
	ts, s := newTestServer(t)
	admin := newClient(t, ts)
	_, id := asRole(t, s, admin, store.RoleAdmin)
	if r := admin.do("PATCH", "/admin/users/"+id, map[string]any{"role": "user"}); r.Code != 400 || !strings.Contains(r.Body, "Нельзя изменить собственную роль") {
		t.Fatalf("self role: %d %s", r.Code, r.Body)
	}
	if r := admin.do("PATCH", "/admin/users/"+id, map[string]any{"blocked": true}); r.Code != 400 || !strings.Contains(r.Body, "Нельзя заблокировать себя") {
		t.Fatalf("self block: %d %s", r.Code, r.Body)
	}
}

func TestAdminValidation(t *testing.T) {
	ts, s := newTestServer(t)
	admin, other := newClient(t, ts), newClient(t, ts)
	asRole(t, s, admin, store.RoleAdmin)
	_, otherID := asRole(t, s, other, store.RoleUser)
	before, _ := s.Store.ListAudit(context.Background(), 1, 0)
	if r := admin.do("PATCH", "/admin/users/"+otherID, map[string]any{"role": "boss"}); r.Code != 400 || !strings.Contains(r.Body, "Неизвестная роль") {
		t.Fatalf("bad role: %d %s", r.Code, r.Body)
	}
	if r := admin.do("PATCH", "/admin/users/01a00000-0000-7000-8000-000000000000", map[string]any{"role": "editor"}); r.Code != 404 || !strings.Contains(r.Body, "Пользователь не найден") {
		t.Fatalf("missing user: %d %s", r.Code, r.Body)
	}
	after, _ := s.Store.ListAudit(context.Background(), 1, 0)
	if len(before) > 0 && len(after) > 0 && after[0].ID != before[0].ID {
		t.Fatal("audit written for a rejected change")
	}
}

func TestAdminStatsDays(t *testing.T) {
	ts, s := newTestServer(t)
	admin := newClient(t, ts)
	asRole(t, s, admin, store.RoleAdmin)
	var st store.Stats
	admin.do("GET", "/admin/stats?days=7", nil).JSON(t, &st)
	if len(st.Days) != 7 {
		t.Fatalf("days: %d", len(st.Days))
	}
	for _, d := range []string{"0", "1000", "abc"} {
		if r := admin.do("GET", "/admin/stats?days="+d, nil); r.Code != 400 {
			t.Fatalf("days=%s: %d", d, r.Code)
		}
	}
}

// Audit 09.12: staff sessions end 12 hours after sign-in or after 2 hours
// idle; a regular user's session is unaffected.
func TestStaffSessionsAreShort(t *testing.T) {
	ts, s := newTestServer(t)
	ctx := context.Background()
	for _, tc := range []struct {
		name, set string
		role      store.Role
		alive     bool
	}{
		{"staff fresh", "", store.RoleLawyer, true},
		{"staff 13h after sign-in", "created_at = now() - interval '13 hours'", store.RoleLawyer, false},
		{"staff 3h idle", "last_seen_at = now() - interval '3 hours'", store.RoleEditor, false},
		{"user 13h after sign-in", "created_at = now() - interval '13 hours', last_seen_at = now() - interval '3 hours'", store.RoleUser, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := newClient(t, ts)
			_, id := asRoleNoMFA(t, s, c, tc.role)
			if tc.set != "" {
				if _, err := s.Store.DB.Exec(ctx, `UPDATE sessions SET `+tc.set+` WHERE user_id = $1`, id); err != nil {
					t.Fatal(err)
				}
			}
			var me struct{ User *publicUser }
			c.do("GET", "/auth/me", nil).JSON(t, &me)
			if (me.User != nil) != tc.alive {
				t.Fatalf("session alive = %v, want %v", me.User != nil, tc.alive)
			}
		})
	}
}

// Audit 09.12: security events reach the admins' chat without personal data.
func TestSecurityNoticesCarryNoPersonalData(t *testing.T) {
	var mu sync.Mutex
	var got []string
	ts, s := newTestServer(t, func(s *Server) {
		s.NotifyAdmins = func(text string, _ func()) {
			mu.Lock()
			got = append(got, text)
			mu.Unlock()
		}
	})
	admin := newClient(t, ts)
	asRole(t, s, admin, store.RoleAdmin)
	target := newClient(t, ts)
	email, id := asRoleNoMFA(t, s, target, store.RoleUser)
	if r := admin.do("PATCH", "/admin/users/"+id, map[string]any{"role": "lawyer"}); r.Code != 200 {
		t.Fatalf("role: %d %s", r.Code, r.Body)
	}
	var notice string
	for i := 0; i < 100 && notice == ""; i++ {
		mu.Lock()
		for _, g := range got {
			if strings.Contains(g, "роль изменена: user → lawyer") {
				notice = g
			}
		}
		mu.Unlock()
		time.Sleep(20 * time.Millisecond)
	}
	if notice == "" {
		t.Fatalf("no role notice in %q", got)
	}
	if strings.Contains(notice, email) || strings.Contains(notice, "Тест") {
		t.Fatalf("notice carries personal data: %s", notice)
	}
}
