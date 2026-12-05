package server

import (
	"context"
	"errors"

	"github.com/dogovor-ai/api/internal/mail"
	"github.com/dogovor-ai/api/internal/store"
	"github.com/google/uuid"
)

// supportEnabled: help requests are accepted only when someone gets them:
// the bot and its group are set, or the fallback address and a mailer are.
func (s *Server) supportEnabled() bool {
	telegram := s.Cfg.TelegramBotToken != "" && s.Cfg.SupportNotifyChatID != ""
	email := s.Cfg.SupportNotifyEmail != "" && s.Mailer != nil
	return telegram || email
}

// staffNoticeText is the whole notice: the request number and the admin
// link, never the text, the email or the document.
func (s *Server) staffNoticeText(topic string, id uuid.UUID, fresh bool) string {
	label := "(сайт)"
	if topic == store.TopicLawyer {
		label = "(юрист)"
	}
	head := "Новое обращение " + label + " №" + lawyerNo(id)
	if !fresh {
		head = "Новое сообщение в обращении " + label + " №" + lawyerNo(id)
	}
	return head + "\n" + s.Cfg.AppURL + "/admin/lawyer/" + id.String()
}

// notifyStaff tells the staff about a new request (fresh) or a new message in
// one: to the topic's Telegram thread, or, when that is not set or the send
// fails, by email to the fallback address.
func (s *Server) notifyStaff(topic string, id uuid.UUID, fresh bool) {
	send := s.NotifySupport
	if topic == store.TopicLawyer {
		send = s.NotifyLawyer
	}
	fallback := func() {
		if err := s.Store.EnqueueRequestMail(context.Background(), s.mailQueue, store.MailStaffNotice, id); err != nil {
			s.Log.Error("staff notice not queued", "err", err)
			return
		}
		s.wakeMail()
	}
	if send == nil {
		fallback()
		return
	}
	send(s.staffNoticeText(topic, id, fresh), fallback)
}

// requestMail builds the emails about a help request: the staff notice
// (fallback channel) and the reply to a guest. ok=false: nothing to send.
func (s *Server) requestMail(ctx context.Context, j store.MailJob) (mail.Message, bool, error) {
	req, _, err := s.Store.AdminGetLawyerRequest(ctx, *j.RequestID)
	if errors.Is(err, store.ErrNotFound) {
		return mail.Message{}, false, nil
	} else if err != nil {
		return mail.Message{}, false, err
	}
	switch j.Kind {
	case store.MailStaffNotice:
		if s.Cfg.SupportNotifyEmail == "" {
			s.Log.Warn("staff notice: no fallback address")
			return mail.Message{}, false, nil
		}
		return mail.Message{To: s.Cfg.SupportNotifyEmail, Subject: "Новое обращение №" + lawyerNo(req.ID), Text: s.staffNoticeText(req.Topic, req.ID, true) + "\n"}, true, nil
	case store.MailSupportReply:
		if req.GuestEmail == "" || j.MessageID == nil {
			return mail.Message{}, false, nil
		}
		reply, err := s.Store.StaffMessage(ctx, req.ID, *j.MessageID)
		if errors.Is(err, store.ErrNotFound) {
			return mail.Message{}, false, nil
		} else if err != nil {
			return mail.Message{}, false, err
		}
		return mail.Message{To: req.GuestEmail, Subject: "Ответ на ваше обращение", Text: "Здравствуйте!\n\n" + reply +
			"\n\nЧтобы задать новый вопрос, нажмите «Помощь» на сайте: " + s.Cfg.AppURL + "\n"}, true, nil
	}
	return mail.Message{}, false, nil
}
