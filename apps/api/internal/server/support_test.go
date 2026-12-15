package server

import (
	"context"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/dogovor-ai/api/internal/mail"
	"github.com/dogovor-ai/api/internal/store"
	"github.com/google/uuid"
)

// supportServer: requests on (a Telegram group), notices captured per topic.
func supportServer(t *testing.T) (*httptest.Server, *Server, *notes) {
	t.Helper()
	n := &notes{}
	ts, s := newTestServer(t, func(s *Server) {
		s.Cfg.TelegramBotToken, s.Cfg.SupportNotifyChatID = "1:T", "-100"
		s.NotifyLawyer = func(_ context.Context, text string) error { n.add(text); return nil }
		s.NotifySupport = func(_ context.Context, text string) error { n.add(text); return nil }
	})
	return ts, s, n
}

// guestRequestsFrom counts support requests from one guest address. The
// address is encrypted, so each guest request is read; counting all guest
// rows would flicker while other tests write to the same database.
func guestRequestsFrom(t *testing.T, s *Server, email string) int {
	t.Helper()
	ctx := context.Background()
	list, err := s.Store.AdminListLawyerRequests(ctx, "", store.TopicSupport)
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, x := range list {
		if full, _, err := s.Store.AdminGetLawyerRequest(ctx, x.ID); err == nil && full.GuestEmail == email {
			n++
		}
	}
	return n
}

// guestDailyCount is today's request counter of a guest address.
func guestDailyCount(t *testing.T, s *Server, email string) int {
	t.Helper()
	var n int
	err := s.DB.QueryRow(context.Background(), `SELECT COALESCE(sum(count), 0) FROM usage_counters WHERE subject = $1`, guestSubject(email)).Scan(&n)
	if err != nil {
		t.Fatal(err)
	}
	return n
}

// uniq is a fresh guest address: daily counters outlive a test run.
func uniq(name string) string { return name + "-" + uuid.NewString()[:8] + "@b.test" }

func guestBody(email string) map[string]any {
	return map[string]any{"topic": "support", "category": "login", "message": "не могу войти уже час", "email": email}
}

func TestSupportConfig(t *testing.T) {
	off, _ := newTestServer(t)
	if r := newClient(t, off).do("GET", "/support/config", nil); r.Code != 200 || !strings.Contains(r.Body, `"enabled":false`) {
		t.Fatalf("%d %s", r.Code, r.Body)
	}
	on, _, _ := supportServer(t)
	if r := newClient(t, on).do("GET", "/support/config", nil); r.Code != 200 || !strings.Contains(r.Body, `"enabled":true`) {
		t.Fatalf("%d %s", r.Code, r.Body)
	}
}

func TestSupportGuestRequest(t *testing.T) {
	ts, s, n := supportServer(t)
	guest := newClient(t, ts)
	email := uniq("Upper")
	r := guest.do("POST", "/support/requests", guestBody(" "+strings.ToUpper(email)+" "))
	if r.Code != 201 || !strings.Contains(r.Body, `"sent":true`) {
		t.Fatalf("%d %s", r.Code, r.Body)
	}
	list, _ := s.Store.AdminListLawyerRequests(context.Background(), "", store.TopicSupport)
	var found bool
	for _, x := range list {
		full, _, _ := s.Store.AdminGetLawyerRequest(context.Background(), x.ID)
		if full.GuestEmail == strings.ToLower(email) && full.Category == "login" && full.Title == "Поддержка: Не могу войти" {
			found = true
		}
	}
	if !found {
		t.Fatal("guest request not stored")
	}
	if got := waitNotices(t, n, 1); len(got) != 1 || !strings.Contains(got[0], "(сайт)") {
		t.Fatalf("notes %q", got)
	}
}

func TestSupportGuestCannotAskLawyer(t *testing.T) {
	ts, s, n := supportServer(t)
	email := uniq("nolawyer")
	guest := newClient(t, ts)
	if r := guest.do("POST", "/support/requests", map[string]any{"topic": "lawyer", "category": "draft", "message": "нужен договор поставки", "email": email}); r.Code != 401 {
		t.Fatalf("lawyer: %d %s", r.Code, r.Body)
	}
	body := guestBody(email)
	body["documentId"] = "01a24668-3628-7a60-9acb-93858c0df535"
	if r := guest.do("POST", "/support/requests", body); r.Code != 400 {
		t.Fatalf("document: %d %s", r.Code, r.Body)
	}
	if guestRequestsFrom(t, s, email) != 0 || len(n.all()) != 0 {
		t.Fatal("stored or notified")
	}
}

