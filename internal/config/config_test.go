package config

import "testing"

func TestLocalProvidersAreValid(t *testing.T) {
	for _, provider := range []string{"claude-code", "codex"} {
		if !IsValidProvider(provider) {
			t.Errorf("IsValidProvider(%q) = false", provider)
		}
	}
}
