package server

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"

	"github.com/dogovor-ai/api/internal/tmpl"
)

const lawyerSlug = "trudovoy-dogovor"

// notes collects the texts the lawyer notifier would post to Telegram.
type notes struct {
	mu   sync.Mutex
	list []string
}

func (n *notes) add(s string) { n.mu.Lock(); n.list = append(n.list, s); n.mu.Unlock() }
func (n *notes) all() []string {
	n.mu.Lock()
	defer n.mu.Unlock()
	return append([]string(nil), n.list...)
}

func lawyerServer(t *testing.T) (*client, *Server, *notes) {
	c, s, n, _ := lawyerServerTS(t)
	return c, s, n
}

func lawyerServerTS(t *testing.T) (*client, *Server, *notes, *httptest.Server) {
	t.Helper()
	n := &notes{}
	ts, s := newTestServer(t, func(s *Server) {
		s.Cfg.TelegramBotToken, s.Cfg.SupportNotifyChatID = "1:T", "-100"
		s.NotifyLawyer = func(_ context.Context, text string) error { n.add(text); return nil }
	})
	c := newClient(t, ts)
	c.register()
	return c, s, n, ts
}

func mustUUID(t *testing.T, s string) uuid.UUID {
	t.Helper()
	id, err := uuid.Parse(s)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

type lawyerCreated struct {
	Request struct {
		ID       string `json:"id"`
		Complete bool   `json:"complete"`
		Status   string `json:"status"`
	} `json:"request"`
	Code    string `json:"code"`
	ID      string `json:"id"`
	Missing []struct {
		ID    string `json:"id"`
		Label string `json:"label"`
	} `json:"missing"`
}

func TestLawyerCheckListsMissing(t *testing.T) {
	c, s, _ := lawyerServer(t)
	r := c.do("POST", "/lawyer/requests/check", map[string]any{"templateSlug": lawyerSlug, "data": map[string]any{}})
	if r.Code != 200 {
		t.Fatalf("%d %s", r.Code, r.Body)
	}
	var out lawyerCreated
	r.JSON(t, &out)
	tp, _ := s.Templates.Published().Get(lawyerSlug)
	want := tmpl.MissingRequired(tp, tmpl.Data{})
	if len(want) == 0 || len(out.Missing) != len(want) {
		t.Fatalf("missing %+v, want %v", out.Missing, want)
	}
	for i, id := range want {
		f, _ := tp.Field(id)
		if out.Missing[i].ID != id || out.Missing[i].Label != f.Label {
			t.Fatalf("missing[%d] = %+v, want %s %q", i, out.Missing[i], id, f.Label)
		}
	}
}

func TestLawyerCreateIncompleteNeedsPartial(t *testing.T) {
	c, _, _ := lawyerServer(t)
	body := map[string]any{"templateSlug": lawyerSlug, "data": map[string]any{}, "edits": map[string]any{}}
	r := c.do("POST", "/lawyer/requests", body)
	var out lawyerCreated
	r.JSON(t, &out)
	if r.Code != 422 || out.Code != "incomplete" || len(out.Missing) == 0 {
		t.Fatalf("%d %s", r.Code, r.Body)
	}
	body["partial"] = true
	r = c.do("POST", "/lawyer/requests", body)
	out = lawyerCreated{}
	r.JSON(t, &out)
	if r.Code != 201 || out.Request.Complete || out.Request.Status != "new" {
		t.Fatalf("%d %s", r.Code, r.Body)
	}
}

func TestLawyerCreateGuestUnauthorized(t *testing.T) {
	ts, _ := newTestServer(t)
	c := newClient(t, ts)
	r := c.do("POST", "/lawyer/requests", map[string]any{"templateSlug": lawyerSlug, "partial": true})
	if r.Code != 401 {
		t.Fatalf("%d %s", r.Code, r.Body)
	}
}

func TestLawyerCreateOpenExists(t *testing.T) {
	c, _, _ := lawyerServer(t)
	var doc struct {
		Document struct {
			ID string `json:"id"`
		} `json:"document"`
	}
	c.do("POST", "/documents", map[string]any{"templateSlug": lawyerSlug}).JSON(t, &doc)
	body := map[string]any{"templateSlug": lawyerSlug, "documentId": doc.Document.ID, "partial": true}
	var first, second lawyerCreated
	r := c.do("POST", "/lawyer/requests", body)
	r.JSON(t, &first)
	if r.Code != 201 {
		t.Fatalf("%d %s", r.Code, r.Body)
	}
	r = c.do("POST", "/lawyer/requests", body)
	r.JSON(t, &second)
	if r.Code != 409 || second.Code != "open_exists" || second.ID != first.Request.ID {
		t.Fatalf("%d %s", r.Code, r.Body)
	}
	var open struct {
		ID string `json:"id"`
	}
	r = c.do("GET", "/lawyer/requests/open?doc="+doc.Document.ID, nil)
	r.JSON(t, &open)
	if r.Code != 200 || open.ID != first.Request.ID {
		t.Fatalf("open: %d %s", r.Code, r.Body)
	}
}

func TestLawyerCreateForeignDocument(t *testing.T) {
	c, _, _ := lawyerServer(t)
	r := c.do("POST", "/lawyer/requests", map[string]any{"templateSlug": lawyerSlug, "documentId": "0190d0c0-0000-7000-8000-000000000000", "partial": true})
	if r.Code != 400 {
		t.Fatalf("%d %s", r.Code, r.Body)
	}
}

func TestLawyerDailyLimit(t *testing.T) {
	c, _, _ := lawyerServer(t)
	body := map[string]any{"templateSlug": lawyerSlug, "partial": true}
	var last lawyerCreated
	for i := 0; i < 3; i++ {
		r := c.do("POST", "/lawyer/requests", body)
		if r.Code != 201 {
			t.Fatalf("request %d: %d %s", i, r.Code, r.Body)
		}
		r.JSON(t, &last)
	}
	if r := c.do("POST", "/lawyer/requests", body); r.Code != 429 {
		t.Fatalf("4th: %d %s", r.Code, r.Body)
	}
	for i := 0; i < 30; i++ {
		if r := c.do("POST", "/lawyer/requests/"+last.Request.ID+"/messages", map[string]any{"text": "вопрос"}); r.Code != 201 {
			t.Fatalf("message %d: %d %s", i, r.Code, r.Body)
		}
	}
	if r := c.do("POST", "/lawyer/requests/"+last.Request.ID+"/messages", map[string]any{"text": "вопрос"}); r.Code != 429 {
		t.Fatalf("31st: %d %s", r.Code, r.Body)
	}
}

func TestLawyerTelegramNoData(t *testing.T) {
	c, s, n := lawyerServer(t)
	var out lawyerCreated
	r := c.do("POST", "/lawyer/requests", map[string]any{"templateSlug": lawyerSlug, "data": map[string]any{"employer.name": "Иванов"}, "message": "Проверьте", "partial": true})
	r.JSON(t, &out)
	if r.Code != 201 {
		t.Fatalf("%d %s", r.Code, r.Body)
	}
	got := waitNotices(t, n, 1)
	if len(got) != 1 || !strings.HasPrefix(got[0], "Новое обращение (юрист) №") || strings.Contains(got[0], "Иванов") || strings.Contains(got[0], "Проверьте") {
		t.Fatalf("notes %q", got)
	}
	// The request is already new: the user's next message posts nothing.
	c.do("POST", "/lawyer/requests/"+out.Request.ID+"/messages", map[string]any{"text": "Ещё"})
	if len(n.all()) != 1 {
		t.Fatalf("notes %q", n.all())
	}
	// After an answer the user's message brings it back with one notice.
	if _, err := s.Store.AddLawyerMessage(t.Context(), mustUUID(t, out.Request.ID), "staff", nil, "Ответ"); err != nil {
		t.Fatal(err)
	}
	c.do("POST", "/lawyer/requests/"+out.Request.ID+"/messages", map[string]any{"text": "Спасибо, а ещё"})
	c.do("POST", "/lawyer/requests/"+out.Request.ID+"/messages", map[string]any{"text": "И ещё"})
	got = waitNotices(t, n, 2)
	if len(got) != 2 || !strings.HasPrefix(got[1], "Новое сообщение в обращении (юрист) №") || strings.Contains(got[1], "Спасибо") {
		t.Fatalf("notes %q", got)
	}
}

func TestLawyerOtherUser404(t *testing.T) {
	c, _, _, ts := lawyerServerTS(t)
	var out lawyerCreated
	c.do("POST", "/lawyer/requests", map[string]any{"templateSlug": lawyerSlug, "partial": true}).JSON(t, &out)
	o := newClient(t, ts)
	o.register()
	id := out.Request.ID
	for _, r := range []resp{
		o.do("GET", "/lawyer/requests/"+id, nil),
		o.do("POST", "/lawyer/requests/"+id+"/messages", map[string]any{"text": "x"}),
		o.do("DELETE", "/lawyer/requests/"+id, nil),
	} {
		if r.Code != 404 {
			t.Fatalf("%d %s", r.Code, r.Body)
		}
	}
	if r := c.do("DELETE", "/lawyer/requests/"+id, nil); r.Code != 204 {
		t.Fatalf("owner delete: %d %s", r.Code, r.Body)
	}
	if r := c.do("GET", "/lawyer/requests/"+id, nil); r.Code != 404 {
		t.Fatalf("after delete: %d", r.Code)
	}
}

func TestLawyerListAndThread(t *testing.T) {
	c, _, _ := lawyerServer(t)
	var out lawyerCreated
	c.do("POST", "/lawyer/requests", map[string]any{"templateSlug": lawyerSlug, "message": "Вопрос", "partial": true}).JSON(t, &out)
	var list struct {
		Requests []struct {
			ID   string          `json:"id"`
			Data json.RawMessage `json:"data"`
		} `json:"requests"`
	}
	c.do("GET", "/lawyer/requests", nil).JSON(t, &list)
	if len(list.Requests) != 1 || list.Requests[0].ID != out.Request.ID || list.Requests[0].Data != nil {
		t.Fatalf("list %+v", list)
	}
	var th struct {
		Messages []struct {
			Author, Text string
		} `json:"messages"`
	}
	c.do("GET", "/lawyer/requests/"+out.Request.ID, nil).JSON(t, &th)
	if len(th.Messages) != 1 || th.Messages[0].Text != "Вопрос" || th.Messages[0].Author != "user" {
		t.Fatalf("thread %+v", th)
	}
	if r := c.do("POST", "/lawyer/requests/"+out.Request.ID+"/messages", map[string]any{"text": " \t "}); r.Code != 400 {
		t.Fatalf("blank: %d", r.Code)
	}
}

func TestCleanMessage(t *testing.T) {
	if got, err := cleanMessage("  \x00привет\n "); err != nil || got != "привет" {
		t.Fatalf("%q %v", got, err)
	}
	if got, err := cleanMessage("строка 1\nстрока 2"); err != nil || got != "строка 1\nстрока 2" {
		t.Fatalf("%q %v", got, err)
	}
	if _, err := cleanMessage(" \t "); err == nil {
		t.Fatal("blank accepted")
	}
	if _, err := cleanMessage(strings.Repeat("я", 2001)); err == nil {
		t.Fatal("too long accepted")
	}
}

// A saved document keeps its template version: the request is built against
// that version, even after a newer one is published, and the document (not
// the posted slug) decides the template.
func TestLawyerRequestUsesDocumentVersion(t *testing.T) {
	c, s, _ := lawyerServer(t)
	slug := testTemplate(t, s.Templates, s.Store, "zaym")
	docID, v1 := createDoc(t, c, slug, fixtureFor(t, "zaym"))
	v2 := publishCopy(t, s.Templates, s.Store, slug, `text: "ДОГОВОР ЗАЙМА" }`, `text: "ДОГОВОР ЗАЙМА (ред. 2)" }`)
	if v2 == v1 {
		t.Fatal("no new version")
	}
	chk := c.do("POST", "/lawyer/requests/check", map[string]any{"templateSlug": lawyerSlug, "documentId": docID, "data": fixtureFor(t, "zaym")})
	var missing lawyerCreated
	chk.JSON(t, &missing)
	if chk.Code != 200 || len(missing.Missing) != 0 {
		t.Fatalf("check against the document's template: %d %s", chk.Code, chk.Body)
	}
	r := c.do("POST", "/lawyer/requests", map[string]any{"templateSlug": lawyerSlug, "documentId": docID, "data": fixtureFor(t, "zaym"), "edits": map[string]any{}})
	if r.Code != 201 {
		t.Fatalf("%d %s", r.Code, r.Body)
	}
	var out struct {
		Request struct {
			TemplateSlug    string `json:"templateSlug"`
			TemplateVersion int    `json:"templateVersion"`
			Complete        bool   `json:"complete"`
		} `json:"request"`
	}
	r.JSON(t, &out)
	if out.Request.TemplateSlug != slug || out.Request.TemplateVersion != v1 || !out.Request.Complete {
		t.Fatalf("request built against %+v, want %s v%d", out.Request, slug, v1)
	}
}

// The optional message with nothing visible in it counts as no message: the
// request goes through (review of batch 5).
func TestLawyerCreateInvisibleMessageIsNone(t *testing.T) {
	c, _, _ := lawyerServer(t)
	body := map[string]any{"templateSlug": lawyerSlug, "data": map[string]any{}, "edits": map[string]any{}, "partial": true, "message": "\u200b\u2060 \ufeff"}
	r := c.do("POST", "/lawyer/requests", body)
	if r.Code != 201 {
		t.Fatalf("%d %s", r.Code, r.Body)
	}
}

// Several sends of one document at once (double click, two tabs): one
// request is made, the others get its id (409), and the daily limit is
// spent once — the losers' units come back (23505 in the store).
func TestLawyerCreateRaceSpendsOnce(t *testing.T) {
	_, s, _, ts := lawyerServerTS(t)
	c := newClient(t, ts)
	email := c.register()
	var doc struct {
		Document struct {
			ID string `json:"id"`
		} `json:"document"`
	}
	c.do("POST", "/documents", map[string]any{"templateSlug": lawyerSlug}).JSON(t, &doc)
	body := map[string]any{"templateSlug": lawyerSlug, "documentId": doc.Document.ID, "partial": true}
	// Up to the daily limit (3): every send takes a unit before the store
	// sees the duplicate, so more at once would get 429 until the units
	// come back.
	const n = lawyerRequestsPerDay
	codes := make([]int, n)
	ids := make([]string, n)
	var wg sync.WaitGroup
	for i := range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			r := c.do("POST", "/lawyer/requests", body)
			var out lawyerCreated
			_ = json.Unmarshal([]byte(r.Body), &out)
			codes[i], ids[i] = r.Code, out.Request.ID+out.ID
		}()
	}
	wg.Wait()
	created := 0
	for i := range n {
		switch codes[i] {
		case 201:
			created++
		case 409:
		default:
			t.Fatalf("send %d: %d", i, codes[i])
		}
		if ids[i] != ids[0] || ids[i] == "" {
			t.Fatalf("ids differ: %v", ids)
		}
	}
	if created != 1 {
		t.Fatalf("created %d requests: %v", created, codes)
	}
	u, err := s.Store.UserByEmail(context.Background(), email)
	if err != nil {
		t.Fatal(err)
	}
	var spent int
	_ = s.DB.QueryRow(context.Background(), `SELECT COALESCE(sum(count), 0) FROM usage_counters WHERE subject = $1 AND kind = 'lawyer-request'`, u.ID.String()).Scan(&spent)
	if spent != 1 {
		t.Fatalf("daily limit spent %d times", spent)
	}
}
