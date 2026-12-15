package store

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestRoleDefaultsToUser(t *testing.T) {
	s := newStore(t)
	u, err := s.CreateUser(context.Background(), uniqueEmail(), "R", "h")
	if err != nil {
		t.Fatal(err)
	}
	if u.Role != RoleUser || u.BlockedAt != nil {
		t.Fatalf("role=%q blocked=%v", u.Role, u.BlockedAt)
	}
}

func TestSetRoleAndBlock(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	u, _ := s.CreateUser(ctx, uniqueEmail(), "B", "h")
	u2, err := s.SetRole(ctx, u.ID, RoleAdmin)
	if err != nil || u2.Role != RoleAdmin {
		t.Fatalf("set role: %v %q", err, u2.Role)
	}
	tok, _, _ := s.CreateSession(ctx, u.ID)
	b, err := s.SetBlocked(ctx, u.ID, true)
	if err != nil || b.BlockedAt == nil {
		t.Fatalf("block: %v", err)
	}
	if _, err := s.SessionByToken(ctx, tok); !errors.Is(err, ErrNotFound) {
		t.Fatal("blocked user's session must be gone")
	}
	ub, err := s.SetBlocked(ctx, u.ID, false)
	if err != nil || ub.BlockedAt != nil {
		t.Fatalf("unblock: %v", err)
	}
}

func TestListUsersSearchIsLiteral(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	tag := uuid.NewString()[:6]
	_, _ = s.CreateUser(ctx, "a%b"+tag+"@test.ru", "", "h")
	_, _ = s.CreateUser(ctx, "axb"+tag+"@test.ru", "", "h")
	rows, total, err := s.ListUsers(ctx, "a%b"+tag, 50, 0)
	if err != nil || len(rows) != 1 || total != 1 {
		t.Fatalf("literal search: %v rows=%d total=%d", err, len(rows), total)
	}
	if _, _, err := s.ListUsers(ctx, "'", 50, 0); err != nil {
		t.Fatalf("quote search: %v", err)
	}
}

func TestListUsersCountsDocuments(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	email := uniqueEmail()
	u, _ := s.CreateUser(ctx, email, "", "h")
	for i := 0; i < 2; i++ {
		_, _ = s.CreateDocument(ctx, u.ID, "zaym", 1, "Д", json.RawMessage(`{}`), json.RawMessage(`{}`))
	}
	rows, total, err := s.ListUsers(ctx, email, 50, 0)
	if err != nil || total < 1 || len(rows) != 1 || rows[0].Documents != 2 {
		t.Fatalf("documents count: %v %+v", err, rows)
	}
}

func TestStatsHasEveryDay(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	_, _ = s.CreateUser(ctx, uniqueEmail(), "", "h")
	st, err := s.Stats(ctx, 7)
	if err != nil {
		t.Fatal(err)
	}
	if len(st.Days) != 7 || st.Days[6].Day != time.Now().UTC().Format("2006-01-02") || st.Totals.Users < 1 {
		t.Fatalf("stats: %+v", st)
	}
}

func TestAuditRoundTrip(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	actor, _ := s.CreateUser(ctx, uniqueEmail(), "", "h")
	target := uuid.NewString()
	if err := s.AddAudit(ctx, actor.ID, "user.role", target, map[string]any{"role": "editor"}); err != nil {
		t.Fatal(err)
	}
	// Other packages' tests write to the same journal at the same time: find
	// this test's entry by its actor, not as the newest one.
	all, err := s.ListAudit(ctx, 200, 0)
	if err != nil {
		t.Fatal(err)
	}
	var mine []AuditEntry
	for _, e := range all {
		if e.ActorEmail == actor.Email {
			mine = append(mine, e)
		}
	}
	if len(mine) != 1 || mine[0].Target != target || mine[0].Action != "user.role" || mine[0].Details["role"] != "editor" {
		t.Fatalf("audit: %+v", mine)
	}
}

// The journal names the account an action was about (role, block, 2FA
// reset), not only its id: ids are shown nowhere else in the admin.
func TestAuditShowsTargetEmail(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	actor, _ := s.CreateUser(ctx, uniqueEmail(), "", "h")
	target, _ := s.CreateUser(ctx, uniqueEmail(), "", "h")
	if err := s.AddAudit(ctx, actor.ID, "user.block", target.ID.String(), nil); err != nil {
		t.Fatal(err)
	}
	if err := s.AddAudit(ctx, actor.ID, "template.publish", "arenda", nil); err != nil {
		t.Fatal(err)
	}
	// Other packages' tests write to the same journal at the same time:
	// pick this test's two entries by their actor, newest first.
	all, err := s.ListAudit(ctx, 200, 0)
	if err != nil {
		t.Fatal(err)
	}
	var list []AuditEntry
	for _, e := range all {
		if e.ActorEmail == actor.Email {
			list = append(list, e)
		}
	}
	if len(list) != 2 {
		t.Fatalf("audit: %+v", list)
	}
	if list[0].Action != "template.publish" || list[0].TargetEmail != "" {
		t.Fatalf("a template target has no email: %+v", list[0])
	}
	if list[1].Action != "user.block" || list[1].TargetEmail != target.Email {
		t.Fatalf("target email = %q, want %q", list[1].TargetEmail, target.Email)
	}
}

