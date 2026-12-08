package server

import (
	"context"
	"time"

	"github.com/google/uuid"
)

// securityNotice tells the admins' Telegram chat about a security event
// (audit 09.12): role and block changes, 2FA enrolment and resets, bursts of
// failed sign-ins. The text carries no personal data: a short account id
// and the audit page link; details are in the audit log. At most
// securityNoticeMax notices an hour, so an attack cannot flood the chat.
func (s *Server) securityNotice(text string, user uuid.UUID) {
	if s.NotifyAdmins == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if ok, err := s.limiter().Hit(ctx, "security-notice", securityNoticeMax, time.Hour); err == nil && !ok {
		return
	}
	msg := "Безопасность: " + text
	if user != uuid.Nil {
		msg += "\nАккаунт …" + user.String()[len(user.String())-8:]
	}
	msg += "\n" + s.Cfg.AppURL + "/admin/audit"
	s.NotifyAdmins(msg, func() { s.Log.Error("security notice not sent") })
}

const securityNoticeMax = 20
