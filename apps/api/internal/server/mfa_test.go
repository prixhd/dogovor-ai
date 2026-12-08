package server

import (
	"context"
	"encoding/base32"
	"encoding/json"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/dogovor-ai/api/internal/config"
	"github.com/dogovor-ai/api/internal/mfa"
	"github.com/dogovor-ai/api/internal/store"
)

const testPassword = "надёжный-пароль"

// enrolMFA runs setup and enable for the client's user; returns the secret
// and the backup codes.
func enrolMFA(t *testing.T, c *client) ([]byte, []string) {
	t.Helper()
	r := c.do("POST", "/auth/mfa/setup", map[string]string{"token": c.mfaToken()})
	if r.Code != 200 {
		t.Fatalf("setup: %d %s", r.Code, r.Body)
	}
	var setup struct{ Secret, URL string }
	r.JSON(t, &setup)
	secret, err := b32decode(setup.Secret)
	if err != nil || !strings.HasPrefix(setup.URL, "otpauth://totp/") {
		t.Fatalf("setup body: %s", r.Body)
	}
	r = c.do("POST", "/auth/mfa/enable", map[string]string{"code": mfa.Code(secret, mfa.Step(time.Now())), "token": c.mfaToken()})
	if r.Code != 200 {
		t.Fatalf("enable: %d %s", r.Code, r.Body)
	}
	var en struct{ BackupCodes []string }
	r.JSON(t, &en)
	return secret, en.BackupCodes
}

// newSession opens a second, independent session for the same account.
func newSession(t *testing.T, c *client, email string) *client {
	t.Helper()
	jar, _ := cookiejar.New(nil)
	c2 := &client{t: t, base: c.base, http: &http.Client{Jar: jar}, ip: c.ip}
	if r := c2.do("POST", "/auth/login", map[string]string{"email": email, "password": testPassword}); r.Code != 200 {
		t.Fatalf("login: %d %s", r.Code, r.Body)
	}
	return c2
}

func TestAdminNeedsMFA(t *testing.T) {
	ts, s := newTestServer(t)
	paths := map[store.Role]string{
		store.RoleAdmin:  "/admin/users",
		store.RoleEditor: "/admin/articles",
		store.RoleLawyer: "/admin/templates",
	}
	for role, path := range paths {
		c := newClient(t, ts)
		asRoleNoMFA(t, s, c, role)
		r := c.do("GET", path, nil)
		if r.Code != 403 || !strings.Contains(r.Body, `"mfa_required"`) || !strings.Contains(r.Body, `"enrolled":false`) {
			t.Errorf("%s %s: %d %s", role, path, r.Code, r.Body)
		}
	}
	u := newClient(t, ts)
	asRole(t, s, u, store.RoleUser)
	if r := u.do("GET", "/admin/users", nil); r.Code != 404 {
		t.Errorf("user: %d", r.Code)
	}
	if r := u.do("POST", "/auth/mfa/setup", nil); r.Code != 404 {
		t.Errorf("user setup: %d", r.Code)
	}
}

func TestMFAEnrolFlow(t *testing.T) {
	ts, s := newTestServer(t)
	c := newClient(t, ts)
	asRoleNoMFA(t, s, c, store.RoleAdmin)
	var st struct {
		Enrolled, Verified bool
		BackupLeft         int
	}
	c.do("GET", "/auth/mfa", nil).JSON(t, &st)
	if st.Enrolled || st.Verified {
		t.Fatalf("before: %+v", st)
	}
	_, codes := enrolMFA(t, c)
	if len(codes) != 10 {
		t.Fatalf("codes: %v", codes)
	}
	if r := c.do("GET", "/admin/users", nil); r.Code != 200 {
		t.Fatalf("after enable: %d %s", r.Code, r.Body)
	}
	c.do("GET", "/auth/mfa", nil).JSON(t, &st)
	if !st.Enrolled || !st.Verified || st.BackupLeft != 10 {
		t.Fatalf("after: %+v", st)
	}
	if r := c.do("POST", "/auth/mfa/setup", map[string]string{"token": c.mfaToken()}); r.Code != 409 {
		t.Fatalf("setup after enable: %d", r.Code)
	}
	var res struct{ Entries []struct{ Action string } }
	c.do("GET", "/admin/audit", nil).JSON(t, &res)
	found := false
	for _, a := range res.Entries {
		found = found || a.Action == "mfa.enable"
	}
	if !found {
		t.Fatalf("no mfa.enable in audit: %+v", res.Entries)
	}
}