// The trap field: the answer looks like success, nothing is stored or
// notified, and the guest's daily limit is not spent.
func TestSupportHoneypot(t *testing.T) {
	ts, s, n := supportServer(t)
	email := uniq("bot")
	body := guestBody(email)
	body["website"] = "x"
	if r := newClient(t, ts).do("POST", "/support/requests", body); r.Code != 201 || !strings.Contains(r.Body, `"sent":true`) {
		t.Fatalf("%d %s", r.Code, r.Body)
	}
	if guestRequestsFrom(t, s, email) != 0 || len(n.all()) != 0 {
		t.Fatal("honeypot request stored or notified")
	}
	if c := guestDailyCount(t, s, email); c != 0 {
		t.Fatalf("honeypot spent the daily limit: %d", c)
	}
}

// A signed-in user cannot attach a document to a request about the site.
func TestSupportSignedInSiteRequestNoDocument(t *testing.T) {
	ts, _, _ := supportServer(t)
	user := newClient(t, ts)
	user.register()
	r := user.do("POST", "/support/requests", map[string]any{"topic": "support", "category": "document", "message": "Ошибка в документе при сохранении", "documentId": uuid.NewString()})
	if r.Code != 400 || !strings.Contains(r.Body, "bad_request") {
		t.Fatalf("%d %s", r.Code, r.Body)
	}
}

func TestSupportGuestEmail(t *testing.T) {
	ts, _, _ := supportServer(t)
	r := newClient(t, ts).do("POST", "/support/requests", guestBody("нет"))
	if r.Code != 400 || !strings.Contains(r.Body, "bad_email") || !strings.Contains(r.Body, "Укажите почту для ответа") {
		t.Fatalf("%d %s", r.Code, r.Body)
	}
}

// The guest address follows the sign-up rule (net/mail, Latin only): a
// comma or a space inside is refused.
func TestSupportGuestEmailStrict(t *testing.T) {
	ts, _, _ := supportServer(t)
	for _, e := range []string{"a,b@c.d", "a b@c.d", "Имя <a@b.c>", "ivan@почта.рф"} {
		r := newClient(t, ts).do("POST", "/support/requests", guestBody(e))
		if r.Code != 400 || !strings.Contains(r.Body, "bad_email") {
			t.Fatalf("%q: %d %s", e, r.Code, r.Body)
		}
	}
}

// A message of control and invisible characters only is empty.
func TestSupportInvisibleMessage(t *testing.T) {
	ts, _, _ := supportServer(t)
	body := guestBody(uniq("m"))
	body["message"] = "\u0001\u200b\u200b\u200b\u200b\u200b\u200b\u200b\u200b\u200b\u200b\u2060\ufeff"
	if r := newClient(t, ts).do("POST", "/support/requests", body); r.Code != 400 || !strings.Contains(r.Body, "bad_message") {
		t.Fatalf("%d %s", r.Code, r.Body)
	}
}

func TestSupportMessageRules(t *testing.T) {
	ts, _, _ := supportServer(t)
	body := guestBody(uniq("m"))
	body["message"] = "коротко"
	if r := newClient(t, ts).do("POST", "/support/requests", body); r.Code != 400 || !strings.Contains(r.Body, "bad_message") {
		t.Fatalf("short: %d %s", r.Code, r.Body)
	}
	body["message"] = "нормальный вопрос"
	body["category"] = "draft" // a lawyer category under support
	if r := newClient(t, ts).do("POST", "/support/requests", body); r.Code != 400 {
		t.Fatalf("category: %d %s", r.Code, r.Body)
	}
}

func TestSupportGuestLimits(t *testing.T) {
	ts, _, _ := supportServer(t)
	ip := newClient(t, ts)
	for i := 0; i < 5; i++ {
		if r := ip.do("POST", "/support/requests", guestBody(uniq(fmt.Sprintf("ip%d", i)))); r.Code != 201 {
			t.Fatalf("%d: %d %s", i, r.Code, r.Body)
		}
	}
	if r := ip.do("POST", "/support/requests", guestBody(uniq("ip6"))); r.Code != 429 {
		t.Fatalf("6th from one IP: %d", r.Code)
	}
	same := uniq("same")
	for i := 0; i < 3; i++ {
		if r := newClient(t, ts).do("POST", "/support/requests", guestBody(same)); r.Code != 201 {
			t.Fatalf("email %d: %d %s", i, r.Code, r.Body)
		}
	}
	if r := newClient(t, ts).do("POST", "/support/requests", guestBody(strings.ToUpper(same))); r.Code != 429 {
		t.Fatalf("4th per email: %d", r.Code)
	}
}

