package ingestion

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/jandro-es/axon/internal/config"
	"github.com/jandro-es/axon/internal/db"
	"github.com/jandro-es/axon/internal/embeddings"
	"github.com/jandro-es/axon/internal/events"
	"github.com/jandro-es/axon/internal/vault"
)

// KnowledgeDir is where ingested source notes are written (docs/04).
const KnowledgeDir = "03-Resources/Knowledge"

// AttachmentsDir holds source images copied into the vault (archive-never-delete,
// S9), keyed by content hash so re-ingest is a no-op.
const AttachmentsDir = KnowledgeDir + "/attachments"

// reviewQueuePath is the human-approval queue for link suggestions (docs/05 §8).
const reviewQueuePath = ".axon/review-queue.md"

// Pipeline turns external sources into clean, linked, retrievable notes. It
// makes NO Claude call in Phase 2: enrichment is deterministic (Heuristic). The
// Embedder may be nil or unreachable — chunks are still written and lexically
// searchable, with vectors marked pending (docs/05 §6).
type Pipeline struct {
	Vault    *vault.FS
	DB       *sql.DB
	Embedder embeddings.Provider
	Enricher Enricher
	Fetcher  Fetcher
	Policy   config.PolicyConfig
	Bus      *events.Bus
	Profile  string
	// OCR, when non-nil, recovers text from scanned PDFs whose text layer is
	// empty (fallback only). nil means OCR is off (ADR-026).
	OCR OCR
	// Vision, when non-nil, describes images whose OCR text is sparse. nil means
	// vision is off. Local perception primitive (ADR-035): budget-exempt, not
	// chokepoint-routed.
	Vision Vision
	// STT transcribes KindAudio files (FR-213, ADR-042); nil means
	// transcription is off and audio is captured untranscribed.
	STT STT
	// STTMaxMinutes is ingestion.stt.max_minutes; 0 uses the 120 default.
	STTMaxMinutes int
	// Captioner fetches transcripts for KindMedia URLs. nil builds a default
	// yt-dlp fetcher on demand. MediaHosts extends the built-in media host set;
	// CaptionLangs is the yt-dlp --sub-langs selector.
	Captioner    Captioner
	MediaHosts   []string
	CaptionLangs string
}

// IngestOptions tune a single run.
type IngestOptions struct {
	DryRun     bool // do everything except write/embed; report intended note
	ApplyLinks bool // if true, suggestions are applied (default: queued for review)
	// AllowLocalFiles permits reading local files (file://, plain paths). It is
	// true for the user-initiated CLI `ingest`, but FALSE for agent-driven paths
	// (the MCP knowledge_ingest tool), so a prompt-injected agent cannot read
	// arbitrary host files (e.g. ~/.ssh/id_rsa) into the vault and the model.
	AllowLocalFiles bool
	// ForceMedia routes ANY http(s) URL through the caption path (the CLI
	// `--media` flag), covering podcasts/Vimeo without host-sniffing.
	ForceMedia bool
	// NoFollowSymlinks refuses a local input that is a symbolic link. Set by
	// callers that picked the path up themselves (the inbox and watch-folder
	// sweep) rather than being handed it by the user: a link planted in a
	// synced vault must not get its target read into the knowledge base. The
	// CLI leaves it false; a link the user typed is theirs to follow.
	//
	// Text, PDF and image inputs are read through one no-follow open. An
	// audio input has to be opened by name by an external transcriber, so it
	// is first copied, through a no-follow open, to a private file, and the
	// transcriber, the hash and the archive all work from that copy. The
	// listed path is opened exactly once either way.
	NoFollowSymlinks bool
}

// IngestResult summarises a run for the CLI/MCP and the event stream.
type IngestResult struct {
	Status        string   `json:"status"` // ok | skipped | redacted | dry-run | failed
	Input         string   `json:"input"`
	NotePath      string   `json:"note_path,omitempty"`
	Title         string   `json:"title,omitempty"`
	Chunks        int      `json:"chunks"`
	Embedded      int      `json:"embedded"`
	Redacted      bool     `json:"redacted"`
	SkippedReason string   `json:"skipped_reason,omitempty"`
	Suggestions   []string `json:"suggestions,omitempty"`

	// Enrichment accounting: how the metadata was produced and what it cost.
	// EnrichKind is "heuristic" (no model call, zero tokens) or "claude".
	EnrichKind   string `json:"enrich_kind,omitempty"`
	EnrichModel  string `json:"enrich_model,omitempty"`
	InputTokens  int    `json:"input_tokens"`
	OutputTokens int    `json:"output_tokens"`
	Tokens       int    `json:"tokens"` // input + output for enrichment
}

