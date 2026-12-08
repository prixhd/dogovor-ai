package server

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/dogovor-ai/api/internal/store"
)

func sourceOf(t *testing.T, s *Server, slug string, v int) string {
	t.Helper()
	tv, err := s.Store.GetTemplateVersion(context.Background(), slug, v)
	if err != nil {
		t.Fatal(err)
	}
	return tv.Source
}

func deleteTemplateAfter(t *testing.T, s *Server, slug string) {
	t.Cleanup(func() {
		_, _ = s.DB.Exec(context.Background(), `DELETE FROM templates WHERE slug = $1`, slug)
		_ = s.Templates.Reload(context.Background())
	})
}

func TestTemplateRoutesAccess(t *testing.T) {
	ts, s := newTestServer(t)
	slug := testTemplate(t, s.Templates, s.Store, "zaym")
	routes := []struct{ method, path string }{
		{"GET", "/admin/templates"},
		{"GET", "/admin/templates/" + slug},
		{"GET", "/admin/templates/" + slug + "/versions/1"},
		{"POST", "/admin/templates/check"},
		{"POST", "/admin/templates"},
		{"POST", "/admin/templates/" + slug + "/versions"},
		{"POST", "/admin/templates/" + slug + "/duplicate"},
		{"POST", "/admin/templates/" + slug + "/versions/1/status"},
		{"POST", "/admin/templates/" + slug + "/publish"},
		{"POST", "/admin/templates/" + slug + "/unpublish"},
	}
	for _, role := range []store.Role{store.RoleUser, store.RoleEditor} {
		c := newClient(t, ts)
		asRole(t, s, c, role)
		for _, rt := range routes {
			if r := c.do(rt.method, rt.path, map[string]any{}); r.Code != 404 {
				t.Errorf("%s %s %s: %d", role, rt.method, rt.path, r.Code)
			}
		}
	}
	lawyer := newClient(t, ts)
	asRole(t, s, lawyer, store.RoleLawyer)
	for _, p := range []string{"/publish", "/unpublish"} {
		if r := lawyer.do("POST", "/admin/templates/"+slug+p, map[string]any{"version": 1}); r.Code != 404 {
			t.Errorf("lawyer %s: %d", p, r.Code)
		}
	}
	if r := lawyer.do("GET", "/admin/templates", nil); r.Code != 200 || !strings.Contains(r.Body, slug) {
		t.Errorf("lawyer list: %d", r.Code)
	}
}

func TestCheckReturnsLineAndPreview(t *testing.T) {
	ts, s := newTestServer(t)
	slug := testTemplate(t, s.Templates, s.Store, "zaym")
	lawyer := newClient(t, ts)
	asRole(t, s, lawyer, store.RoleLawyer)
	src := sourceOf(t, s, slug, 1)

	bad := strings.Replace(src, "{{amount}}", "{{amountt}}", 1)
	var res struct {
		Diagnostics []struct {
			Line    int
			Message string
			Warning bool
		}
		Document *struct{ Blocks []any }
	}
	lawyer.do("POST", "/admin/templates/check", map[string]any{"source": bad}).JSON(t, &res)
	if len(res.Diagnostics) == 0 || res.Diagnostics[0].Line <= 0 || res.Diagnostics[0].Message != "поле amountt не объявлено" {
		t.Fatalf("bad check: %+v", res.Diagnostics)
	}

	res.Diagnostics, res.Document = nil, nil
	lawyer.do("POST", "/admin/templates/check", map[string]any{"source": src, "data": fixtureFor(t, "zaym")}).JSON(t, &res)
	if len(res.Diagnostics) != 0 || res.Document == nil || len(res.Document.Blocks) == 0 {
		t.Fatalf("good check: %+v", res)
	}

	cite := strings.Replace(src, "(статья 807 ГК РФ)", "(статья 999 ГК РФ)", 1)
	res.Diagnostics = nil
	lawyer.do("POST", "/admin/templates/check", map[string]any{"source": cite}).JSON(t, &res)
	if len(res.Diagnostics) != 1 || !res.Diagnostics[0].Warning || !strings.Contains(res.Diagnostics[0].Message, "ст. 999 ГК РФ") {
		t.Fatalf("citation warning: %+v", res.Diagnostics)
	}
}

