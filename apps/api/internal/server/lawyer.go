package server

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/dogovor-ai/api/internal/httpx"
	"github.com/dogovor-ai/api/internal/store"
	"github.com/dogovor-ai/api/internal/tmpl"
)

// «Наш юрист»: a signed-in user sends a snapshot of a document to the site's
// lawyer and writes in the request; admins answer (lawyer_admin.go). Texts
// and data never reach the logs, Telegram or emails: notices carry the
// request number and a link only.
const (
	lawyerRequestsPerDay = 3
	lawyerMessagesPerDay = 30
	lawyerMessageMax     = 2000
)

// cleanMessage drops control characters (line breaks stay) and surrounding
// spaces; an empty or too long message is an error. A message with nothing
// to see (only spaces and format characters such as U+200B) is empty;
// format characters inside text stay (ZWJ joins emoji).
func cleanMessage(in string) (string, error) {
	out := strings.Map(func(r rune) rune {
		if r == '\n' {
			return r
		}
		if r == '\t' {
			return ' '
		}
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, in)
	out = strings.TrimSpace(out)
	if !hasVisible(out) {
		return "", errors.New("empty message")
	}
	if utf8.RuneCountInString(out) > lawyerMessageMax {
		return "", errors.New("message too long")
	}
	return out, nil
}

// hasVisible reports whether s has a rune other than a space, a control or
// a format character.
func hasVisible(s string) bool {
	for _, r := range s {
		if !unicode.IsSpace(r) && !unicode.IsControl(r) && !unicode.Is(unicode.Cf, r) {
			return true
		}
	}
	return false
}

// lawyerNo is the short request number used in notices.
func lawyerNo(id uuid.UUID) string { return id.String()[:8] }

type missingField struct {
	ID    string `json:"id"`
	Label string `json:"label"`
}

// missingFields lists empty required fields in questionnaire order.
func missingFields(t *tmpl.Template, d tmpl.Data) []missingField {
	out := []missingField{}
	for _, id := range tmpl.MissingRequired(t, d) {
		f, _ := t.Field(id)
		out = append(out, missingField{ID: id, Label: f.Label})
	}
	return out
}

// lawyerTemplate picks the template a request is built against. A saved
// document decides it (its own slug and version, published or not), so the
// lawyer sees what the person filled in; otherwise the published template of
// slug. Writes the error and returns false when there is none.
func (s *Server) lawyerTemplate(w http.ResponseWriter, ctx context.Context, user uuid.UUID, slug string, docID *uuid.UUID) (*tmpl.Template, bool) {
	if docID == nil {
		t, ok := s.Templates.Published().Get(slug)
		if !ok {
			httpx.Error(w, http.StatusBadRequest, "unknown_template", "Шаблон не найден")
		}
		return t, ok
	}
	doc, err := s.Store.GetDocument(ctx, user, *docID)
	if err != nil && !errors.Is(err, store.ErrNotFound) { // the database failed: the document may well exist
		s.fail(w, err)
		return nil, false
	}
	if err != nil || doc.TemplateSlug == "" {
		httpx.Error(w, http.StatusBadRequest, "bad_document", "Документ не найден")
		return nil, false
	}
	t, err := s.Templates.Version(ctx, doc.TemplateSlug, doc.TemplateVersion)
	if err != nil {
		httpx.Error(w, http.StatusBadRequest, "unknown_template", "Шаблон не найден")
		return nil, false
	}
	return t, true
}

// supportOff answers 503 when nobody would get a request.
func (s *Server) supportOff(w http.ResponseWriter) bool {
	if s.supportEnabled() {
		return false
	}
	httpx.Error(w, http.StatusServiceUnavailable, "support_off", "Обращения временно не принимаются")
	return true
}

func (s *Server) lawyerCheck(w http.ResponseWriter, r *http.Request) {
	if s.supportOff(w) {
		return
	}
	if ok, err := s.limiter().Hit(r.Context(), "lawyer-check:"+sessionFrom(r).User.ID.String(), 60, time.Hour); err == nil && !ok {
		httpx.Error(w, http.StatusTooManyRequests, "rate_limited", "Слишком много запросов. Попробуйте позже")
		return
	}
	var req struct {
		TemplateSlug string     `json:"templateSlug"`
		DocumentID   *uuid.UUID `json:"documentId"`
		Data         tmpl.Data  `json:"data"`
	}
	if err := httpx.Decode(w, r, &req); err != nil {
		httpx.Error(w, http.StatusBadRequest, "bad_request", "Некорректный запрос")
		return
	}
	t, ok := s.lawyerTemplate(w, r.Context(), sessionFrom(r).User.ID, req.TemplateSlug, req.DocumentID)
	if !ok {
		return
	}
	clean, err := sanitizeData(t, req.Data)
	if err != nil {
		httpx.Error(w, http.StatusBadRequest, "bad_request", "Некорректные данные документа")
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"missing": missingFields(t, clean)})
}

