package server

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/dogovor-ai/api/internal/ai"
	"github.com/dogovor-ai/api/internal/tmpl"
)

func TestGigaChatPrivacyTemplateMatrix(t *testing.T) {
	provider, captured, oauth := newGigaChatPrivacyMock(t)
	ts, server := newTestServer(t, func(s *Server) {
		s.Cfg.AIUserLimit = 100
		s.Cfg.RegisterPerHour = 100
		s.AI.Provider = provider
	})
	templates := server.Templates.Published().List()
	if len(templates) != 16 {
		t.Fatalf("want 16 published templates, got %d", len(templates))
	}

	const terms = "Цена 48 620,75 руб. Срок передачи до 18.06.2031. Уведомить письменно за 9 рабочих дней."
	const email = "matrix.contact@example.test"
	const freeName = "Листомир Черновиков"
	const passport = "4599 345678"
	const phone = "+7 (999) 765-43-21"
	const freeText = terms + " Почта " + email + ". Паспорт " + passport + ". Телефон " + phone + ". Курьер " + freeName + "."
	requests := 0

	for _, template := range templates {
		t.Run(template.Slug, func(t *testing.T) {
			c := newClient(t, ts)
			accountEmail := c.register()
			data, private := syntheticMatrixData(t, template)
			doc := tmpl.Render(template, data, tmpl.Edits{})
			rendered := doc.Text()
			renderedPrivate := 0
			for _, probe := range private {
				if strings.Contains(rendered, probe.Text) {
					renderedPrivate++
				}
			}
			if renderedPrivate == 0 {
				t.Fatal("no synthetic private fields rendered in the original")
			}
			// Compare actual rendered money/date values in regular paragraphs
			// as well as the shared clause. Columns and titles can be omitted
			// by design, so keep them out of this observation.
			nativeTerms := make(map[string]string)
			for _, block := range doc.Blocks {
				if block.Style == "cols" || block.Style == "title" || block.Style == "subtitle" {
					continue
				}
				for _, segment := range block.Segments {
					field, ok := template.Field(segment.Field)
					if ok && !segment.Missing && (field.Type == tmpl.TypeMoney || field.Type == tmpl.TypeDate) {
						nativeTerms[field.ID] = ai.NormalizePrivacyText(segment.Text)
					}
				}
			}
			var anchor string
			for _, block := range doc.Blocks {
				if block.Style == "clause" || block.Style == "para" {
					anchor = block.ID
					break
				}
			}
			if anchor == "" {
				t.Fatal("no paragraph for the synthetic clause")
			}
			edits := tmpl.Edits{Inserted: []tmpl.InsertedBlock{{ID: "matrix-clause", After: anchor, Style: "para", Text: freeText}}}
			structured := map[string]any{"templateSlug": template.Slug, "data": data, "edits": edits}
			// A repeated field value in free text must be hidden by the
			// structured context, even when the value has no recognisable format.
			repeatedValue := ""
			for _, field := range template.Fields() {
				if field.Bind == "name" {
					repeatedValue, _ = data[field.ID].(string)
					break
				}
			}
			instruction := "Уточни срок и условия документа. " + terms + " " + repeatedValue
			inspect := func(route string, response resp, status int, structuredContext bool) {
				t.Helper()
				if response.Code != status {
					t.Fatalf("%s: HTTP %d want %d: %s", route, response.Code, status, response.Body)
				}
				var raw map[string]json.RawMessage
				select {
				case raw = <-captured:
				default:
					if strings.HasPrefix(route, "extract/") {
						t.Logf("OBS route=%s localOnly=true status=%d", route, response.Code)
						return
					}
					t.Fatalf("%s: local provider received no request", route)
				}
				requests++
				var messages []ai.Message
				if err := json.Unmarshal(raw["messages"], &messages); err != nil {
					t.Fatal(err)
				}
				var payload strings.Builder
				for _, message := range messages {
					payload.WriteString(message.Content)
					payload.WriteByte('\n')
				}
				out := payload.String()
				for _, probe := range []syntheticRecord{{"pasted-email", email}, {"account-email", accountEmail}, {"passport", passport}, {"phone", phone}} {
					if strings.Contains(out, probe.Text) {
						t.Errorf("%s: synthetic %s reached the provider", route, probe.Key)
					}
				}
				if strings.HasPrefix(route, "extract/") && strings.Contains(out, terms) {
					t.Errorf("%s: unrelated financial conditions reached extraction", route)
				}
				if structuredContext {
					for _, probe := range private {
						if strings.Contains(out, probe.Text) {
							t.Errorf("%s: structured private field %s reached the provider", route, probe.Key)
						}
					}
					if !strings.Contains(messages[0].Content, terms) {
						t.Errorf("%s: inserted clause missing from document context", route)
					}
				}
				if !strings.HasPrefix(route, "extract/") && !strings.Contains(out, terms) {
					t.Errorf("%s: amount, date or notice clause missing", route)
				}
				visibleFieldValues := 0
				for _, probe := range private {
					if strings.Contains(out, probe.Text) {
						visibleFieldValues++
					}
				}
				if route == "check" {
					for _, probe := range []string{"14.03.1988", "Янтарных Макетов", "дом 17"} {
						if strings.Contains(out, probe) {
							t.Errorf("check: synthetic personal detail %q reached the provider", probe)
						}
					}
				}
				if structuredContext || route == "check" {
					for key, value := range nativeTerms {
						if value != "" && !strings.Contains(out, value) {
							t.Logf("OBS route=%s nativeTermMissing=%s", route, key)
						}
					}
					t.Logf("OBS route=%s renderedMoneyDateFields=%d", route, len(nativeTerms))
				}
				t.Logf("OBS route=%s privateFields=%d renderedPrivate=%d visibleFieldValues=%d freeNameVisible=%t status=%d", route, len(private), renderedPrivate, visibleFieldValues, strings.Contains(out, freeName), response.Code)
			}
			inspect("chat", chat(c, instruction, structured), 200, true)
			structured["instruction"] = instruction
			inspect("edit", c.do("POST", "/ai/edit", structured), 200, true)
			inspect("prefill", prefill(c, template.Slug, freeText), 200, false)
			inspect("draft", c.do("POST", "/ai/draft", map[string]string{"description": "Составь документ «" + template.Title + "». " + freeText}), 201, false)
			// The check route receives a file, with no template field metadata.
			file := rendered + "\nЗаёмщик Макетный Пробников, 14.03.1988 г. р., мкр. Янтарных Макетов, дом 17.\n" + freeText
			inspect("check", c.upload(template.Slug+".txt", []byte(file)), 201, false)
			for _, role := range template.Roles {
				for _, field := range template.Fields() {
					if field.Role == role.ID && field.Bind != "" && !field.Sensitive {
						inspect("extract/"+role.ID, c.do("POST", "/ai/extract", map[string]string{
							"templateSlug": template.Slug, "role": role.ID, "text": freeText + "\nДолжность: генеральный директор\nОснование: Устава",
						}), 200, false)
						break
					}
				}
			}
		})
	}
	t.Logf("OBS templates=%d generationRequests=%d oauthRequests=%d", len(templates), requests, oauth.Load())
	if len(captured) != 0 || oauth.Load() != 1 {
		t.Errorf("unexpected requests: leftover generation=%d OAuth=%d", len(captured), oauth.Load())
	}
}

func syntheticMatrixData(t *testing.T, template *tmpl.Template) (tmpl.Data, []syntheticRecord) {
	data := tmpl.Data(fixtureFor(t, template.Slug))
	var private []syntheticRecord
	for _, field := range template.Fields() {
		if field.Sensitive || privateAIField(field, "") {
			// Use a name that will only be recognised from its schema field.
			value := fmt.Sprintf("ЛичноеЗначениеНомер%03d", len(private)+1)
			data[field.ID] = value
			private = append(private, syntheticRecord{field.ID, value})
		}
	}
	for key, value := range data {
		if text, ok := value.(string); ok {
			data[key] = strings.ReplaceAll(text, "risuem-vmeste.ru", "matrix-site.example.test")
		}
	}
	return data, private
}