// Ingest runs the full pipeline for one input. Errors are returned and also
// reflected as Status="failed"; a denied domain fails before any fetch.
func (p *Pipeline) Ingest(ctx context.Context, arg string, opts IngestOptions) (IngestResult, error) {
	in := ClassifyInput(arg, p.MediaHosts, opts.ForceMedia)
	res := IngestResult{Input: arg, Status: "failed"}

	// Stage 1 — policy. URLs are gated by the egress allowlist; local files are
	// refused unless the caller explicitly allowed them (CLI only, never the
	// agent-driven MCP path) — an SSRF/local-file-read guard (NFR-05).
	switch in.Kind {
	case KindURL, KindMedia:
		if err := CheckIngestPolicy(p.Policy, in.Host); err != nil {
			return res, err
		}
	case KindFile, KindPDF, KindImage, KindAudio:
		if !opts.AllowLocalFiles {
			return res, fmt.Errorf("local-file ingestion of %q is not permitted on this path (agent-driven ingestion is URL-only)", arg)
		}
		if opts.NoFollowSymlinks {
			if li, lerr := os.Lstat(in.Path); lerr == nil && li.Mode()&os.ModeSymlink != 0 {
				return res, fmt.Errorf("%q %w", filepath.Base(in.Path), ErrSymlink)
			}
			if in.Kind == KindAudio {
				private, cleanup, cerr := privateCopy(in.Path)
				if cerr != nil {
					return res, cerr
				}
				defer cleanup()
				in.private = private
			}
		}
	}

	// Stage 2 — fetch / read.
	doc, err := p.read(ctx, in, opts.NoFollowSymlinks)
	if err != nil {
		if in.Kind == KindMedia && errors.Is(err, ErrNoCaptions) {
			return p.writeCapturedNote(in, "no captions available", "media")
		}
		// Audio that cannot be transcribed is archived and recorded, never a
		// failure: a recorded failure per dropped file would make capture and
		// watch-folders noisy for everyone who has not configured STT.
		if in.Kind == KindAudio {
			switch {
			case errors.Is(err, ErrNoSTT):
				return p.writeCapturedNote(in, "no transcription provider configured — set ingestion.stt.mode", "audio")
			case errors.Is(err, ErrTooLong), errors.Is(err, ErrTooLarge):
				return p.writeCapturedNote(in, err.Error(), "audio")
			}
		}
		return res, err
	}

	// Stage 3+4 — extract main content and clean to Markdown.
	ex, err := p.extract(ctx, in, doc)
	if err != nil {
		return res, err
	}
	if strings.TrimSpace(ex.Markdown) == "" && in.Kind != KindImage {
		return res, fmt.Errorf("ingest %q: empty extraction (nothing readable)", arg)
	}

	// Stage 5 — redact before anything is persisted or could reach a model.
	redactor, err := NewRedactor(p.Policy.RedactionRules)
	if err != nil {
		return res, err
	}
	cleaned, redacted := redactor.Redact(ex.Markdown)
	// Redact provenance fields too — a secret in an HTML <title>/byline would
	// otherwise reach the model (enrich prompt), the note frontmatter, the note
	// path slug, and the event stream unredacted.
	var rm bool
	ex.Title, rm = redactor.Redact(ex.Title)
	redacted = redacted || rm
	ex.Author, rm = redactor.Redact(ex.Author)
	redacted = redacted || rm
	ex.Date, rm = redactor.Redact(ex.Date)
	redacted = redacted || rm
	res.Redacted = redacted

	// Stage 6 — hash + idempotency. For images the image bytes ARE the content
	// (so two textless images never collide on an empty-text hash, and the
	// attachment filename is stable across re-ingests).
	hash := config.ContentHash(cleaned)
	if in.Kind == KindImage {
		hash = config.ContentHash(string(doc.Body))
	}
	existing, err := db.GetSourceByURL(ctx, p.DB, in.URL)
	if err != nil {
		return res, err
	}
	if existing != nil && existing.ContentHash == hash {
		res.Status = "skipped"
		res.SkippedReason = "unchanged content (hash match)"
		p.emit(events.LevelInfo, "ingest.skip", fmt.Sprintf("skipped %s — unchanged", arg), res)
		return res, nil // NO enrich, NO embed, NO model call (FR-24/FR-31)
	}

	// Stage 7 — enrich (deterministic; grounded by a hybrid search of existing notes).
	related := p.relatedNotes(ctx, ex.Title+"\n"+cleaned)
	enr, err := p.Enricher.Enrich(ctx, EnrichInput{Title: ex.Title, Markdown: cleaned, Related: related})
	if err != nil {
		return res, err
	}
	if enr.Title == "" {
		enr.Title = "Untitled source"
	}
	res.Title = enr.Title
	res.Suggestions = enr.SuggestedLinks
	res.EnrichKind = enr.Kind
	res.EnrichModel = enr.Model
	res.InputTokens = enr.InputTokens
	res.OutputTokens = enr.OutputTokens
	res.Tokens = enr.InputTokens + enr.OutputTokens

	// Resolve the destination note path (stable across re-ingests).
	notePath, err := p.notePathFor(ctx, existing, enr.Title)
	if err != nil {
		return res, err
	}
	res.NotePath = notePath

	chunks := DefaultChunks(cleaned)
	res.Chunks = len(chunks)

	if opts.DryRun {
		res.Status = "dry-run"
		return res, nil
	}

	// Stage 8 — write the note (managed blocks; never clobbers human prose).
	if err := p.writeNote(ctx, notePath, enr, cleaned, ex, in, hash, doc.Body); err != nil {
		return res, err
	}

	// Stages 9–11 — persist note row, source, chunks, embed, index.
	embedded, status, err := p.persist(ctx, notePath, in, enr, cleaned, hash, chunks, redacted)
	if err != nil {
		return res, err
	}
	res.Embedded = embedded
	res.Status = status

	// Suggested links go to the review queue (human approves) unless applied.
	if len(enr.SuggestedLinks) > 0 && !opts.ApplyLinks {
		if err := p.appendReviewQueue(notePath, enr.SuggestedLinks); err != nil {
			p.emit(events.LevelWarn, "ingest.review_queue.fail",
				fmt.Sprintf("could not write link suggestions to the review queue: %v", err), nil)
		}
	}

	p.emit(events.LevelInfo, "ingest.done",
		fmt.Sprintf("ingested %s -> %s (%d chunks, %d embedded)", arg, notePath, res.Chunks, embedded), res)
	return res, nil
}

