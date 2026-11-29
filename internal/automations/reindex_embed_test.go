package automations

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/jandro-es/axon/internal/db"
)

// downEmbedder is an embedding provider whose every request fails, as Ollama
// does when it is stopped or a request outruns its timeout.
type downEmbedder struct{}

func (downEmbedder) Embed(context.Context, []string) ([][]float32, error) {
	return nil, errors.New("ollama embed request: connection refused")
}
func (downEmbedder) Model() string                     { return "down" }
func (downEmbedder) Dim() int                          { return 768 }
func (downEmbedder) Healthcheck(context.Context) error { return errors.New("down") }

// The nightly reindex used to discard the embedding error and report "ok"
// while most of the vault had no vectors. A run that leaves chunks unembedded
// must fail, and say why.
func TestKnowledgeReindexFailsWhenEmbeddingFails(t *testing.T) {
	rc, _ := newRC(t, map[string]string{"01-Projects/a.md": "some project notes\n"})
	rc.Embedder = downEmbedder{}
	ctx := context.Background()

	_, err := (KnowledgeReindex{}).Run(ctx, rc)
	if err == nil {
		t.Fatal("run reported success although no chunk could be embedded")
	}
	if !strings.Contains(err.Error(), "connection refused") {
		t.Errorf("error = %q, want it to carry the provider's cause", err)
	}
	// The notes mirror is still rebuilt: only the embedding step failed.
	var notes int
	if err := rc.DB.QueryRowContext(ctx, "SELECT COUNT(*) FROM notes").Scan(&notes); err != nil {
		t.Fatal(err)
	}
	if notes != 1 {
		t.Errorf("notes indexed = %d, want 1 (reindex itself must still complete)", notes)
	}
}

// The change gate runs before Run. If it only looks at the vault, a backlog of
// unembedded chunks on an unchanged vault is never retried.
func TestKnowledgeReindexRunsWhileChunksAwaitEmbedding(t *testing.T) {
	rc, _ := newRC(t, map[string]string{"01-Projects/a.md": "some project notes\n"})
	ctx := context.Background()
	a := KnowledgeReindex{}
	good := rc.Embedder

	ch, err := a.DetectChange(ctx, rc)
	if err != nil {
		t.Fatal(err)
	}
	rc.LastCursor = ch.Cursor // vault is now "unchanged"

	// A run with the provider down leaves the note's chunks pending.
	rc.Embedder = downEmbedder{}
	if _, err := a.Run(ctx, rc); err == nil {
		t.Fatal("setup: expected the run to fail with the provider down")
	}
	if pending, _ := db.PendingEmbeddings(ctx, rc.DB); pending == 0 {
		t.Fatal("setup: expected pending chunks after a failed embed")
	}

	rc.Embedder = good
	ch2, err := a.DetectChange(ctx, rc)
	if err != nil {
		t.Fatal(err)
	}
	if !ch2.Changed {
		t.Fatalf("gate skipped (%q) although chunks still await embedding", ch2.Reason)
	}
	if !strings.Contains(ch2.Reason, "awaiting embedding") {
		t.Errorf("reason = %q, want it to mention chunks awaiting embedding", ch2.Reason)
	}

	// Once the backlog is embedded, the unchanged vault skips again.
	if _, err := a.Run(ctx, rc); err != nil {
		t.Fatal(err)
	}
	rc.LastCursor = ch2.Cursor
	ch3, err := a.DetectChange(ctx, rc)
	if err != nil {
		t.Fatal(err)
	}
	if ch3.Changed {
		t.Errorf("gate should skip once nothing is pending, got %q", ch3.Reason)
	}
}
