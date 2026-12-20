package server

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/dogovor-ai/api/internal/httpx"
	"github.com/dogovor-ai/api/internal/store"
	"github.com/dogovor-ai/api/internal/tmpl"
	"github.com/dogovor-ai/api/internal/validate"
)

// partyKeys whitelists card fields per kind. Keys match template `bind`.
var partyKeys = map[string][]string{
	"org":    {"name", "short_name", "inn", "kpp", "ogrn", "address", "signer_name", "signer_position", "signer_basis", "bank", "bik", "account", "corr_account", "phone", "email"},
	"ip":     {"name", "inn", "ogrn", "address", "bank", "bik", "account", "corr_account", "phone", "email"},
	"person": {"name", "birth_date", "passport", "passport_foreign", "passport_issued", "address", "inn", "phone", "email"},
}

type partyReq struct {
	Kind  string            `json:"kind"`
	Title string            `json:"title"`
	Data  map[string]string `json:"data"`
}

// recheckKeys are fields whose rules came after cards were already saved:
// a value equal to the stored one is not checked again, so an old card can
// still be edited; a new or changed value is.
var recheckKeys = map[string]bool{"kpp": true, "passport": true, "birth_date": true}

// validateParty cleans card data and returns field errors (Russian). prev is
// the stored card data on update, nil on create.
func validateParty(req *partyReq, prev map[string]string) map[string]string {
	errs := map[string]string{}
	keys, ok := partyKeys[req.Kind]
	if !ok {
		errs["kind"] = "Выберите тип: организация, ИП или физлицо"
		return errs
	}
	clean := map[string]string{}
	for _, k := range keys {
		v := strings.TrimSpace(req.Data[k])
		if v == "" {
			continue
		}
		if utf8.RuneCountInString(v) > 500 {
			errs[k] = "Слишком длинное значение"
			continue
		}
		clean[k] = v
	}
	// The «foreign document» flag: only "true" is kept.
	if clean["passport_foreign"] != "true" {
		delete(clean, "passport_foreign")
	}
	req.Data = clean
	req.Title = strings.TrimSpace(req.Title)
	if req.Title == "" {
		req.Title = clean["short_name"]
	}
	if req.Title == "" {
		req.Title = clean["name"]
	}
	if req.Title == "" {
		errs["name"] = "Укажите наименование или ФИО"
	}
	if utf8.RuneCountInString(req.Title) > 200 {
		errs["title"] = "Слишком длинное название"
	}
	unchanged := func(key string) bool {
		if prev == nil || !recheckKeys[key] || prev[key] != clean[key] {
			return false
		}
		// Switching the foreign flag changes the passport rule.
		return key != "passport" || prev["passport_foreign"] == clean["passport_foreign"]
	}
	check := func(key string, fn func(string) error) {
		if v, ok := clean[key]; ok && !unchanged(key) {
			if err := fn(v); err != nil {
				errs[key] = capitalize(err.Error())
			}
		}
	}
	check("inn", validate.INN)
	check("ogrn", validate.OGRN)
	check("bik", validate.BIK)
	check("email", validate.Email)
	check("phone", validate.Phone)
	check("kpp", validate.KPP)
	if clean["passport_foreign"] != "true" {
		check("passport", validate.Passport)
	}
	check("birth_date", func(v string) error { return validate.BirthDate(v, time.Now()) })
	if inn, ok := clean["inn"]; ok && errs["inn"] == "" {
		if req.Kind == "org" && len(inn) != 10 {
			errs["inn"] = "ИНН организации содержит 10 цифр"
		}
		if req.Kind != "org" && len(inn) != 12 {
			errs["inn"] = "ИНН физлица и ИП содержит 12 цифр"
		}
	}
	if acc, ok := clean["account"]; ok {
		if err := validate.Account(acc, clean["bik"]); err != nil {
			errs["account"] = capitalize(err.Error())
		}
	}
	return errs
}

func (s *Server) partyID(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.Error(w, http.StatusNotFound, "not_found", "Карточка не найдена")
		return uuid.Nil, false
	}
	return id, true
}

func (s *Server) decodeParty(w http.ResponseWriter, r *http.Request, prev map[string]string) (*partyReq, bool) {
	var req partyReq
	if err := httpx.Decode(w, r, &req); err != nil {
		httpx.Error(w, http.StatusBadRequest, "bad_request", "Некорректный запрос")
		return nil, false
	}
	if errs := validateParty(&req, prev); len(errs) > 0 {
		httpx.JSON(w, http.StatusUnprocessableEntity, map[string]any{"error": "validation", "message": "Проверьте реквизиты", "fields": errs})
		return nil, false
	}
	return &req, true
}

