// Package server wires HTTP routes to their handlers.
package server

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"sync/atomic"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/dogovor-ai/api/internal/config"
	"github.com/dogovor-ai/api/internal/errtrack"
	"github.com/dogovor-ai/api/internal/httpx"
	"github.com/dogovor-ai/api/internal/mail"
	"github.com/dogovor-ai/api/internal/mfa"
	"github.com/dogovor-ai/api/internal/seal"
	"github.com/dogovor-ai/api/internal/store"
	"github.com/dogovor-ai/api/internal/tmpl"
	"github.com/dogovor-ai/api/internal/uploads"
)

// Server holds shared dependencies of all handlers.
type Server struct {
	// stopping is set when shutdown starts (Stopping): a request cut then is
	// the server's doing, not the client leaving.
	stopping  atomic.Bool
	Cfg       config.Config
	DB        *pgxpool.Pool
	Store     *store.Store
	Log       *slog.Logger
	Templates *TemplateService
	Yandex    YandexEndpoints
	// CaptchaURL overrides the SmartCaptcha check address (tests).
	CaptchaURL string
	rateInfo   keyRatesInfo
	// Limits counts rate limits (nil: Postgres; see limiter).
	Limits Limiter
	// Uploads stores article pictures (folder or S3 bucket; see uploadStorage).
	Uploads uploads.Storage
	AI      AI
	// MFA seals staff TOTP secrets.
	MFA *mfa.Sealer
	// Mailer sends confirmation and password-reset emails (nil: not configured).
	Mailer mail.Mailer
	// Errors sends 500s, panics and site errors to GlitchTip (nil: disabled).
	Errors *errtrack.Tracker
	// mailQueue names this server's email queue in the database ("main"; test
	// servers use their own); mailWake wakes its senders for a new job.
	mailQueue string
	mailWake  chan struct{}
	// NotifyLawyer and NotifySupport post «new request» notices to the
	// Telegram topics (nil: not set); see deliverStaffNotice.
	NotifyLawyer  func(context.Context, string) error
	NotifySupport func(context.Context, string) error
	// NotifyAdmins posts operational notices (the duty requisites check) to
	// the admins' Telegram chat; nil when it is not set up.
	NotifyAdmins func(text string, onFail func())
	// uploadsLoggedAt: when a storage failure was last logged (unix ns), so
	// an unreachable bucket writes one line a minute, not one per request.
	uploadsLoggedAt atomic.Int64
}

