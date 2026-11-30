// Package config loads 12-factor configuration from environment variables.
package config

import (
	"os"
	"strconv"
	"strings"
)

// Config holds all runtime settings of the API service.
type Config struct {
	Addr               string
	AppURL             string
	DatabaseURL        string
	TemplatesDir       string
	KnowledgeDir       string
	UploadsDir         string
	CookieSecure       bool
	TrustProxy         bool
	LLMProvider        string
	GigaChatAuthKey    string
	GigaChatScope      string
	GigaChatURL        string
	OpenRouterKey      string
	OpenRouterModel    string
	YandexClientID     string
	YandexClientSecret string
	// MFAKey encrypts staff TOTP secrets: 32 bytes, base64.
	MFAKey string
	// DataKey encrypts documents and cards at rest: 32 bytes, base64.
	DataKey string
	// SMTP relay for confirmation and password-reset emails.
	SMTPHost, SMTPPort, SMTPUser, SMTPPassword, SMTPFrom, SMTPTLS string
	AIGuestLimit                                                  int
	AIUserLimit                                                   int
	AIGlobalLimit                                                 int
	RegisterPerHour                                               int
}

// Load reads configuration from the environment with sane local defaults.
func Load() Config {
	appURL := env("APP_URL", "http://localhost:3000")
	return Config{
		Addr:               env("API_ADDR", ":8080"),
		AppURL:             appURL,
		DatabaseURL:        env("DATABASE_URL", "postgres://dogovor:dogovor@localhost:5432/dogovor?sslmode=disable"),
		TemplatesDir:       env("TEMPLATES_DIR", "../../templates"),
		KnowledgeDir:       env("KNOWLEDGE_DIR", "../../knowledge"),
		UploadsDir:         env("UPLOADS_DIR", "../../uploads"),
		CookieSecure:       envBool("COOKIE_SECURE", strings.HasPrefix(appURL, "https://")),
		TrustProxy:         envBool("TRUST_PROXY", true),
		LLMProvider:        env("LLM_PROVIDER", "stub"),
		GigaChatAuthKey:    os.Getenv("GIGACHAT_AUTH_KEY"),
		GigaChatScope:      env("GIGACHAT_SCOPE", "GIGACHAT_API_PERS"),
		GigaChatURL:        env("GIGACHAT_URL", "https://gigachat.devices.sberbank.ru"),
		OpenRouterKey:      os.Getenv("OPENROUTER_API_KEY"),
		OpenRouterModel:    os.Getenv("OPENROUTER_MODEL"),
		YandexClientID:     os.Getenv("YANDEX_CLIENT_ID"),
		YandexClientSecret: os.Getenv("YANDEX_CLIENT_SECRET"),
		MFAKey:             os.Getenv("MFA_KEY"),
		DataKey:            os.Getenv("DATA_KEY"),
		SMTPHost:           env("SMTP_HOST", ""),
		SMTPPort:           env("SMTP_PORT", "587"),
		SMTPUser:           os.Getenv("SMTP_USER"),
		SMTPPassword:       os.Getenv("SMTP_PASSWORD"),
		SMTPFrom:           env("SMTP_FROM", ""),
		SMTPTLS:            env("SMTP_TLS", "starttls"),
		AIGuestLimit:       envInt("AI_DAILY_GUEST_LIMIT", 5),
		AIUserLimit:        envInt("AI_DAILY_USER_LIMIT", 30),
		AIGlobalLimit:      envInt("AI_DAILY_GLOBAL_LIMIT", 500),
		RegisterPerHour:    envInt("AUTH_REGISTER_PER_HOUR", 10),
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

func envBool(key string, def bool) bool {
	if b, err := strconv.ParseBool(env(key, "")); err == nil {
		return b
	}
	return def
}