func listPageSize(r *http.Request) int {
	if n, err := strconv.Atoi(r.URL.Query().Get("pageSize")); err == nil && n > 0 {
		return min(n, 100)
	}
	return 25
}

func (s *Server) listParties(w http.ResponseWriter, r *http.Request) {
	ctx, owner := r.Context(), sessionFrom(r).User.ID
	params := r.URL.Query()
	paged := params.Has("page") || params.Has("pageSize")
	page, size := 1, 500
	var total int
	if paged {
		page, size = pageParam(r), listPageSize(r)
		var err error
		total, err = s.Store.CountParties(ctx, owner)
		if err != nil {
			s.fail(w, err)
			return
		}
	}
	list, err := s.Store.ListParties(ctx, owner, size, (page-1)*size)
	if err != nil {
		s.fail(w, err)
		return
	}
	if list == nil {
		list = []store.Party{}
	}
	out := map[string]any{"parties": list}
	if paged {
		out["total"], out["page"], out["pageSize"] = total, page, size
	}
	w.Header().Set("Cache-Control", "no-store")
	httpx.JSON(w, http.StatusOK, out)
}

func (s *Server) createParty(w http.ResponseWriter, r *http.Request) {
	req, ok := s.decodeParty(w, r, nil)
	if !ok {
		return
	}
	p, err := s.Store.CreateParty(r.Context(), sessionFrom(r).User.ID, req.Kind, req.Title, req.Data)
	if err != nil {
		s.fail(w, err)
		return
	}
	httpx.JSON(w, http.StatusCreated, map[string]any{"party": p})
}

func (s *Server) updateParty(w http.ResponseWriter, r *http.Request) {
	id, ok := s.partyID(w, r)
	if !ok {
		return
	}
	owner := sessionFrom(r).User.ID
	// The stored card first: someone else's id reads as missing before any
	// validation, and unchanged legacy values are not re-checked.
	old, err := s.Store.GetParty(r.Context(), owner, id)
	if s.storeErr(w, err, "Карточка не найдена") {
		return
	}
	req, ok := s.decodeParty(w, r, old.Data)
	if !ok {
		return
	}
	p, err := s.Store.UpdateParty(r.Context(), owner, id, req.Kind, req.Title, req.Data)
	if s.storeErr(w, err, "Карточка не найдена") {
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"party": p})
}

