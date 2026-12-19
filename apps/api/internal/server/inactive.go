package server

import (
	"context"
	"fmt"
	"os"
	"time"

	"github.com/dogovor-ai/api/internal/mail"
)

func (s *Server) RunInactivity(ctx context.Context) {
	apply := os.Getenv("RETENTION_APPLY") == "true"
	for ctx.Err() == nil {
		r, err := s.Store.ProcessInactive(ctx, apply, func(ctx context.Context, address string, days int) error {
			sendCtx, cancel := context.WithTimeout(ctx, mailSendTimeout)
			defer cancel()
			return s.send(sendCtx, mail.Message{To: address, Subject: "договор.ai — предупреждение об удалении аккаунта", Text: fmt.Sprintf("Вы давно не заходили на договор.ai. До возможного удаления аккаунта и его данных осталось не менее %d сут. Чтобы сохранить аккаунт, войдите на сайт. Если вы уже вошли, ничего делать не нужно.", days)})
		})
		if err != nil {
			s.Log.Error("inactivity check failed")
		} else if r.Warnings+r.Deletions+r.Held > 0 {
			s.Log.Info("inactive accounts", "apply", apply, "warnings_due", r.Warnings, "deletions_due", r.Deletions, "review", r.Held)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Hour):
		}
	}
}
