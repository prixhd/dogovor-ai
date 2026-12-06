package server

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/go-chi/chi/v5"
	"gopkg.in/yaml.v3"

	"github.com/dogovor-ai/api/internal/httpx"
	"github.com/dogovor-ai/api/internal/store"
	"github.com/dogovor-ai/api/internal/tmpl"
)

const maxTemplateSource = 200_000

var (
	slugLineRe  = regexp.MustCompile(`(?m)^slug:[ \t]*\S+[ \t]*(?:#.*)?$`)
	multiCiteRe = regexp.MustCompile(`(\d+(?:\.\d+)?), (\d+(?:\.\d+)?) (ГК|ТК) РФ`)
	newSlugRe   = regexp.MustCompile(`^[a-z0-9-]{2,64}$`)
)

func (s *Server) logAudit(r *http.Request, action, target string, details map[string]any) {
	if err := s.Store.AddAudit(r.Context(), sessionFrom(r).User.ID, action, target, details); err != nil {
		s.Log.Error("audit", "err", err, "action", action)
	}
}

// citationWarnings flags article references that are not in knowledge/.
func (s *Server) citationWarnings(source string, t *tmpl.Template) []tmpl.Diagnostic {
	if s.AI.Knowledge == nil {
		return nil
	}
	// Raw block texts, not a render: conditional clauses and {{#if}} spans
	// hidden by the current data must be checked too.
	var raw strings.Builder
	for _, b := range t.Body {
		raw.WriteString(b.Text + "\n")
		for _, c := range b.Cols {
			raw.WriteString(c + "\n")
		}
	}
	text := multiCiteRe.ReplaceAllString(raw.String(), "$1 $3 РФ, ст. $2 $3 РФ")
	var out []tmpl.Diagnostic
	for _, c := range s.AI.Knowledge.Citations(text) {
		if c.Verified {
			continue
		}
		short := strings.TrimSuffix(strings.TrimPrefix(c.Ref, "ст. "), " РФ") // "999 ГК"
		out = append(out, tmpl.Diagnostic{Line: lineContaining(source, short), Message: c.Ref + " нет в базе норм: проверьте ссылку", Warning: true})
	}
	return out
}

func lineContaining(src, needle string) int {
	lines := strings.Split(src, "\n")
	for i, l := range lines {
		if strings.Contains(l, needle) {
			return i + 1
		}
	}
	// A reference written out in full («статья 9 Федерального закона
	// № 152-ФЗ»): the line where the number follows «ст…» (the article's,
	// not a point's) and the other words of the short one come after it,
	// in order.
	want := citeWords(needle)
	if len(want) == 0 {
		return 0
	}
	for i, l := range lines {
		if citesInOrder(citeWords(l), want) {
			return i + 1
		}
	}
	return 0
}

// articleWord: «ст», «ст.» (the full stop is trimmed) or a form of «статья».
func articleWord(w string) bool {
	w = strings.ToLower(w)
	return w == "ст" || strings.HasPrefix(w, "стать")
}

func citesInOrder(words, want []string) bool {
	for i := 1; i < len(words); i++ {
		if words[i] != want[0] || !articleWord(words[i-1]) {
			continue
		}
		rest := want[1:]
		for _, w := range words[i+1:] {
			if len(rest) > 0 && w == rest[0] {
				rest = rest[1:]
			}
		}
		if len(rest) == 0 {
			return true
		}
	}
	return false
}

// citeWords splits text into words, keeping «152-ФЗ» and «9.1» whole.
func citeWords(s string) []string {
	words := strings.FieldsFunc(s, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '-' && r != '.'
	})
	for i, w := range words {
		words[i] = strings.Trim(w, ".") // the full stop ending a sentence
	}
	return words
}

type sourceReq struct {
	Source      string    `json:"source"`
	Data        tmpl.Data `json:"data"`
	Slug        string    `json:"slug"`
	BaseVersion int       `json:"baseVersion"`
}