func (s *Server) lawyerCreate(w http.ResponseWriter, r *http.Request) {
	if s.supportOff(w) {
		return
	}
	var req struct {
		TemplateSlug string     `json:"templateSlug"`
		DocumentID   *uuid.UUID `json:"documentId"`
		Data         tmpl.Data  `json:"data"`
		Edits        tmpl.Edits `json:"edits"`
		Title        *string    `json:"title"`
		Message      string     `json:"message"`
		Partial      bool       `json:"partial"`
	}
	if err := httpx.Decode(w, r, &req); err != nil {
		httpx.Error(w, http.StatusBadRequest, "bad_request", "Некорректный запрос")
		return
	}
	ctx := r.Context()
	user := sessionFrom(r).User.ID
	t, ok := s.lawyerTemplate(w, ctx, user, req.TemplateSlug, req.DocumentID)
	if !ok {
		return
	}
	clean, err := sanitizeData(t, req.Data)
	title, terr := cleanTitle(req.Title, t.Title)
	if err != nil || terr != nil || ValidateEdits(req.Edits) != nil {
		httpx.Error(w, http.StatusBadRequest, "bad_request", "Некорректные данные документа")
		return
	}
	msg := ""
	if hasVisible(req.Message) { // nothing visible: no message
		if msg, err = cleanMessage(req.Message); err != nil {
			httpx.Error(w, http.StatusBadRequest, "bad_message", "Сообщение пустое или длиннее 2000 символов")
			return
		}
	}
	if req.DocumentID != nil {
		if open, err := s.Store.OpenLawyerRequestForDoc(ctx, user, *req.DocumentID); err == nil {
			httpx.JSON(w, http.StatusConflict, openExists(open))
			return
		}
	}
	missing := missingFields(t, clean)
	if len(missing) > 0 && !req.Partial {
		httpx.JSON(w, http.StatusUnprocessableEntity, map[string]any{"error": "incomplete", "code": "incomplete", "message": "Документ заполнен не полностью", "missing": missing})
		return
	}
	subject := user.String()
	if _, ok, err := s.Store.TakeDaily(ctx, subject, "lawyer-request", lawyerRequestsPerDay); err != nil {
		s.fail(w, err)
		return
	} else if !ok {
		httpx.Error(w, http.StatusTooManyRequests, "rate_limited", "Сегодня можно отправить юристу не больше 3 документов. Продолжите переписку в уже отправленных обращениях")
		return
	}
	dj, _ := json.Marshal(clean)
	ej, _ := json.Marshal(req.Edits)
	created, err := s.Store.CreateLawyerRequest(ctx, user, req.DocumentID, t.Slug, t.Version, title, dj, ej, len(missing) == 0, msg)
	var open store.OpenRequestError
	if errors.As(err, &open) {
		_ = s.Store.RefundDaily(context.WithoutCancel(ctx), subject, "lawyer-request")
		httpx.JSON(w, http.StatusConflict, openExists(open.ID))
		return
	}
	if err != nil {
		_ = s.Store.RefundDaily(context.WithoutCancel(ctx), subject, "lawyer-request")
		s.fail(w, err)
		return
	}
	s.notifyStaff(store.TopicLawyer, created.ID, true)
	created.Data, created.Edits = nil, nil
	httpx.JSON(w, http.StatusCreated, map[string]any{"request": created})
}

