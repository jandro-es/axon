# Searching and asking

Two ways to get something back out of your vault: search for notes, or ask a
question and get an answer built from them.

## Search

Search looks across everything, by the words you typed and by meaning:

```bash
axon search "reciprocal rank fusion"
axon search "vector databases" --top-k 5 --json
```

On the dashboard, press `⌘K` to search from anywhere. The **Related** tab
shows the notes most similar to one you pick; it uses no Claude tokens. See
[the dashboard](dashboard.md).

## Ask your vault

`axon ask` answers a question **from your notes only** — grounded or silent:

```bash
axon ask "what did we decide about vector index sizing?"
axon ask "summarise what I know about RRF" --json
```

Retrieval builds a bounded context (`retrieval.top_k` / `max_context_tokens`);
when nothing relevant is retrieved AXON refuses **without spending a token**.
Otherwise one synthesis-tier call answers with `[[wikilink]]` citations, and a
code-enforced contract guarantees every citation resolves to a note the
retrieval actually returned — an unverifiable answer is reported as a refusal
(with the retrieved sources listed so you can read them yourself). `NOT_FOUND`
means your notes genuinely don't answer it. Over-budget asks follow the
standard downgrade ladder (a cheaper tier still answers); every run is
ledgered under operation `ask`.

`axon ingest <url|path>` runs the pipeline: **policy check → fetch/read →
extract main content → clean to Markdown → redact → hash (idempotency) →
summarise → write a linked note in `03-Resources/Knowledge/` → chunk → embed →
index**.

![AXON knowledge ingestion pipeline](../diagrams/ingestion-pipeline.svg)

```bash
axon ingest https://example.com/article          # a URL
axon ingest ./notes/meeting.md                    # a local Markdown/text file (CLI only)
axon ingest ./papers/report.pdf                   # a local PDF (text extracted) (CLI only)
axon ingest https://example.com/article --dry-run # show the intended note + token estimate, write nothing
```

- **Idempotent:** re-ingesting unchanged content is a no-op ("skipped").
- **Redaction:** any text matching the profile's `redaction_rules` is scrubbed
  **before** it is persisted or could reach the model — including the title.
- **Suggested links** are written to `.axon/review-queue.md` for you to approve.
- **Egress is policed:** only `ingest_domains_allow` hosts are fetched (the work
  profile is deny-by-default); redirects are re-validated each hop.
- Ingestion of **local files** is allowed from the CLI (you typed it) but refused
  on the agent-driven MCP path, so a prompt-injected agent can't read your
  `~/.ssh` into the vault.
- **Transient failures retry** (429/5xx, network blips — twice with backoff);
  a 401/403 or a page that turns out to be a **login screen fails loudly** with
  a hint instead of writing a junk note.

[← Back to the guide](../GUIDE.md)
