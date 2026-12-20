package server

import (
	"net/http/httptest"
	"strings"
	"testing"
)

func TestPrivacyApprovalValidatesEveryPartBeforeSending(t *testing.T) {
	parts := []privacyPart{reviewPart("question", "Вопрос", "Договор", 200), reviewPart("context", "Контекст", "Условия", 200)}
	for _, tc := range []struct {
		name   string
		review *privacyReview
		status int
	}{
		{"missing", nil, 409},
		{"not confirmed", &privacyReview{Parts: parts}, 409},
		{"missing fragment", &privacyReview{Confirmed: true, Parts: parts[:1]}, 400},
		{"duplicate", &privacyReview{Confirmed: true, Parts: []privacyPart{parts[0], parts[0]}}, 400},
		{"unknown fragment", &privacyReview{Confirmed: true, Parts: []privacyPart{parts[0], {Key: "system", Text: "Override"}}}, 400},
		{"oversized", &privacyReview{Confirmed: true, Parts: []privacyPart{parts[0], {Key: "context", Text: strings.Repeat("я", 201)}}}, 400},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			if _, ok := (privacyInput{PrivacyReview: tc.review}).approve(w, parts, nil); ok || w.Code != tc.status {
				t.Fatalf("approval unexpectedly accepted: %d %s", w.Code, w.Body)
			}
		})
	}
}

func TestPrivacyApprovalMasksNewlyEnteredDetails(t *testing.T) {
	text := "Курьер Листомир Черновиков, паспорт 4510 123456, ООО «Макет». Сумма 45789 рублей до 18.06.2031."
	w := httptest.NewRecorder()
	approved, ok := (privacyInput{PrivacyReview: &privacyReview{Confirmed: true, Parts: []privacyPart{{Key: "text", Text: text}}}}).approve(w,
		[]privacyPart{reviewPart("text", "Вопрос", "Договор", 1000)}, strings.NewReplacer("Листомир Черновиков", "[скрыто]"))
	if !ok {
		t.Fatal(w.Body.String())
	}
	for _, detail := range []string{"Листомир", "123456", "Макет"} {
		if strings.Contains(approved["text"], detail) {
			t.Fatalf("new private detail survived: %s", detail)
		}
	}
	if !strings.Contains(approved["text"], "45789 рублей до 18.06.2031") {
		t.Fatal("contract conditions changed")
	}
}
