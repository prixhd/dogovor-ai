// Package config loads 12-factor configuration from environment variables.
package config

import (
	"math"
	"os"
	"runtime"
	"strconv"
	"strings"
)

// Config holds all runtime settings of the API service.
type Config struct {
	// SentryDSN is the GlitchTip project address (Sentry protocol); empty:
	// errors are not sent anywhere (development, tests).
	SentryDSN         string
	SentryEnvironment string
	// Telegram alert group: new kinds of errors are posted there.
	TelegramBotToken string
	TelegramChatID   string
	// Help widget notices (same bot): a forum group and the topics for lawyer
	// and site requests; SupportNotifyEmail is the fallback address. Requests
	// are accepted only when the group or the address is set.
	SupportNotifyChatID       string
	SupportNotifyLawyerThread string
	SupportNotifySiteThread   string
	SupportNotifyEmail        string
	Addr                      string
	AppURL                    string
	DatabaseURL               string
	// DBMigrate: the API migrates at start (local, tests). On a server the
	// one-shot «api migrate» step does it as the owner (DB_MIGRATE=false).
	DBMigrate bool
	// DBAppRole is the role «api migrate» grants row access to (DB_APP_ROLE).
	DBAppRole    string
	TemplatesDir string
	KnowledgeDir string
	UploadsDir   string
	// S3 bucket for article pictures; empty S3Endpoint keeps them in UploadsDir.
	S3Endpoint, S3Bucket, S3AccessKey, S3SecretKey, S3Region string
	S3Insecure                                               bool
	CookieSecure                                             bool
	TrustProxy                                               bool
	// ProxyHops is how many trusted proxies stand before the API (dev:
	// Next.js = 1; server: Caddy and Next.js = 2); 0 trusts no header.
	ProxyHops       int
	LLMProvider     string
	GigaChatAuthKey string
	GigaChatScope   string
	GigaChatURL     string
	OpenRouterKey   string
	OpenRouterModel string
	CloudRuKey      string
	CloudRuModel    string
	CloudRuURL      string
	// CloudRuExtraTokens is added to every request's token limit: reasoning
	// models (GigaChat-4) spend part of it thinking before they answer.
	CloudRuExtraTokens int
	YandexClientID     string
	YandexClientSecret string
	// MFAKey encrypts staff TOTP secrets: 32 bytes, base64.
	MFAKey string
	// DataKey encrypts documents and cards at rest: 32 bytes, base64.
	DataKey string
	// AI spending: price in rubles per 1000 tokens (prompt + answer) and
	// monthly ceilings in rubles and in tokens (0 = no ceiling).
	AIPriceRubPer1K     float64
	AIBudgetInvalid     string
	AIMonthlyBudgetRub  int
	AIMonthlyTokenLimit int64
	// SMTP relay for confirmation and password-reset emails.
	SMTPHost, SMTPPort, SMTPUser, SMTPPassword, SMTPFrom, SMTPTLS string
	AIGuestLimit                                                  int
	AIUserLimit                                                   int
	AIGlobalLimit                                                 int
	AIUnverifiedLimit                                             int // signed in, address not confirmed
	AIGlobalReservePct                                            int // share of AIGlobalLimit kept for confirmed users
	RegisterPerHour                                               int
	LoginPerIP                                                    int    // sign-in attempts per IP per 15 minutes
	SupportGuestPerHour                                           int    // help-widget requests per guest IP
	APIPerMinuteIP                                                int    // all API requests per address (0: off)
	CaptchaClientKey                                              string // Yandex SmartCaptcha; both keys switch it on
	CaptchaServerKey                                              string
	// PDFConcurrency is how many LibreOffice conversions run at once. Each
	// takes a whole core: by default half of the cores, so the site always
	// keeps the rest (docs/load-test.md).
	PDFConcurrency int
}