// Router builds the chi router with all routes.
func (s *Server) Router() http.Handler {
	r := chi.NewRouter()
	// errtrack sits inside the logger, so its 500 for a panic is logged too;
	// chi's Recoverer stays outermost as the last resort.
	r.Use(middleware.Recoverer, httpx.SecurityHeaders, httpx.Logger(s.Log), s.Errors.Middleware, s.ipLimit)

	r.Get("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		httpx.JSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	r.Get("/readyz", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		if err := s.DB.Ping(ctx); err != nil {
			httpx.Error(w, http.StatusServiceUnavailable, "db_unavailable", "База данных недоступна")
			return
		}
		httpx.JSON(w, http.StatusOK, map[string]string{"status": "ready"})
	})

	r.Get("/mailz", s.mailHealth)
	r.Get("/templates", s.listTemplates)
	r.Get("/templates/{slug}", s.getTemplate)
	// Public and the same for everyone: no session lookup.
	r.Get("/ai/limits", s.aiLimits)
	r.Get("/captcha/config", s.captchaConfig)
	r.Get("/calc/rates", s.calcRates)
	r.Get("/duty/requisites", s.dutyRequisites)
	r.Get("/duty/rates", s.dutyRates)
	r.Get("/articles", s.listArticles)
	r.Get("/articles/{slug}", s.getArticle)
	r.Get("/uploads/{name}", s.serveUpload)
	// Browsers post CSP reports without our CSRF header; nothing is stored.
	r.Post("/csp-report", s.cspReport)
	r.Post("/client-errors", s.clientError)

	r.Group(func(r chi.Router) {
		r.Use(s.withSession, s.csrfProtect)
		r.Post("/templates/{slug}/preview", s.previewTemplate)

		r.Get("/auth/me", s.me)
		r.Post("/auth/register", s.register)
		r.Post("/auth/login", s.login)
		r.Post("/auth/logout", s.logout)
		r.Post("/auth/password/forgot", s.forgotPassword)
		r.Post("/auth/password/reset", s.resetPassword)
		r.Post("/auth/verify", s.verifyEmail)
		r.Get("/auth/yandex/start", s.yandexStart)
		r.Get("/auth/yandex/callback", s.yandexCallback)
		r.Group(func(r chi.Router) {
			r.Use(requireStaff)
			r.Get("/auth/mfa", s.mfaStatus)
			r.Post("/auth/mfa/link", s.mfaEnrolLink)
			r.Post("/auth/mfa/setup", s.mfaSetup)
			r.Post("/auth/mfa/enable", s.mfaEnable)
			r.Post("/auth/mfa/verify", s.mfaVerify)
			r.Post("/auth/mfa/backup-codes", s.mfaBackupCodes)
		})

		r.Get("/support/config", s.supportConfig)
		r.Post("/support/requests", s.supportCreate)
		r.Post("/support/erase", s.eraseStart)
		r.Post("/support/erase/confirm", s.eraseConfirm)
		r.Get("/ai/quota", s.aiQuota)
		r.Post("/calc/395", s.calc395)
		r.Post("/calc/395.docx", s.calc395DOCX)
		r.Post("/ai/chat", s.aiChat)
		r.Post("/ai/feedback", s.aiFeedback)
		r.Post("/ai/edit", s.aiEdit)
		r.Post("/ai/extract", s.aiExtract)
		r.Post("/ai/prefill", s.aiPrefill)

		r.Group(func(r chi.Router) {
			r.Use(requireUser)
			r.Post("/auth/verify/resend", s.resendVerification)
			r.Post("/auth/logout-all", s.logoutEverywhere)
			r.Delete("/auth/account", s.deleteAccount)
			r.Get("/privacy", s.getPrivacy)
			r.Patch("/privacy", s.setPrivacy)
			r.Get("/privacy/export", s.exportPrivacy)
			r.Delete("/privacy/history", s.clearHistory)
			r.Delete("/privacy/drafts", s.clearDrafts)
			r.Delete("/privacy/sessions/{id}", s.revokeSession)
			r.Get("/documents/{id}/links", s.documentLinks)
			r.Post("/documents/{id}/keep", s.keepCheck)
			r.Post("/ai/draft", s.aiDraft)
			r.Post("/checks", s.createCheck)
			r.Patch("/documents/{id}/check", s.setCheckDecisions)
			r.Get("/documents/{id}/check.docx", s.checkTable)
			r.Post("/documents/{id}/preview", s.previewDocument)
			r.Get("/ai/conversations", s.listConversations)
			r.Get("/ai/conversations/{id}", s.getConversation)
			r.Delete("/ai/conversations/{id}", s.deleteConversation)
			r.Get("/documents", s.listDocuments)
			r.Post("/documents", s.createDocument)
			r.Post("/documents/{id}/duplicate", s.duplicateDocument)
			r.Delete("/documents/{id}", s.deleteDocument)
			r.Get("/parties", s.listParties)
			r.Post("/parties", s.createParty)
			r.Put("/parties/{id}", s.updateParty)
			r.Delete("/parties/{id}", s.deleteParty)
			r.Get("/documents/{id}", s.getDocument)
			r.Patch("/documents/{id}", s.updateDocument)
			r.Get("/documents/{id}/export", s.exportDocument)
			r.Post("/lawyer/requests/check", s.lawyerCheck)
			r.Post("/lawyer/requests", s.lawyerCreate)
			r.Get("/lawyer/requests", s.lawyerList)
			r.Get("/lawyer/requests/open", s.lawyerOpenForDoc)
			r.Get("/lawyer/requests/{id}", s.lawyerGet)
			r.Post("/lawyer/requests/{id}/messages", s.lawyerMessage)
			r.Delete("/lawyer/requests/{id}", s.lawyerDelete)
		})

		r.Route("/admin", func(r chi.Router) {
			r.Group(func(r chi.Router) {
				r.Use(requireRole(store.RoleAdmin))
				r.Get("/users", s.adminListUsers)
				r.Patch("/users/{id}", s.adminUpdateUser)
				r.Post("/users/{id}/mfa-reset", s.adminResetMFA)
				r.Get("/stats", s.adminStats)
				r.Get("/audit", s.adminAudit)
				r.Get("/key-rates", s.adminKeyRates)
				r.Post("/key-rates", s.adminSetKeyRate)
				r.Delete("/key-rates/{date}", s.adminDeleteKeyRate)
				r.Post("/templates/{slug}/publish", s.adminTemplatePublish)
				r.Post("/templates/{slug}/unpublish", s.adminTemplateUnpublish)
				r.Get("/duty-requisites", s.adminRequisitesList)
				r.Post("/duty-requisites/{court}/confirm", s.adminRequisitesConfirm)
				r.Get("/duty-rates", s.adminDutyRates)
				r.Post("/duty-rates/confirm", s.adminDutyRatesConfirm)
			})
			r.Group(func(r chi.Router) {
				r.Use(requireRole(store.RoleEditor, store.RoleAdmin))
				r.Get("/articles", s.adminListArticles)
				r.Post("/articles", s.adminCreateArticle)
				r.Post("/articles/preview", s.adminPreviewArticle)
				r.Get("/articles/{id}", s.adminGetArticle)
				r.Put("/articles/{id}", s.adminSaveArticle)
				r.Post("/articles/{id}/publish", s.adminArticleStatus("published", "article.publish"))
				r.Post("/articles/{id}/unpublish", s.adminArticleStatus("draft", "article.unpublish"))
				r.Delete("/articles/{id}", s.adminDeleteArticle)
				r.Post("/uploads", s.adminUpload)
			})
			r.Group(func(r chi.Router) {
				r.Use(requireRole(store.RoleLawyer, store.RoleAdmin))
				// Requests: a lawyer sees only those to the lawyer (requestScope).
				r.Get("/lawyer-requests", s.adminLawyerList)
				r.Get("/lawyer-requests/{id}", s.adminLawyerGet)
				r.Post("/lawyer-requests/{id}/messages", s.adminLawyerReply)
				r.Patch("/lawyer-requests/{id}", s.adminLawyerStatus)
				r.Get("/mailz", s.mailHealth)
				r.Get("/templates", s.adminTemplateList)
				r.Post("/templates", s.adminTemplateCreate)
				r.Post("/templates/check", s.adminTemplateCheck)
				r.Get("/templates/{slug}", s.adminTemplateGet)
				r.Get("/templates/{slug}/versions/{v}", s.adminTemplateVersion)
				r.Post("/templates/{slug}/versions", s.adminTemplateSave)
				r.Post("/templates/{slug}/duplicate", s.adminTemplateDuplicate)
				r.Post("/templates/{slug}/versions/{v}/status", s.adminTemplateStatus)
			})
		})
	})
	return r
}