func (s *Server) decodeSource(w http.ResponseWriter, r *http.Request) (*sourceReq, bool) {
	var req sourceReq
	if err := httpx.Decode(w, r, &req); err != nil {
		httpx.Error(w, http.StatusBadRequest, "bad_request", "Некорректный запрос")
		return nil, false
	}
	if len(req.Source) > maxTemplateSource {
		httpx.Error(w, http.StatusUnprocessableEntity, "too_long", "Слишком длинный шаблон")
		return nil, false
	}
	return &req, true
}

// checkForSave diagnoses a source; on errors it writes 422 and returns nil.
func (s *Server) checkForSave(w http.ResponseWriter, source, wantSlug string) *tmpl.Template {
	t, diags := tmpl.Diagnose([]byte(source))
	if t == nil {
		httpx.JSON(w, http.StatusUnprocessableEntity, map[string]any{"error": "invalid_template", "message": "В шаблоне есть ошибки", "diagnostics": diags})
		return nil
	}
	if wantSlug != "" && t.Slug != wantSlug {
		httpx.Error(w, http.StatusUnprocessableEntity, "slug_mismatch", fmt.Sprintf("slug в тексте должен быть «%s»", wantSlug))
		return nil
	}
	return t
}

func (s *Server) adminTemplateCheck(w http.ResponseWriter, r *http.Request) {
	// The editor checks while typing; cap it so a stuck client cannot spin the API.
	if !s.limit(w, r, "tplcheck:"+sessionFrom(r).User.ID.String(), 120, time.Minute) {
		return
	}
	req, ok := s.decodeSource(w, r)
	if !ok {
		return
	}
	t, diags := tmpl.Diagnose([]byte(req.Source))
	resp := map[string]any{"diagnostics": diags}
	if t != nil {
		resp["diagnostics"] = append(diags, s.citationWarnings(req.Source, t)...)
		resp["template"] = t
		resp["document"] = tmpl.Render(t, req.Data, tmpl.Edits{})
		resp["dataErrors"] = tmpl.ValidateData(t, req.Data)
	}
	if resp["diagnostics"] == nil || len(resp["diagnostics"].([]tmpl.Diagnostic)) == 0 {
		resp["diagnostics"] = []tmpl.Diagnostic{}
	}
	httpx.JSON(w, http.StatusOK, resp)
}

func (s *Server) adminTemplateList(w http.ResponseWriter, r *http.Request) {
	rows, err := s.Store.ListTemplatesAdmin(r.Context())
	if err != nil {
		s.fail(w, err)
		return
	}
	for i := range rows {
		var head struct {
			Title string `yaml:"title"`
		}
		if yaml.Unmarshal([]byte(rows[i].LatestSource), &head) == nil {
			rows[i].Title = head.Title
		}
	}
	if rows == nil {
		rows = []store.TemplateRow{}
	}
	w.Header().Set("Cache-Control", "no-store")
	httpx.JSON(w, http.StatusOK, map[string]any{"templates": rows})
}

func (s *Server) templateMustExist(w http.ResponseWriter, ctx context.Context, slug string) bool {
	ok, err := s.Store.TemplateExists(ctx, slug)
	if err != nil {
		s.fail(w, err)
		return false
	}
	if !ok {
		httpx.Error(w, http.StatusNotFound, "not_found", "Шаблон не найден")
	}
	return ok
}

func (s *Server) adminTemplateGet(w http.ResponseWriter, r *http.Request) {
	slug := chi.URLParam(r, "slug")
	if !s.templateMustExist(w, r.Context(), slug) {
		return
	}
	versions, err := s.Store.ListTemplateVersions(r.Context(), slug)
	if err != nil || len(versions) == 0 {
		s.fail(w, errors.Join(err, errors.New("template without versions")))
		return
	}
	latest, err := s.Store.GetTemplateVersion(r.Context(), slug, versions[0].Version)
	if err != nil {
		s.fail(w, err)
		return
	}
	var published *int
	if t, ok := s.Templates.Published().Get(slug); ok {
		published = &t.Version
	}
	w.Header().Set("Cache-Control", "no-store")
	httpx.JSON(w, http.StatusOK, map[string]any{"slug": slug, "publishedVersion": published, "versions": versions, "source": latest.Source})
}

