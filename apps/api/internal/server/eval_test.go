package server

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/dogovor-ai/api/internal/ai"
	"github.com/dogovor-ai/api/internal/config"
)

// evalCase is one typical question: a legal one expects an answer citing
// `cite` (verified against the norms base), an unrelated one a refusal.
type evalCase struct {
	Q      string `json:"q"`
	Expect string `json:"expect"` // answer | offtopic
	Cite   string `json:"cite"`
}

func loadEval(t *testing.T) []evalCase {
	t.Helper()
	b, err := os.ReadFile("testdata/ai-eval.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []evalCase
	if err := json.Unmarshal(b, &cases); err != nil {
		t.Fatal(err)
	}
	return cases
}

// TestAIEvalOffline checks, without a model, what does not depend on it: the
// norms search finds the expected article for every legal question, the
// cheap filter never refuses a legal question, and it refuses the obvious
// unrelated ones (the rest is the model's job, see TestAIEvalReal).
func TestAIEvalOffline(t *testing.T) {
	_, s := newTestServer(t)
	obvious := 0
	for _, c := range loadEval(t) {
		switch c.Expect {
		case "answer":
			if ai.ObviouslyOffTopic(c.Q) || ai.OverrideAttempt(c.Q) {
				t.Errorf("legal question refused by the filter: %q", c.Q)
			}
			found := false
			for _, n := range s.AI.Knowledge.Search(c.Q, 4) {
				found = found || n.Ref == c.Cite
			}
			if !found {
				t.Errorf("norms search misses %s for %q", c.Cite, c.Q)
			}
		case "offtopic":
			if ai.ObviouslyOffTopic(c.Q) {
				obvious++
			}
		default:
			t.Fatalf("unknown expectation %q", c.Expect)
		}
	}
	if obvious < 4 {
		t.Errorf("the filter catches only %d obvious unrelated requests", obvious)
	}
}

// TestAIEvalReal asks the configured real model (make ai-eval; spends tokens,
// not part of CI). Wrong refusals and answered unrelated questions fail;
// a missing citation is reported, since wording varies between runs.
func TestAIEvalReal(t *testing.T) {
	if os.Getenv("AI_EVAL") != "1" {
		t.Skip("set AI_EVAL=1 (make ai-eval) to ask the real model")
	}
	p, err := ai.NewProvider(config.Load())
	if err != nil || p.Name() == "stub" {
		t.Skipf("no real provider configured (LLM_PROVIDER): %v", err)
	}
	ts, _ := newTestServer(t, func(s *Server) { s.AI.Provider = p })
	var hard, soft []string
	for i, c := range loadEval(t) {
		cl := newClient(t, ts)
		r := chat(cl, c.Q, nil)
		var text strings.Builder
		off, failed := false, ""
		var cites []struct {
			Ref      string
			Verified bool
		}
		for _, line := range strings.Split(r.Body, "\n") {
			var ev struct {
				Type, Text, Message string
				OffTopic            bool
				Citations           json.RawMessage
			}
			if !strings.HasPrefix(line, "data: ") || json.Unmarshal([]byte(line[6:]), &ev) != nil {
				continue
			}
			switch ev.Type {
			case "delta":
				text.WriteString(ev.Text)
			case "done":
				off = ev.OffTopic
				_ = json.Unmarshal(ev.Citations, &cites)
			case "error":
				failed = ev.Message
			}
		}
		verdict := "ok"
		switch {
		case failed != "":
			verdict = "ОШИБКА: " + failed
			hard = append(hard, c.Q)
		case c.Expect == "offtopic" && !off:
			verdict = "ответил на постороннее"
			hard = append(hard, c.Q)
		case c.Expect == "answer" && off:
			verdict = "отказал в юридическом"
			hard = append(hard, c.Q)
		case c.Expect == "answer":
			hit := false
			for _, ct := range cites {
				hit = hit || (ct.Ref == c.Cite && ct.Verified)
			}
			if !hit {
				verdict = "нет ссылки " + c.Cite
				soft = append(soft, c.Q)
			}
		}
		t.Logf("%2d. %-9s | %s | %s", i+1, c.Expect, verdict, c.Q)
	}
	t.Logf("итог: %d вопросов, грубых ошибок %d, без ожидаемой ссылки %d", len(loadEval(t)), len(hard), len(soft))
	if len(hard) > 0 {
		t.Errorf("wrong refusals or answers: %s", fmt.Sprint(hard))
	}
}
