package cmd

import (
	"testing"

	"github.com/orangekame3/arq/internal/config"
)

func TestEffectiveAPIKeyLocalProvidersNeedNoKey(t *testing.T) {
	for _, provider := range []string{"claude-code", "codex"} {
		t.Run(provider, func(t *testing.T) {
			cfg := config.Config{
				Translate: config.TranslateConfig{
					Provider: provider,
					APIKey:   "unused-configured-key",
				},
			}
			if got := effectiveAPIKey(cfg); got != "" {
				t.Errorf("effectiveAPIKey() = %q, want empty", got)
			}
		})
	}
}