func versionParam(r *http.Request) (int, bool) {
	v, err := strconv.Atoi(chi.URLParam(r, "v"))
	return v, err == nil && v > 0
}

func (s *Server) adminTemplateVersion(w http.ResponseWriter, r *http.Request) {
	v, ok := versionParam(r)
	if !ok {
		httpx.Error(w, http.StatusNotFound, "not_found", "Версия не найдена")
		return
	}
	tv, err := s.Store.GetTemplateVersion(r.Context(), chi.URLParam(r, "slug"), v)
	if s.storeErr(w, err, "Версия не найдена") {
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"version": tv})
}

func (s *Server) adminTemplateCreate(w http.ResponseWriter, r *http.Request) {
	req, ok := s.decodeSource(w, r)
	if !ok {
		return
	}
	t := s.checkForSave(w, req.Source, "")
	if t == nil {
		return
	}
	if !newSlugRe.MatchString(t.Slug) {
		httpx.Error(w, http.StatusUnprocessableEntity, "bad_slug", "slug: латиница в нижнем регистре, цифры и дефис, от 2 до 64 символов")
		return
	}
	s.createTemplate(w, r, t.Slug, req.Source, "template.create", nil)
}

// createTemplate stores version 1 of a new (unpublished) template.
func (s *Server) createTemplate(w http.ResponseWriter, r *http.Request, slug, source, action string, details map[string]any) {
	v, err := s.Store.CreateTemplate(r.Context(), slug, source, sessionFrom(r).User.ID)
	if errors.Is(err, store.ErrTemplateExists) {
		httpx.Error(w, http.StatusConflict, "exists", "Шаблон с таким slug уже есть")
		return
	}
	if err != nil {
		s.fail(w, err)
		return
	}
	s.logAudit(r, action, slug, details)
	httpx.JSON(w, http.StatusCreated, map[string]any{"version": v})
}

func (s *Server) adminTemplateSave(w http.ResponseWriter, r *http.Request) {
	slug := chi.URLParam(r, "slug")
	req, ok := s.decodeSource(w, r)
	if !ok || !s.templateMustExist(w, r.Context(), slug) {
		return
	}
	if s.checkForSave(w, req.Source, slug) == nil {
		return
	}
	v, err := s.Store.SaveTemplateVersionAfter(r.Context(), slug, req.Source, sessionFrom(r).User.ID, req.BaseVersion)
	if errors.Is(err, store.ErrStaleVersion) {
		httpx.Error(w, http.StatusConflict, "stale", "Шаблон изменён другим пользователем после того, как вы его открыли. Скопируйте свои правки и обновите страницу")
		return
	}
	if err != nil {
		s.fail(w, err)
		return
	}
	s.logAudit(r, "template.save", slug, map[string]any{"version": v.Version})
	httpx.JSON(w, http.StatusCreated, map[string]any{"version": v})
}

func (s *Server) adminTemplateDuplicate(w http.ResponseWriter, r *http.Request) {
	from := chi.URLParam(r, "slug")
	req, ok := s.decodeSource(w, r)
	if !ok || !s.templateMustExist(w, r.Context(), from) {
		return
	}
	if !newSlugRe.MatchString(req.Slug) {
		httpx.Error(w, http.StatusBadRequest, "bad_slug", "slug: латиница в нижнем регистре, цифры и дефис, от 2 до 64 символов")
		return
	}
	versions, err := s.Store.ListTemplateVersions(r.Context(), from)
	if err != nil || len(versions) == 0 {
		s.fail(w, errors.Join(err, errors.New("template without versions")))
		return
	}
	latest, err := s.Store.GetTemplateVersion(r.Context(), from, versions[0].Version)
	if err != nil {
		s.fail(w, err)
		return
	}
	source := slugLineRe.ReplaceAllString(latest.Source, "slug: "+req.Slug)
	if s.checkForSave(w, source, req.Slug) == nil {
		return
	}
	s.createTemplate(w, r, req.Slug, source, "template.duplicate", map[string]any{"from": from})
}

