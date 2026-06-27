package llm

import (
	"context"
	"errors"
	"io"
	"reflect"
	"strings"
	"testing"
	"time"
)

type executorFunc func(context.Context, string, []string, io.Reader) ([]byte, []byte, error)

func (f executorFunc) Run(ctx context.Context, binary string, args []string, stdin io.Reader) ([]byte, []byte, error) {
	return f(ctx, binary, args, stdin)
}

func TestGenerateLocalCommands(t *testing.T) {
	tests := []struct {
		name       string
		provider   string
		model      string
		binaryEnv  string
		binary     string
		timeoutEnv string
		args       []string
	}{
		{
			name:       "claude code",
			provider:   "claude-code",
			model:      "sonnet",
			binaryEnv:  "ARQ_CLAUDE_CODE_BINARY",
			binary:     "claude-custom",
			timeoutEnv: "ARQ_CLAUDE_CODE_TIMEOUT",
			args: []string{
				"-p",
				"--model", "sonnet",
				"--setting-sources", "",
				"--tools", "",
				"--no-session-persistence",
				"--output-format", "text",
			},
		},
		{
			name:       "codex",
			provider:   "codex",
			model:      "gpt-5.4-mini",
			binaryEnv:  "ARQ_CODEX_BINARY",
			binary:     "codex-custom",
			timeoutEnv: "ARQ_CODEX_TIMEOUT",
			args: []string{
				"exec",
				"--skip-git-repo-check",
				"--ephemeral",
				"--sandbox", "read-only",
				"--color", "never",
				"--ignore-user-config",
				"--ignore-rules",
				"--model", "gpt-5.4-mini",
				"-",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv(tt.binaryEnv, tt.binary)
			t.Setenv(tt.timeoutEnv, "17s")

			called := false
			mock := executorFunc(func(ctx context.Context, binary string, args []string, stdin io.Reader) ([]byte, []byte, error) {
				called = true
				if binary != tt.binary {
					t.Errorf("binary = %q, want %q", binary, tt.binary)
				}
				if !reflect.DeepEqual(args, tt.args) {
					t.Errorf("args = %#v, want %#v", args, tt.args)
				}
				prompt, err := io.ReadAll(stdin)
				if err != nil {
					t.Fatalf("read stdin: %v", err)
				}
				if string(prompt) != "prompt with ; $(shell) and spaces" {
					t.Errorf("stdin = %q", prompt)
				}
				deadline, ok := ctx.Deadline()
				if !ok {
					t.Error("command context has no deadline")
				} else if remaining := time.Until(deadline); remaining <= 0 || remaining > 17*time.Second {
					t.Errorf("deadline remaining = %s", remaining)
				}
				return []byte("  generated text\n"), nil, nil
			})

			got, err := generateLocal(context.Background(), tt.provider, tt.model, "prompt with ; $(shell) and spaces", mock)
			if err != nil {
				t.Fatalf("generateLocal: %v", err)
			}
			if !called {
				t.Fatal("executor was not called")
			}
			if got != "generated text" {
				t.Errorf("response = %q", got)
			}
		})
	}
}

func TestGenerateLocalDefaultBinaries(t *testing.T) {
	tests := []struct {
		provider  string
		binaryEnv string
		want      string
	}{
		{provider: "claude-code", binaryEnv: "ARQ_CLAUDE_CODE_BINARY", want: "claude"},
		{provider: "codex", binaryEnv: "ARQ_CODEX_BINARY", want: "codex"},
	}

	for _, tt := range tests {
		t.Run(tt.provider, func(t *testing.T) {
			t.Setenv(tt.binaryEnv, "")
			mock := executorFunc(func(_ context.Context, binary string, _ []string, _ io.Reader) ([]byte, []byte, error) {
				if binary != tt.want {
					t.Errorf("binary = %q, want %q", binary, tt.want)
				}
				return []byte("ok"), nil, nil
			})

			if _, err := generateLocal(context.Background(), tt.provider, "model", "prompt", mock); err != nil {
				t.Fatalf("generateLocal: %v", err)
			}
		})
	}
}

func TestGenerateLocalErrors(t *testing.T) {
	t.Run("invalid timeout", func(t *testing.T) {
		t.Setenv("ARQ_CODEX_TIMEOUT", "eventually")
		mock := executorFunc(func(context.Context, string, []string, io.Reader) ([]byte, []byte, error) {
			t.Fatal("executor must not run with invalid timeout")
			return nil, nil, nil
		})

		_, err := generateLocal(context.Background(), "codex", "model", "prompt", mock)
		if err == nil || !strings.Contains(err.Error(), `invalid ARQ_CODEX_TIMEOUT "eventually"`) {
			t.Fatalf("error = %v", err)
		}
	})

	t.Run("command stderr", func(t *testing.T) {
		t.Setenv("ARQ_CLAUDE_CODE_BINARY", "missing claude")
		mock := executorFunc(func(context.Context, string, []string, io.Reader) ([]byte, []byte, error) {
			return nil, []byte("authentication required\n"), errors.New("exit status 1")
		})

		_, err := generateLocal(context.Background(), "claude-code", "model", "prompt", mock)
		want := `claude-code command "missing claude" failed: exit status 1: authentication required`
		if err == nil || err.Error() != want {
			t.Fatalf("error = %q, want %q", err, want)
		}
	})

	t.Run("timeout", func(t *testing.T) {
		t.Setenv("ARQ_CODEX_TIMEOUT", "1ms")
		mock := executorFunc(func(ctx context.Context, _ string, _ []string, _ io.Reader) ([]byte, []byte, error) {
			<-ctx.Done()
			return nil, nil, ctx.Err()
		})

		_, err := generateLocal(context.Background(), "codex", "model", "prompt", mock)
		if err == nil || err.Error() != "codex command timed out after 1ms" {
			t.Fatalf("error = %q", err)
		}
	})

	t.Run("empty response", func(t *testing.T) {
		mock := executorFunc(func(context.Context, string, []string, io.Reader) ([]byte, []byte, error) {
			return []byte(" \n"), nil, nil
		})

		_, err := generateLocal(context.Background(), "codex", "model", "prompt", mock)
		if err == nil || err.Error() != "codex command returned an empty response" {
			t.Fatalf("error = %q", err)
		}
	})
}

func TestLocalSystemPromptUsesStdin(t *testing.T) {
	provider, err := resolveLocalProvider("codex")
	if err != nil {
		t.Fatal(err)
	}

	var prompt string
	mock := executorFunc(func(_ context.Context, _ string, _ []string, stdin io.Reader) ([]byte, []byte, error) {
		value, err := io.ReadAll(stdin)
		if err != nil {
			t.Fatal(err)
		}
		prompt = string(value)
		return []byte("ok"), nil, nil
	})

	if _, err := generateLocal(context.Background(), "codex", "model", joinPrompts("system", "user"), mock); err != nil {
		t.Fatal(err)
	}
	if prompt != "system\n\nuser" {
		t.Fatalf("prompt = %q", prompt)
	}
	if got := provider.args("model"); got[len(got)-1] != "-" {
		t.Fatalf("codex stdin marker missing: %#v", got)
	}
}