func (p *Pipeline) read(ctx context.Context, in Input, noFollow bool) (*Document, error) {
	switch in.Kind {
	case KindURL:
		return p.Fetcher.Fetch(ctx, in.URL)
	case KindMedia:
		c := p.Captioner
		if c == nil {
			c = newCaptionFetcher(p.CaptionLangs)
		}
		transcript, title, err := c.Fetch(ctx, in.URL)
		if err != nil {
			return nil, err // may be ErrNoCaptions
		}
		return &Document{URL: in.URL, Body: []byte(transcript), Title: title, FetchedAt: time.Now().UTC()}, nil
	case KindAudio:
		if p.STT == nil {
			return nil, ErrNoSTT
		}
		st, serr := os.Stat(in.openPath())
		if serr != nil {
			return nil, fmt.Errorf("read audio %q: %w", in.Path, serr)
		}
		if st.Size() > sttMaxBytes {
			return nil, fmt.Errorf("%w: %d MB exceeds %d MB", ErrTooLarge, st.Size()>>20, int64(sttMaxBytes)>>20)
		}
		// Probe BEFORE transcribing: reading the duration off a finished
		// transcript would mean the CPU was already spent, which is what the
		// cap exists to prevent. (0, nil) means "unknown, proceed".
		if d, perr := p.STT.Probe(ctx, in.openPath()); perr == nil && d > 0 {
			if limit := time.Duration(p.sttMaxMinutes()) * time.Minute; d > limit {
				return nil, fmt.Errorf("%w: %s exceeds %s", ErrTooLong, d.Round(time.Second), limit)
			}
		}
		tr, terr := p.STT.Transcribe(ctx, in.openPath())
		if terr != nil {
			return nil, fmt.Errorf("transcribe %q: %w", filepath.Base(in.Path), terr)
		}
		// The TRANSCRIPT is the document. Audio bytes go only to the archive.
		return &Document{URL: "file://" + in.Path, Body: []byte(tr.Text), FetchedAt: time.Now().UTC()}, nil
	case KindFile, KindPDF, KindImage:
		// All are local files; PDFs and images are parsed in the extract stage.
		if noFollow {
			return ReadFileNoFollow(in.Path)
		}
		return ReadFile(in.Path)
	default:
		return nil, fmt.Errorf("unsupported input kind %q", in.Kind)
	}
}