func TestMFASetupTwiceBeforeEnable(t *testing.T) {
	ts, s := newTestServer(t)
	c := newClient(t, ts)
	asRoleNoMFA(t, s, c, store.RoleLawyer)
	var first, second struct{ Secret string }
	c.do("POST", "/auth/mfa/setup", map[string]string{"token": c.mfaToken()}).JSON(t, &first)
	c.do("POST", "/auth/mfa/setup", map[string]string{"token": c.mfaToken()}).JSON(t, &second)
	old, _ := b32decode(first.Secret)
	if r := c.do("POST", "/auth/mfa/enable", map[string]string{"code": mfa.Code(old, mfa.Step(time.Now())), "token": c.mfaToken()}); r.Code != 400 {
		t.Fatalf("code from replaced secret: %d %s", r.Code, r.Body)
	}
}

func TestMFAReplayRejected(t *testing.T) {
	ts, s := newTestServer(t)
	c := newClient(t, ts)
	email, id := asRoleNoMFA(t, s, c, store.RoleEditor)
	secret, _ := enrolMFA(t, c)
	// Pin the last used step so the test does not depend on 30-second boundaries.
	now := mfa.Step(time.Now())
	if _, err := s.DB.Exec(context.Background(), `UPDATE user_mfa SET last_step = $2 WHERE user_id = $1`, uuid.MustParse(id), now); err != nil {
		t.Fatal(err)
	}
	c2 := newSession(t, c, email)
	if r := c2.do("POST", "/auth/mfa/verify", map[string]string{"code": mfa.Code(secret, now)}); r.Code != 400 {
		t.Fatalf("used step accepted again: %d", r.Code)
	}
	next := mfa.Code(secret, now+1)
	if r := c2.do("POST", "/auth/mfa/verify", map[string]string{"code": next[:3] + " " + next[3:]}); r.Code != 204 {
		t.Fatalf("next code (typed with a space): %d %s", r.Code, r.Body)
	}
	c3 := newSession(t, c, email)
	if r := c3.do("POST", "/auth/mfa/verify", map[string]string{"code": next}); r.Code != 400 {
		t.Fatalf("replayed code: %d", r.Code)
	}
	if r := c3.do("GET", "/admin/articles", nil); r.Code != 403 {
		t.Fatalf("unverified session reached admin: %d", r.Code)
	}
}

func TestMFABackupCode(t *testing.T) {
	ts, s := newTestServer(t)
	c := newClient(t, ts)
	email, _ := asRoleNoMFA(t, s, c, store.RoleAdmin)
	_, codes := enrolMFA(t, c)
	c2 := newSession(t, c, email)
	typed := strings.ToLower(codes[0][:5]) + "-" + codes[0][5:]
	if r := c2.do("POST", "/auth/mfa/verify", map[string]string{"code": typed}); r.Code != 204 {
		t.Fatalf("backup code: %d %s", r.Code, r.Body)
	}
	if r := c2.do("GET", "/admin/users", nil); r.Code != 200 {
		t.Fatalf("after backup code: %d", r.Code)
	}
	c3 := newSession(t, c, email)
	if r := c3.do("POST", "/auth/mfa/verify", map[string]string{"code": codes[0]}); r.Code != 400 {
		t.Fatalf("backup code reused: %d", r.Code)
	}
	var st struct{ BackupLeft int }
	c2.do("GET", "/auth/mfa", nil).JSON(t, &st)
	if st.BackupLeft != 9 {
		t.Fatalf("left %d", st.BackupLeft)
	}
}

func TestMFARegenerateBackupCodes(t *testing.T) {
	ts, s := newTestServer(t)
	c := newClient(t, ts)
	email, _ := asRoleNoMFA(t, s, c, store.RoleAdmin)
	secret, old := enrolMFA(t, c)
	r := c.do("POST", "/auth/mfa/backup-codes", map[string]string{"code": mfa.Code(secret, mfa.Step(time.Now())+1)})
	if r.Code != 200 {
		t.Fatalf("regenerate: %d %s", r.Code, r.Body)
	}
	var res struct{ BackupCodes []string }
	r.JSON(t, &res)
	if len(res.BackupCodes) != 10 || res.BackupCodes[0] == old[0] {
		t.Fatalf("codes: %v", res.BackupCodes)
	}
	c2 := newSession(t, c, email)
	if r := c2.do("POST", "/auth/mfa/verify", map[string]string{"code": old[1]}); r.Code != 400 {
		t.Fatalf("old backup code still works: %d", r.Code)
	}
	if r := c.do("POST", "/auth/mfa/backup-codes", map[string]string{"code": res.BackupCodes[0]}); r.Code != 400 {
		t.Fatalf("regenerate with a backup code: %d", r.Code)
	}
}

