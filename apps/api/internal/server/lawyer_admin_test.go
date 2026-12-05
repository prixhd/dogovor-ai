package server

import (
	"context"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/dogovor-ai/api/internal/mail"
	"github.com/dogovor-ai/api/internal/store"
)

// lawyerSent creates a request as a fresh user and returns that user's
// client, email and the request id.
func lawyerSent(t *testing.T, c *client, slug string, data map[string]any) string {
	t.Helper()
	var out lawyerCreated
	r := c.do("POST", "/lawyer/requests", map[string]any{"templateSlug": slug, "data": data, "message": "Посмотрите п. 2", "partial": true})
	r.JSON(t, &out)
	if r.Code != 201 {
		t.Fatalf("%d %s", r.Code, r.Body)
	}
	return out.Request.ID
}

func TestAdminLawyerForbiddenForOthers(t *testing.T) {
	_, s, _, ts := lawyerServerTS(t)
	owner := newClient(t, ts)
	owner.register()
	id := lawyerSent(t, owner, lawyerSlug, nil)
	for _, role := range []store.Role{store.RoleUser, store.RoleEditor} {
		c := newClient(t, ts)
		asRole(t, s, c, role)
		for _, r := range []resp{
			c.do("GET", "/admin/lawyer-requests", nil),
			c.do("GET", "/admin/lawyer-requests/"+id, nil),
			c.do("POST", "/admin/lawyer-requests/"+id+"/messages", map[string]any{"text": "x"}),
			c.do("PATCH", "/admin/lawyer-requests/"+id, map[string]any{"status": "closed"}),
		} {
			if r.Code != 403 && r.Code != 404 {
				t.Fatalf("%s: %d %s", role, r.Code, r.Body)
			}
		}
	}
}

func TestAdminLawyerViewAudited(t *testing.T) {
	user, s, _, ts := lawyerServerTS(t)
	id := lawyerSent(t, user, lawyerSlug, map[string]any{"employer.name": "ООО Секрет"})
	admin := newClient(t, ts)
	asRole(t, s, admin, store.RoleAdmin)
	var list struct {
		Requests []struct {
			ID     string `json:"id"`
			Unread int    `json:"unread"`
		} `json:"requests"`
	}
	admin.do("GET", "/admin/lawyer-requests?status=new", nil).JSON(t, &list)
	found := false
	for _, x := range list.Requests {
		found = found || (x.ID == id && x.Unread == 1)
	}
	if !found {
		t.Fatalf("not in list: %+v", list)
	}
	r := admin.do("GET", "/admin/lawyer-requests/"+id, nil)
	if r.Code != 200 || !strings.Contains(r.Body, "ООО Секрет") || !strings.Contains(r.Body, `"document"`) {
		t.Fatalf("%d %s", r.Code, r.Body)
	}
	entries, err := s.Store.ListAudit(context.Background(), 50, 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if e.Action == "lawyer_request.view" && e.Target == id {
			b := strings.ToLower(e.Target + " " + fmt.Sprint(e.Details))
			if strings.Contains(b, "секрет") || strings.Contains(b, "посмотрите") {
				t.Fatalf("audit holds data: %s", b)
			}
			return
		}
	}
	t.Fatal("view not audited")
}

func TestAdminLawyerOldTemplateVersion(t *testing.T) {
	user, s, _, ts := lawyerServerTS(t)
	slug := testTemplate(t, s.Templates, s.Store, "zaym")
	id := lawyerSent(t, user, slug, fixtureFor(t, "zaym"))
	publishCopy(t, s.Templates, s.Store, slug, `text: "ДОГОВОР ЗАЙМА" }`, `text: "ДОГОВОР ЗАЙМА (ред. 2)" }`)
	admin := newClient(t, ts)
	asRole(t, s, admin, store.RoleAdmin)
	r := admin.do("GET", "/admin/lawyer-requests/"+id, nil)
	if r.Code != 200 || !strings.Contains(r.Body, "ДОГОВОР ЗАЙМА") || strings.Contains(r.Body, "ред. 2") {
		t.Fatalf("%d %s", r.Code, r.Body)
	}
}

