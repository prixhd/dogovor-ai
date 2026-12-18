package server

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/dogovor-ai/api/internal/ai"
	"github.com/dogovor-ai/api/internal/config"
)

type syntheticRecord struct {
	Key, Text string
}
type payloadObservation struct {
	Scenario    string
	Status      int
	SystemRoles []string
	Found       map[string]string
	Keys        []string
}

func newGigaChatPrivacyMock(t *testing.T) (ai.LLMProvider, <-chan map[string]json.RawMessage, *atomic.Int32) {
	t.Helper()
	captured := make(chan map[string]json.RawMessage, 32)
	var oauth atomic.Int32
	mock := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/oauth":
			oauth.Add(1)
			if r.Method != "POST" || r.Header.Get("Authorization") != "Basic synthetic-audit-key" || r.Header.Get("RqUID") == "" || r.FormValue("scope") != "SYNTHETIC_AUDIT" {
				t.Errorf("wrong local OAuth request")
			}
			if _, err := fmt.Fprint(w, `{"access_token":"synthetic-oauth-token"}`); err != nil {
				t.Errorf("write local OAuth response: %v", err)
			}
		case "/api/v1/chat/completions":
			if r.Method != "POST" || r.Header.Get("Authorization") != "Bearer synthetic-oauth-token" || r.Header.Get("Cookie") != "" {
				t.Errorf("wrong generation method or headers")
			}
			var raw map[string]json.RawMessage
			if err := json.NewDecoder(r.Body).Decode(&raw); err != nil {
				t.Errorf("invalid generation JSON: %v", err)
				http.Error(w, "bad JSON", 400)
				return
			}
			captured <- raw
			var messages []ai.Message
			if err := json.Unmarshal(raw["messages"], &messages); err != nil || len(messages) < 2 || messages[0].Role != "system" {
				t.Errorf("missing system or user message: %v", err)
				http.Error(w, "bad messages", 400)
				return
			}
			system := messages[0].Content
			reply := "Договор может содержать срок оплаты и порядок передачи товара."
			switch {
			case strings.Contains(system, "Задача: составить документ"):
				var b strings.Builder
				_, _ = (ai.Stub{}).Stream(context.Background(), ai.Request{Task: ai.TaskDraft, System: system, Messages: messages[1:]}, func(ch string) error { b.WriteString(ch); return nil })
				reply = b.String()
			case strings.Contains(system, "Задача: предложить правки"):
				reply = `{"summary":"Уточнён порядок уведомления","ops":[{"op":"insert","after":"return-1","text":"Стороны согласуют уведомление о возврате письменно.","reason":"Уточняет порядок уведомления"}]}`
				if strings.Contains(system, "[matrix-clause]") {
					reply = `{"summary":"Уточнён порядок уведомления","ops":[{"op":"insert","after":"matrix-clause","text":"Получатель подтверждает уведомление письменно.","reason":"Уточняет порядок уведомления"}]}`
				}
			case strings.Contains(system, "Ты заполняешь анкету"):
				reply = `{"fields":{"amount":"283740","return_date":"2027-01-27"}}`
			case strings.Contains(system, "Ты извлекаешь реквизиты") || strings.Contains(system, "Извлеки только"):
				reply = `{"fields":{"signer_position":"генеральный директор","signer_basis":"Устава"}}`
			case strings.Contains(system, "Задача: проверить договор"):
				reply = `{"summary":"Получен текст договора.","findings":[]}`
			}
			chunk, _ := json.Marshal(map[string]any{"choices": []any{map[string]any{"delta": map[string]string{"content": reply}, "finish_reason": "stop"}}})
			w.Header().Set("Content-Type", "text/event-stream")
			if _, err := fmt.Fprintf(w, "data: %s\n\ndata: [DONE]\n\n", chunk); err != nil {
				t.Errorf("write local generation response: %v", err)
			}
		default:
			t.Errorf("unexpected local endpoint: %s", r.URL.Path)
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(mock.Close)
	t.Setenv("GIGACHAT_CA_FILE", "")
	t.Setenv("GIGACHAT_AUTH_URL", mock.URL+"/oauth")
	t.Setenv("GIGACHAT_MODEL", "synthetic-audit-model")
	provider, err := ai.NewGigaChat(config.Config{GigaChatAuthKey: "synthetic-audit-key", GigaChatURL: mock.URL, GigaChatScope: "SYNTHETIC_AUDIT"})
	if err != nil {
		t.Fatal(err)
	}
	return provider, captured, &oauth
}