func TestMFAStaleConfirmation(t *testing.T) {
	ts, s := newTestServer(t)
	c := newClient(t, ts)
	_, id := asRole(t, s, c, store.RoleAdmin)
	if _, err := s.DB.Exec(context.Background(), `UPDATE sessions SET mfa_at = now() - interval '13 hours' WHERE user_id = $1`, uuid.MustParse(id)); err != nil {
		t.Fatal(err)
	}
	r := c.do("GET", "/admin/users", nil)
	if r.Code != 403 || !strings.Contains(r.Body, `"enrolled":true`) {
		t.Fatalf("stale: %d %s", r.Code, r.Body)
	}
}

func TestMFAAttemptLimit(t *testing.T) {
	ts, s := newTestServer(t)
	c := newClient(t, ts)
	asRoleNoMFA(t, s, c, store.RoleAdmin)
	c.do("POST", "/auth/mfa/setup", map[string]string{"token": c.mfaToken()})
	for i := 0; i < 5; i++ {
		if r := c.do("POST", "/auth/mfa/enable", map[string]string{"code": "000000", "token": c.mfaToken()}); r.Code != 400 {
			t.Fatalf("attempt %d: %d", i, r.Code)
		}
	}
	if r := c.do("POST", "/auth/mfa/enable", map[string]string{"code": "000000", "token": c.mfaToken()}); r.Code != 429 {
		t.Fatalf("6th attempt: %d", r.Code)
	}
}

func TestAdminResetsMFA(t *testing.T) {
	ts, s := newTestServer(t)
	admin, lawyer := newClient(t, ts), newClient(t, ts)
	_, adminID := asRole(t, s, admin, store.RoleAdmin)
	_, lawyerID := asRole(t, s, lawyer, store.RoleLawyer)
	if r := admin.do("POST", "/admin/users/"+adminID+"/mfa-reset", nil); r.Code != 400 || !strings.Contains(r.Body, "self_mfa") {
		t.Fatalf("self reset: %d %s", r.Code, r.Body)
	}
	if r := admin.do("POST", "/admin/users/"+uuid.NewString()+"/mfa-reset", nil); r.Code != 404 {
		t.Fatalf("unknown user: %d", r.Code)
	}
	if r := lawyer.do("POST", "/admin/users/"+adminID+"/mfa-reset", nil); r.Code != 404 {
		t.Fatalf("lawyer resets admin: %d", r.Code)
	}
	if r := admin.do("POST", "/admin/users/"+lawyerID+"/mfa-reset", nil); r.Code != 204 {
		t.Fatalf("reset: %d %s", r.Code, r.Body)
	}
	if r := lawyer.do("GET", "/auth/me", nil); !strings.Contains(r.Body, `"user":null`) {
		t.Fatalf("lawyer session survived: %s", r.Body)
	}
	var res struct {
		Entries []struct{ Action, Target string }
	}
	admin.do("GET", "/admin/audit", nil).JSON(t, &res)
	found := false
	for _, e := range res.Entries {
		found = found || (e.Action == "mfa.reset" && e.Target == lawyerID)
	}
	if !found {
		t.Fatalf("no mfa.reset in audit: %+v", res.Entries)
	}
	var users struct {
		Users []struct {
			ID  string
			MFA bool
		}
	}
	admin.do("GET", "/admin/users?q=", nil).JSON(t, &users)
	for _, u := range users.Users {
		if u.ID == lawyerID && u.MFA {
			t.Fatal("lawyer still shown with 2FA")
		}
		if u.ID == adminID && !u.MFA {
			t.Fatal("admin shown without 2FA")
		}
	}
}

func b32decode(s string) ([]byte, error) {
	return base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(s)
}

func TestMFAConfirmRotatesSession(t *testing.T) {
	ts, s := newTestServer(t)
	c := newClient(t, ts)
	asRoleNoMFA(t, s, c, store.RoleAdmin)
	before := sessionToken(t, c)
	enrolMFA(t, c)
	after := sessionToken(t, c)
	if before == "" || after == "" || before == after {
		t.Fatalf("session token not rotated: %q -> %q", before, after)
	}
	if _, err := s.Store.SessionByToken(context.Background(), before); err == nil {
		t.Fatal("pre-2FA token still valid")
	}
	if r := c.do("GET", "/admin/users", nil); r.Code != 200 {
		t.Fatalf("rotated session: %d", r.Code)
	}
}

