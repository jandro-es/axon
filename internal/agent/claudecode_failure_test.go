package agent

import (
	"bytes"
	"context"
	"errors"
	"os"
	"strings"
	"testing"
)

// authFailureJSON is the verbatim stdout of `claude -p --output-format json`
// (CLI 2.1.332) rejecting a bogus OAuth token. The reason sits past byte 1024,
// behind usage and telemetry fields — which is why a "first 1024 bytes of
// stdout" failure message recorded no cause at all.
func authFailureJSON(t *testing.T) []byte {
	t.Helper()
	raw, err := os.ReadFile("testdata/claude_auth_failure.json")
	if err != nil {
		t.Fatal(err)
	}
	if i := bytes.Index(raw, []byte(`"result"`)); i < 1024 {
		t.Fatalf("fixture no longer exercises the bug: \"result\" is at byte %d, want it past 1024", i)
	}
	return raw
}

const authFailureReason = "Failed to authenticate. API Error: 401 OAuth access token is invalid."

func TestClaudeCodeRunErrorReportsTheCLIsReason(t *testing.T) {
	stdout := authFailureJSON(t)
	c := NewClaudeCode(ClaudeCodeOptions{OAuthToken: "sk-ant-oat01-x"})
	c.run = func(ctx context.Context, bin string, args, env []string, stdin string) ([]byte, []byte, error) {
		return stdout, nil, errors.New("exit status 1")
	}
	_, err := c.Run(context.Background(), Request{Operation: "automation.briefing", Prompt: "p"})
	if err == nil {
		t.Fatal("expected error")
	}
	msg := err.Error()
	for _, want := range []string{authFailureReason, "api_error_status 401", "authentication_error", "exit status 1"} {
		if !strings.Contains(msg, want) {
			t.Errorf("error missing %q; got %q", want, msg)
		}
	}
	// The message is persisted (runs.error) and shown on the dashboard: it
	// should be the reason, not a dump of the CLI's telemetry object.
	if strings.Contains(msg, "duration_api_ms") || strings.Contains(msg, "truncated") {
		t.Errorf("error still carries raw CLI JSON: %q", msg)
	}
}

func TestFailureReason(t *testing.T) {
	cases := []struct {
		name   string
		stdout string
		want   string // "" = no reason extracted, caller falls back to raw output
	}{
		{"api error with status and type",
			`{"type":"result","is_error":true,"subtype":"success","terminal_reason":"api_error","api_error_status":529,"api_error_type":"overloaded_error","result":"API Error: 529 Overloaded"}`,
			"API Error: 529 Overloaded (api_error_status 529, overloaded_error, terminal_reason api_error)"},
		{"error subtype with no result text",
			`{"type":"result","is_error":true,"subtype":"error_max_turns","num_turns":8}`,
			"error_max_turns"},
		{"result text only",
			`{"type":"result","is_error":true,"result":"Credit balance is too low"}`,
			"Credit balance is too low"},
		{"null status is not reported",
			`{"type":"result","is_error":true,"api_error_status":null,"result":"boom"}`,
			"boom"},
		{"a successful result is not a failure reason",
			`{"type":"result","is_error":false,"subtype":"success","result":"the answer"}`,
			""},
		{"plain text", "Invalid API key · Please run /login", ""},
		{"json that is not a result object", `{"foo":1}`, ""},
		{"empty", "", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := failureReason([]byte(tc.stdout))
			if got != tc.want || ok != (tc.want != "") {
				t.Errorf("failureReason = %q, %v; want %q", got, ok, tc.want)
			}
		})
	}
}

// A reason is still bounded: a CLI that put a whole transcript in "result"
// must not land wholesale in runs.error.
func TestClaudeCodeRunErrorBoundsALongReason(t *testing.T) {
	c := NewClaudeCode(ClaudeCodeOptions{})
	c.run = func(ctx context.Context, bin string, args, env []string, stdin string) ([]byte, []byte, error) {
		return []byte(`{"type":"result","is_error":true,"result":"` + strings.Repeat("x", 10_000) + `"}`), nil, errors.New("exit status 1")
	}
	_, err := c.Run(context.Background(), Request{Operation: "op", Prompt: "p"})
	if err == nil {
		t.Fatal("expected error")
	}
	if len(err.Error()) > 3000 {
		t.Errorf("error message not bounded: %d chars", len(err.Error()))
	}
}

// In stream-json mode the CLI reports a failure as a final "result" event on
// STDOUT and leaves stderr empty. The agentic path passed only stderr to the
// failure message, so those runs were recorded as `exit status 1: ` and
// nothing else.
func TestAgenticRunErrorReportsTheCLIsReason(t *testing.T) {
	result := strings.TrimSpace(string(authFailureJSON(t)))
	c := agenticAdapter()
	c.runStream = func(ctx context.Context, bin string, args, env []string, stdin string, onLine func([]byte) bool) ([]byte, error) {
		for _, l := range []string{
			`{"type":"system","subtype":"init"}`,
			`{"type":"system","subtype":"api_retry","error":"authentication_failed"}`,
			`{"type":"assistant","error":"authentication_failed","api_error_status":401,"message":{"usage":{"input_tokens":0,"output_tokens":0}}}`,
			result,
		} {
			onLine([]byte(l))
		}
		return nil, errors.New("exit status 1") // stderr is empty, as observed
	}
	_, err := c.Run(t.Context(), Request{Operation: "automation.compaction", Prompt: "p", Tools: []string{"vault_read"}})
	if err == nil {
		t.Fatal("expected error")
	}
	for _, want := range []string{authFailureReason, "api_error_status 401", "exit status 1"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error missing %q; got %q", want, err.Error())
		}
	}
}

// Not every failure is JSON: the CLI prints some (login prompts, crashes) as
// plain text on stdout even in stream mode. That text must reach the message.
func TestAgenticRunErrorIncludesPlainStdout(t *testing.T) {
	c := agenticAdapter()
	c.runStream = func(ctx context.Context, bin string, args, env []string, stdin string, onLine func([]byte) bool) ([]byte, error) {
		onLine([]byte("Not logged in · Please run /login"))
		return []byte("warn: something"), errors.New("exit status 1")
	}
	_, err := c.Run(t.Context(), Request{Operation: "op", Prompt: "p", Tools: []string{"vault_read"}})
	if err == nil {
		t.Fatal("expected error")
	}
	for _, want := range []string{"Not logged in · Please run /login", "warn: something"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error missing %q; got %q", want, err.Error())
		}
	}
}

// The scanner reuses its line buffer, so a captured line must be copied —
// otherwise the reason is overwritten by whatever the CLI prints next.
func TestAgenticRunErrorSurvivesBufferReuse(t *testing.T) {
	result := strings.TrimSpace(string(authFailureJSON(t)))
	c := agenticAdapter()
	c.runStream = func(ctx context.Context, bin string, args, env []string, stdin string, onLine func([]byte) bool) ([]byte, error) {
		buf := []byte(result)
		onLine(buf)
		for i := range buf { // what bufio.Scanner does to the slice on the next Scan
			buf[i] = ' '
		}
		return nil, errors.New("exit status 1")
	}
	_, err := c.Run(t.Context(), Request{Operation: "op", Prompt: "p", Tools: []string{"vault_read"}})
	if err == nil || !strings.Contains(err.Error(), authFailureReason) {
		t.Fatalf("err = %v, want the CLI's reason", err)
	}
}
