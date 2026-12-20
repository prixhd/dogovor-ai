package server

import (
	"context"
	"errors"
	"time"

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

// deliverStaffNotice sends an already queued notice through Telegram first,
// then falls back to email. The worker retries when neither channel succeeds.
func (s *Server) deliverStaffNotice(ctx context.Context, j store.MailJob) error {
	if j.RequestID == nil {
		return nil
	}
	topic, err := s.Store.LawyerRequestTopic(ctx, *j.RequestID)
	if errors.Is(err, store.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	send := s.NotifySupport
	if topic == store.TopicLawyer {
		send = s.NotifyLawyer
	}
	text := s.staffNoticeText(topic, *j.RequestID, j.MessageID == nil)
	if send != nil {
		tgCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
		err = send(tgCtx, text)
		cancel()
		if err == nil {
			return nil
		}
	}
	if s.Cfg.SupportNotifyEmail == "" || s.Mailer == nil {
		if err != nil {
			return err
		}
		return errMailNotConfigured
	}
	subject := "Новое обращение №"
	if j.MessageID != nil {
		subject = "Новое сообщение в обращении №"
	}
	return s.send(ctx, mail.Message{To: s.Cfg.SupportNotifyEmail, Subject: subject + lawyerNo(*j.RequestID), Text: text + "\n"})
}

// requestMail builds a reply to a guest. ok=false means nothing to send.
func (s *Server) requestMail(ctx context.Context, j store.MailJob) (mail.Message, bool, error) {
	req, _, err := s.Store.AdminGetLawyerRequest(ctx, *j.RequestID)
	if errors.Is(err, store.ErrNotFound) {
		return mail.Message{}, false, nil
	} else if err != nil {
		return mail.Message{}, false, err
	}
	switch j.Kind {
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

func (s *Server) deliverClosingWarning(ctx context.Context, j store.MailJob) error {
	if j.RequestID == nil {
		return errObsoleteWarning
	}
	req, _, err := s.Store.AdminGetLawyerRequest(ctx, *j.RequestID)
	if errors.Is(err, store.ErrNotFound) {
		return errObsoleteWarning
	}
	if err != nil {
		return err
	}
	address := req.GuestEmail
	if req.UserID != nil {
		u, err := s.Store.UserByID(ctx, *req.UserID)
		if err != nil {
			return err
		}
		address = u.Email
	}
	current, err := s.Store.WarningCurrent(ctx, j)
	if err != nil {
		return err
	}
	if !current {
		return errObsoleteWarning
	}
	if address == "" {
		return errNoAddress
	}
	return s.send(ctx, mail.Message{To: address, Subject: "договор.ai — закрытие обращения №" + lawyerNo(req.ID), Text: "Ваше обращение ожидает ответа. Через семь дней оно будет закрыто. Если вопрос актуален, напишите в обращении или свяжитесь с поддержкой через сайт."})
}