func sessionToken(t *testing.T, c *client) string {
	t.Helper()
	req, _ := http.NewRequest("GET", c.base, nil)
	for _, ck := range c.http.Jar.Cookies(req.URL) {
		if ck.Name == sessionCookie {
			return ck.Value
		}
	}
	return ""
}

func TestMFAPromotionDuringSession(t *testing.T) {
	ts, s := newTestServer(t)
	c := newClient(t, ts)
	_, id := asRole(t, s, c, store.RoleUser)
	if _, err := s.Store.SetRole(context.Background(), uuid.MustParse(id), store.RoleAdmin); err != nil {
		t.Fatal(err)
	}
	if r := c.do("GET", "/admin/users", nil); r.Code != 403 || !strings.Contains(r.Body, "mfa_required") {
		t.Fatalf("promoted in a live session: %d %s", r.Code, r.Body)
	}
}

func TestMFARequiredAfterYandexSignIn(t *testing.T) {
	email := uniqueEmail()
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/token":
			_, _ = w.Write([]byte(`{"access_token":"tok"}`))
		case "/info":
			_ = json.NewEncoder(w).Encode(map[string]string{"id": "ya-" + email, "default_email": email, "real_name": "Юрист"})
		}
	}))
	defer fake.Close()
	ts, s := newTestServer(t, func(s *Server) {
		s.Cfg.YandexClientID, s.Cfg.YandexClientSecret = "id", "secret"
		s.Yandex = YandexEndpoints{Authorize: fake.URL + "/authorize", Token: fake.URL + "/token", Info: fake.URL + "/info"}
	})
	c := newClient(t, ts)
	loc := c.do("GET", "/auth/yandex/start", nil).Header.Get("Location")
	c.do("GET", "/auth/yandex/callback?code=good&state="+loc[strings.Index(loc, "state=")+6:], nil)
	u, err := s.Store.UserByEmail(context.Background(), email)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Store.SetRole(context.Background(), u.ID, store.RoleLawyer); err != nil {
		t.Fatal(err)
	}
	if r := c.do("GET", "/admin/templates", nil); r.Code != 403 || !strings.Contains(r.Body, "mfa_required") {
		t.Fatalf("yandex staff without 2FA: %d %s", r.Code, r.Body)
	}
}

func TestMFAConcurrentSameCode(t *testing.T) {
	ts, s := newTestServer(t)
	c := newClient(t, ts)
	email, id := asRoleNoMFA(t, s, c, store.RoleAdmin)
	secret, _ := enrolMFA(t, c)
	now := mfa.Step(time.Now())
	_, _ = s.DB.Exec(context.Background(), `UPDATE user_mfa SET last_step = $2 WHERE user_id = $1`, uuid.MustParse(id), now)
	code := mfa.Code(secret, now+1)
	clients := []*client{newSession(t, c, email), newSession(t, c, email), newSession(t, c, email)}
	codes := make([]int, len(clients))
	var wg sync.WaitGroup
	for i, cl := range clients {
		wg.Add(1)
		go func() {
			defer wg.Done()
			codes[i] = cl.do("POST", "/auth/mfa/verify", map[string]string{"code": code}).Code
		}()
	}
	wg.Wait()
	ok := 0
	for _, code := range codes {
		if code == 204 {
			ok++
		}
	}
	if ok != 1 {
		t.Fatalf("one code accepted %d times: %v", ok, codes)
	}
}

func TestMFAEndpointsNeedCSRFAndAreNotCached(t *testing.T) {
	ts, s := newTestServer(t)
	c := newClient(t, ts)
	asRoleNoMFA(t, s, c, store.RoleAdmin)
	if r := c.do("POST", "/auth/mfa/setup", nil, "X-CSRF-Token", "forged"); r.Code != 403 {
		t.Fatalf("setup without CSRF: %d", r.Code)
	}
	for _, r := range []resp{c.do("POST", "/auth/mfa/setup", nil), c.do("GET", "/auth/mfa", nil), c.do("GET", "/admin/users", nil)} {
		if r.Header.Get("Cache-Control") != "no-store" {
			t.Errorf("Cache-Control %q on %d %s", r.Header.Get("Cache-Control"), r.Code, r.Body)
		}
	}
}