func TestSupportSignedInLawyer(t *testing.T) {
	ts, _, n := supportServer(t)
	c := newClient(t, ts)
	c.register()
	r := c.do("POST", "/support/requests", map[string]any{"topic": "lawyer", "category": "court", "message": "нужно исковое заявление"})
	if r.Code != 201 || !strings.Contains(r.Body, `"topic":"lawyer"`) || !strings.Contains(r.Body, "Вопрос юристу: Судебные документы") {
		t.Fatalf("%d %s", r.Code, r.Body)
	}
	if l := c.do("GET", "/lawyer/requests", nil); !strings.Contains(l.Body, "Вопрос юристу: Судебные документы") {
		t.Fatalf("list %s", l.Body)
	}
	if got := waitNotices(t, n, 1); len(got) != 1 || !strings.Contains(got[0], "(юрист)") {
		t.Fatalf("notes %q", got)
	}
}

func TestSupportDisabled(t *testing.T) {
	ts, _ := newTestServer(t)
	if r := newClient(t, ts).do("POST", "/support/requests", guestBody("a@b.test")); r.Code != 503 {
		t.Fatalf("%d %s", r.Code, r.Body)
	}
}

func TestAdminReplyToGuestMailsText(t *testing.T) {
	ts, s, _ := supportServer(t)
	guest := newClient(t, ts)
	replyTo := uniq("reply")
	if r := guest.do("POST", "/support/requests", guestBody(replyTo)); r.Code != 201 {
		t.Fatalf("%d %s", r.Code, r.Body)
	}
	list, _ := s.Store.AdminListLawyerRequests(context.Background(), "", store.TopicSupport)
	id := ""
	for _, x := range list {
		if full, _, _ := s.Store.AdminGetLawyerRequest(context.Background(), x.ID); full.GuestEmail == replyTo {
			id = x.ID.String()
		}
	}
	admin := newClient(t, ts)
	asRole(t, s, admin, store.RoleAdmin)
	if r := admin.do("POST", "/admin/lawyer-requests/"+id+"/messages", map[string]any{"text": "Попробуйте сбросить пароль"}); r.Code != 201 {
		t.Fatalf("%d %s", r.Code, r.Body)
	}
	m := waitMailSubject(t, admin, replyTo, "Ответ на ваше обращение")
	if !strings.Contains(m.Text, "Попробуйте сбросить пароль") || strings.Contains(m.Text, "/account/lawyer") {
		t.Fatalf("email: %s", m.Text)
	}
	// A guest has no account: exactly one email (the support reply), and
	// nothing that links to the cabinet. Both replies share the subject, so
	// every email to the address is read after the queue had time to run.
	time.Sleep(500 * time.Millisecond)
	v, _ := mailers.Load(admin.base)
	all := v.(*mail.Memory).All(replyTo)
	if len(all) != 1 {
		t.Fatalf("%d emails to the guest", len(all))
	}
	for _, m := range all {
		if strings.Contains(m.Text, "/account/") {
			t.Fatalf("an email to the guest links to the cabinet: %s", m.Text)
		}
	}
}

func TestAdminListTopicFilter(t *testing.T) {
	ts, s, _ := supportServer(t)
	if r := newClient(t, ts).do("POST", "/support/requests", guestBody(uniq("filter"))); r.Code != 201 {
		t.Fatal(r.Body)
	}
	admin := newClient(t, ts)
	asRole(t, s, admin, store.RoleAdmin)
	r := admin.do("GET", "/admin/lawyer-requests?topic=support", nil)
	if r.Code != 200 || strings.Contains(r.Body, `"topic":"lawyer"`) || !strings.Contains(r.Body, `"topic":"support"`) {
		t.Fatalf("%d %s", r.Code, r.Body)
	}
	if r := admin.do("GET", "/admin/lawyer-requests?topic=x", nil); r.Code != 400 {
		t.Fatalf("bad topic: %d", r.Code)
	}
}

// The hourly per-IP guest limit comes from the config (SUPPORT_GUEST_PER_HOUR),
// so e2e can raise it like AUTH_REGISTER_PER_HOUR.
func TestSupportGuestPerHourFromConfig(t *testing.T) {
	ts, s, _ := supportServer(t)
	s.Cfg.SupportGuestPerHour = 2
	ip := newClient(t, ts)
	for i := 0; i < 2; i++ {
		if r := ip.do("POST", "/support/requests", guestBody(uniq(fmt.Sprintf("cfg%d", i)))); r.Code != 201 {
			t.Fatalf("%d: %d %s", i, r.Code, r.Body)
		}
	}
	if r := ip.do("POST", "/support/requests", guestBody(uniq("cfg3"))); r.Code != 429 {
		t.Fatalf("3rd with limit 2: %d", r.Code)
	}
}
