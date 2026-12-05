package server

import (
	"context"
	"encoding/json"
	"net/http"

	"github.com/dogovor-ai/api/internal/httpx"
	"github.com/dogovor-ai/api/internal/mail"
	"github.com/dogovor-ai/api/internal/store"
	"github.com/dogovor-ai/api/internal/tmpl"
	"github.com/google/uuid"
)

// Admins read requests to the lawyer and answer them. Opening a request shows
// a user's document, so every view, answer and status change is audited (ids
// and statuses only, never texts or data).

func (s *Server) lawyerAudit(r *http.Request, action, target string, details map[string]any) {
	if err := s.Store.AddAudit(r.Context(), sessionFrom(r).User.ID, action, target, details); err != nil {
		s.Log.Error("audit failed", "action", action, "err", err)
	}
}

// requestScope is which requests this staff member may see and answer: all
// for admins (topic ""), only requests to the lawyer for lawyers. Any other
// role gets nothing (ok false), should it ever reach these routes.
func requestScope(r *http.Request) (topic string, ok bool) {
	sess := sessionFrom(r)
	if sess == nil {
		return "", false
	}
	switch sess.User.Role {
	case store.RoleAdmin:
		return "", true
	case store.RoleLawyer:
		return store.TopicLawyer, true
	}
	return "", false
}

// requestInScope looks up the request's topic, without decrypting anything,
// and answers 404 with msg both for a missing request and for one this staff
// member may not see: the two cannot be told apart.
func (s *Server) requestInScope(w http.ResponseWriter, r *http.Request, id uuid.UUID, msg string) bool {
	sc, ok := requestScope(r)
	if !ok {
		httpx.Error(w, http.StatusNotFound, "not_found", msg)
		return false
	}
	topic, err := s.Store.LawyerRequestTopic(r.Context(), id)
	if s.storeErr(w, err, msg) {
		return false
	}
	if sc != "" && topic != sc {
		httpx.Error(w, http.StatusNotFound, "not_found", msg)
		return false
	}
	return true
}