func (s *Server) deleteParty(w http.ResponseWriter, r *http.Request) {
	id, ok := s.partyID(w, r)
	if !ok {
		return
	}
	if s.storeErr(w, s.Store.DeleteParty(r.Context(), sessionFrom(r).User.ID, id), "Карточка не найдена") {
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) listDocuments(w http.ResponseWriter, r *http.Request) {
	ctx, owner := r.Context(), sessionFrom(r).User.ID
	params := r.URL.Query()
	paged := params.Has("page") || params.Has("pageSize") || params.Has("q") || params.Has("sort")
	type templateInfo struct{ title, category string }
	versions := make(map[store.DocumentTemplateRef]templateInfo)
	resolveTemplate := func(ref store.DocumentTemplateRef) templateInfo {
		if info, ok := versions[ref]; ok {
			return info
		}
		info := templateInfo{}
		if t, err := s.Templates.Version(ctx, ref.Slug, ref.Version); err == nil {
			info = templateInfo{t.Title, t.Category}
		}
		versions[ref] = info
		return info
	}
	var list, recent []store.Document
	var total, page, size int
	var err error
	if !paged {
		list, err = s.Store.ListDocuments(ctx, owner)
	} else {
		page, size = pageParam(r), listPageSize(r)
		q := strings.ToLower(strings.TrimSpace(params.Get("q")))
		asc := params.Get("sort") == "oldest"
		var match func(store.Document) bool
		if q != "" {
			if utf8.RuneCountInString(q) > 400 {
				httpx.Error(w, http.StatusBadRequest, "bad_query", "Сократите запрос поиска")
				return
			}
			refs, err := s.Store.DocumentTemplateRefs(ctx, owner)
			if err != nil {
				s.fail(w, err)
				return
			}
			for _, ref := range refs {
				resolveTemplate(ref)
			}
			match = func(d store.Document) bool {
				label := versions[store.DocumentTemplateRef{Slug: d.TemplateSlug, Version: d.TemplateVersion}].title
				if d.CheckFindings != nil {
					label = "Проверка договора"
				} else if d.TemplateSlug == "" {
					label = "Составлено ИИ"
				}
				return strings.Contains(strings.ToLower(d.Title+" "+label), q)
			}
		}
		list, total, err = s.Store.PageDocuments(ctx, owner, size, (page-1)*size, asc, match)
		if err == nil {
			if page == 1 && !asc && match == nil && size >= 4 {
				recent = list[:min(len(list), 4)]
			} else {
				recent, _, err = s.Store.PageDocuments(ctx, owner, 4, 0, false, nil)
			}
		}
	}
	if err != nil {
		s.fail(w, err)
		return
	}
	type item struct {
		ID            string `json:"id"`
		Title         string `json:"title"`
		TemplateSlug  string `json:"templateSlug"`
		TemplateTitle string `json:"templateTitle"`
		Category      string `json:"category"`
		CreatedAt     string `json:"createdAt"`
		UpdatedAt     string `json:"updatedAt"`
		Draft         bool   `json:"draft"`
		Permanent     bool   `json:"permanent"`
	}
	items := func(list []store.Document) []item {
		out := make([]item, 0, len(list))
		for _, d := range list {
			it := item{ID: d.ID.String(), Title: d.Title, TemplateSlug: d.TemplateSlug, CreatedAt: d.CreatedAt.UTC().Format("2006-01-02T15:04:05Z"), UpdatedAt: d.UpdatedAt.UTC().Format("2006-01-02T15:04:05Z"), Draft: d.Draft, Permanent: d.Permanent}
			if d.CheckFindings != nil {
				it.TemplateTitle, it.Category = "Проверка договора", "check"
			} else if d.TemplateSlug == "" {
				it.TemplateTitle, it.Category = "Составлено ИИ", "ai"
			} else {
				info := resolveTemplate(store.DocumentTemplateRef{Slug: d.TemplateSlug, Version: d.TemplateVersion})
				it.TemplateTitle, it.Category = info.title, info.category
			}
			out = append(out, it)
		}
		return out
	}
	w.Header().Set("Cache-Control", "no-store")
	response := map[string]any{"documents": items(list)}
	if paged {
		response["total"], response["page"], response["pageSize"], response["recent"] = total, page, size, items(recent)
	}
	httpx.JSON(w, http.StatusOK, response)
}

func (s *Server) duplicateDocument(w http.ResponseWriter, r *http.Request) {
	id, ok := s.docID(w, r)
	if !ok {
		return
	}
	owner := sessionFrom(r).User.ID
	d, err := s.Store.GetDocument(r.Context(), owner, id)
	if s.storeErr(w, err, "Документ не найден") {
		return
	}
	if r.ContentLength != 0 {
		var req struct {
			Title     *string           `json:"title"`
			Edits     tmpl.Edits        `json:"edits"`
			Decisions map[string]string `json:"decisions"`
		}
		if err := httpx.Decode(w, r, &req); err != nil || d.TemplateSlug != "" || ValidateEdits(req.Edits) != nil {
			httpx.Error(w, http.StatusBadRequest, "bad_request", "Некорректные данные копии")
			return
		}
		if d.CheckFindings != nil {
			if !validCheckDecisions(d.CheckFindings, req.Decisions) {
				httpx.Error(w, http.StatusBadRequest, "bad_request", "Некорректные решения по проверке")
				return
			}
			d.CheckDecisions, _ = json.Marshal(req.Decisions)
		}
		d.Title, err = cleanTitle(req.Title, d.Title)
		if err != nil {
			httpx.Error(w, http.StatusBadRequest, "bad_request", "Слишком длинное название")
			return
		}
		d.Edits, _ = json.Marshal(req.Edits)
	}
	d, err = s.Store.CopyDocument(r.Context(), owner, d)
	if s.storeErr(w, err, "Документ не найден") {
		return
	}
	httpx.JSON(w, http.StatusCreated, map[string]any{"document": d})
}

func (s *Server) deleteDocument(w http.ResponseWriter, r *http.Request) {
	id, ok := s.docID(w, r)
	if !ok {
		return
	}
	if s.storeErr(w, s.Store.RemoveDocument(r.Context(), sessionFrom(r).User.ID, id, r.URL.Query().Get("requests") == "delete"), "Документ не найден") {
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
