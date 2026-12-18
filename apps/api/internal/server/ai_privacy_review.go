package server

import (
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/dogovor-ai/api/internal/ai"
	"github.com/dogovor-ai/api/internal/httpx"
	"github.com/dogovor-ai/api/internal/tmpl"
)

// Review is explicit per request. Preparation performs no provider call or writes.
type privacyInput struct {
	PrivacyPreview bool           `json:"privacyPreview,omitempty"`
	PrivacyReview  *privacyReview `json:"privacyReview,omitempty"`
}

type privacyReview struct {
	Confirmed bool          `json:"confirmed"`
	Parts     []privacyPart `json:"parts"`
}

type privacyPart struct {
	Key   string `json:"key"`
	Label string `json:"label,omitempty"`
	Text  string `json:"text"`
	limit int
}

func reviewPart(key, label, text string, limit int) privacyPart {
	return privacyPart{Key: key, Label: label, Text: text, limit: limit}
}

// Review edits replace only user data; instructions, schemas and norms are never editable.
func (in privacyInput) approve(w http.ResponseWriter, parts []privacyPart, redact *strings.Replacer) (map[string]string, bool) {
	w.Header().Set("Cache-Control", "no-store")
	if in.PrivacyPreview {
		if parts == nil {
			parts = []privacyPart{}
		}
		httpx.JSON(w, http.StatusOK, map[string]any{"privacyPreview": true, "parts": parts, "localOnly": len(parts) == 0})
		return nil, false
	}
	if in.PrivacyReview == nil || !in.PrivacyReview.Confirmed {
		httpx.Error(w, http.StatusConflict, "privacy_review_required", "Проверьте подготовленный текст перед отправкой ИИ")
		return nil, false
	}
	allowed := make(map[string]privacyPart, len(parts))
	for _, part := range parts {
		allowed[part.Key] = part
	}
	if len(in.PrivacyReview.Parts) != len(parts) {
		httpx.Error(w, http.StatusBadRequest, "privacy_review_invalid", "Состав текста изменился. Подготовьте его заново")
		return nil, false
	}
	out := make(map[string]string, len(parts))
	for _, edited := range in.PrivacyReview.Parts {
		original, ok := allowed[edited.Key]
		_, duplicate := out[edited.Key]
		if !ok || duplicate || utf8.RuneCountInString(edited.Text) > original.limit {
			httpx.Error(w, http.StatusBadRequest, "privacy_review_invalid", "Некорректный подготовленный текст. Подготовьте его заново")
			return nil, false
		}
		text := ai.NormalizePrivacyText(edited.Text)
		if redact != nil {
			text = redact.Replace(text)
		}
		out[edited.Key] = ai.PrepareUserText(text, original.limit)
	}
	return out, true
}

// Only questionnaire conditions may be inferred by a provider. Party fields
// remain local even if a template forgot the sensitive flag.
func allowedAIConditionField(f tmpl.Field) bool {
	if f.Sensitive || f.Role != "" || f.Bind != "" || privateAIField(f, "") {
		return false
	}
	id := strings.ToLower(f.ID)
	for _, label := range []string{"name", "passport", "address", "email", "phone", "inn", "ogrn", "account", "bik", "birth", "signer", "bank", "contact"} {
		if strings.Contains(id, label) {
			return false
		}
	}
	switch f.Type {
	case tmpl.TypeText, tmpl.TypeTextarea, tmpl.TypeMoney, tmpl.TypeNumber, tmpl.TypeDate, tmpl.TypeToggle, tmpl.TypeSelect:
		return true
	}
	return false
}
