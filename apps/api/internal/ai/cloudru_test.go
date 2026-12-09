package ai

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/dogovor-ai/api/internal/config"
)

// fakeChat is an OpenAI-compatible /chat/completions endpoint that records
// the last request and streams two deltas plus, when asked, a usage chunk.
type fakeChat struct {
	path, authz string
	body        map[string]any
}

func (f *fakeChat) handler(t *testing.T) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		f.path, f.authz = r.URL.Path, r.Header.Get("Authorization")
		f.body = nil
		if err := json.NewDecoder(r.Body).Decode(&f.body); err != nil {
			t.Errorf("decode body: %v", err)
		}
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"При\"}}]}\n\n")
		_, _ = fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"вет\"},\"finish_reason\":\"stop\"}]}\n\n")
		// Like vLLM-based servers: usage only on request, in a chunk without choices.
		if so, _ := f.body["stream_options"].(map[string]any); so["include_usage"] == true {
			_, _ = fmt.Fprint(w, "data: {\"choices\":[],\"usage\":{\"prompt_tokens\":12,\"completion_tokens\":3}}\n\n")
		}
		_, _ = fmt.Fprint(w, "data: [DONE]\n\n")
	}
}

func TestCloudRuStreamsAndCountsUsage(t *testing.T) {
	f := &fakeChat{}
	srv := httptest.NewServer(f.handler(t))
	defer srv.Close()

	p, err := NewProvider(config.Config{
		LLMProvider:  "cloudru",
		CloudRuKey:   "secret-key",
		CloudRuModel: "ai-sage/GigaChat3-10B-A1.8B",
		CloudRuURL:   srv.URL + "/v1/",
	})
	if err != nil {
		t.Fatalf("NewProvider: %v", err)
	}
	if p.Name() != "cloudru" || ModelOf(p) != "ai-sage/GigaChat3-10B-A1.8B" {
		t.Fatalf("name/model = %q/%q", p.Name(), ModelOf(p))
	}
	text, u, err := Complete(context.Background(), p, Request{System: "s", Messages: []Message{{Role: "user", Content: "привет"}}})
	if err != nil {
		t.Fatalf("Complete: %v", err)
	}
	if text != "Привет" {
		t.Errorf("text = %q", text)
	}
	// Spending limits are counted from these numbers: zero would disable them.
	if u.PromptTokens != 12 || u.CompletionTokens != 3 {
		t.Errorf("usage = %+v, want 12/3", u)
	}
	if f.path != "/v1/chat/completions" {
		t.Errorf("path = %q", f.path)
	}
	if f.authz != "Bearer secret-key" {
		t.Errorf("Authorization = %q", f.authz)
	}
	if f.body["model"] != "ai-sage/GigaChat3-10B-A1.8B" || f.body["stream"] != true {
		t.Errorf("body = %v", f.body)
	}
}

// reasoningChat behaves like GigaChat-4 on cloud.ru (checked live 09.12):
// thoughts come in delta.reasoning before the answer, and every chunk
// carries the running usage total.
func reasoningChat(t *testing.T, body *map[string]any) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		*body = nil
		if err := json.NewDecoder(r.Body).Decode(body); err != nil {
			t.Errorf("decode body: %v", err)
		}
		w.Header().Set("Content-Type", "text/event-stream")
		chunks := []string{
			`{"choices":[{"delta":{"role":"assistant","content":""}}],"usage":{"prompt_tokens":46,"completion_tokens":0}}`,
			`{"choices":[{"delta":{"reasoning":"Надо дать определение"}}],"usage":{"prompt_tokens":46,"completion_tokens":5}}`,
			`{"choices":[{"delta":{"content":"Договор займа","reasoning":null}}],"usage":{"prompt_tokens":46,"completion_tokens":8}}`,
			`{"choices":[{"delta":{"content":" — соглашение."},"finish_reason":"stop"}],"usage":{"prompt_tokens":46,"completion_tokens":11}}`,
		}
		for _, c := range chunks {
			_, _ = fmt.Fprintf(w, "data: %s\n\n", c)
		}
		_, _ = fmt.Fprint(w, "data: [DONE]\n\n")
	}
}

func TestCloudRuReasoningModel(t *testing.T) {
	var body map[string]any
	srv := httptest.NewServer(reasoningChat(t, &body))
	defer srv.Close()

	for _, tc := range []struct{ extra, want int }{{0, 200}, {600, 800}} {
		p, err := NewProvider(config.Config{LLMProvider: "cloudru", CloudRuKey: "k", CloudRuModel: "GigaChat/GigaChat-4-37B-A3",
			CloudRuURL: srv.URL, CloudRuExtraTokens: tc.extra})
		if err != nil {
			t.Fatalf("NewProvider: %v", err)
		}
		text, u, err := Complete(context.Background(), p, Request{MaxTokens: 200})
		if err != nil {
			t.Fatalf("extra %d: Complete: %v", tc.extra, err)
		}
		// Thoughts never reach the user; the reserve keeps them from eating the answer.
		if text != "Договор займа — соглашение." {
			t.Errorf("extra %d: text = %q", tc.extra, text)
		}
		if got := body["max_tokens"]; got != float64(tc.want) {
			t.Errorf("extra %d: max_tokens = %v, want %d", tc.extra, got, tc.want)
		}
		// Running totals: the last one counts, summing would overcharge.
		if u.PromptTokens != 46 || u.CompletionTokens != 11 {
			t.Errorf("extra %d: usage = %+v, want 46/11", tc.extra, u)
		}
	}
}

func TestCloudRuRequiresKeyAndModel(t *testing.T) {
	for _, cfg := range []config.Config{
		{LLMProvider: "cloudru", CloudRuModel: "m"},
		{LLMProvider: "cloudru", CloudRuKey: "k"},
	} {
		if _, err := NewProvider(cfg); err == nil || !strings.Contains(err.Error(), "CLOUDRU_") {
			t.Errorf("cfg %+v: err = %v, want CLOUDRU_ hint", cfg, err)
		}
	}
}

// GigaChat and OpenRouter keep their request shape: stream_options is sent
// only where it was asked for.
func TestStreamOptionsOnlyWhenAsked(t *testing.T) {
	f := &fakeChat{}
	srv := httptest.NewServer(f.handler(t))
	defer srv.Close()
	p := &openAICompat{name: "x", url: srv.URL, model: "m", client: srv.Client(),
		auth: func(context.Context) (string, error) { return "Bearer k", nil }}
	if _, _, err := Complete(context.Background(), p, Request{}); err != nil {
		t.Fatalf("Complete: %v", err)
	}
	if _, ok := f.body["stream_options"]; ok {
		t.Errorf("stream_options sent without includeUsage: %v", f.body)
	}
}
