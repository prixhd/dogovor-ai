package server

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/dogovor-ai/api/internal/httpx"
	"github.com/dogovor-ai/api/internal/mail"
	"github.com/dogovor-ai/api/internal/mfa"
	"github.com/dogovor-ai/api/internal/store"
)

// mfaFresh is how long a confirmed second factor opens the admin area.
const mfaFresh = 12 * time.Hour

const mfaIssuer = "договор.ai"

// Code attempts per user: a short window against bursts and a daily cap
// against slow online guessing.
const (
	mfaBurst     = 5
	mfaBurstWin  = 15 * time.Minute
	mfaDaily     = 20
	mfaDailyWin  = 24 * time.Hour
	msgEnabled   = "Двухфакторный вход уже подключён"
	msgNotEnable = "Двухфакторный вход ещё не подключён"
)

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
	// Token is the one-time enrolment link (setup and enable only).
	Token string `json:"token"`
}

// enrolTTL is how long the emailed enrolment link works.
const enrolTTL = time.Hour

// mfaEnrolLink emails a staff member the one-time link that opens the first
// 2FA enrolment (audit 09.12). Knowing the password is not enough to enrol:
// the link goes only to the account's own address. Asking again replaces
// the earlier link.
func (s *Server) mfaEnrolLink(w http.ResponseWriter, r *http.Request) {
	sess := sessionFrom(r)
	if m, err := s.Store.MFAByUser(r.Context(), sess.User.ID); err == nil && m.EnabledAt != nil {
		httpx.Error(w, http.StatusConflict, "mfa_enabled", msgEnabled)
		return
	} else if err != nil && !errors.Is(err, store.ErrNotFound) {
		s.fail(w, err)
		return
	}
	if !s.limit(w, r, "mfa-link:"+sess.User.ID.String(), 3, time.Hour) {
		return
	}
	s.enqueueMail(r.Context(), store.MailMFAEnroll, &sess.User.ID)
	go s.securityNotice("запрошена ссылка для подключения двухфакторного входа ("+string(sess.User.Role)+")", sess.User.ID)
	w.WriteHeader(http.StatusNoContent)
}

// mfaEnrolMail builds the enrolment link email.
func (s *Server) mfaEnrolMail(ctx context.Context, u store.User) (mail.Message, error) {
	tok, err := s.Store.IssueEmailToken(ctx, u.ID, store.TokenMFAEnroll, enrolTTL)
	if err != nil {
		return mail.Message{}, err
	}
	return mail.Message{To: u.Email, Subject: "Подключение двухфакторного входа на договор.ai", Text: "Здравствуйте!\n\n" +
		"Чтобы подключить приложение-аутентификатор для входа в админку, откройте ссылку, войдя в свой аккаунт:\n" + s.link("/admin", tok) + "\n\n" +
		"Ссылка действует 1 час и работает один раз. Если вы её не запрашивали, кто-то знает ваш пароль: смените его через «Забыли пароль?» и сообщите администратору.\n"}, nil
}

// loadMFA returns the enrolment and its decrypted secret. An enrolment whose
// secret no longer decrypts is dropped and reported as ErrNotFound.
func (s *Server) loadMFA(r *http.Request) (store.MFA, []byte, error) {
	uid := sessionFrom(r).User.ID
	m, err := s.Store.MFAByUser(r.Context(), uid)
	if err != nil {
		return m, nil, err
	}
	secret, err := s.MFA.Open(m.SecretEnc, uid[:])
	if err != nil {
		s.Log.Warn("mfa secret undecryptable, enrolment dropped", "user", uid.String())
		if err := s.Store.DropMFA(r.Context(), uid); err != nil {
			return m, nil, err
		}
		return m, nil, store.ErrNotFound
	}
	return m, secret, nil
}

