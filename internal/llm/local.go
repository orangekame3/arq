package llm

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"time"
)

const defaultLocalTimeout = 5 * time.Minute

type localProvider struct {
	binaryEnv  string
	binary     string
	timeoutEnv string
	args       func(model string) []string
}

type executor interface {
	Run(ctx context.Context, binary string, args []string, stdin io.Reader) (stdout, stderr []byte, err error)
}

func joinPrompts(system, user string) string {
	if system == "" {
		return user
	}
	return system + "\n\n" + user
}

type commandExecutor struct{}

func (commandExecutor) Run(ctx context.Context, binary string, args []string, stdin io.Reader) ([]byte, []byte, error) {
	cmd := exec.CommandContext(ctx, binary, args...)
	cmd.Stdin = stdin

	var stdout bytes.Buffer
	var stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	return stdout.Bytes(), stderr.Bytes(), err
}

func isLocalProvider(provider string) bool {
	return provider == "claude-code" || provider == "codex"
}

func generateLocal(ctx context.Context, providerName, model, prompt string, exec executor) (string, error) {
	provider, err := resolveLocalProvider(providerName)
	if err != nil {
		return "", err
	}

	binary := envOrDefault(provider.binaryEnv, provider.binary)
	timeout, err := localTimeout(provider.timeoutEnv)
	if err != nil {
		return "", fmt.Errorf("%s: %w", providerName, err)
	}

	commandCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	stdout, stderr, err := exec.Run(commandCtx, binary, provider.args(model), strings.NewReader(prompt))
	if err != nil {
		switch {
		case errors.Is(ctx.Err(), context.Canceled), errors.Is(ctx.Err(), context.DeadlineExceeded):
			return "", fmt.Errorf("%s command canceled: %w", providerName, ctx.Err())
		case errors.Is(commandCtx.Err(), context.DeadlineExceeded):
			return "", fmt.Errorf("%s command timed out after %s", providerName, timeout)
		case errors.Is(commandCtx.Err(), context.Canceled):
			return "", fmt.Errorf("%s command canceled: %w", providerName, commandCtx.Err())
		}

		message := strings.TrimSpace(string(stderr))
		if message == "" {
			return "", fmt.Errorf("%s command %q failed: %w", providerName, binary, err)
		}
		return "", fmt.Errorf("%s command %q failed: %w: %s", providerName, binary, err, message)
	}

	text := strings.TrimSpace(string(stdout))
	if text == "" {
		return "", fmt.Errorf("%s command returned an empty response", providerName)
	}
	return text, nil
}

func resolveLocalProvider(name string) (localProvider, error) {
	switch name {
	case "claude-code":
		return localProvider{
			binaryEnv:  "ARQ_CLAUDE_CODE_BINARY",
			binary:     "claude",
			timeoutEnv: "ARQ_CLAUDE_CODE_TIMEOUT",
			args: func(model string) []string {
				return []string{
					"-p",
					"--model", model,
					"--setting-sources", "",
					"--tools", "",
					"--no-session-persistence",
					"--output-format", "text",
				}
			},
		}, nil
	case "codex":
		return localProvider{
			binaryEnv:  "ARQ_CODEX_BINARY",
			binary:     "codex",
			timeoutEnv: "ARQ_CODEX_TIMEOUT",
			args: func(model string) []string {
				return []string{
					"exec",
					"--skip-git-repo-check",
					"--ephemeral",
					"--sandbox", "read-only",
					"--color", "never",
					"--ignore-user-config",
					"--ignore-rules",
					"--model", model,
					"-",
				}
			},
		}, nil
	default:
		return localProvider{}, fmt.Errorf("unknown local provider %q", name)
	}
}

func localTimeout(envVar string) (time.Duration, error) {
	value := os.Getenv(envVar)
	if value == "" {
		return defaultLocalTimeout, nil
	}

	timeout, err := time.ParseDuration(value)
	if err != nil || timeout <= 0 {
		return 0, fmt.Errorf("invalid %s %q: use a positive duration such as 30s or 5m", envVar, value)
	}
	return timeout, nil
}

func envOrDefault(name, fallback string) string {
	if value := os.Getenv(name); value != "" {
		return value
	}
	return fallback
}