func (p *Pipeline) extract(ctx context.Context, in Input, doc *Document) (Extracted, error) {
	switch in.Kind {
	case KindURL:
		return ExtractHTML(doc.Body, in.URL)
	case KindPDF:
		ex, err := ExtractPDF(doc.Body, in.Path)
		if err != nil {
			return ex, err
		}
		return ocrFallback(ctx, ex, doc.Body, p.OCR)
	case KindImage:
		ex, err := extractImage(ctx, doc.Body, mimeForImage(in.Path), p.OCR, p.Vision)
		if err != nil {
			return ex, err
		}
		if ex.Title == "" {
			base := filepath.Base(in.Path)
			ex.Title = strings.TrimSuffix(base, filepath.Ext(base))
		}
		return ex, nil
	case KindMedia:
		return Extracted{Title: doc.Title, Markdown: normalizeMarkdown(string(doc.Body))}, nil
	default:
		return ExtractFile(doc.Body, in.Path), nil
	}
}

// relatedNotes runs a best-effort hybrid search to ground link suggestions in
// existing notes. Embedding the query is best-effort; if it fails, the search
// degrades to lexical-only.
func (p *Pipeline) relatedNotes(ctx context.Context, query string) []string {
	var qv []float32
	if p.Embedder != nil {
		probe := query
		if len(probe) > 2000 {
			probe = probe[:2000]
		}
		if vecs, err := p.Embedder.Embed(ctx, []string{probe}); err == nil && len(vecs) == 1 {
			qv = vecs[0]
		}
	}
	hits, err := db.HybridSearch(ctx, p.DB, db.SearchOpts{Query: query, QueryVector: qv, TopK: 5})
	if err != nil {
		return nil
	}
	seen := map[string]bool{}
	var paths []string
	for _, h := range hits {
		if h.Path == "" || seen[h.Path] {
			continue
		}
		seen[h.Path] = true
		paths = append(paths, h.Path)
	}
	return paths
}

// notePathFor returns the destination path: the existing note for a re-ingest,
// or a fresh unique slug under the Knowledge dir.
func (p *Pipeline) notePathFor(ctx context.Context, existing *db.SourceRow, title string) (string, error) {
	if existing != nil && existing.NoteID != nil {
		if path, err := db.GetNotePathByID(ctx, p.DB, *existing.NoteID); err == nil && path != "" {
			return path, nil
		}
	}
	base := slugify(title)
	if base == "" {
		base = "source"
	}
	candidate := KnowledgeDir + "/" + base + ".md"
	for i := 2; p.Vault.Exists(candidate); i++ {
		candidate = fmt.Sprintf("%s/%s-%d.md", KnowledgeDir, base, i)
	}
	return candidate, nil
}