func TestSetRoleUnknownUser(t *testing.T) {
	s := newStore(t)
	if _, err := s.SetRole(context.Background(), uuid.New(), RoleAdmin); !errors.Is(err, ErrNotFound) {
		t.Fatalf("want ErrNotFound, got %v", err)
	}
}

func TestSetRoleByEmail(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	email := "upper" + uuid.NewString()[:6] + "@test.ru"
	_, _ = s.CreateUser(ctx, email, "", "h")
	u, err := s.SetRoleByEmail(ctx, "  "+strings.ToUpper(email)+" ", RoleAdmin)
	if err != nil || u.Role != RoleAdmin {
		t.Fatalf("by email: %v %q", err, u.Role)
	}
	if _, err := s.SetRoleByEmail(ctx, "nobody-"+uuid.NewString()+"@test.ru", RoleAdmin); !errors.Is(err, ErrNotFound) {
		t.Fatalf("unknown email: %v", err)
	}
}

func TestAdminUpdateUserIsAtomicWithAudit(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	admin, _ := s.CreateUser(ctx, uniqueEmail(), "", "h")
	u, _ := s.CreateUser(ctx, uniqueEmail(), "", "h")
	tok, _, _ := s.CreateSession(ctx, u.ID)
	lawyer, blocked := RoleLawyer, true

	// The audit insert fails (unknown actor violates the FK): nothing may change.
	if _, err := s.AdminUpdateUser(ctx, uuid.New(), u.ID, &lawyer, &blocked); err == nil {
		t.Fatal("expected error when the audit entry cannot be written")
	}
	cur, _ := s.UserByID(ctx, u.ID)
	if cur.Role != RoleUser || cur.BlockedAt != nil {
		t.Fatalf("change applied without audit: %+v", cur)
	}
	if _, err := s.SessionByToken(ctx, tok); err != nil {
		t.Fatal("session deleted although the change was rolled back")
	}

	// Real actor: role and block applied together, two audit entries, sessions gone.
	got, err := s.AdminUpdateUser(ctx, admin.ID, u.ID, &lawyer, &blocked)
	if err != nil || got.Role != RoleLawyer || got.BlockedAt == nil {
		t.Fatalf("update: %v %+v", err, got)
	}
	if _, err := s.SessionByToken(ctx, tok); !errors.Is(err, ErrNotFound) {
		t.Fatal("blocked user's session survived")
	}
	list, _ := s.ListAudit(ctx, 2, 0)
	if len(list) != 2 || list[0].Action != "user.block" || list[1].Action != "user.role" || list[1].Details["from"] != "user" {
		t.Fatalf("audit: %+v", list)
	}
	if _, err := s.AdminUpdateUser(ctx, admin.ID, uuid.New(), &lawyer, nil); !errors.Is(err, ErrNotFound) {
		t.Fatalf("unknown user: %v", err)
	}
}

func TestListUsersDoesNotOpenAccountsOutsideRequestedPage(t *testing.T) {
	s := newStore(t)
	ctx := t.Context()
	old, err := s.CreateUser(ctx, uniqueEmail(), "Old", "h")
	if err != nil {
		t.Fatal(err)
	}
	newest, err := s.CreateUser(ctx, uniqueEmail(), "Newest", "h")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = s.DB.Exec(context.Background(), `DELETE FROM users WHERE id = $1 OR id = $2`, old.ID, newest.ID)
	})
	if _, err := s.DB.Exec(ctx, `UPDATE users SET name_enc = decode('ff','hex'), created_at='2000-01-01' WHERE id = $1`, old.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.DB.Exec(ctx, `UPDATE users SET created_at='2100-01-01' WHERE id = $1`, newest.ID); err != nil {
		t.Fatal(err)
	}
	rows, total, err := s.ListUsers(ctx, "", 1, 0)
	if err != nil || len(rows) != 1 || rows[0].ID != newest.ID || total < 2 {
		t.Fatalf("looked outside the requested page: %+v, %d, %v", rows, total, err)
	}
}