// openExists answers a second request for a document whose request is still
// open; the web client reads the id from fields (see apps/web/src/lib/api.ts).
func openExists(id uuid.UUID) map[string]any {
	return map[string]any{"error": "open_exists", "code": "open_exists", "message": "По этому документу уже есть открытое обращение", "id": id, "fields": map[string]string{"id": id.String()}}
}

func lawyerID(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.Error(w, http.StatusNotFound, "not_found", "Обращение не найдено")
		return uuid.Nil, false
	}
	return id, true
}

func (s *Server) lawyerList(w http.ResponseWriter, r *http.Request) {
	list, err := s.Store.ListLawyerRequests(r.Context(), sessionFrom(r).User.ID)
	if err != nil {
		s.fail(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	httpx.JSON(w, http.StatusOK, map[string]any{"requests": list})
}

func (s *Server) lawyerOpenForDoc(w http.ResponseWriter, r *http.Request) {
	doc, err := uuid.Parse(r.URL.Query().Get("doc"))
	if err != nil {
		httpx.Error(w, http.StatusNotFound, "not_found", "Обращение не найдено")
		return
	}
	id, err := s.Store.OpenLawyerRequestForDoc(r.Context(), sessionFrom(r).User.ID, doc)
	if s.storeErr(w, err, "Обращение не найдено") {
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	httpx.JSON(w, http.StatusOK, map[string]any{"id": id})
}

func (s *Server) lawyerGet(w http.ResponseWriter, r *http.Request) {
	id, ok := lawyerID(w, r)
	if !ok {
		return
	}
	req, msgs, err := s.Store.GetLawyerRequest(r.Context(), sessionFrom(r).User.ID, id)
	if s.storeErr(w, err, "Обращение не найдено") {
		return
	}
	req.Data, req.Edits = nil, nil
	w.Header().Set("Cache-Control", "no-store")
	httpx.JSON(w, http.StatusOK, map[string]any{"request": req, "messages": msgs})
}

func (s *Server) lawyerMessage(w http.ResponseWriter, r *http.Request) {
	id, ok := lawyerID(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	user := sessionFrom(r).User.ID
	topic, err := s.Store.OwnLawyerRequestTopic(ctx, user, id)
	if s.storeErr(w, err, "Обращение не найдено") {
		return
	}
	var req struct {
		Text string `json:"text"`
	}
	if err := httpx.Decode(w, r, &req); err != nil {
		httpx.Error(w, http.StatusBadRequest, "bad_request", "Некорректный запрос")
		return
	}
	text, err := cleanMessage(req.Text)
	if err != nil {
		httpx.Error(w, http.StatusBadRequest, "bad_message", "Сообщение пустое или длиннее 2000 символов")
		return
	}
	subject := user.String()
	if _, ok, err := s.Store.TakeDaily(ctx, subject, "lawyer-message", lawyerMessagesPerDay); err != nil {
		s.fail(w, err)
		return
	} else if !ok {
		httpx.Error(w, http.StatusTooManyRequests, "rate_limited", "Сегодня отправлено слишком много сообщений. Продолжите завтра")
		return
	}
	prev, err := s.Store.AddLawyerMessage(ctx, id, "user", nil, text)
	if err != nil {
		_ = s.Store.RefundDaily(context.WithoutCancel(ctx), subject, "lawyer-message")
		s.storeErr(w, err, "Обращение не найдено")
		return
	}
	if prev != store.LawyerNew {
		s.notifyStaff(topic, id, false)
	}
	httpx.JSON(w, http.StatusCreated, map[string]any{"message": store.LawyerMessage{Author: "user", Text: text, CreatedAt: time.Now()}})
}

func (s *Server) lawyerDelete(w http.ResponseWriter, r *http.Request) {
	id, ok := lawyerID(w, r)
	if !ok {
		return
	}
	if s.storeErr(w, s.Store.DeleteLawyerRequest(r.Context(), sessionFrom(r).User.ID, id), "Обращение не найдено") {
		return
	}
	s.lawyerAudit(r, "lawyer_request.delete", id.String(), nil)
	w.WriteHeader(http.StatusNoContent)
}