func (s *Server) adminTemplateStatus(w http.ResponseWriter, r *http.Request) {
	slug := chi.URLParam(r, "slug")
	v, ok := versionParam(r)
	var req struct {
		Status string `json:"status"`
	}
	if err := httpx.Decode(w, r, &req); err != nil || !ok {
		httpx.Error(w, http.StatusBadRequest, "bad_request", "Некорректный запрос")
		return
	}
	if !store.ValidTplStatus(req.Status) {
		httpx.Error(w, http.StatusBadRequest, "bad_status", "Неизвестный статус")
		return
	}
	tv, err := s.Store.SetTemplateVersionStatus(r.Context(), slug, v, req.Status, sessionFrom(r).User.ID)
	if s.storeErr(w, err, "Версия не найдена") {
		return
	}
	s.Templates.Invalidate(slug, v)
	if err := s.Templates.Reload(r.Context()); err != nil {
		s.Log.Error("reload", "err", err)
	}
	s.logAudit(r, "template.status", slug, map[string]any{"version": v, "status": req.Status})
	httpx.JSON(w, http.StatusOK, map[string]any{"version": tv})
}

func (s *Server) adminTemplatePublish(w http.ResponseWriter, r *http.Request) {
	slug := chi.URLParam(r, "slug")
	var req struct {
		Version int `json:"version"`
		// ConfirmUnreviewed must be set to publish a version the lawyer has
		// not marked «проверено» (owner decision 2026-11-29).
		ConfirmUnreviewed bool `json:"confirmUnreviewed"`
	}
	if err := httpx.Decode(w, r, &req); err != nil || req.Version < 1 {
		httpx.Error(w, http.StatusBadRequest, "bad_request", "Укажите версию")
		return
	}
	tv, err := s.Store.GetTemplateVersion(r.Context(), slug, req.Version)
	if s.storeErr(w, err, "Версия не найдена") {
		return
	}
	if t, _ := tmpl.Diagnose([]byte(tv.Source)); t == nil || t.Slug != slug {
		httpx.Error(w, http.StatusUnprocessableEntity, "invalid_template", "В этой версии есть ошибки, опубликовать её нельзя")
		return
	}
	unreviewed := tv.Status != store.TplReviewed
	if unreviewed && !req.ConfirmUnreviewed {
		httpx.Error(w, http.StatusConflict, "unreviewed", "Эта версия не проверена юристом. Подтвердите публикацию с пометкой «черновик»")
		return
	}
	if s.storeErr(w, s.Store.PublishTemplateVersion(r.Context(), slug, req.Version), "Версия не найдена") {
		return
	}
	s.Templates.Invalidate(slug, req.Version)
	if err := s.Templates.Reload(r.Context()); err != nil {
		s.fail(w, err)
		return
	}
	details := map[string]any{"version": req.Version}
	if unreviewed {
		details["unreviewed"] = true
	}
	s.logAudit(r, "template.publish", slug, details)
	httpx.JSON(w, http.StatusOK, map[string]any{"publishedVersion": req.Version})
}

func (s *Server) adminTemplateUnpublish(w http.ResponseWriter, r *http.Request) {
	slug := chi.URLParam(r, "slug")
	if s.storeErr(w, s.Store.UnpublishTemplate(r.Context(), slug), "Шаблон не найден") {
		return
	}
	if err := s.Templates.Reload(r.Context()); err != nil {
		s.Log.Error("reload", "err", err)
	}
	s.logAudit(r, "template.unpublish", slug, nil)
	w.WriteHeader(http.StatusNoContent)
}