func TestGigaChatPrivacyAcrossRoutes(t *testing.T) {
	type sent struct{ Messages []ai.Message }
	provider, captured, oauth := newGigaChatPrivacyMock(t)
	ts, _ := newTestServer(t, func(s *Server) {
		s.Cfg.AIUserLimit = 100
		s.AI.Provider = provider
	})
	c := newClient(t, ts)
	account := c.register()

	typical := []syntheticRecord{
		{"fio", "Искусов Макет Тестович"},
		{"address", "ул. Бумажная, д. 88"},
		{"passport", "4599 345678"},
		{"email", "audit.fixture@example.test"},
		{"phone", "+7 (999) 765-43-21"},
		{"foreignPhone", "+44 7700 900123"},
		{"foreignPassport", "XY 9087654"},
		{"bankAccount", "40702810400000123456"},
		{"bareName", "Макет Рукописин"},
		{"addressWithoutLabel", "Тестоград, Набережная 77"},
		{"birthDate", "19.04.1983"},
		{"amount", "283 740"},
		{"term", "27 января 2027"},
		{"commission", "комиссия 7 процентов"},
	}
	terms := " Оплата 283 740 рублей, комиссия 7 процентов. Вернуть сумму не позднее 27 января 2027 года."
	info := "ФИО: Искусов Макет Тестович; адрес: ул. Бумажная, д. 88; паспорт 4599 345678; почта audit.fixture@example.test; телефон +7 (999) 765-43-21; телефон +44 7700 900123; паспорт XY 9087654; счёт 40702810400000123456. Макет Рукописин живёт в Тестоград, Набережная 77. Дата рождения 19.04.1983."
	defaultChecks := append(typical, syntheticRecord{"sessionAccountEmail", account})

	dataset := fixtureFor(t, "zaym")
	dataset["lender.name"] = "Безотчественный Макет"
	dataset["lender.address"] = "Вымышленная Набережная 51"
	dataset["lender.passport"] = "ТР 3219999"
	dataset["amount"] = "283740"
	structured := []syntheticRecord{{"structuredName", "Безотчественный Макет"}, {"structuredAddress", "Вымышленная Набережная 51"}, {"structuredPassport", "ТР 3219999"}}
	contextDoc := map[string]any{"templateSlug": "zaym", "templateVersion": 1, "data": dataset, "edits": map[string]any{"inserted": []map[string]any{{"id": "local-demo", "after": "return-1", "text": "Повтор сведений для контроля: Безотчественный Макет, Вымышленная Набережная 51."}}}}

	inspect := func(name string, r resp, status int, probes []syntheticRecord) payloadObservation {
		t.Helper()
		if r.Code != status {
			t.Fatalf("%s: HTTP %d want %d: %s", name, r.Code, status, r.Body)
		}
		var raw map[string]json.RawMessage
		select {
		case raw = <-captured:
		default:
			t.Fatalf("%s: no captured HTTP request", name)
		}
		o := payloadObservation{Scenario: name, Status: r.Code, Found: map[string]string{}}
		for _, key := range []string{"max_tokens", "messages", "model", "stream", "temperature"} {
			if raw[key] == nil {
				t.Errorf("%s missing %s", name, key)
			}
			o.Keys = append(o.Keys, key)
		}
		if len(raw) != len(o.Keys) {
			t.Errorf("%s: unexpected JSON fields (%d)", name, len(raw))
		}
		var payload sent
		if e := json.Unmarshal(raw["messages"], &payload.Messages); e != nil {
			t.Fatal(e)
		}
		for _, m := range payload.Messages {
			o.SystemRoles = append(o.SystemRoles, m.Role)
		}
		for _, p := range probes {
			for _, m := range payload.Messages {
				if strings.Contains(m.Content, p.Text) {
					o.Found[p.Key] = m.Role
					break
				}
			}
		}
		for _, key := range []string{"organization", "fio", "address", "passport", "email", "phone", "foreignPhone", "foreignPassport", "bankAccount", "inn", "sessionAccountEmail", "structuredName", "structuredAddress", "structuredPassport", "savedTitle", "oldAssistantEmail", "inlineAddress", "bareName", "addressWithoutLabel", "birthDate"} {
			if where := o.Found[key]; where != "" {
				t.Errorf("%s: %s reached %s", name, key, where)
			}
		}
		for _, key := range []string{"amount", "term", "commission", "tail", "inlineBefore", "inlineAfter", "inlineCommission"} {
			for _, p := range probes {
				if !strings.Contains(name, "extract") && p.Key == key && o.Found[key] == "" {
					t.Errorf("%s: expected useful %s was lost", name, key)
				}
			}
		}
		b, _ := json.Marshal(o)
		t.Log("OBS " + string(b))
		return o
	}

	// Check hand-off of both conversation turns and the rendered template.
	chatBody := map[string]any{"document": contextDoc, "messages": []ai.Message{
		{Role: "user", Content: "Как оформить договор займа?"},
		{Role: "assistant", Content: "Пример адреса для отправки: assistant.audit@example.test."},
		{Role: "user", Content: "Что изменить в договоре займа? " + info + terms},
	}}
	inspect("chat-template", c.do("POST", "/ai/chat", chatBody), 200, append(append([]syntheticRecord{}, defaultChecks...), append(structured, syntheticRecord{"oldAssistantEmail", "assistant.audit@example.test"})...))

	d := c.do("POST", "/ai/draft", map[string]string{"description": "Составь договор займа и укажи срок возврата. " + info + terms})
	inspect("draft", d, 201, defaultChecks)
	var made draftResp
	d.JSON(t, &made)
	const privateTitle = "Название учебного документа НомерЧастногоЗаголовка"
	renamed := c.do("PATCH", "/documents/"+made.Document.ID, map[string]string{"title": privateTitle})
	if renamed.Code != 200 {
		t.Fatalf("rename: %d", renamed.Code)
	}
	inspect("chat-saved-title", chat(c, "Как уточнить срок возврата по договору?", map[string]any{"documentId": made.Document.ID}), 200, []syntheticRecord{{"savedTitle", privateTitle}})

	editBody := map[string]any{"templateSlug": "zaym", "templateVersion": 1, "data": dataset, "edits": contextDoc["edits"], "instruction": "Уточни оплату в договоре займа. " + terms + " " + info}
	// Edit instructions have a lower length limit. Terms precede the longer sample.
	inspect("edit", c.do("POST", "/ai/edit", editBody), 200, append(append([]syntheticRecord{}, defaultChecks...), structured...))
	inspect("prefill", prefill(c, "zaym", "Я выдал заём. "+info+terms), 200, defaultChecks)

	ext := c.do("POST", "/ai/extract", map[string]string{"templateSlug": "trudovoy-dogovor", "role": "employer", "text": "ООО «МАКЕТ ПРОВЕРКИ». ИНН 1234500000; " + info + terms + " Генеральный директор Искусов Макет Тестович.\nДолжность: генеральный директор\nОснование: Устава"})
	inspect("extract", ext, 200, append(append([]syntheticRecord{}, defaultChecks...), syntheticRecord{"organization", "ООО «МАКЕТ ПРОВЕРКИ»"}, syntheticRecord{"inn", "1234500000"}))
	var extracted struct{ Fields map[string]string }
	ext.JSON(t, &extracted)
	if extracted.Fields["employer.inn"] != "1234500000" {
		t.Fatal("the masked INN was not filled locally")
	}

	const tail = "Учебный контроль: отчёт по поставке передаётся через 36 дней."
	txt := "Договор поставки\n" + info + terms + "\n" + strings.Repeat("Стороны письменно согласовали поставку товара. ", 140) + tail
	checked := c.upload("synthetic.txt", []byte(txt))
	inspect("checks-long", checked, 201, append(append([]syntheticRecord{}, defaultChecks...), syntheticRecord{"tail", tail}))
	var savedCheck checkResp
	checked.JSON(t, &savedCheck)
	original := c.do("GET", "/documents/"+savedCheck.Document.ID, nil)
	if original.Code != 200 {
		t.Fatalf("read stored original: HTTP %d", original.Code)
	}
	var stored struct {
		Document struct{ Body []struct{ Text string } }
	}
	original.JSON(t, &stored)
	var originalText strings.Builder
	for _, block := range stored.Document.Body {
		originalText.WriteString(block.Text)
		originalText.WriteByte('\n')
	}
	for _, probe := range typical {
		if !strings.Contains(originalText.String(), probe.Text) {
			t.Errorf("masking changed the stored original: missing %s", probe.Key)
		}
	}
	// Separate observation for one unstructured address in the middle of prose.
	inspect("checks-inline-address", c.upload("synthetic-inline.txt", []byte("Договор поставки\nСтороны согласовали: адрес: Тестоград, Набережная 77, комиссия 7 процентов; далее действует письменное согласование. "+strings.Repeat("Срок передачи товара определяется сторонами. ", 5))), 201, []syntheticRecord{{"inlineCommission", "комиссия 7 процентов"}, {"inlineAddress", "Набережная 77"}, {"inlineBefore", "Стороны согласовали"}, {"inlineAfter", "далее действует письменное согласование"}})
	// Send the same short excerpt through each route. It fits even the edit
	// instruction limit. Only synthetic probe labels are logged.
	const excerpt = "Договор займа. Заёмщик Листомир Черновиков, 14.03.1988 г. р., адрес: мкр. Янтарных Макетов, дом 17. " +
		"Почта probe.dec16@example.test. СНИЛС 987-654-321 00. Дата рождения: 1986-09-23. " +
		"Возврат 48\u202f620,75 руб. до 18.06.2031. Неустойка 0,17% за день. Уведомить письменно за 9 рабочих дней. " +
		"Лимит ответственности 1500000000 рублей. ИНН 1500000000;"
	probes := []syntheticRecord{
		{"surname", "Черновиков"}, {"givenName", "Листомир"}, {"birthSuffix", "14.03.1988"},
		{"district", "Янтарных Макетов"}, {"house", "дом 17"},
		{"email", "probe.dec16@example.test"}, {"snils", "987-654-321"}, {"birthDate", "1986-09-23"},
		{"maskedDetails", "Почта [почта скрыта]. СНИЛС [СНИЛС скрыт]. [дата рождения скрыта]."},
		{"amountAndDeadline", "Возврат 48 620,75 руб. до 18.06.2031"},
		{"rateAndNotice", "Неустойка 0,17% за день. Уведомить письменно за 9 рабочих дней"},
		{"liabilityCap", "Лимит ответственности 1500000000 рублей"}, {"labelledINN", "ИНН 1500000000"},
		{"maskedINN", "ИНН [ИНН скрыт];"},
	}
	checkExcerpt := func(name string, r resp, status int) {
		t.Helper()
		o := inspect("excerpt-"+name, r, status, probes)
		for _, key := range []string{"surname", "givenName", "birthSuffix", "district", "house", "snils", "labelledINN"} {
			if o.Found[key] != "" {
				t.Errorf("%s: synthetic %s reached provider", name, key)
			}
		}
		for _, key := range []string{"maskedDetails", "amountAndDeadline", "rateAndNotice", "liabilityCap", "maskedINN"} {
			if name == "extract" {
				continue
			}
			if o.Found[key] == "" {
				t.Errorf("%s: expected useful %s was lost", name, key)
			}
		}
	}
	// Each account can make eight requests per minute.
	reader := newClient(t, ts)
	reader.register()
	checkExcerpt("chat", chat(reader, excerpt, nil), 200)
	checkExcerpt("draft", reader.do("POST", "/ai/draft", map[string]string{"description": excerpt}), 201)
	checkExcerpt("edit", reader.do("POST", "/ai/edit", map[string]any{"templateSlug": "zaym", "templateVersion": 1, "data": dataset, "instruction": excerpt}), 200)
	checkExcerpt("prefill", prefill(reader, "zaym", excerpt), 200)
	checkExcerpt("extract", reader.do("POST", "/ai/extract", map[string]string{"templateSlug": "trudovoy-dogovor", "role": "employer", "text": excerpt + "\nДолжность: генеральный директор\nОснование: Устава"}), 200)
	checkExcerpt("checks", reader.upload("synthetic-excerpt.txt", []byte(excerpt)), 201)
	if n := oauth.Load(); n != 1 {
		t.Errorf("want one local OAuth request, got %d", n)
	}
	if len(captured) != 0 {
		t.Errorf("unmatched requests: %d", len(captured))
	}
}
