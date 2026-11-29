package server

import (
	"errors"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/dogovor-ai/api/internal/httpx"
	"github.com/dogovor-ai/api/internal/mfa"
	"github.com/dogovor-ai/api/internal/store"
)

// mfaFresh is how long a confirmed second factor opens the admin area.
const mfaFresh = 12 * time.Hour

const mfaIssuer = "договор.ai"

func isStaff(r store.Role) bool {
	return r == store.RoleAdmin || r == store.RoleLawyer || r == store.RoleEditor
}

// mfaFreshIn reports whether the session confirmed the second factor recently.
func mfaFreshIn(sess *store.Session) bool {
	return sess.MFAAt != nil && time.Since(*sess.MFAAt) < mfaFresh
}

// requireStaff guards the second-factor endpoints: only staff enrol.
func requireStaff(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if sess := sessionFrom(r); sess == nil || !isStaff(sess.User.Role) {
			httpx.Error(w, http.StatusNotFound, "not_found", "Страница не найдена")
			return
		}
		next.ServeHTTP(w, r)
	})
}

type mfaCode struct {
	Code string `json:"code"`
}

func (s *Server) mfaStatus(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	sess := sessionFrom(r)
	m, err := s.Store.MFAByUser(r.Context(), sess.User.ID)
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		s.fail(w, err)
		return
	}
	enrolled := err == nil && m.EnabledAt != nil
	left := 0
	if enrolled {
		if left, err = s.Store.BackupCodesLeft(r.Context(), sess.User.ID); err != nil {
			s.fail(w, err)
			return
		}
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"enrolled": enrolled, "verified": enrolled && mfaFreshIn(sess), "backupLeft": left})
}

func (s *Server) mfaSetup(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	sess := sessionFrom(r)
	secret := mfa.NewSecret()
	enc, err := s.MFA.Seal(secret)
	if err != nil {
		s.fail(w, err)
		return
	}
	if err := s.Store.StartMFA(r.Context(), sess.User.ID, enc); errors.Is(err, store.ErrConflict) {
		httpx.Error(w, http.StatusConflict, "mfa_enabled", "Двухфакторный вход уже подключён")
		return
	} else if err != nil {
		s.fail(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]string{
		"secret": mfa.EncodeSecret(secret),
		"url":    mfa.OTPAuthURL(secret, sess.User.Email, mfaIssuer),
	})
}

// readCode decodes the body and applies the attempt limit.
func (s *Server) readCode(w http.ResponseWriter, r *http.Request) (string, bool) {
	var req mfaCode
	if err := httpx.Decode(w, r, &req); err != nil {
		httpx.Error(w, http.StatusBadRequest, "bad_request", "Некорректный запрос")
		return "", false
	}
	if !s.limit(w, r, "mfa:"+sessionFrom(r).User.ID.String(), 5, 15*time.Minute) {
		return "", false
	}
	return req.Code, true
}

func badCode(w http.ResponseWriter) {
	httpx.Error(w, http.StatusBadRequest, "bad_code", "Неверный код")
}

// openSecret loads the enrolment and decrypts its secret.
func (s *Server) openSecret(r *http.Request) (store.MFA, []byte, error) {
	m, err := s.Store.MFAByUser(r.Context(), sessionFrom(r).User.ID)
	if err != nil {
		return m, nil, err
	}
	secret, err := s.MFA.Open(m.SecretEnc)
	return m, secret, err
}

func (s *Server) mfaEnable(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	code, ok := s.readCode(w, r)
	if !ok {
		return
	}
	sess := sessionFrom(r)
	m, secret, err := s.openSecret(r)
	if errors.Is(err, store.ErrNotFound) {
		httpx.Error(w, http.StatusConflict, "mfa_not_started", "Сначала отсканируйте QR-код")
		return
	} else if err != nil {
		s.fail(w, err)
		return
	}
	if m.EnabledAt != nil {
		httpx.Error(w, http.StatusConflict, "mfa_enabled", "Двухфакторный вход уже подключён")
		return
	}
	step, ok := mfa.Verify(secret, code, time.Now(), 0)
	if !ok {
		badCode(w)
		return
	}
	plain, hashes := mfa.NewBackupCodes()
	if err := s.Store.EnableMFA(r.Context(), sess.User.ID, step, hashes); errors.Is(err, store.ErrConflict) {
		httpx.Error(w, http.StatusConflict, "mfa_enabled", "Двухфакторный вход уже подключён")
		return
	} else if err != nil {
		s.fail(w, err)
		return
	}
	if !s.confirmSession(w, r, "mfa.enable", nil) {
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"backupCodes": plain})
}