func TestSaveRejectsErrorsAndForeignSlug(t *testing.T) {
	ts, s := newTestServer(t)
	slug := testTemplate(t, s.Templates, s.Store, "zaym")
	lawyer := newClient(t, ts)
	asRole(t, s, lawyer, store.RoleLawyer)
	src := sourceOf(t, s, slug, 1)
	path := "/admin/templates/" + slug + "/versions"
	if r := lawyer.do("POST", path, map[string]any{"source": strings.Replace(src, "{{amount}}", "{{x}}", 1)}); r.Code != 422 || !strings.Contains(r.Body, "diagnostics") {
		t.Fatalf("errors: %d %s", r.Code, r.Body)
	}
	if r := lawyer.do("POST", path, map[string]any{"source": strings.Replace(src, "slug: "+slug, "slug: zaym", 1)}); r.Code != 422 || !strings.Contains(r.Body, "slug в тексте должен быть") {
		t.Fatalf("foreign slug: %d %s", r.Code, r.Body)
	}
	if r := lawyer.do("POST", path, map[string]any{"source": src + "\n# " + strings.Repeat("x", 200_001)}); r.Code != 422 || !strings.Contains(r.Body, "Слишком длинный шаблон") {
		t.Fatalf("too long: %d", r.Code)
	}
}

func TestLawyerFlowPublishedByAdmin(t *testing.T) {
	ts, s := newTestServer(t)
	base := testTemplate(t, s.Templates, s.Store, "zaym")
	lawyer, admin := newClient(t, ts), newClient(t, ts)
	_, lawyerID := asRole(t, s, lawyer, store.RoleLawyer)
	asRole(t, s, admin, store.RoleAdmin)

	copySlug := "copy-" + uuid.NewString()[:8]
	deleteTemplateAfter(t, s, copySlug)
	if r := lawyer.do("POST", "/admin/templates/"+base+"/duplicate", map[string]any{"slug": copySlug}); r.Code != 201 {
		t.Fatalf("duplicate: %d %s", r.Code, r.Body)
	}
	src := sourceOf(t, s, copySlug, 1)
	edited := strings.Replace(src, `text: "ДОГОВОР ЗАЙМА" }`, `text: "ДОГОВОР ЗАЙМА (копия)" }`, 1)
	if r := lawyer.do("POST", "/admin/templates/"+copySlug+"/versions", map[string]any{"source": edited}); r.Code != 201 || !strings.Contains(r.Body, `"version":2`) {
		t.Fatalf("save: %d %s", r.Code, r.Body)
	}
	r := lawyer.do("POST", "/admin/templates/"+copySlug+"/versions/2/status", map[string]any{"status": "reviewed"})
	if r.Code != 200 || !strings.Contains(r.Body, lawyerID) {
		t.Fatalf("review: %d %s", r.Code, r.Body)
	}
	if r := lawyer.do("POST", "/admin/templates/"+copySlug+"/publish", map[string]any{"version": 2}); r.Code != 404 {
		t.Fatalf("lawyer publish: %d", r.Code)
	}
	if r := admin.do("POST", "/admin/templates/"+copySlug+"/publish", map[string]any{"version": 2}); r.Code != 200 {
		t.Fatalf("admin publish: %d %s", r.Code, r.Body)
	}
	var cat struct {
		Templates []struct{ Slug, Status string }
	}
	admin.do("GET", "/templates", nil).JSON(t, &cat)
	found := false
	for _, tp := range cat.Templates {
		found = found || (tp.Slug == copySlug && tp.Status == "reviewed")
	}
	if !found {
		t.Fatalf("published copy not in catalog as reviewed: %+v", cat)
	}
	audit := admin.do("GET", "/admin/audit", nil).Body
	for _, a := range []string{"template.duplicate", "template.save", "template.status", "template.publish"} {
		if !strings.Contains(audit, a) {
			t.Errorf("audit misses %s", a)
		}
	}
}

func TestStatusChangeOnPublishedVersionShowsAtOnce(t *testing.T) {
	ts, s := newTestServer(t)
	slug := testTemplate(t, s.Templates, s.Store, "zaym")
	lawyer := newClient(t, ts)
	asRole(t, s, lawyer, store.RoleLawyer)
	if r := lawyer.do("POST", "/admin/templates/"+slug+"/versions/1/status", map[string]any{"status": "reviewed"}); r.Code != 200 {
		t.Fatalf("status: %d %s", r.Code, r.Body)
	}
	if r := lawyer.do("GET", "/templates/"+slug, nil); !strings.Contains(r.Body, `"status":"reviewed"`) {
		t.Fatalf("catalog status not updated: %s", r.Body[:200])
	}
}