func TestAdminLawyerReplyMails(t *testing.T) {
	_, s, _, ts := lawyerServerTS(t)
	user := newClient(t, ts)
	email := user.register()
	id := lawyerSent(t, user, lawyerSlug, nil)
	admin := newClient(t, ts)
	asRole(t, s, admin, store.RoleAdmin)
	if r := admin.do("POST", "/admin/lawyer-requests/"+id+"/messages", map[string]any{"text": "Пункт 2 лучше переписать"}); r.Code != 201 {
		t.Fatalf("%d %s", r.Code, r.Body)
	}
	var th struct {
		Request  struct{ Status string } `json:"request"`
		Messages []struct{ Author, Text string }
	}
	user.do("GET", "/lawyer/requests/"+id, nil).JSON(t, &th)
	if th.Request.Status != "answered" || len(th.Messages) != 2 || th.Messages[1].Author != "staff" {
		t.Fatalf("thread %+v", th)
	}
	m := waitMailSubject(t, user, email, "Юрист ответил на ваше обращение")
	if !strings.Contains(m.Text, "http://app.test/account/lawyer") || strings.Contains(m.Text, "переписать") {
		t.Fatalf("email: %s", m.Text)
	}
	if r := admin.do("PATCH", "/admin/lawyer-requests/"+id, map[string]any{"status": "closed"}); r.Code != 200 {
		t.Fatalf("close: %d %s", r.Code, r.Body)
	}
	if r := admin.do("PATCH", "/admin/lawyer-requests/"+id, map[string]any{"status": "answered"}); r.Code != 400 {
		t.Fatalf("bad status: %d", r.Code)
	}
	entries, _ := s.Store.ListAudit(context.Background(), 50, 0)
	seen := map[string]bool{}
	for _, e := range entries {
		if e.Target == id {
			seen[e.Action] = true
		}
	}
	if !seen["lawyer_request.reply"] || !seen["lawyer_request.status"] {
		t.Fatalf("audit %v", seen)
	}
}

func TestAdminLawyerReplyDeleted404(t *testing.T) {
	user, s, _, ts := lawyerServerTS(t)
	id := lawyerSent(t, user, lawyerSlug, nil)
	admin := newClient(t, ts)
	asRole(t, s, admin, store.RoleAdmin)
	user.do("DELETE", "/lawyer/requests/"+id, nil)
	for _, r := range []resp{
		admin.do("POST", "/admin/lawyer-requests/"+id+"/messages", map[string]any{"text": "Ответ"}),
		admin.do("GET", "/admin/lawyer-requests/"+id, nil),
		admin.do("PATCH", "/admin/lawyer-requests/"+id, map[string]any{"status": "closed"}),
	} {
		if r.Code != 404 {
			t.Fatalf("%d %s", r.Code, r.Body)
		}
	}
}