func (s *Server) mfaStatus(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	sess := sessionFrom(r)
	m, _, err := s.loadMFA(r)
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
	var req mfaCode
	if err := httpx.Decode(w, r, &req); err != nil {
		httpx.Error(w, http.StatusBadRequest, "bad_request", "Некорректный запрос")
		return
	}
	if m, err := s.Store.MFAByUser(r.Context(), sess.User.ID); err == nil && m.EnabledAt != nil {
		httpx.Error(w, http.StatusConflict, "mfa_enabled", msgEnabled)
		return
	}
	if !s.enrolTokenOK(w, r, req.Token) {
		return
	}
	// Drops an enrolment sealed under a previous key, so StartMFA can proceed.
	if _, _, err := s.loadMFA(r); err != nil && !errors.Is(err, store.ErrNotFound) {
		s.fail(w, err)
		return
	}
	secret := mfa.NewSecret()
	enc, err := s.MFA.Seal(secret, sess.User.ID[:])
	if err != nil {
		s.fail(w, err)
		return
	}
	if err := s.Store.StartMFA(r.Context(), sess.User.ID, enc); errors.Is(err, store.ErrConflict) {
		httpx.Error(w, http.StatusConflict, "mfa_enabled", msgEnabled)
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

// enrolTokenOK checks the emailed enrolment link of the signed-in user
// without spending it (setup may be repeated; enable spends it) and answers
// 403 itself. The token has 256 bits: guessing needs no extra limit.
func (s *Server) enrolTokenOK(w http.ResponseWriter, r *http.Request, token string) bool {
	if token != "" {
		u, err := s.Store.TokenUser(r.Context(), token, store.TokenMFAEnroll)
		if err == nil && u.ID == sessionFrom(r).User.ID {
			return true
		}
		if err != nil && !errors.Is(err, store.ErrNotFound) {
			s.fail(w, err)
			return false
		}
	}
	httpx.Error(w, http.StatusForbidden, "mfa_link_required", "Откройте ссылку для подключения из письма. Запросить новую можно на этой странице")
	return false
}

// readCode decodes the body and applies the attempt limits. Unlike the
// sign-in limits, these fail closed: a broken limiter must not open the
// door to guessing.
func (s *Server) readCode(w http.ResponseWriter, r *http.Request) (string, bool) {
	req, ok := s.readCodeReq(w, r)
	return req.Code, ok
}

// readCodeReq is readCode with the whole body (enable needs the token too).
func (s *Server) readCodeReq(w http.ResponseWriter, r *http.Request) (mfaCode, bool) {
	var req mfaCode
	if err := httpx.Decode(w, r, &req); err != nil {
		httpx.Error(w, http.StatusBadRequest, "bad_request", "Некорректный запрос")
		return req, false
	}
	uid := sessionFrom(r).User.ID.String()
	for _, l := range []struct {
		key string
		n   int
		win time.Duration
	}{{"mfa:" + uid, mfaBurst, mfaBurstWin}, {"mfa-day:" + uid, mfaDaily, mfaDailyWin}} {
		ok, err := s.limiter().Hit(r.Context(), l.key, l.n, l.win)
		if err != nil {
			s.fail(w, err)
			return req, false
		}
		if !ok {
			httpx.Error(w, http.StatusTooManyRequests, "rate_limited", "Слишком много попыток. Попробуйте позже")
			return req, false
		}
	}
	req.Code = strings.TrimSpace(req.Code)
	return req, true
}

// totpInput returns the code without spaces if it looks like an app code.
func totpInput(code string) (string, bool) {
	c := strings.ReplaceAll(code, " ", "")
	if len(c) != 6 {
		return "", false
	}
	for _, ch := range c {
		if ch < '0' || ch > '9' {
			return "", false
		}
	}
	return c, true
}

// badCode answers 400 and records the failed attempt (no code in the log).
func (s *Server) badCode(w http.ResponseWriter, r *http.Request, kind string) {
	uid := sessionFrom(r).User.ID
	if err := s.Store.AddAudit(r.Context(), uid, "mfa.fail", uid.String(), map[string]any{"kind": kind}); err != nil {
		s.Log.Error("audit mfa.fail", "err", err)
	}
	httpx.Error(w, http.StatusBadRequest, "bad_code", "Неверный код")
}

func (s *Server) mfaEnable(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	req, ok := s.readCodeReq(w, r)
	if !ok || !s.enrolTokenOK(w, r, req.Token) {
		return
	}
	code := req.Code
	sess := sessionFrom(r)
	m, secret, err := s.loadMFA(r)
	if errors.Is(err, store.ErrNotFound) {
		httpx.Error(w, http.StatusConflict, "mfa_not_started", "Сначала отсканируйте QR-код")
		return
	} else if err != nil {
		s.fail(w, err)
		return
	}
	if m.EnabledAt != nil {
		httpx.Error(w, http.StatusConflict, "mfa_enabled", msgEnabled)
		return
	}
	c, isTOTP := totpInput(code)
	step, ok := mfa.Verify(secret, c, time.Now(), 0)
	if !isTOTP || !ok {
		s.badCode(w, r, "enable")
		return
	}
	// The link works once: spent only after the app code proved the scan.
	if err := s.Store.SpendToken(r.Context(), req.Token, store.TokenMFAEnroll, sess.User.ID); errors.Is(err, store.ErrNotFound) {
		httpx.Error(w, http.StatusForbidden, "mfa_link_required", "Ссылка для подключения уже использована. Запросите новую")
		return
	} else if err != nil {
		s.fail(w, err)
		return
	}
	plain := mfa.NewBackupCodes()
	hashes := make([][]byte, len(plain))
	for i, p := range plain {
		hashes[i] = s.MFA.BackupHash(sess.User.ID[:], p)
	}
	if err := s.Store.EnableMFA(r.Context(), sess.User.ID, step, hashes); errors.Is(err, store.ErrConflict) {
		httpx.Error(w, http.StatusConflict, "mfa_enabled", msgEnabled)
		return
	} else if err != nil {
		s.fail(w, err)
		return
	}
	if !s.confirmSession(w, r, "mfa.enable", nil) {
		return
	}
	go s.securityNotice("сотрудник ("+string(sess.User.Role)+") подключил двухфакторный вход", sess.User.ID)
	httpx.JSON(w, http.StatusOK, map[string]any{"backupCodes": plain})
}

// verifyTOTP checks an app code and records its step against replay.
func (s *Server) verifyTOTP(r *http.Request, m store.MFA, secret []byte, code string) (bool, error) {
	c, isTOTP := totpInput(code)
	if !isTOTP {
		return false, nil
	}
	step, ok := mfa.Verify(secret, c, time.Now(), m.LastStep)
	if !ok {
		return false, nil
	}
	return s.Store.AdvanceMFAStep(r.Context(), sessionFrom(r).User.ID, step)
}

// enabledMFA loads an enabled enrolment or answers 409 itself.
func (s *Server) enabledMFA(w http.ResponseWriter, r *http.Request) (store.MFA, []byte, bool) {
	m, secret, err := s.loadMFA(r)
	if errors.Is(err, store.ErrNotFound) || (err == nil && m.EnabledAt == nil) {
		httpx.Error(w, http.StatusConflict, "mfa_not_enabled", msgNotEnable)
		return m, nil, false
	} else if err != nil {
		s.fail(w, err)
		return m, nil, false
	}
	return m, secret, true
}

func (s *Server) mfaVerify(w http.ResponseWriter, r *http.Request) {
	code, ok := s.readCode(w, r)
	if !ok {
		return
	}
	sess := sessionFrom(r)
	m, secret, ok := s.enabledMFA(w, r)
	if !ok {
		return
	}
	if _, isTOTP := totpInput(code); isTOTP {
		ok, err := s.verifyTOTP(r, m, secret, code)
		if err != nil {
			s.fail(w, err)
			return
		}
		if !ok {
			s.badCode(w, r, "totp")
			return
		}
		if s.confirmSession(w, r, "mfa.verify", nil) {
			w.WriteHeader(http.StatusNoContent)
		}
		return
	}
	left, ok, err := s.Store.UseBackupCode(r.Context(), sess.User.ID, s.MFA.BackupHash(sess.User.ID[:], code))
	if err != nil {
		s.fail(w, err)
		return
	}
	if !ok {
		s.badCode(w, r, "backup")
		return
	}
	if s.confirmSession(w, r, "mfa.backup_used", map[string]any{"left": left}) {
		w.WriteHeader(http.StatusNoContent)
	}
}

// confirmSession swaps the session for a fresh confirmed one (new cookies)
// and writes the audit entry. It answers errors itself and returns false.
func (s *Server) confirmSession(w http.ResponseWriter, r *http.Request, action string, details map[string]any) bool {
	sess := sessionFrom(r)
	tok, csrf, err := s.Store.ConfirmSessionMFA(r.Context(), sess.TokenHash, sess.User.ID, time.Now())
	if err != nil {
		s.fail(w, err)
		return false
	}
	s.setSessionCookies(w, tok, csrf)
	if err := s.Store.AddAudit(r.Context(), sess.User.ID, action, sess.User.ID.String(), details); err != nil {
		s.fail(w, err)
		return false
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
	m, secret, ok := s.enabledMFA(w, r)
	if !ok {
		return
	}
	if ok, err := s.verifyTOTP(r, m, secret, code); err != nil {
		s.fail(w, err)
		return
	} else if !ok {
		s.badCode(w, r, "regenerate")
		return
	}
	plain := mfa.NewBackupCodes()
	hashes := make([][]byte, len(plain))
	for i, p := range plain {
		hashes[i] = s.MFA.BackupHash(sess.User.ID[:], p)
	}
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
	go s.securityNotice("администратор сбросил двухфакторный вход сотрудника", id)
	w.WriteHeader(http.StatusNoContent)
}
