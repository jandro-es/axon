# AXON guide

How to use AXON, one task at a time. If you have not installed it yet, start
with the [quickstart](QUICKSTART.md) (Mac) or the
[install guide](../INSTALL.md). Unfamiliar word? See the
[glossary](GLOSSARY.md).

## The pages

| If you want to… | Read |
|---|---|
| Save a link, a file, a feed or a recording | [Capturing things](guide/capture.md) |
| Find a note, or get an answer from your notes | [Searching and asking](guide/search-and-ask.md) |
| Accept or dismiss AXON's suggestions, and keep a task list | [Reviewing suggestions and tracking tasks](guide/review-and-tasks.md) |
| See, run, tune or switch off the background jobs | [Automations](guide/automations.md) |
| Define a background job of your own | [Recipes](guide/recipes.md) |
| Control how much of your Claude plan AXON uses | [Budgets](guide/budgets.md) |
| Find your way around the web dashboard | [The dashboard](guide/dashboard.md) |
| Use the Mac menu bar app | [Companion](guide/companion.md) |
| Understand what AXON remembers about you | [Memory](guide/memory.md) |
| Use AXON's tools from Claude Code or Claude Desktop | [Using AXON from Claude](guide/claude-clients.md) |
| Keep work notes separate | [A work profile](guide/work-profile.md) |
| Change settings, switch model providers, move your vault | [Setup and settings](guide/setup-and-settings.md) |
| Keep AXON running in the background, or back it up | [Running in the background, and backups](guide/running-and-backup.md) |
| Fix something that is not working | [Troubleshooting](guide/troubleshooting.md) |

Reference pages, for looking things up: [every command](COMMANDS.md),
[every automation](AUTOMATIONS.md), and [profiles](PROFILES.md).

## How it works

![AXON system architecture](diagrams/architecture.svg)

- **The vault is the source of truth.** Everything lives as plain Markdown on
  disk. AXON's SQLite database is *derived* and disposable — `axon reindex`
  rebuilds it from the vault at any time.
- **One binary.** The daemon, CLI, MCP server and the embedded dashboard are a
  single static Go binary. The only external services are **Claude** (reached
  through Claude Code on your subscription, not an API key) and **Ollama** (local
  embeddings).
- **Two cardinal rules** are enforced in code, not by convention:
  1. Every call to Claude goes through the token manager (estimate → budget →
     run → ledger). Nothing spends tokens off the books.
  2. Every vault write is wikilink-safe: renames rewrite inbound links, edits go
     into `axon:*` managed blocks, and there is **no delete**.
- **Profiles** isolate everything. A `personal` install (Claude Max) and a `work`
  install (Claude Enterprise) are separate, on separate machines, sharing no
  data, secrets or account.

## A typical day

1. **Capture** — drop a thought into `00-Inbox/` or today's daily note, in
   Obsidian, as normal. Paste a link there and AXON saves the page for you.
   See [Capturing things](guide/capture.md).
2. **Search or ask** — find a note, or ask a question answered from your notes.
   See [Searching and asking](guide/search-and-ask.md).
3. **Let the automations run** — with AXON running in the background, the
   scheduler maintains the vault whenever there is new material. Each morning
   the `briefing` automation writes an orientation block into the daily note.
   See [Automations](guide/automations.md).
4. **Review proposals** — suggested links, moves and merges wait on the
   dashboard's **Review** tab until you accept or dismiss them. See
   [Reviewing suggestions and tracking tasks](guide/review-and-tasks.md).
5. **Check the budget** any time with `axon status`, or on the dashboard. See
   [Budgets](guide/budgets.md).

## What AXON guarantees

These are enforced in code and verified by tests — not left to good intentions:

- **No generative call bypasses the token manager** — every model call (Claude
  via `claude -p`, a local Ollama/Apple model, or the optional `api_key`
  direct-API mode) is estimated, budget-checked, executed through one
  chokepoint, and ledgered. No secret is ever sent to the model or written to
  the ledger/events/logs.
- **No unsafe vault mutation** — renames go through `vault_move` (inbound links
  rewritten); edits land in `axon:*` managed blocks via `vault_patch`; new notes
  via `vault_write`; there is **no delete**. The vault filesystem is sandboxed
  against `../` path traversal. Writes are atomic (temp + rename).
- **Fetched content is data, not instructions** — egress is allow-listed,
  redaction runs pre-persist/pre-send, redirects are re-validated, and local-file
  ingestion is refused on the agent path.
- **Local-first** — all state is on local disk; the only network egress is Claude
  (via Claude Code), Ollama, and the ingest domains you allow.
- **The vault is recoverable** — the SQLite database is derived and disposable;
  `axon reindex` rebuilds it entirely from Markdown.