// Load reads configuration from the environment with sane local defaults.
func Load() Config {
	// Help-widget notices carry only a request number and an admin link, so
	// they may go to the alerts group when no separate chat is configured;
	// this lets a fresh server show the widget without extra setup.
	supportNotifyChat := strings.TrimSpace(os.Getenv("SUPPORT_NOTIFY_CHAT_ID"))
	if supportNotifyChat == "" {
		supportNotifyChat = os.Getenv("TELEGRAM_CHAT_ID")
	}
	appURL := env("APP_URL", "http://localhost:3000")
	return Config{
		AIBudgetInvalid:           invalidBudgetSetting(),
		Addr:                      env("API_ADDR", ":8080"),
		SentryDSN:                 os.Getenv("SENTRY_DSN"),
		SentryEnvironment:         env("SENTRY_ENVIRONMENT", "production"),
		TelegramBotToken:          os.Getenv("TELEGRAM_BOT_TOKEN"),
		TelegramChatID:            os.Getenv("TELEGRAM_CHAT_ID"),
		SupportNotifyChatID:       supportNotifyChat,
		SupportNotifyLawyerThread: os.Getenv("SUPPORT_NOTIFY_LAWYER_THREAD"),
		SupportNotifySiteThread:   os.Getenv("SUPPORT_NOTIFY_SITE_THREAD"),
		SupportNotifyEmail:        strings.TrimSpace(os.Getenv("SUPPORT_NOTIFY_EMAIL")),
		AppURL:                    appURL,
		DatabaseURL:               env("DATABASE_URL", "postgres://dogovor:dogovor@localhost:5432/dogovor?sslmode=disable"),
		DBMigrate:                 envBool("DB_MIGRATE", true),
		DBAppRole:                 env("DB_APP_ROLE", ""),
		TemplatesDir:              env("TEMPLATES_DIR", "../../templates"),
		KnowledgeDir:              env("KNOWLEDGE_DIR", "../../knowledge"),
		UploadsDir:                env("UPLOADS_DIR", "../../uploads"),
		S3Endpoint:                os.Getenv("S3_ENDPOINT"),
		S3Bucket:                  os.Getenv("S3_BUCKET"),
		S3AccessKey:               os.Getenv("S3_ACCESS_KEY"),
		S3SecretKey:               os.Getenv("S3_SECRET_KEY"),
		S3Region:                  os.Getenv("S3_REGION"),
		S3Insecure:                os.Getenv("S3_INSECURE") == "1",
		CookieSecure:              envBool("COOKIE_SECURE", strings.HasPrefix(appURL, "https://")),
		TrustProxy:                envBool("TRUST_PROXY", true),
		ProxyHops:                 proxyHops(),
		LLMProvider:               env("LLM_PROVIDER", "stub"),
		GigaChatAuthKey:           os.Getenv("GIGACHAT_AUTH_KEY"),
		GigaChatScope:             env("GIGACHAT_SCOPE", "GIGACHAT_API_PERS"),
		GigaChatURL:               env("GIGACHAT_URL", "https://gigachat.devices.sberbank.ru"),
		OpenRouterKey:             os.Getenv("OPENROUTER_API_KEY"),
		OpenRouterModel:           os.Getenv("OPENROUTER_MODEL"),
		CloudRuKey:                os.Getenv("CLOUDRU_API_KEY"),
		CloudRuModel:              os.Getenv("CLOUDRU_MODEL"),
		CloudRuURL:                env("CLOUDRU_URL", "https://foundation-models.api.cloud.ru/v1"),
		CloudRuExtraTokens:        envInt("CLOUDRU_EXTRA_TOKENS", 0),
		YandexClientID:            os.Getenv("YANDEX_CLIENT_ID"),
		YandexClientSecret:        os.Getenv("YANDEX_CLIENT_SECRET"),
		MFAKey:                    os.Getenv("MFA_KEY"),
		DataKey:                   os.Getenv("DATA_KEY"),
		AIPriceRubPer1K:           budgetPrice(),
		AIMonthlyBudgetRub:        envInt("AI_MONTHLY_BUDGET_RUB", 0),
		AIMonthlyTokenLimit:       int64(envInt("AI_MONTHLY_TOKEN_LIMIT", 0)),
		SMTPHost:                  env("SMTP_HOST", ""),
		SMTPPort:                  env("SMTP_PORT", "587"),
		SMTPUser:                  os.Getenv("SMTP_USER"),
		SMTPPassword:              os.Getenv("SMTP_PASSWORD"),
		SMTPFrom:                  env("SMTP_FROM", ""),
		SMTPTLS:                   env("SMTP_TLS", "starttls"),
		AIGuestLimit:              envInt("AI_DAILY_GUEST_LIMIT", 5),
		AIUserLimit:               envInt("AI_DAILY_USER_LIMIT", 30),
		AIGlobalLimit:             envInt("AI_DAILY_GLOBAL_LIMIT", 500),
		AIUnverifiedLimit:         envInt("AI_DAILY_UNVERIFIED_LIMIT", 10),
		AIGlobalReservePct:        envInt("AI_GLOBAL_RESERVE_PCT", 20),
		RegisterPerHour:           envInt("AUTH_REGISTER_PER_HOUR", 10),
		LoginPerIP:                envInt("AUTH_LOGIN_PER_IP", 30),
		SupportGuestPerHour:       envInt("SUPPORT_GUEST_PER_HOUR", 5),
		APIPerMinuteIP:            envInt("API_PER_MINUTE_IP", 1200),
		CaptchaClientKey:          env("SMARTCAPTCHA_CLIENT_KEY", ""),
		CaptchaServerKey:          os.Getenv("SMARTCAPTCHA_SERVER_KEY"),
		PDFConcurrency:            envInt("PDF_CONCURRENCY", defaultPDFConcurrency(runtime.NumCPU())),
	}
}

