package automations

import (
	"context"
	"strings"
	"testing"

	"github.com/jandro-es/axon/internal/agent"
	"github.com/jandro-es/axon/internal/tokens"
)

// Compaction hands the model vault_patch together with the text of a long
// note, which may be an ingested web page. The run must be confined to the
// one block it exists to write: axon:summary in the note being compacted.
func TestCompactionScopesItsWriteToTheNoteBeingCompacted(t *testing.T) {
	rc, fake := newRC(t, map[string]string{
		"03-Resources/Knowledge/big page.md": "# Big\n\n" + strings.Repeat("word ", 50),
	})
	mustReindex(t, rc)
	var got agent.Request
	fake.RespondFn = func(r agent.Request) (*agent.Response, error) {
		if len(r.Tools) > 0 {
			got = r
		}
		return &agent.Response{Text: "- bullet summary"}, nil
	}
	if _, err := (Compaction{WordThreshold: 5}).Run(context.Background(), rc); err != nil {
		t.Fatal(err)
	}
	if got.WritePath != "03-Resources/Knowledge/big page.md" || got.WriteMarker != "summary" {
		t.Fatalf("agentic request scope = %q / %q, want the compacted note and its summary block",
			got.WritePath, got.WriteMarker)
	}
}

// A future automation that asks for a write tool without saying what it will
// write must fail its run (and its tests), not quietly get the whole vault.
func TestRunAgenticRequiresAScopeForWriteTools(t *testing.T) {
	rc, fake := newRC(t, nil)
	call := tokens.AgentCall{
		Operation: "automation.test", ModelKey: "synthesis",
		Messages: []tokens.Message{{Role: "user", Content: "p"}},
	}
	_, _, _, err := runAgentic(context.Background(), rc, call, []string{"vault_read", "vault_patch"}, 2)
	if err == nil || !strings.Contains(err.Error(), "write scope") {
		t.Fatalf("err = %v, want a refusal naming the missing write scope", err)
	}
	if fake.CallCount() != 0 {
		t.Error("the model was called despite the refusal")
	}

	// Read-only agentic runs need no scope.
	if _, _, _, err := runAgentic(context.Background(), rc, call, []string{"vault_read", "vault_links"}, 2); err != nil {
		t.Errorf("read-only agentic run refused: %v", err)
	}
}