// writeNote creates the source note, or updates only its managed blocks on
// re-ingest, preserving frontmatter and any human prose (cardinal rule 2).
func (p *Pipeline) writeNote(ctx context.Context, path string, enr Enrichment, cleaned string, ex Extracted, in Input, hash string, img []byte) error {
	if p.Vault.Exists(path) {
		if err := p.Vault.Patch(ctx, path, "summary", enr.Summary); err != nil {
			return err
		}
		return p.Vault.Patch(ctx, path, "source", cleaned)
	}
	// Archive the source image (copy, never move) so the vault is self-contained.
	// Archive the source audio by STREAMING — never as a string, which would
	// hold the whole recording in memory (ADR-042).
	if in.Kind == KindAudio {
		// Keyed on the AUDIO's bytes, not the note hash — which for audio is
		// the transcript's. Matches the image intent above ("stable across
		// re-ingests"): swapping whisper models changes the transcript, and
		// that must not re-archive the same recording under a new name.
		ab, rerr := os.ReadFile(in.openPath())
		if rerr != nil {
			return fmt.Errorf("archive audio %q: %w", filepath.Base(in.Path), rerr)
		}
		if err := p.Vault.CopyFile(attachmentPath(config.ContentHash(string(ab)), in.Path), in.openPath()); err != nil {
			return err
		}
	}
	if in.Kind == KindImage && len(img) > 0 {
		if _, err := p.Vault.Create(attachmentPath(hash, in.Path), string(img)); err != nil {
			return err
		}
	}
	content := buildSourceNote(enr, cleaned, ex, in, hash)
	if _, err := p.Vault.Create(path, content); err != nil {
		return err
	}
	return nil
}

// persist writes the note row, source row, chunks (+FTS) and best-effort
// vectors, returning the number embedded and the source status.
func (p *Pipeline) persist(ctx context.Context, notePath string, in Input, enr Enrichment, cleaned, hash string, chunks []Chunk, redacted bool) (int, string, error) {
	now := time.Now().UTC().Format(time.RFC3339)
	status := "ok"
	if redacted {
		status = "redacted"
	}

	tx, err := p.DB.BeginTx(ctx, nil)
	if err != nil {
		return 0, "failed", err
	}
	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback()
		}
	}()

	// The notes row records the hash of the NOTE BODY as written — the same
	// convention reindex uses — so a routine reindex does not mistake every
	// ingested note for "changed" and churn its chunks. The source row below
	// keeps the cleaned-content hash for re-ingest change detection.
	bodyHash := hash
	if n, rerr := p.Vault.Read(ctx, notePath); rerr == nil {
		bodyHash = config.ContentHash(n.Body)
	}
	noteID, err := db.UpsertNote(ctx, tx, db.NoteRow{
		Path: notePath, Title: enr.Title, Type: "source", Tags: enr.Tags,
		ContentHash: bodyHash, WordCount: len(strings.Fields(cleaned)),
		Created: now, Updated: now, LastIndexed: now,
	})
	if err != nil {
		return 0, "failed", err
	}
	sourceID, err := db.UpsertSource(ctx, tx, db.SourceRow{
		NoteID: &noteID, URL: in.URL, Kind: string(in.Kind),
		FetchedAt: now, ContentHash: hash, Status: status,
	})
	if err != nil {
		return 0, "failed", err
	}
	if err := db.DeleteChunksForSource(ctx, tx, sourceID); err != nil {
		return 0, "failed", err
	}

	chunkIDs := make([]int64, len(chunks))
	for i, c := range chunks {
		id, err := db.InsertChunk(ctx, tx, db.ChunkRow{
			NoteID: &noteID, SourceID: &sourceID, Ordinal: c.Ordinal,
			Text: c.Text, TokenCount: c.TokenCount, ContentHash: c.ContentHash,
		})
		if err != nil {
			return 0, "failed", err
		}
		if err := db.InsertChunkFTS(ctx, tx, id, c.Text); err != nil {
			return 0, "failed", err
		}
		chunkIDs[i] = id
	}
	if err := tx.Commit(); err != nil {
		return 0, "failed", err
	}
	committed = true

	// Embedding is best-effort and happens outside the write transaction; a
	// failure leaves chunks lexically searchable with vectors pending.
	embedded := p.embedChunks(ctx, chunkIDs, chunks)
	return embedded, status, nil
}