func TestCreateConflict(t *testing.T) {
	ts, s := newTestServer(t)
	slug := testTemplate(t, s.Templates, s.Store, "zaym")
	admin := newClient(t, ts)
	asRole(t, s, admin, store.RoleAdmin)
	if r := admin.do("POST", "/admin/templates", map[string]any{"source": sourceOf(t, s, slug, 1)}); r.Code != 409 {
		t.Fatalf("conflict: %d %s", r.Code, r.Body)
	}
}

func TestCheckWarnsAboutCitationsInsideConditions(t *testing.T) {
	ts, s := newTestServer(t)
	slug := testTemplate(t, s.Templates, s.Store, "zaym")
	lawyer := newClient(t, ts)
	asRole(t, s, lawyer, store.RoleLawyer)
	src := sourceOf(t, s, slug, 1)
	// "interest-fixed" is shown only when interest_mode == fixed; with default
	// data it is hidden, but its citation must still be checked.
	if !strings.Contains(src, "(статья 809 ГК РФ)") {
		t.Fatal("fixture changed")
	}
	cite := strings.Replace(src, "одновременно с возвратом суммы займа (статья 809 ГК РФ)", "одновременно с возвратом суммы займа (статья 998 ГК РФ)", 1)
	var res struct {
		Diagnostics []struct {
			Message string
			Warning bool
		}
	}
	lawyer.do("POST", "/admin/templates/check", map[string]any{"source": cite, "data": map[string]any{}}).JSON(t, &res)
	found := false
	for _, d := range res.Diagnostics {
		found = found || (d.Warning && strings.Contains(d.Message, "ст. 998 ГК РФ"))
	}
	if !found {
		t.Fatalf("citation in a hidden conditional clause not checked: %+v", res.Diagnostics)
	}
}

func TestSaveRejectsStaleBaseVersion(t *testing.T) {
	ts, s := newTestServer(t)
	slug := testTemplate(t, s.Templates, s.Store, "zaym")
	a, b := newClient(t, ts), newClient(t, ts)
	asRole(t, s, a, store.RoleLawyer)
	asRole(t, s, b, store.RoleLawyer)
	src := sourceOf(t, s, slug, 1)
	if r := a.do("POST", "/admin/templates/"+slug+"/versions", map[string]any{"source": src, "baseVersion": 1}); r.Code != 201 {
		t.Fatalf("first save: %d %s", r.Code, r.Body)
	}
	r := b.do("POST", "/admin/templates/"+slug+"/versions", map[string]any{"source": src, "baseVersion": 1})
	if r.Code != 409 || !strings.Contains(r.Body, "изменён") {
		t.Fatalf("stale save must be rejected: %d %s", r.Code, r.Body)
	}
}

func TestPublishRejectsBrokenVersion(t *testing.T) {
	ts, s := newTestServer(t)
	slug := testTemplate(t, s.Templates, s.Store, "zaym")
	admin := newClient(t, ts)
	asRole(t, s, admin, store.RoleAdmin)
	v, err := s.Store.SaveTemplateVersion(context.Background(), slug, "slug: [broken", uuid.Nil)
	if err != nil {
		t.Fatal(err)
	}
	r := admin.do("POST", "/admin/templates/"+slug+"/publish", map[string]any{"version": v.Version})
	if r.Code != 422 {
		t.Fatalf("broken version published: %d %s", r.Code, r.Body)
	}
	if p, _ := s.Templates.Published().Get(slug); p == nil || p.Version != 1 {
		t.Fatal("published version must stay 1")
	}
}

func TestCreateValidatesSlugLength(t *testing.T) {
	ts, s := newTestServer(t)
	admin := newClient(t, ts)
	asRole(t, s, admin, store.RoleAdmin)
	src := strings.Replace(sourceOf(t, s, testTemplate(t, s.Templates, s.Store, "zaym"), 1), "slug: zaym-", "slug: x"+strings.Repeat("y", 70)+"-", 1)
	if r := admin.do("POST", "/admin/templates", map[string]any{"source": src}); r.Code != 422 {
		t.Fatalf("long slug: %d %s", r.Code, r.Body)
	}
}