func env(key, def string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		// Allow inline comments in .env values ("stub   # comment").
		if i := strings.Index(v, " #"); i >= 0 {
			v = strings.TrimSpace(v[:i])
		}
		return v
	}
	return def
}

func envInt(key string, def int) int {
	if n, err := strconv.Atoi(env(key, "")); err == nil {
		return n
	}
	return def
}

// proxyHops reads TRUST_PROXY_HOPS; without it TRUST_PROXY=true means one
// proxy (Next.js in development) and false means none.
func proxyHops() int {
	if n := envInt("TRUST_PROXY_HOPS", -1); n >= 0 {
		return n
	}
	if envBool("TRUST_PROXY", true) {
		return 1
	}
	return 0
}

func envFloat(key string, def float64) float64 {
	if f, err := strconv.ParseFloat(strings.ReplaceAll(env(key, ""), ",", "."), 64); err == nil && f >= 0 {
		return f
	}
	return def
}

func envBool(key string, def bool) bool {
	if b, err := strconv.ParseBool(env(key, "")); err == nil {
		return b
	}
	return def
}

// defaultPDFConcurrency leaves at least half of the cores to the site.
func defaultPDFConcurrency(cpus int) int {
	return max(1, cpus/2)
}

// Missing settings retain local defaults. An explicitly malformed setting
// must never silently turn a paid ceiling into unlimited usage.
func invalidBudgetSetting() string {
	for _, key := range []string{"AI_MONTHLY_BUDGET_RUB", "AI_MONTHLY_TOKEN_LIMIT", "AI_PRICE_RUB_PER_1K_TOKENS"} {
		if _, set := os.LookupEnv(key); !set {
			continue
		}
		if key == "AI_PRICE_RUB_PER_1K_TOKENS" {
			price := envFloat(key, -1)
			if price < 0 || math.IsInf(price, 0) || price > 1e9 {
				return key
			}
			continue
		}
		n := envInt(key, -1)
		if n < 0 || int64(n) > 1<<53-1 {
			return key
		}
	}
	return ""
}

func budgetPrice() float64 {
	p := envFloat("AI_PRICE_RUB_PER_1K_TOKENS", 0)
	if p > 1e9 {
		return 0
	}
	return p
}