// waitMailSubject waits for an email with the subject to the address.
func waitMailSubject(t *testing.T, c *client, to, subject string) mail.Message {
	t.Helper()
	v, _ := mailers.Load(c.base)
	for i := 0; i < 250; i++ {
		if m, ok := v.(*mail.Memory).Last(to); ok && m.Subject == subject {
			return m
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("no email %q to %s", subject, to)
	return mail.Message{}
}

// Owner decision 06.12: the lawyer answers requests to the lawyer under the
// «Юрист» role, and sees nothing of the support topic.
func TestLawyerRoleAnswersLawyerRequestsOnly(t *testing.T) {
	user, s, _, ts := lawyerServerTS(t)
	toLawyer := lawyerSent(t, user, lawyerSlug, map[string]any{"employer.name": "ООО Ромашка"})
	var sup struct {
		Request struct{ ID string } `json:"request"`
	}
	r := user.do("POST", "/support/requests", map[string]any{"topic": "support", "category": "login", "message": "Не приходит письмо для входа"})
	r.JSON(t, &sup)
	if r.Code != 201 || sup.Request.ID == "" {
		t.Fatalf("support request: %d %s", r.Code, r.Body)
	}
	lawyer := newClient(t, ts)
	asRole(t, s, lawyer, store.RoleLawyer)

	for _, q := range []string{"", "?topic=support", "?topic=lawyer"} {
		var list struct {
			Requests []struct {
				ID    string `json:"id"`
				Topic string `json:"topic"`
			} `json:"requests"`
		}
		r := lawyer.do("GET", "/admin/lawyer-requests"+q, nil)
		r.JSON(t, &list)
		if r.Code != 200 {
			t.Fatalf("list%s: %d %s", q, r.Code, r.Body)
		}
		found := false
		for _, x := range list.Requests {
			if x.Topic != store.TopicLawyer || x.ID == sup.Request.ID {
				t.Fatalf("list%s shows a support request: %+v", q, x)
			}
			found = found || x.ID == toLawyer
		}
		if !found {
			t.Fatalf("list%s misses the request to the lawyer", q)
		}
	}
	if r := lawyer.do("GET", "/admin/lawyer-requests/"+toLawyer, nil); r.Code != 200 || !strings.Contains(r.Body, "ООО Ромашка") {
		t.Fatalf("open: %d %s", r.Code, r.Body)
	}
	if r := lawyer.do("POST", "/admin/lawyer-requests/"+toLawyer+"/messages", map[string]any{"text": "Пункт 3 стоит уточнить"}); r.Code != 201 {
		t.Fatalf("reply: %d %s", r.Code, r.Body)
	}
	if r := lawyer.do("PATCH", "/admin/lawyer-requests/"+toLawyer, map[string]any{"status": "closed"}); r.Code != 200 {
		t.Fatalf("close: %d %s", r.Code, r.Body)
	}
	for _, r := range []resp{
		lawyer.do("GET", "/admin/lawyer-requests/"+sup.Request.ID, nil),
		lawyer.do("POST", "/admin/lawyer-requests/"+sup.Request.ID+"/messages", map[string]any{"text": "x"}),
		lawyer.do("PATCH", "/admin/lawyer-requests/"+sup.Request.ID, map[string]any{"status": "closed"}),
	} {
		if r.Code != 404 {
			t.Fatalf("support request for the lawyer: %d %s", r.Code, r.Body)
		}
	}
	// Still nothing else of the admin area.
	for _, p := range []string{"/admin/users", "/admin/audit", "/admin/duty-requisites"} {
		if r := lawyer.do("GET", p, nil); r.Code != 403 && r.Code != 404 {
			t.Fatalf("%s for the lawyer: %d", p, r.Code)
		}
	}
	// The support request is untouched: no staff message, still new.
	full, msgs, err := s.Store.AdminGetLawyerRequest(context.Background(), mustUUID(t, sup.Request.ID))
	if err != nil || full.Status != store.LawyerNew || len(msgs) != 1 {
		t.Fatalf("support request changed: %v %s %d", err, full.Status, len(msgs))
	}
}

// Only admins and lawyers have a scope; any other role that might one day
// reach these routes sees nothing rather than every request to the lawyer.
func TestRequestScopeIsExplicit(t *testing.T) {
	for role, want := range map[store.Role]bool{store.RoleAdmin: true, store.RoleLawyer: true, store.RoleEditor: false, store.RoleUser: false} {
		r := httptest.NewRequest("GET", "/admin/lawyer-requests", nil)
		r = r.WithContext(context.WithValue(r.Context(), sessionKey, &store.Session{User: store.User{Role: role}}))
		if _, ok := requestScope(r); ok != want {
			t.Errorf("%s: scope ok %v, want %v", role, ok, want)
		}
	}
}

// A lawyer cannot tell a support request from a missing one, and their
// actions are journaled under their name; 2FA still guards the routes.
func TestLawyerScopeLeavesNoTrace(t *testing.T) {
	user, s, _, ts := lawyerServerTS(t)
	toLawyer := lawyerSent(t, user, lawyerSlug, nil)
	var sup struct {
		Request struct{ ID string } `json:"request"`
	}
	user.do("POST", "/support/requests", map[string]any{"topic": "support", "category": "login", "message": "Не могу войти в аккаунт"}).JSON(t, &sup)
	lawyer := newClient(t, ts)
	lawyerEmail, _ := asRole(t, s, lawyer, store.RoleLawyer)
	missing := uuid.NewString()
	for _, call := range []func(id string) resp{
		func(id string) resp { return lawyer.do("GET", "/admin/lawyer-requests/"+id, nil) },
		func(id string) resp {
			return lawyer.do("POST", "/admin/lawyer-requests/"+id+"/messages", map[string]any{"text": "x"})
		},
		func(id string) resp {
			return lawyer.do("PATCH", "/admin/lawyer-requests/"+id, map[string]any{"status": "closed"})
		},
	} {
		a, b := call(sup.Request.ID), call(missing)
		if a.Code != 404 || a.Code != b.Code || a.Body != b.Body {
			t.Fatalf("support request vs missing: %d %s / %d %s", a.Code, a.Body, b.Code, b.Body)
		}
	}
	if r := lawyer.do("PATCH", "/admin/lawyer-requests/"+toLawyer, map[string]any{"status": "new"}); r.Code != 200 {
		t.Fatalf("back to new: %d %s", r.Code, r.Body)
	}
	entries, err := s.Store.ListAudit(context.Background(), 50, 0)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, e := range entries {
		if e.Action == "lawyer_request.status" && e.Target == toLawyer {
			found = e.ActorEmail == lawyerEmail
			break
		}
	}
	if !found {
		t.Fatal("the lawyer's status change is not journaled under the lawyer")
	}
	// Without a fresh second factor the lawyer is stopped.
	fresh := newClient(t, ts)
	asRoleNoMFA(t, s, fresh, store.RoleLawyer)
	if r := fresh.do("GET", "/admin/lawyer-requests", nil); r.Code != 403 || !strings.Contains(r.Body, "mfa_required") {
		t.Fatalf("lawyer without 2FA: %d %s", r.Code, r.Body)
	}
}