func (s *Server) adminLawyerList(w http.ResponseWriter, r *http.Request) {
	status := r.URL.Query().Get("status")
	if status != "" && status != store.LawyerNew && status != store.LawyerAnswered && status != store.LawyerClosed {
		httpx.Error(w, http.StatusBadRequest, "bad_status", "Неизвестный статус")
		return
	}
	topic := r.URL.Query().Get("topic")
	if topic != "" && topic != store.TopicLawyer && topic != store.TopicSupport {
		httpx.Error(w, http.StatusBadRequest, "bad_topic", "Неизвестная тема")
		return
	}
	sc, ok := requestScope(r)
	if !ok {
		httpx.Error(w, http.StatusNotFound, "not_found", "Страница не найдена")
		return
	}
	if sc != "" {
		topic = sc
	}
	list, err := s.Store.AdminListLawyerRequests(r.Context(), status, topic)
	if err != nil {
		s.fail(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	httpx.JSON(w, http.StatusOK, map[string]any{"requests": list})
}

func (s *Server) adminLawyerGet(w http.ResponseWriter, r *http.Request) {
	id, ok := lawyerID(w, r)
	if !ok {
		return
	}
	if !s.requestInScope(w, r, id, "Обращение не найдено") {
		return
	}
	ctx := r.Context()
	req, msgs, err := s.Store.AdminGetLawyerRequest(ctx, id)
	if s.storeErr(w, err, "Обращение не найдено") {
		return
	}
	out := map[string]any{"messages": msgs}
	// An old template version still renders: the lawyer sees what was sent.
	if t, terr := s.Templates.Version(ctx, req.TemplateSlug, req.TemplateVersion); terr == nil {
		var data tmpl.Data
		var edits tmpl.Edits
		_ = json.Unmarshal(req.Data, &data)
		_ = json.Unmarshal(req.Edits, &edits)
		out["document"] = tmpl.Render(t, data, edits)
	} else {
		out["document"] = nil
	}
	req.Data, req.Edits = nil, nil
	out["request"] = req
	s.lawyerAudit(r, "lawyer_request.view", id.String(), nil)
	w.Header().Set("Cache-Control", "no-store")
	httpx.JSON(w, http.StatusOK, out)
}

func (s *Server) adminLawyerReply(w http.ResponseWriter, r *http.Request) {
	id, ok := lawyerID(w, r)
	if !ok {
		return
	}
	var body struct {
		Text string `json:"text"`
	}
	if err := httpx.Decode(w, r, &body); err != nil {
		httpx.Error(w, http.StatusBadRequest, "bad_request", "Некорректный запрос")
		return
	}
	text, err := cleanMessage(body.Text)
	if err != nil {
		httpx.Error(w, http.StatusBadRequest, "bad_message", "Сообщение пустое или длиннее 2000 символов")
		return
	}
	if !s.requestInScope(w, r, id, "Обращение удалено") {
		return
	}
	ctx := r.Context()
	req, _, err := s.Store.AdminGetLawyerRequest(ctx, id)
	if s.storeErr(w, err, "Обращение удалено") {
		return
	}
	staff := sessionFrom(r).User.ID
	msgID, err := s.Store.AddStaffMessage(ctx, id, &staff, text)
	if s.storeErr(w, err, "Обращение удалено") {
		return
	}
	s.lawyerAudit(r, "lawyer_request.reply", id.String(), nil)
	if req.UserID != nil {
		if err := s.Store.EnqueueUserRequestMail(context.WithoutCancel(ctx), s.mailQueue, store.MailLawyerReply, *req.UserID, id); err != nil {
			s.Log.Error("email not queued", "kind", store.MailLawyerReply, "err", err)
		} else {
			s.wakeMail()
		}
	} else if err := s.Store.EnqueueReplyMail(context.WithoutCancel(ctx), s.mailQueue, id, msgID); err != nil {
		s.Log.Error("guest reply not queued", "err", err)
	} else {
		s.wakeMail()
	}
	httpx.JSON(w, http.StatusCreated, map[string]any{"message": store.LawyerMessage{Author: "staff", Text: text}})
}

func (s *Server) adminLawyerStatus(w http.ResponseWriter, r *http.Request) {
	id, ok := lawyerID(w, r)
	if !ok {
		return
	}
	var body struct {
		Status string `json:"status"`
	}
	if err := httpx.Decode(w, r, &body); err != nil || (body.Status != store.LawyerClosed && body.Status != store.LawyerNew) {
		httpx.Error(w, http.StatusBadRequest, "bad_status", "Можно закрыть обращение или вернуть его в новые")
		return
	}
	if !s.requestInScope(w, r, id, "Обращение удалено") {
		return
	}
	if s.storeErr(w, s.Store.SetLawyerStatus(r.Context(), id, body.Status), "Обращение удалено") {
		return
	}
	s.lawyerAudit(r, "lawyer_request.status", id.String(), map[string]any{"status": body.Status})
	httpx.JSON(w, http.StatusOK, map[string]any{"status": body.Status})
}

// lawyerReplyMail tells the user the lawyer answered: a link only, no text
// and no document title (it may hold personal data). A request about the
// site is answered by support, so its email names no lawyer.
func (s *Server) lawyerReplyMail(u store.User, topic string) mail.Message {
	if topic == store.TopicSupport {
		return mail.Message{
			To:      u.Email,
			Subject: "Ответ на ваше обращение",
			Text:    "Здравствуйте!\n\nМы ответили на ваше обращение. Открыть переписку: " + s.Cfg.AppURL + "/account/lawyer\n",
		}
	}
	return mail.Message{
		To:      u.Email,
		Subject: "Юрист ответил на ваше обращение",
		Text:    "Здравствуйте!\n\nЮрист ответил на ваше обращение по документу. Открыть переписку: " + s.Cfg.AppURL + "/account/lawyer\n",
	}
}