func TestDuplicateKeepsTrailingComment(t *testing.T) {
	ts, s := newTestServer(t)
	base := testTemplate(t, s.Templates, s.Store, "zaym")
	ctx := context.Background()
	src := strings.Replace(sourceOf(t, s, base, 1), "slug: "+base, "slug: "+base+"  # адрес", 1)
	if _, err := s.Store.SaveTemplateVersion(ctx, base, src, uuid.Nil); err != nil {
		t.Fatal(err)
	}
	lawyer := newClient(t, ts)
	asRole(t, s, lawyer, store.RoleLawyer)
	newSlug := "dup-" + uuid.NewString()[:8]
	deleteTemplateAfter(t, s, newSlug)
	if r := lawyer.do("POST", "/admin/templates/"+base+"/duplicate", map[string]any{"slug": newSlug}); r.Code != 201 {
		t.Fatalf("duplicate with trailing comment: %d %s", r.Code, r.Body)
	}
}

func TestListShowsUnescapedTitle(t *testing.T) {
	ts, s := newTestServer(t)
	slug := testTemplate(t, s.Templates, s.Store, "zaym")
	src := strings.Replace(sourceOf(t, s, slug, 1), "title: Договор займа с распиской", `title: "Договор \"А\""`, 1)
	if _, err := s.Store.SaveTemplateVersion(context.Background(), slug, src, uuid.Nil); err != nil {
		t.Fatal(err)
	}
	lawyer := newClient(t, ts)
	asRole(t, s, lawyer, store.RoleLawyer)
	var res struct {
		Templates []struct{ Slug, Title string }
	}
	lawyer.do("GET", "/admin/templates", nil).JSON(t, &res)
	for _, tp := range res.Templates {
		if tp.Slug == slug && tp.Title != `Договор "А"` {
			t.Fatalf("title: %q", tp.Title)
		}
	}
}

func TestCheckIsRateLimited(t *testing.T) {
	// A recording limiter instead of 250 real requests: the old loop needed
	// them to fit in two minute windows and failed on a slow machine
	// (tech debt 08.12). The Postgres windows have their own store tests.
	rec := &recordLimiter{deny: "tplcheck:"}
	ts, s := newTestServer(t, func(s *Server) { s.Limits = rec })
	lawyer := newClient(t, ts)
	asRole(t, s, lawyer, store.RoleLawyer)
	if r := lawyer.do("POST", "/admin/templates/check", map[string]any{"source": "slug: x"}); r.Code != 429 {
		t.Fatalf("check over the limit: %d %s", r.Code, r.Body)
	}
	got, ok := rec.seen("tplcheck:")
	if !ok || got.limit != 120 || got.window != time.Minute {
		t.Fatalf("check limit: %+v (asked: %v), want 120 a minute", got, ok)
	}
}

// Owner decision (checkpoint F4): an unreviewed version may be published, but
// only with an explicit confirmation that is recorded in the audit log.
func TestPublishUnreviewedNeedsConfirmation(t *testing.T) {
	ts, s := newTestServer(t)
	admin := newClient(t, ts)
	asRole(t, s, admin, store.RoleAdmin)
	slug := "unrev-" + uuid.NewString()[:8]
	if r := admin.do("POST", "/admin/templates/zaym/duplicate", map[string]string{"slug": slug}); r.Code != 201 {
		t.Fatalf("duplicate: %d %s", r.Code, r.Body)
	}
	t.Cleanup(func() { admin.do("POST", "/admin/templates/"+slug+"/unpublish", nil) })
	r := admin.do("POST", "/admin/templates/"+slug+"/publish", map[string]any{"version": 1})
	if r.Code != 409 || !strings.Contains(r.Body, "unreviewed") {
		t.Fatalf("unreviewed publish without confirmation: %d %s", r.Code, r.Body)
	}
	if r := admin.do("POST", "/admin/templates/"+slug+"/publish", map[string]any{"version": 1, "confirmUnreviewed": true}); r.Code != 200 {
		t.Fatalf("confirmed publish: %d %s", r.Code, r.Body)
	}
	var audit struct {
		Entries []struct {
			Action, Target string
			Details        map[string]any
		}
	}
	admin.do("GET", "/admin/audit", nil).JSON(t, &audit)
	e := audit.Entries[0]
	if e.Action != "template.publish" || e.Target != slug || e.Details["unreviewed"] != true {
		t.Fatalf("audit must record the unreviewed publish: %+v", e)
	}
}
