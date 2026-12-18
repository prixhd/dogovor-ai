package server

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"strings"
	"testing"

	"github.com/dogovor-ai/api/internal/ai"
	"github.com/dogovor-ai/api/internal/tmpl"
)

// upload posts a file as multipart form data to /checks.
func (c *client) upload(name string, data []byte) resp {
	c.t.Helper()
	preview := c.uploadReview(name, data, "privacyPreview", "true")
	var prepared struct {
		PrivacyPreview bool            `json:"privacyPreview"`
		Parts          json.RawMessage `json:"parts"`
	}
	if preview.Code != 200 || json.Unmarshal([]byte(preview.Body), &prepared) != nil || !prepared.PrivacyPreview {
		return preview
	}
	review, _ := json.Marshal(map[string]any{"confirmed": true, "parts": prepared.Parts})
	return c.uploadReview(name, data, "privacyReview", string(review))
}

func (c *client) uploadReview(name string, data []byte, field, value string) resp {
	c.t.Helper()
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	if field != "" {
		_ = mw.WriteField(field, value)
	}
	fw, _ := mw.CreateFormFile("file", name)
	_, _ = fw.Write(data)
	_ = mw.Close()
	req, _ := http.NewRequest("POST", c.base+"/checks", &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.Header.Set("X-CSRF-Token", c.csrf())
	req.Header.Set("X-Forwarded-For", c.ip)
	res, err := c.http.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	b, _ := io.ReadAll(res.Body)
	return resp{res.StatusCode, string(b), res.Header}
}

func contractDOCX(t *testing.T) []byte {
	t.Helper()
	lines := []string{
		"ДОГОВОР ПОСТАВКИ № 7",
		"1. Поставщик обязуется передать Покупателю товар, а Покупатель обязуется принять и оплатить его.",
		"2. Цена товара составляет 500 000 рублей и оплачивается в течение 10 дней после поставки.",
		"3. За просрочку оплаты Покупатель уплачивает неустойку в размере 1% от суммы долга за каждый день.",
		"4. Поставщик вправе в одностороннем порядке изменить цену товара.",
		"5. Договор вступает в силу с момента подписания.",
	}
	blocks := make([]tmpl.Block, len(lines))
	for i, l := range lines {
		blocks[i] = tmpl.Block{ID: string(rune('a' + i)), Style: "para", Text: l}
	}
	var buf bytes.Buffer
	if err := tmpl.WriteDOCX(&buf, tmpl.Render(tmpl.FromBlocks("Договор", blocks), tmpl.Data{}, tmpl.Edits{})); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

type checkResp struct {
	Document struct {
		ID, Title     string
		CheckFindings []ai.Finding
	}
	Findings       []ai.Finding
	ConversationID string
	Remaining      int
}

func TestCheckSendsEndOfLongParagraph(t *testing.T) {
	provider := &capture{}
	ts, _ := newTestServer(t, func(s *Server) { s.AI.Provider = provider })
	c := newClient(t, ts)
	c.register()
	contract := "Договор поставки\n" + strings.Repeat("Условия передачи товара. ", 250) + "Контрольное условие: поставка через 18 дней."
	if r := c.upload("contract.txt", []byte(contract)); r.Code != 201 {
		t.Fatalf("contract upload: HTTP %d: %s", r.Code, r.Body)
	}
	provider.mu.Lock()
	defer provider.mu.Unlock()
	if !strings.Contains(provider.last.System, "Контрольное условие: поставка через 18 дней.") {
		t.Fatal("provider did not receive the end of the paragraph")
	}
}

func TestCheckUploadAndResult(t *testing.T) {
	ts, _ := newTestServer(t)
	g := newClient(t, ts)
	if r := g.upload("c.docx", contractDOCX(t)); r.Code != 401 {
		t.Fatalf("guest: %d", r.Code)
	}
	c := newClient(t, ts)
	c.register()
	if r := c.upload("c.docx", []byte("\x89PNG\r\n\x1a\n\x00\x00")); r.Code != 415 {
		t.Fatalf("png named .docx: %d %s", r.Code, r.Body)
	}
	if r := c.upload("c.txt", bytes.Repeat([]byte("а"), 11<<20)); r.Code != 413 {
		t.Fatalf("too big: %d", r.Code)
	}
	if r := c.upload("c.txt", []byte("Короткий текст.")); r.Code != 422 {
		t.Fatalf("too short: %d %s", r.Code, r.Body)
	}
	if r := c.upload("c.txt", []byte(strings.Repeat("Длинный договор. ", 4000))); r.Code != 413 {
		t.Fatalf("over 50000 chars: %d %s", r.Code, r.Body)
	}

	var before struct{ Remaining int }
	c.do("GET", "/ai/quota", nil).JSON(t, &before)
	r := c.upload("Договор поставки.docx", contractDOCX(t))
	if r.Code != 201 {
		t.Fatalf("check: %d %s", r.Code, r.Body)
	}
	var cr checkResp
	r.JSON(t, &cr)
	if len(cr.Findings) == 0 || cr.ConversationID == "" || cr.Remaining != before.Remaining-5 {
		t.Fatalf("check response: %+v (before %d)", cr, before.Remaining)
	}
	var penalty *ai.Finding
	for i, f := range cr.Findings {
		if strings.Contains(f.Norm, "333") {
			penalty = &cr.Findings[i]
		}
	}
	if penalty == nil || penalty.Verified == nil || !*penalty.Verified || penalty.Op != "replace" {
		t.Fatalf("verified penalty finding expected: %+v", cr.Findings)
	}
	id := cr.Document.ID

	// Listed as a check; history has a «check» conversation for it.
	var list struct {
		Documents []struct{ ID, Category, TemplateTitle string }
	}
	c.do("GET", "/documents", nil).JSON(t, &list)
	ok := false
	for _, d := range list.Documents {
		ok = ok || (d.ID == id && d.Category == "check" && d.TemplateTitle == "Проверка договора")
	}
	if !ok {
		t.Fatalf("list: %+v", list.Documents)
	}
	var conv struct {
		Conversation struct{ Kind, DocumentID string }
	}
	c.do("GET", "/ai/conversations/"+cr.ConversationID, nil).JSON(t, &conv)
	if conv.Conversation.Kind != "check" || conv.Conversation.DocumentID != id {
		t.Fatalf("conversation: %+v", conv)
	}

	// Accept the penalty fix: edits + decisions are saved; DOCX files download.
	// Decisions and edits are saved together in one request.
	edits := map[string]any{"replaced": map[string]string{penalty.Block: penalty.Text}}
	if r := c.do("PATCH", "/documents/"+id+"/check", map[string]any{"decisions": map[string]string{"0": "accepted", "1": "rejected"}, "edits": edits}); r.Code != 200 {
		t.Fatalf("decisions: %d %s", r.Code, r.Body)
	}
	for name, bad := range map[string]map[string]any{
		"bad value":     {"decisions": map[string]string{"0": "maybe"}},
		"out of range":  {"decisions": map[string]string{"99": "accepted"}},
		"duplicate ids": {"decisions": map[string]string{}, "edits": map[string]any{"inserted": []map[string]string{{"id": "chk-1", "after": "b1", "text": "а"}, {"id": "chk-1", "after": "b1", "text": "б"}}}},
	} {
		if r := c.do("PATCH", "/documents/"+id+"/check", bad); r.Code != 400 {
			t.Fatalf("%s: %d", name, r.Code)
		}
	}
	var got struct {
		Document struct {
			CheckDecisions map[string]string
			Edits          struct{ Replaced map[string]string }
		}
	}
	c.do("GET", "/documents/"+id, nil).JSON(t, &got)
	if got.Document.CheckDecisions["0"] != "accepted" || got.Document.Edits.Replaced[penalty.Block] == "" {
		t.Fatalf("decisions and edits not saved together: %+v", got)
	}
	// A copy keeps the risks.
	var dup struct {
		Document struct{ CheckFindings []ai.Finding }
	}
	c.do("POST", "/documents/"+id+"/duplicate", nil).JSON(t, &dup)
	if len(dup.Document.CheckFindings) != len(cr.Findings) {
		t.Fatalf("duplicate lost findings: %+v", dup)
	}
	if r := c.do("GET", "/documents/"+id+"/export?format=docx", nil); r.Code != 200 {
		t.Fatalf("export contract: %d %s", r.Code, r.Body)
	}
	if r := c.do("GET", "/documents/"+id+"/check.docx", nil); r.Code != 200 || !strings.Contains(r.Header.Get("Content-Type"), "wordprocessingml") {
		t.Fatalf("risk table: %d %s", r.Code, r.Body)
	}

	o := newClient(t, ts)
	o.register()
	if r := o.do("GET", "/documents/"+id+"/check.docx", nil); r.Code != 404 {
		t.Fatalf("foreign table: %d", r.Code)
	}
	if r := o.do("PATCH", "/documents/"+id+"/check", map[string]any{"decisions": map[string]string{"0": "accepted"}}); r.Code != 404 {
		t.Fatalf("foreign decisions: %d", r.Code)
	}
}

// notJSON returns a non-JSON answer.
type notJSON struct{ ai.Stub }

func (notJSON) Stream(_ context.Context, _ ai.Request, on func(string) error) (ai.Usage, error) {
	return ai.Usage{}, on("Не могу проверить этот договор.")
}

func TestCheckBadModelOutputRefundsAll(t *testing.T) {
	ts, _ := newTestServer(t, func(s *Server) { s.AI.Provider = notJSON{} })
	c := newClient(t, ts)
	c.register()
	var before, after struct{ Remaining int }
	c.do("GET", "/ai/quota", nil).JSON(t, &before)
	if r := c.upload("c.docx", contractDOCX(t)); r.Code != 502 {
		t.Fatalf("bad output: %d %s", r.Code, r.Body)
	}
	c.do("GET", "/ai/quota", nil).JSON(t, &after)
	if after.Remaining != before.Remaining {
		t.Fatalf("all 5 requests must be refunded: %d → %d", before.Remaining, after.Remaining)
	}
}

func TestCheckCostMessageAndRate(t *testing.T) {
	ts, _ := newTestServer(t)
	c := newClient(t, ts)
	c.register()
	// Spend 1 of 5: a check (5) no longer fits, and the message says so.
	chat(c, "вопрос про отпуск", nil)
	r := c.upload("c.docx", contractDOCX(t))
	if r.Code != 429 || !strings.Contains(r.Body, "нужно 5 запросов") || !strings.Contains(r.Body, "осталось 4") {
		t.Fatalf("cost message: %d %s", r.Code, r.Body)
	}
	// Uploads are rate limited before parsing.
	for i := 0; i < checkPerHour; i++ {
		c.upload("c.txt", []byte("коротко"))
	}
	if r := c.upload("c.txt", []byte("коротко")); r.Code != 429 || !strings.Contains(r.Body, "проверок за час") {
		t.Fatalf("rate: %d %s", r.Code, r.Body)
	}
}