func TestMFAKeyChangeLetsStaffEnrolAgain(t *testing.T) {
	ts, s := newTestServer(t)
	c := newClient(t, ts)
	email, _ := asRoleNoMFA(t, s, c, store.RoleAdmin)
	_, codes := enrolMFA(t, c)
	other, err := mfa.NewSealer("b3RoZXIta2V5LWZvci0yZmEtdGVzdHMtMzJieXRlcyE=")
	if err != nil {
		t.Fatal(err)
	}
	s.MFA = other // the operator replaced MFA_KEY
	c2 := newSession(t, c, email)
	if r := c2.do("POST", "/auth/mfa/verify", map[string]string{"code": codes[0]}); r.Code != 409 {
		t.Fatalf("old backup code after key change: %d %s", r.Code, r.Body)
	}
	var st struct{ Enrolled bool }
	c2.do("GET", "/auth/mfa", nil).JSON(t, &st)
	if st.Enrolled {
		t.Fatal("void enrolment still reported")
	}
	enrolMFA(t, c2)
	if r := c2.do("GET", "/admin/users", nil); r.Code != 200 {
		t.Fatalf("after re-enrolment: %d", r.Code)
	}
}

func TestMFADailyCapAndFailuresAudited(t *testing.T) {
	ts, s := newTestServer(t)
	c := newClient(t, ts)
	_, id := asRoleNoMFA(t, s, c, store.RoleAdmin)
	c.do("POST", "/auth/mfa/setup", map[string]string{"token": c.mfaToken()})
	if r := c.do("POST", "/auth/mfa/enable", map[string]string{"code": "000000", "token": c.mfaToken()}); r.Code != 400 {
		t.Fatalf("wrong code: %d", r.Code)
	}
	var n int
	_ = s.DB.QueryRow(context.Background(), `SELECT count(*) FROM admin_audit WHERE action = 'mfa.fail' AND target = $1`, id).Scan(&n)
	if n != 1 {
		t.Fatalf("mfa.fail entries: %d", n)
	}
	for i := 0; i < mfaDaily; i++ {
		_, _ = s.Store.Hit(context.Background(), "mfa-day:"+id, mfaDaily, mfaDailyWin)
	}
	if r := c.do("POST", "/auth/mfa/enable", map[string]string{"code": "000000", "token": c.mfaToken()}); r.Code != 429 {
		t.Fatalf("daily cap: %d", r.Code)
	}
}

func TestDevMFAKeyRefusedWithSecureCookies(t *testing.T) {
	_, err := New(config.Config{MFAKey: mfa.DevKey, CookieSecure: true}, nil, nil)
	if err == nil || !strings.Contains(err.Error(), "development key") {
		t.Fatalf("dev key accepted in production: %v", err)
	}
}

// Audit 09.12: a password alone does not let someone enrol their own app as
// a staff member's second factor; the one-time link goes to the account's
// email and works for that account only, once.
func TestMFAEnrolNeedsTheEmailedLink(t *testing.T) {
	ts, s := newTestServer(t)
	c := newClient(t, ts)
	email, id := asRoleNoMFA(t, s, c, store.RoleAdmin)
	for _, body := range []any{nil, map[string]string{}, map[string]string{"token": "guess"}} {
		if r := c.do("POST", "/auth/mfa/setup", body); r.Code != 403 && r.Code != 400 {
			t.Fatalf("setup without the link (%v): %d %s", body, r.Code, r.Body)
		}
	}
	other := newClient(t, ts)
	asRoleNoMFA(t, s, other, store.RoleLawyer)
	if r := c.do("POST", "/auth/mfa/setup", map[string]string{"token": other.mfaToken()}); r.Code != 403 {
		t.Fatalf("someone else's link: %d %s", r.Code, r.Body)
	}
	secret, _ := enrolMFA(t, c)
	if len(secret) == 0 {
		t.Fatal("no secret")
	}
	// The link is spent: after a reset the same link does not open enrolment.
	if err := s.Store.ResetMFA(context.Background(), uuid.MustParse(id)); err != nil {
		t.Fatal(err)
	}
	c2 := newSession(t, c, email)
	if r := c2.do("POST", "/auth/mfa/setup", map[string]string{"token": c.enrol}); r.Code != 403 {
		t.Fatalf("spent link reused: %d %s", r.Code, r.Body)
	}
}