// embedChunks embeds chunk texts and stores vectors; returns how many were
// embedded. Any failure is non-fatal (vectors remain pending for re-embed).
func (p *Pipeline) embedChunks(ctx context.Context, ids []int64, chunks []Chunk) int {
	if p.Embedder == nil || len(chunks) == 0 {
		if p.Embedder == nil {
			p.emit(events.LevelWarn, "ingest.embed.skip", "no embedder configured; vectors pending", nil)
		}
		return 0
	}
	texts := make([]string, len(chunks))
	for i, c := range chunks {
		texts[i] = c.Text
	}
	vecs, err := p.Embedder.Embed(ctx, texts)
	if err != nil {
		p.emit(events.LevelWarn, "ingest.embed.fail",
			fmt.Sprintf("embedding failed (%v); vectors pending, lexical search still works", err), nil)
		return 0
	}
	model := p.Embedder.Model()
	embedded := 0
	for i, v := range vecs {
		if i >= len(ids) {
			break
		}
		if err := db.UpsertChunkVector(ctx, p.DB, ids[i], model, v); err != nil {
			p.emit(events.LevelWarn, "ingest.embed.fail", fmt.Sprintf("store vector: %v", err), nil)
			continue
		}
		embedded++
	}
	return embedded
}

func (p *Pipeline) appendReviewQueue(notePath string, suggestions []string) error {
	var b strings.Builder
	stamp := time.Now().UTC().Format("2006-01-02 15:04")
	fmt.Fprintf(&b, "\n## Link suggestions for [[%s]] (%s)\n", vault.RelNoExt(notePath), stamp)
	for _, s := range suggestions {
		fmt.Fprintf(&b, "- [ ] link to [[%s]]\n", vault.RelNoExt(s))
	}
	return p.Vault.Append(reviewQueuePath, b.String())
}

func (p *Pipeline) emit(level events.Level, kind, msg string, res any) {
	if p.Bus == nil {
		return
	}
	data := map[string]any{"profile": p.Profile}
	if res != nil {
		data["result"] = res
	}
	p.Bus.Publish(events.Event{Level: level, Kind: kind, Message: msg, Data: data})
}

// buildSourceNote renders a fresh source note: frontmatter + an axon:summary
// managed block + a human Notes area + an axon:source managed block holding the
// cleaned full text. Frontmatter order is fixed and deterministic.
func buildSourceNote(enr Enrichment, cleaned string, ex Extracted, in Input, hash string) string {
	now := time.Now().UTC().Format("2006-01-02")
	var b strings.Builder
	b.WriteString("---\n")
	fmt.Fprintf(&b, "title: %s\n", yamlString(enr.Title))
	b.WriteString("type: source\n")
	fmt.Fprintf(&b, "created: %s\n", now)
	fmt.Fprintf(&b, "updated: %s\n", now)
	b.WriteString("tags: " + yamlList(enr.Tags) + "\n")
	b.WriteString("aliases: []\n")
	fmt.Fprintf(&b, "source_url: %s\n", yamlString(sourceURL(in)))
	fmt.Fprintf(&b, "source_author: %s\n", yamlString(ex.Author))
	fmt.Fprintf(&b, "source_date: %s\n", yamlString(ex.Date))
	b.WriteString("ingested_by: axon\n")
	fmt.Fprintf(&b, "content_hash: %s\n", yamlString(hash))
	b.WriteString("axon_managed: true\n")
	b.WriteString("---\n")
	b.WriteString("<!-- axon:summary:start -->\n")
	if enr.Summary != "" {
		b.WriteString(enr.Summary + "\n")
	}
	b.WriteString("<!-- axon:summary:end -->\n\n")
	b.WriteString("## Notes\n\n")
	b.WriteString("<!-- axon:source:start -->\n")
	if in.Kind == KindImage {
		b.WriteString("![[attachments/" + hash + filepathExt(in.Path) + "]]\n\n")
	}
	b.WriteString(cleaned)
	if !strings.HasSuffix(cleaned, "\n") {
		b.WriteString("\n")
	}
	b.WriteString("<!-- axon:source:end -->\n")
	return b.String()
}

