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
