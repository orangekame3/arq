package llm

import "testing"

func TestResolveProviderPreservesAPIAutoDetection(t *testing.T) {
	tests := []struct {
		name       string
		provider   string
		apiKey     string
		openAI     string
		anthropic  string
		openrouter string
		want       string
	}{
		{name: "explicit local", provider: "claude-code", want: "claude-code"},
		{name: "configured key", apiKey: "configured", want: "openai"},
		{name: "openai first", openAI: "key", anthropic: "key", openrouter: "key", want: "openai"},
		{name: "anthropic second", anthropic: "key", openrouter: "key", want: "anthropic"},
		{name: "openrouter third", openrouter: "key", want: "openrouter"},
		{name: "none", want: ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("OPENAI_API_KEY", tt.openAI)
			t.Setenv("ANTHROPIC_API_KEY", tt.anthropic)
			t.Setenv("OPENROUTER_API_KEY", tt.openrouter)
			if got := ResolveProvider(tt.provider, tt.apiKey); got != tt.want {
				t.Errorf("ResolveProvider() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestLocalProviderModels(t *testing.T) {
	tests := []struct {
		provider  string
		wantModel string
	}{
		{provider: "claude-code", wantModel: "haiku"},
		{provider: "codex", wantModel: "gpt-5.4-mini"},
	}

	for _, tt := range tests {
		t.Run(tt.provider, func(t *testing.T) {
			if models := Models(tt.provider); len(models) == 0 {
				t.Fatal("Models returned no choices")
			}
			if got := DefaultModel(tt.provider); got != tt.wantModel {
				t.Errorf("DefaultModel() = %q, want %q", got, tt.wantModel)
			}
		})
	}
}