// dataCipher builds the cipher for documents and cards from DATA_KEY.
func dataCipher(cfg config.Config) (*seal.Box, error) {
	master, err := seal.MasterKey("DATA_KEY", cfg.DataKey)
	if err != nil {
		return nil, fmt.Errorf("%w (generate one: openssl rand -base64 32; keep it safe: without it documents cannot be read)", err)
	}
	if cfg.CookieSecure && cfg.DataKey == seal.DevDataKey {
		return nil, errors.New("DATA_KEY is the development key from the Makefile; set your own (openssl rand -base64 32)")
	}
	if cfg.DataKey == cfg.MFAKey {
		return nil, errors.New("DATA_KEY and MFA_KEY must be different keys")
	}
	return seal.New(master, seal.PurposeUserData)
}

// New constructs a Server.
func New(cfg config.Config, pool *pgxpool.Pool, log *slog.Logger) (*Server, error) {
	st := store.New(pool)
	tmpl.SetPDFConcurrency(cfg.PDFConcurrency)
	ts := NewTemplateService(st, log)
	sealer, err := mfa.NewSealer(cfg.MFAKey)
	if err != nil {
		return nil, fmt.Errorf("%w (generate one: openssl rand -base64 32)", err)
	}
	if cfg.CookieSecure && cfg.MFAKey == mfa.DevKey {
		return nil, errors.New("MFA_KEY is the development key from the Makefile; set your own (openssl rand -base64 32)")
	}
	mailer, err := newMailer(cfg)
	if err != nil {
		return nil, err
	}
	box, err := dataCipher(cfg)
	if err != nil {
		return nil, err
	}
	st.WithCipher(box)
	ctx := context.Background()
	seeded, err := ts.Seed(ctx, cfg.TemplatesDir)
	if err != nil {
		return nil, err
	}
	if err := ts.Reload(ctx); err != nil {
		return nil, err
	}
	if err := st.CheckDataKey(ctx); err != nil {
		return nil, fmt.Errorf("%w; set the DATA_KEY used before (documents cannot be read with another key)", err)
	}
	moved, err := st.EncryptLegacy(ctx)
	if err != nil {
		return nil, fmt.Errorf("encrypt existing documents and cards: %w", err)
	}
	if moved > 0 {
		// Old plain row versions stay in the data files until the table is rewritten.
		// VACUUM FULL needs the table owner; the API's own role on a server
		// cannot run it, so a failure is reported, not fatal.
		if err := st.VacuumUserData(ctx); err != nil {
			log.Warn("vacuum after encryption failed; run VACUUM FULL parties, documents, lawyer_requests, users as the owner", "err", err)
		}
		log.Info("existing documents, cards and accounts encrypted", "rows", moved)
	}
	log.Info("templates loaded", "published", len(ts.Published().List()), "seeded", seeded, "pdf", tmpl.PDFAvailable())
	// Error collection is optional: a wrong SENTRY_DSN must not stop the
	// site, so the API starts without it and says so in the log.
	// The server is built after the tracker; the shared notice check reaches
	// it through s, set below.
	var s *Server
	tracker, err := errtrack.New(errtrack.Options{
		DSN:         cfg.SentryDSN,
		Environment: cfg.SentryEnvironment,
		Notify:      errtrack.Telegram(cfg.TelegramBotToken, cfg.TelegramChatID, "", log),
		Claim: func(key string, limit int, window time.Duration) bool {
			return s == nil || s.claimNotice(key, limit, window) // nil: not built yet, post
		},
	})
	if err != nil {
		log.Error("error collection is off: SENTRY_DSN is not a valid DSN")
		tracker = nil
	}
	s = &Server{Cfg: cfg, DB: pool, Store: st, Log: log, Templates: ts, Yandex: defaultYandex, MFA: sealer, Mailer: mailer, Errors: tracker}
	s.useMailQueue(defaultMailQueue)
	s.NotifyLawyer = errtrack.TelegramDelivery(cfg.TelegramBotToken, cfg.SupportNotifyChatID, cfg.SupportNotifyLawyerThread, "", log)
	s.NotifySupport = errtrack.TelegramDelivery(cfg.TelegramBotToken, cfg.SupportNotifyChatID, cfg.SupportNotifySiteThread, "", log)
	s.NotifyAdmins = errtrack.TelegramRetrying(cfg.TelegramBotToken, cfg.TelegramChatID, "", log)
	if s.Uploads, err = uploadStorage(ctx, cfg); err != nil {
		return nil, fmt.Errorf("article pictures storage: %w", err)
	}
	if err := s.initAI(); err != nil {
		return nil, err
	}
	if err := s.initCalc(); err != nil {
		return nil, err
	}
	if cfg.AIBudgetInvalid != "" {
		log.Warn("invalid AI setting, AI requests blocked", "setting", cfg.AIBudgetInvalid)
	} else if !s.validAIBudgetPrice() {
		log.Warn("AI_MONTHLY_BUDGET_RUB requires a positive AI_PRICE_RUB_PER_1K_TOKENS: AI requests will be blocked")
	}
	log.Info("ai ready", "provider", s.AI.Provider.Name(), "norms", len(s.AI.Knowledge.Chunks))
	return s, nil
}

// Stopping marks the server as shutting down (main calls it at the signal,
// before http.Server.Shutdown).
func (s *Server) Stopping() { s.stopping.Store(true) }
