package core

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/jandro-es/axon/internal/db"
	"github.com/jandro-es/axon/internal/embeddings"
)

// ReembedResult reports how many chunks were embedded.
type ReembedResult struct {
	Embedded int
	Total    int
	Failed   int
}

// defaultEmbedBatch is used when the caller passes no batch size (hand-built
// profiles; config validation requires embeddings.batch_size >= 1).
const defaultEmbedBatch = 32

// maxConsecutiveEmbedFailures stops a run once this many batches in a row have
// failed: the provider is down, so further requests would only fail the same way.
const maxConsecutiveEmbedFailures = 3

// ReembedPending embeds chunks that have no stored vector (or all chunks when
// forceAll is set, e.g. after an embedding-model change). It is the worker
// behind `reindex --embeddings` and recovers vectors that were left pending when
// Ollama was unavailable during ingest. Embeddings are local and free (no Claude
// cost), so this respects the cardinal token rule trivially.
//
// Chunks go to the provider batchSize at a time and each batch's vectors are
// stored before the next request. Sending the whole backlog in one request is
// what stalled a real index: Ollama answers an oversized /api/embed request
// (observed at 3,634 inputs, 8.3 MB) with HTTP 400 — its runner connection
// resets — so past some backlog size the request could never succeed, and
// nothing was kept. A failed batch is skipped, not fatal, so
// one bad batch cannot pin the chunks behind it; the returned error reports how
// many chunks are still pending and the first cause, and the result still
// carries what was embedded.
func ReembedPending(ctx context.Context, sqlDB *sql.DB, embedder embeddings.Provider, batchSize int, forceAll bool) (ReembedResult, error) {
	var res ReembedResult
	if embedder == nil {
		return res, fmt.Errorf("re-embed requires an embedding provider")
	}
	if batchSize <= 0 {
		batchSize = defaultEmbedBatch
	}
	pending, err := db.ListPendingChunks(ctx, sqlDB, forceAll)
	if err != nil {
		return res, err
	}
	res.Total = len(pending)

	model := embedder.Model()
	var firstErr error
	consecutive := 0
	for start := 0; start < len(pending); start += batchSize {
		batch := pending[start:min(start+batchSize, len(pending))]
		if err := embedBatch(ctx, sqlDB, embedder, model, batch); err != nil {
			if firstErr == nil {
				firstErr = err
			}
			consecutive++
			if consecutive >= maxConsecutiveEmbedFailures || ctx.Err() != nil {
				break
			}
			continue
		}
		consecutive = 0
		res.Embedded += len(batch)
	}
	res.Failed = res.Total - res.Embedded
	if firstErr != nil {
		return res, fmt.Errorf("embed pending chunks: %d of %d not embedded: %w", res.Failed, res.Total, firstErr)
	}
	return res, nil
}

// embedBatch embeds one batch and stores its vectors.
func embedBatch(ctx context.Context, sqlDB *sql.DB, embedder embeddings.Provider, model string, batch []db.PendingChunk) error {
	texts := make([]string, len(batch))
	for i, c := range batch {
		texts[i] = c.Text
	}
	vecs, err := embedder.Embed(ctx, texts)
	if err != nil {
		return err
	}
	if len(vecs) != len(batch) {
		return fmt.Errorf("provider returned %d vectors for %d chunks", len(vecs), len(batch))
	}
	for i, c := range batch {
		if err := db.UpsertChunkVector(ctx, sqlDB, c.ID, model, vecs[i]); err != nil {
			return err
		}
	}
	return nil
}

// EmbedPendingMemoryFacts fills embeddings for memory_facts rows that have none,
// best-effort (ADR-028): a nil embedder or an unreachable Ollama leaves them
// NULL — the interval/injection paths do not need them, and the next reindex
// with Ollama up backfills. Embeddings are local and free, so this respects the
// token rule trivially. Returns how many facts were embedded.
func EmbedPendingMemoryFacts(ctx context.Context, sqlDB *sql.DB, embedder embeddings.Provider) (int, error) {
	if embedder == nil {
		return 0, nil
	}
	pending, err := db.MemoryFactsMissingEmbedding(ctx, sqlDB)
	if err != nil || len(pending) == 0 {
		return 0, err
	}
	texts := make([]string, len(pending))
	for i, f := range pending {
		texts[i] = f.Text
	}
	vecs, err := embedder.Embed(ctx, texts)
	if err != nil {
		return 0, nil // best-effort: Ollama down; leave embeddings NULL
	}
	n := 0
	for i, f := range pending {
		if i >= len(vecs) {
			break
		}
		if err := db.SetMemoryFactEmbedding(ctx, sqlDB, f.ID, vecs[i]); err != nil {
			return n, err
		}
		n++
	}
	return n, nil
}