// verifyTOTP checks an app code and records its step against replay.
func (s *Server) verifyTOTP(r *http.Request, m store.MFA, secret []byte, code string) (bool, error) {
	step, ok := mfa.Verify(secret, code, time.Now(), m.LastStep)
	if !ok {
		return false, nil
	}
	return s.Store.AdvanceMFAStep(r.Context(), sessionFrom(r).User.ID, step)
}

func (s *Server) mfaVerify(w http.ResponseWriter, r *http.Request) {
	code, ok := s.readCode(w, r)
	if !ok {
		return
	}
	sess := sessionFrom(r)
	m, secret, err := s.openSecret(r)
	if errors.Is(err, store.ErrNotFound) || (err == nil && m.EnabledAt == nil) {
		httpx.Error(w, http.StatusConflict, "mfa_not_enabled", "Двухфакторный вход ещё не подключён")
		return
	} else if err != nil {
		s.fail(w, err)
		return
	}
	if len(code) == 6 {
		ok, err := s.verifyTOTP(r, m, secret, code)
		if err != nil {
			s.fail(w, err)
			return
		}
		if !ok {
			badCode(w)
			return
		}
		if s.confirmSession(w, r, "", nil) {
			w.WriteHeader(http.StatusNoContent)
		}
		return
	}
	left, ok, err := s.Store.UseBackupCode(r.Context(), sess.User.ID, mfa.HashBackupCode(code))
	if err != nil {
		s.fail(w, err)
		return
	}
	if !ok {
		badCode(w)
		return
	}
	if s.confirmSession(w, r, "mfa.backup_used", map[string]any{"left": left}) {
		w.WriteHeader(http.StatusNoContent)
	}
}

// confirmSession marks the session as confirmed and writes the audit entry
// (when action is set). It answers 500 itself and returns false on error.
func (s *Server) confirmSession(w http.ResponseWriter, r *http.Request, action string, details map[string]any) bool {
	sess := sessionFrom(r)
	if err := s.Store.MarkSessionMFA(r.Context(), sess.TokenHash); err != nil {
		s.fail(w, err)
		return false
	}
	if action != "" {
		if err := s.Store.AddAudit(r.Context(), sess.User.ID, action, sess.User.ID.String(), details); err != nil {
			s.fail(w, err)
			return false
		}
	}
	return true
}

func (s *Server) mfaBackupCodes(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	code, ok := s.readCode(w, r)
	if !ok {
		return
	}
	sess := sessionFrom(r)
	m, secret, err := s.openSecret(r)
	if errors.Is(err, store.ErrNotFound) || (err == nil && m.EnabledAt == nil) {
		httpx.Error(w, http.StatusConflict, "mfa_not_enabled", "Двухфакторный вход ещё не подключён")
		return
	} else if err != nil {
		s.fail(w, err)
		return
	}
	if ok, err := s.verifyTOTP(r, m, secret, code); err != nil {
		s.fail(w, err)
		return
	} else if !ok {
		badCode(w)
		return
	}
	plain, hashes := mfa.NewBackupCodes()
	if err := s.Store.ReplaceBackupCodes(r.Context(), sess.User.ID, hashes); err != nil {
		s.fail(w, err)
		return
	}
	if err := s.Store.AddAudit(r.Context(), sess.User.ID, "mfa.backup_regenerate", sess.User.ID.String(), nil); err != nil {
		s.fail(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"backupCodes": plain})
}

func (s *Server) adminResetMFA(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.Error(w, http.StatusNotFound, "not_found", "Пользователь не найден")
		return
	}
	actor := sessionFrom(r).User
	if id == actor.ID {
		httpx.Error(w, http.StatusBadRequest, "self_mfa", "Нельзя сбросить собственную 2FA")
		return
	}
	if _, err := s.Store.UserByID(r.Context(), id); s.storeErr(w, err, "Пользователь не найден") {
		return
	}
	if err := s.Store.ResetMFA(r.Context(), id); err != nil {
		s.fail(w, err)
		return
	}
	if err := s.Store.AddAudit(r.Context(), actor.ID, "mfa.reset", id.String(), nil); err != nil {
		s.fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
