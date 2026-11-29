package core

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/jandro-es/axon/internal/db"
)

// batchEmbedder records the size of every Embed request and fails the calls
// named in failOn (1-based), so tests can assert how ReembedPending batches
// and what it keeps when a batch fails.
type batchEmbedder struct {
	sizes  []int
	failOn map[int]bool
	always bool // every call fails
}

func (e *batchEmbedder) Embed(_ context.Context, texts []string) ([][]float32, error) {
	e.sizes = append(e.sizes, len(texts))
	if e.always || e.failOn[len(e.sizes)] {
		return nil, errors.New("ollama embed: status 400: connection reset by peer")
	}
	out := make([][]float32, len(texts))
	for i := range texts {
		out[i] = []float32{1, 0, 0, 0}
	}
	return out, nil
}
func (e *batchEmbedder) Model() string                     { return "test-embed" }
func (e *batchEmbedder) Dim() int                          { return 4 }
func (e *batchEmbedder) Healthcheck(context.Context) error { return nil }

// seedPendingChunks inserts n chunks with no stored vector.
func seedPendingChunks(t *testing.T, d *sql.DB, n int) {
	t.Helper()
	for i := 0; i < n; i++ {
		if _, err := d.ExecContext(context.Background(),
			`INSERT INTO chunks (note_id, ordinal, text, token_count, content_hash) VALUES (NULL,?,?,1,?)`,
			i, fmt.Sprintf("chunk %d", i), fmt.Sprintf("h%d", i)); err != nil {
			t.Fatal(err)
		}
	}
}

func countVectors(t *testing.T, d *sql.DB) int {
	t.Helper()
	n, err := db.CountVectors(context.Background(), d)
	if err != nil {
		t.Fatal(err)
	}
	return n
}

// One request for the whole backlog is what stalled a real index: Ollama
// rejects an oversized request outright, so it could never succeed. The
// backlog must go out in batch_size pieces.
func TestReembedPendingEmbedsInBatches(t *testing.T) {
	d := migratedDB(t)
	seedPendingChunks(t, d, 70)
	e := &batchEmbedder{}

	res, err := ReembedPending(context.Background(), d, e, 32, false)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := fmt.Sprint(e.sizes), "[32 32 6]"; got != want {
		t.Errorf("request sizes = %s, want %s", got, want)
	}
	if res.Embedded != 70 || res.Total != 70 || res.Failed != 0 {
		t.Errorf("result = %+v, want 70 embedded of 70, 0 failed", res)
	}
	if n := countVectors(t, d); n != 70 {
		t.Errorf("stored vectors = %d, want 70", n)
	}
}

// A failed batch must not discard the batches that succeeded, and must not
// block the ones after it — otherwise one bad batch pins the backlog forever.
func TestReembedPendingKeepsProgressWhenABatchFails(t *testing.T) {
	d := migratedDB(t)
	seedPendingChunks(t, d, 70)
	e := &batchEmbedder{failOn: map[int]bool{2: true}}

	res, err := ReembedPending(context.Background(), d, e, 32, false)
	if err == nil {
		t.Fatal("want an error reporting the failed batch, got nil")
	}
	if !strings.Contains(err.Error(), "32 of 70") || !strings.Contains(err.Error(), "connection reset by peer") {
		t.Errorf("error = %q, want it to say 32 of 70 chunks failed and carry the cause", err)
	}
	if res.Embedded != 38 || res.Failed != 32 {
		t.Errorf("result = %+v, want 38 embedded, 32 failed", res)
	}
	if n := countVectors(t, d); n != 38 {
		t.Errorf("stored vectors = %d, want 38 (batches 1 and 3 kept)", n)
	}

	// The next run only has the failed batch left to do.
	e2 := &batchEmbedder{}
	res2, err := ReembedPending(context.Background(), d, e2, 32, false)
	if err != nil {
		t.Fatal(err)
	}
	if res2.Embedded != 32 || countVectors(t, d) != 70 {
		t.Errorf("second run embedded %d, vectors %d; want 32 and 70", res2.Embedded, countVectors(t, d))
	}
}

// With the provider down every batch fails; give up early rather than issue
// one doomed request per batch.
func TestReembedPendingStopsAfterConsecutiveFailures(t *testing.T) {
	d := migratedDB(t)
	seedPendingChunks(t, d, 100)
	e := &batchEmbedder{always: true}

	res, err := ReembedPending(context.Background(), d, e, 10, false)
	if err == nil {
		t.Fatal("want an error, got nil")
	}
	if len(e.sizes) != 3 {
		t.Errorf("made %d requests, want 3 (stop after 3 consecutive failures)", len(e.sizes))
	}
	if res.Embedded != 0 || res.Failed != 100 {
		t.Errorf("result = %+v, want 0 embedded, 100 failed (all still pending)", res)
	}
}

// Test profiles and hand-built configs leave batch_size at zero; that must
// mean "use the default", not "send everything in one request".
func TestReembedPendingDefaultsBatchSize(t *testing.T) {
	d := migratedDB(t)
	seedPendingChunks(t, d, 40)
	e := &batchEmbedder{}

	if _, err := ReembedPending(context.Background(), d, e, 0, false); err != nil {
		t.Fatal(err)
	}
	if got, want := fmt.Sprint(e.sizes), "[32 8]"; got != want {
		t.Errorf("request sizes = %s, want %s (default batch of 32)", got, want)
	}
}
