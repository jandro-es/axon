package agent

import (
	"encoding/json"
	"slices"
	"testing"
)

func mcpArgs(t *testing.T, raw string) []string {
	t.Helper()
	var cfg struct {
		MCPServers map[string]struct {
			Args []string `json:"args"`
		} `json:"mcpServers"`
	}
	if err := json.Unmarshal([]byte(raw), &cfg); err != nil {
		t.Fatalf("mcp config not valid JSON: %v\n%s", err, raw)
	}
	return cfg.MCPServers["axon"].Args
}

// The scope has to reach the subprocess MCP server, because that server — not
// the prompt — is what refuses an out-of-scope write.
func TestBuildMCPConfigCarriesTheWriteScope(t *testing.T) {
	c := &ClaudeCode{mcpCommand: "axon", mcpArgs: []string{"mcp"}}
	raw, err := c.buildMCPConfig(Request{
		Tools:     []string{"vault_read", "vault_patch"},
		WritePath: "03-Resources/Knowledge/big page.md", WriteMarker: "summary",
	})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"mcp", "--tools", "vault_read,vault_patch",
		"--write-path=03-Resources/Knowledge/big page.md", "--write-marker=summary"}
	if got := mcpArgs(t, raw); !slices.Equal(got, want) {
		t.Fatalf("args = %q, want %q", got, want)
	}
}

// A note whose name begins with a dash must not be read as a flag by the
// subprocess: the value travels inside the same argument as its flag.
func TestBuildMCPConfigScopePathCannotBecomeAFlag(t *testing.T) {
	c := &ClaudeCode{mcpCommand: "axon", mcpArgs: []string{"mcp"}}
	raw, err := c.buildMCPConfig(Request{Tools: []string{"vault_patch"}, WritePath: "--dry-run", WriteMarker: "summary"})
	if err != nil {
		t.Fatal(err)
	}
	if got := mcpArgs(t, raw); slices.Contains(got, "--dry-run") {
		t.Fatalf("a path of \"--dry-run\" became its own argument: %q", got)
	}
}

func TestBuildMCPConfigWithoutScopeAddsNoScopeFlags(t *testing.T) {
	c := &ClaudeCode{mcpCommand: "axon", mcpArgs: []string{"mcp"}}
	raw, err := c.buildMCPConfig(Request{Tools: []string{"vault_search"}})
	if err != nil {
		t.Fatal(err)
	}
	if got, want := mcpArgs(t, raw), []string{"mcp", "--tools", "vault_search"}; !slices.Equal(got, want) {
		t.Fatalf("args = %q, want %q", got, want)
	}
}
