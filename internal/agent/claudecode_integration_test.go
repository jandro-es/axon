package agent

import (
	"context"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

// TestClaudeCodeAuthIsAttemptedHeadless drives the REAL claude CLI through the
// adapter's actual argv/env with a deliberately bogus OAuth token. The CLI must
// respond with a 401 (credentials were consulted and rejected) — NOT with
// "Not logged in", which is what --bare produced: bare mode skips credential
// lookup entirely, silently breaking every headless automation. Spends no
// tokens (auth is rejected before any model call). Skipped without the CLI.
func TestClaudeCodeAuthIsAttemptedHeadless(t *testing.T) {
	if _, err := exec.LookPath("claude"); err != nil {
		t.Skip("claude CLI not on PATH")
	}
	if testing.Short() {
		t.Skip("skipping real CLI invocation in -short mode")
	}
	cfg := t.TempDir()
	// Isolate from any real session/keychain state as much as possible.
	os.Unsetenv("ANTHROPIC_API_KEY")
	c := NewClaudeCode(ClaudeCodeOptions{
		ConfigDir:  cfg,
		OAuthToken: "sk-ant-oat01-bogus-integration-test",
		AuthMode:   "enterprise",
		Timeout:    45 * time.Second,
	})
	_, err := c.Run(context.Background(), Request{Operation: "auth-probe", Prompt: "say ok"})
	if err == nil {
		t.Fatal("expected an auth failure with a bogus token")
	}
	msg := err.Error()
	if strings.Contains(msg, "Not logged in") {
		t.Errorf("CLI never consulted the OAuth token (the --bare regression): %s", msg)
	}
	if !strings.Contains(msg, "401") {
		t.Errorf("expected a 401 bearer-token rejection, got: %s", msg)
	}
}

// TestClaudeCodeAgenticFailureCarriesReason is the stream-json twin of the
// test above: the REAL CLI, the agentic argv, a bogus token. In this mode the
// CLI reports the rejection only as a result event on stdout (stderr is
// empty), so a failure message built from stderr alone says nothing — which is
// how agentic runs came to be recorded as a bare `exit status 1: `. Spends no
// tokens. Skipped without the CLI.
func TestClaudeCodeAgenticFailureCarriesReason(t *testing.T) {
	if _, err := exec.LookPath("claude"); err != nil {
		t.Skip("claude CLI not on PATH")
	}
	if testing.Short() {
		t.Skip("skipping real CLI invocation in -short mode")
	}
	os.Unsetenv("ANTHROPIC_API_KEY")
	c := NewClaudeCode(ClaudeCodeOptions{
		ConfigDir:      t.TempDir(),
		OAuthToken:     "sk-ant-oat01-bogus-integration-test",
		AuthMode:       "enterprise",
		AgenticTimeout: 45 * time.Second,
		// The run never gets far enough to call a tool; any command will do.
		MCPCommand: "true",
	})
	_, err := c.Run(context.Background(), Request{
		Operation: "auth-probe-agentic", Prompt: "say ok", Tools: []string{"vault_read"}, MaxTurns: 1,
	})
	if err == nil {
		t.Fatal("expected an auth failure with a bogus token")
	}
	if !strings.Contains(err.Error(), "401") {
		t.Errorf("agentic failure does not say why (want the 401 rejection): %s", err)
	}
}