// writeCapturedNote records a caption-less (or yt-dlp-absent) media URL as a
// flagged 00-Inbox capture — zero model calls, never a failure. The flagged
// note is the hook for a future STT pass.
// reason is recorded in the note and the result; prefix names the note file
// ("media" for a caption-less URL, "audio" for an untranscribable recording).
func (p *Pipeline) writeCapturedNote(in Input, reason, prefix string) (IngestResult, error) {
	res := IngestResult{Input: in.Raw, Status: "captured", SkippedReason: reason}
	stamp := time.Now().UTC().Format("20060102-150405")
	notePath := fmt.Sprintf("00-Inbox/%s-%s.md", prefix, stamp)
	for i := 2; p.Vault.Exists(notePath); i++ {
		notePath = fmt.Sprintf("00-Inbox/%s-%s-%d.md", prefix, stamp, i)
	}
	if _, err := p.Vault.Create(notePath, buildCapturedNote(in, reason)); err != nil {
		return res, err
	}
	// A captured local file is archived too, so the recording is never lost
	// just because it could not be transcribed (ADR-042, archive-never-delete).
	if in.Path != "" {
		if b, rerr := os.ReadFile(in.openPath()); rerr == nil {
			// config.ContentHash, the same function the transcribed path uses,
			// so one recording archives to ONE filename whichever route ran.
			_ = p.Vault.CopyFile(attachmentPath(config.ContentHash(string(b)), in.Path), in.openPath())
		}
	}
	res.NotePath = notePath
	p.emit(events.LevelInfo, "ingest.done",
		fmt.Sprintf("captured %s -> %s (%s)", in.Raw, notePath, reason), res)
	return res, nil
}

// buildCapturedNote renders the flagged capture note.
func buildCapturedNote(in Input, reason string) string {
	now := time.Now().UTC().Format("2006-01-02")
	// The tag names what is missing, so a "needs-captions" Dataview query keeps
	// working while audio gets its own bucket.
	tag := "needs-captions"
	if in.Kind == KindAudio {
		tag = "needs-transcript"
	}
	var b strings.Builder
	b.WriteString("---\n")
	b.WriteString("type: capture\n")
	b.WriteString("status: captured\n")
	fmt.Fprintf(&b, "created: %s\n", now)
	fmt.Fprintf(&b, "source_url: %s\n", yamlString(in.URL))
	fmt.Fprintf(&b, "tags: [%s]\n", yamlString(tag))
	b.WriteString("ingested_by: axon\n")
	b.WriteString("---\n")
	fmt.Fprintf(&b, "#%s\n\n", tag)
	fmt.Fprintf(&b, "⚠ %s\n\n", reason)
	fmt.Fprintf(&b, "%s\n", in.URL)
	return b.String()
}

// sourceURL returns the human-facing source reference for the frontmatter.
func sourceURL(in Input) string {
	if in.Kind == KindURL {
		return in.URL
	}
	return in.Raw
}

// attachmentPath is the vault-relative path an ingested image is archived to,
// keyed by content hash so identical bytes land on one file.
func attachmentPath(hash, srcPath string) string {
	return AttachmentsDir + "/" + hash + filepathExt(srcPath)
}

var slugRe = regexp.MustCompile(`[^a-z0-9]+`)

// slugify produces a filesystem- and link-friendly slug from a title.
func slugify(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	s = slugRe.ReplaceAllString(s, "-")
	s = strings.Trim(s, "-")
	if len(s) > 80 {
		s = strings.Trim(s[:80], "-")
	}
	return s
}

// yamlString quotes a scalar for safe YAML frontmatter.
func yamlString(s string) string {
	if s == "" {
		return `""`
	}
	return `"` + strings.ReplaceAll(s, `"`, `\"`) + `"`
}

// yamlList renders a string slice as a YAML flow sequence.
func yamlList(items []string) string {
	if len(items) == 0 {
		return "[]"
	}
	quoted := make([]string, len(items))
	for i, it := range items {
		quoted[i] = yamlString(it)
	}
	return "[" + strings.Join(quoted, ", ") + "]"
}

// sttMaxMinutes is the configured duration cap, defaulting to 120.
func (p *Pipeline) sttMaxMinutes() int {
	if p.STTMaxMinutes <= 0 {
		return 120
	}
	return p.STTMaxMinutes
}
