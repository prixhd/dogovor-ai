package ai

import (
	"context"
	"unicode/utf8"
)

// charsPerToken is a conservative estimate for Russian text (real tokenizers
// give about 3–4 characters per token): spending is rather over- than
// under-counted when the provider does not report it.
const charsPerToken = 3

// EstimateTokens estimates the tokens of a text.
func EstimateTokens(s string) int {
	n := utf8.RuneCountInString(s)
	return (n + charsPerToken - 1) / charsPerToken
}

// WithEstimates wraps a provider so that every call reports token usage:
// when the provider gives none (a stream cut by the client, a timeout, a
// provider that does not send usage), it is estimated from the texts. A call
// that failed before any output is not charged.
func WithEstimates(p LLMProvider) LLMProvider {
	if _, ok := p.(estimating); ok {
		return p
	}
	return estimating{p}
}

type estimating struct{ LLMProvider }

// Model passes the wrapped provider's model through.
func (e estimating) Model() string { return ModelOf(e.LLMProvider) }

func (e estimating) Stream(ctx context.Context, req Request, onDelta func(string) error) (Usage, error) {
	out := 0
	u, err := e.LLMProvider.Stream(ctx, req, func(d string) error {
		out += utf8.RuneCountInString(d)
		return onDelta(d)
	})
	if u.PromptTokens+u.CompletionTokens == 0 && (err == nil || out > 0) {
		prompt := EstimateTokens(req.System)
		for _, m := range req.Messages {
			prompt += EstimateTokens(m.Content)
		}
		u = Usage{PromptTokens: prompt, CompletionTokens: (out + charsPerToken - 1) / charsPerToken}
	}
	return u, err
}
