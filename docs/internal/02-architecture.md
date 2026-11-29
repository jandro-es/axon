# 02 — Architecture

## 1. System at a glance

```mermaid
flowchart TB
    subgraph Human["Human"]
        OBS["Obsidian (editor + native graph)"]
        DASH["Dashboard (browser)"]
        CC["Claude Code (interactive, in vault)"]
    end

    subgraph Vault["Vault (source of truth — Markdown on disk)"]
        PARA["00-Inbox / 01-Projects / 02-Areas / 03-Resources / 04-Archive"]
        DAILY["Daily/ + MOCs/ + Templates/"]
        AXDIR[".axon/ (logs, exports, snapshots, dashboards)"]
        CLDIR[".claude/ (CLAUDE.md, skills/, agents/, hooks, .mcp.json)"]
    end

    subgraph Daemon["axon daemon (Go — single static binary)"]
        SCHED["Scheduler (robfig/cron)"]
        AUTO["Automation runners"]
        INGEST["Knowledge ingestion pipeline"]
        TOKENS["Context & token manager"]
        MCP["AXON MCP server"]
        API["Dashboard API + SSE"]
        DB[("SQLite + FTS5 + vectors (ADR-010)\n(one file per profile)")]
    end

    subgraph External["External"]
        CLAUDE["Claude Code (claude -p + interactive)\n— subscription / enterprise login —\n(optional: Claude API in api_key mode)"]
        OLLAMA["Ollama (local embeddings)"]
        WEB["URLs / articles / PDFs"]
    end

    OBS <--> Vault
    CC <--> MCP
    CC <-->|hooks/skills/CLAUDE.md| CLDIR
    DASH <--> API
    SCHED --> AUTO
    AUTO -->|claude -p headless| CLAUDE
    AUTO --> Vault
    AUTO --> DB
    INGEST --> WEB
    INGEST --> OLLAMA
    INGEST --> Vault
    INGEST --> DB
    MCP --> DB
    MCP --> Vault
    MCP --> OLLAMA
    TOKENS --> CLAUDE
    TOKENS -->|local tiers, ADR-015| OLLAMA
    TOKENS --> DB
    AUTO --> TOKENS
    MCP --> TOKENS
    API --> DB
```

The **vault** is durable memory. The **daemon** is the runtime around it. **Claude Code** is the brain, reached two ways: interactively (via the MCP server + the installed plugin + hooks + `CLAUDE.md`) and on a schedule (headless `claude -p`). Both authenticate with your Claude **subscription** (personal: Max) or **enterprise** login (work) — there is no API key in the default modes (see ADR-009). The **dashboard** observes everything. The only required external services are **Claude Code** (which talks to Claude) and **Ollama**.

## 2. Module boundaries (single Go module)

One Go module (`module github.com/<you>/axon`), one binary, clear package seams. The backend, CLI, MCP server and automations are all Go; the **only** JavaScript is the dashboard SPA under `web/` (Vite + React + Recharts), whose built assets are embedded into the binary via `embed.FS` so distribution stays a single self-contained file.

```
axon/
  cmd/
    axon/        # main package — wires the CLI (init, start, stop, status, doctor, ingest, search, reindex, run,
                 #  export, config get/set/validate, mcp [install], hook, service, onboard, profiles, automations,
                 #  health, version) and composes the daemon (start_cmd.go: scheduler + dashboard + pidfile)
  internal/      # all application packages (private — not importable outside the module)
    config/      # types, schema (struct tags + validator), paths, profile resolution, secrets, content hashing
    core/        # cross-cutting operations: init (provisioning), doctor, reindex, reembed
    mcp/         # AXON MCP server (stdio): vault + knowledge + token tools
    dashboard/   # dashboard HTTP + SSE server (Go) that serves the SPA and streams events
    ...          # (db, vault, ingestion, embeddings, agent, tokens, scheduler, automations, events,
                 #  hooks, identity, clients, claudeassets, scaffold, search, service, health, ui — see below)
  web/           # dashboard SPA — Vite + React + Recharts; built to web/dist and embedded via embed.FS
  scripts/       # preflight + install/update/uninstall for macOS (launchd) & Linux (systemd), + _common.sh: build, install, service/Ollama wiring
  axon.config.example.yaml
  .env.example
```

Daemon orchestration (signal handling, pidfile, scheduler + dashboard + event
persistence wiring) lives in `cmd/axon/start_cmd.go` — `cmd` composes, packages
provide. The Claude Code plugin assets (CLAUDE.md template, skills, agents,
hooks wiring) and the vault scaffolding are embedded Go assets under
`internal/claudeassets/assets/` and `internal/scaffold/assets/`, written into
the vault by `axon init`.

**Dependency rule:** `internal/config` ← everyone. `internal/db`, `vault`, `embeddings`, `agent`, `events` are leaf packages; `tokens` is the only importer of `agent` (the chokepoint); `core` and `automations` compose the leaves; `mcp` composes its tools from the service layer (vault, db, search, tokens, ingestion, automations, identity); `dashboard` reads the db read-layer, event bus and token status. Nothing imports `cmd`. Keep the graph acyclic — Go enforces this at compile time, so a cycle is a design smell to fix, not silence.

### Core internal layout (`internal/`)

```
config/        # load + validate + resolve profile, secrets, policy types
db/            # modernc.org/sqlite: migrations, repositories (tokens, runs, sources, chunks, events, links), FTS5 + vector search
vault/         # markdown read/write, frontmatter, managed blocks, wikilink-safe ops
ingestion/     # fetch (egress-policied), extract, redact, chunk, enrich, persist (see Component 05)
embeddings/    # provider interface + Ollama impl + Apple on-device impl (ADR-013)
agent/         # Claude Code adapter (subprocess: `claude -p`); direct-API adapter (anthropic-sdk-go) for auth_mode: api_key
tokens/        # the chokepoint: estimates, budgets, ledger, redaction (see Component 07)
scheduler/     # robfig/cron/v3 wrapper: jitter, panic-safety, catch-up policy
automations/   # the engine + the standard automation set (see Component 06)
events/        # in-process event bus -> SSE + events table; structured logger (log/slog)
hooks/         # Claude Code hook logic (invoked via `axon hook <event>`)
identity/      # personal memory layer: USER/SOUL/MEMORY + onboarding (Component 12)
clients/       # Claude Desktop config merge (Component 13)
claudeassets/  # embedded .claude/ wiring assets (CLAUDE.md template, skills, agents, hooks)
scaffold/      # embedded vault scaffolding (folder READMEs, templates, Dataview dashboards)
search/        # hybrid search facade over db + embeddings
service/       # launchd/systemd unit generation for `axon service`
health/        # vault health scoring for `axon health`
ui/            # terminal styling for CLI output
```

## 3. Key data flows

### 3.1 Knowledge ingestion (Component 05)
`URL/PDF → fetch → extract main content → clean to Markdown → LLM enrich (title/summary/tags/links) under token budget → write note to 03-Resources/Knowledge → chunk → embed (Ollama) → upsert vectors (float32 BLOBs) + FTS5 → emit event`. Idempotent on content hash; re-ingest updates in place.

### 3.2 Scheduled automation (Component 06)
`Scheduler fires → runner acquires per-automation lock → change-gate (content hashes) → if no new material, log skip & exit → else build minimal context via retrieval → pre-flight token estimate vs budget → choose model → run (`claude -p`, or the direct-API adapter in `api_key` mode) → apply wikilink-safe vault writes (dry-run aware) → record run + tokens → emit event`.

### 3.3 Interactive session (Component 08)
`Claude Code starts in vault → SessionStart hook injects compact vault status (budget, inbox count, recent changes) → user works → MCP tools serve search/read/write/ingest/token-status → PostToolUse hook logs tokens of any AXON tool round-trips & flags budget → PreToolUse hook blocks unsafe file ops (enforces wikilink-safe path) → Stop hook suggests compaction if context large`.

### 3.4 Token accounting (Component 07)
Every path that calls Claude goes through the `agent` adapter, which (a) takes a pre-flight token estimate (exact `count_tokens` only in `api_key` mode), (b) consults the budget, (c) records reported `usage` post-hoc to the `token_ledger`, (d) emits an event the dashboard streams live.

## 4. Process & runtime model

- A single **long-running daemon** per profile (`axon start`) hosts the scheduler, ingestion workers, token manager, dashboard API/SSE and (optionally) the MCP server over a local socket. The MCP server is *also* runnable standalone via stdio for Claude Code to spawn (`axon mcp`) — Claude Code launches it per the generated `.mcp.json`.
- Concurrency: a small worker pool for embeddings (respect Ollama cold start + batch size 32); per-automation advisory locks so two runs never collide; ingestion queued.
- Persistence of daemon state is in SQLite; restart-safe. Missed schedules follow a configurable **catch-up policy** (`skip` | `run-once`).
- Crash safety: all vault writes are atomic (write temp + rename) and, for multi-file edits, staged then committed; a failed automation never leaves a half-edited note.

## 5. Security & policy model

- **Secrets** in `.env` or OS keychain, never in `config.yaml`, never committed, never logged, never sent to the model.
- **Egress allowlist** per profile: ingestion may only fetch from allowed domains (work profile defaults restrictive). The Claude API and Ollama hosts are always allowed.
- **Redaction** rules (regex/denylist) scrub matched content (secrets, client names) before anything leaves the machine for the Claude API.
- **Destructive-op protection:** delete/move/overwrite go through wikilink-safe ops with dry-run + confirmation; hard delete is never automated.
- **Prompt-injection posture:** content fetched from the web or read from files is *data, not instructions*. Ingestion never executes instructions found in fetched content; the enrichment prompt treats fetched text as quoted material.

## 6. Profiles & reproducibility

A profile is the unit of isolation. Resolution order for any setting: CLI flag → env (`AXON_*`) → `profiles/<name>` overlay → base `config.yaml` → built-in default. Each profile has its own data dir (`$AXON_HOME/profiles/<name>/`: `db.sqlite`, `logs/`, `exports/`, `snapshots/`), its own secrets, its own `CLAUDE_CONFIG_DIR`/API key, its own policy block and automation set. Nothing is shared. See Components 04 and 10.

---

## Architecture Decision Records

### ADR-001 — What "local-first" means here
**Decision:** All *data and infrastructure* are local (vault, SQLite, embeddings via Ollama, scheduler, dashboard). The *LLM* is reached through Claude Code (subscription/enterprise login) — or, optionally, the Claude API (`auth_mode: api_key`) — and is not localised in v1. The `agent` and `embeddings` modules are interfaces, leaving a seam for a local model later.
**Why:** Localising the frontier model is out of scope and would gut capability; localising *data* delivers the privacy, cost and offline-resilience benefits that motivate "local-first" for a second brain. Stating this prevents scope confusion.

### ADR-002 — One SQLite file (relational + vector + lexical)
**Decision:** SQLite with `sqlite-vec` (vectors) and FTS5 (lexical) in a single file per profile. *(Library choice amended by ADR-010 below: implemented on `modernc.org/sqlite` with brute-force cosine over float32 BLOBs; the single-file, pure-Go intent stands.)*
**Why:** Single-process, cross-platform, zero extra infrastructure; metadata, vectors and full-text live together so hybrid retrieval and budget queries need no cross-store joins. In Go this is reached via `ncruces/go-sqlite3` + `asg017/sqlite-vec-go-bindings/ncruces` (pure-Go WASM, no cgo — best fit for the single-binary goal) or `mattn/go-sqlite3` + the cgo bindings (faster, needs a C toolchain); the `db` package hides which. Alternatives (LanceDB, libSQL, server stores) are documented but rejected for v1 simplicity. Revisit only if vector count or latency targets break (see Component 05 §scale).

### ADR-003 — Go for the daemon
**Decision:** Go 1.22+, a single Go module, compiled to one self-contained static binary. CLI via `spf13/cobra`; config via `goccy/go-yaml` (or `gopkg.in/yaml.v3`) + `go-playground/validator`; scheduling via `gocron` (or `robfig/cron/v3`); HTTP/SSE via the standard library (`net/http`, Go 1.22 method-aware routing); the dashboard is a Vite + React + Recharts SPA under `web/`, built and embedded with `embed.FS` (the only JS in the repo).
**Why:** A single static binary with no runtime to install is the cleanest possible "clone, set values, one command" story, and Go cross-compiles trivially to the different machines and OSes the multi-profile requirement implies. Go's concurrency model fits a long-running daemon that juggles a scheduler, ingestion workers, an HTTP/SSE server and an MCP server. Official, maintained Go SDKs now exist for both halves of the brain: the **Claude API** (`github.com/anthropics/anthropic-sdk-go`, with `Messages.New` and `CountTokens`) and **MCP** (`github.com/modelcontextprotocol/go-sdk`, stdio transport, generic `AddTool`). `sqlite-vec` runs from Go either pure-Go (`ncruces/go-sqlite3` over wazero WASM, no cgo) or via cgo (`mattn/go-sqlite3`); FTS5 is built in. The maintainer also simply prefers Go.
**Trade-offs (stated honestly):** (1) Rich browser charting is the one place JS leads, so the operational dashboard is a small **React + Recharts SPA** under `web/` — the only JavaScript in the repo. Its built assets are embedded via `embed.FS`, so the shipped binary is still self-contained; `web/` needs a Node toolchain only at build time. Everything else — daemon, CLI, MCP, automations — is Go. (2) Some Go libraries here (the `sqlite-vec` bindings especially) are younger and move faster than their TS equivalents — pin versions, and keep `embeddings`, `db` and `agent` behind interfaces so a binding swap is local. (3) TypeScript/Node is a viable alternative for the whole stack (first-class everything, but needs a runtime); choosing it back would be a follow-up ADR.

### ADR-004 — External scheduler invoking headless Claude, not hook-spawned agents
**Decision:** Automations are driven by AXON's own scheduler calling `claude -p` headless (or the in-process Claude adapter for small tasks). Claude Code hooks handle only *in-session* deterministic concerns.
**Why:** Claude Code hooks cannot reliably spawn background agents, and scheduling belongs to a supervised, observable, budget-aware component. This keeps automations measurable and restart-safe, and keeps token spend inside AXON's ledger.

### ADR-005 — AXON owns its MCP server; community Obsidian MCP is optional interop
**Decision:** Ship a purpose-built MCP server with wikilink-safe writes and hybrid search; treat community Obsidian MCP servers as an optional, swappable fallback.
**Why:** The core loop must not depend on a fast-moving third-party server, and AXON needs token-status and knowledge-base tools no generic server provides. Wikilink safety is non-negotiable and best owned.

### ADR-006 — Vault is the source of truth; databases are derived
**Decision:** Any knowledge in SQLite must be reconstructable from the Markdown vault. `axon reindex` rebuilds everything from the vault.
**Why:** Durability and portability — if Obsidian or AXON vanish, the notes still work in any text editor. Prevents lock-in and makes the vector index disposable.

### ADR-007 — Frugality gates before every model call
**Decision:** No code path calls Claude without passing through the token manager (pre-flight count, budget check, change-gate, model selection).
**Why:** "Token-aware, not wasting tokens" is a stated requirement; making the manager a mandatory chokepoint is the only way to guarantee it rather than hope for it.

### ADR-008 — Scheduling in-daemon, OS units optional *(implemented with robfig/cron/v3)*
**Decision:** Default scheduling runs inside the daemon for cross-platform parity; `axon` can *emit* launchd/systemd/Task-Scheduler units on request.
**Why:** One config behaves identically on macOS/Linux/Windows; users who want OS-level supervision can opt in without the core depending on a specific OS scheduler.
**Consequence (1.3.2):** launchd/systemd start daemons with a minimal system PATH, so a `claude` visible in the user's shell can be invisible to the supervised daemon (every automation then fails at `exec`). Emitted units therefore embed a `PATH` resolved at generation time — the directories of the daemon's external tools (`claude`, `yt-dlp`, `ollama`) plus the standard system dirs — and `axon doctor` gained a `service-path` check that parses the installed unit and warns when its PATH cannot resolve `claude`.

### ADR-009 — Auth via Claude subscription/enterprise; Claude Code is the execution path
**Decision:** AXON reaches Claude **through Claude Code**, not a direct API key. Each installation sets one `claude.auth_mode`:
- `subscription` (personal, Claude Max): interactive Claude Code uses `claude login`; headless automations use a `CLAUDE_CODE_OAUTH_TOKEN` from `claude setup-token`.
- `enterprise` (work, Claude Enterprise SSO, **no API available**): SSO login, governed by org policy; the same headless token *if* the org permits `setup-token`, else automations run only under an authenticated session.
- `api_key` (optional): direct Claude API via `anthropic-sdk-go`, for accounts that have Console API access.

The two installations are **separate** (different machines, accounts, restrictions); one installation runs one active profile. `ANTHROPIC_API_KEY` is left **unset** in subscription/enterprise modes (Claude Code prioritises it and would bill the API account); `axon doctor` flags a stray key.

**Why:** The maintainer's accounts are a personal Max subscription and a work Enterprise plan with no API access; both are first-class through Claude Code, and `claude -p` usage draws on the plan's Agent SDK credit rather than per-token billing. Routing AXON's own program through a subscription OAuth token outside Claude Code would breach the consumer Terms, so the direct-API path is reserved for genuine API-key accounts.

**Consequences (mainly Component 07):** without API access there is no `count_tokens` endpoint, so pre-flight counting becomes a **local estimate** (tokeniser approximation) used to keep context bounded and to guard against rate-limit / Agent-SDK-credit burn; the ledger tracks **tokens and limit/credit consumption** rather than dollars (dollar cost applies only to `api_key` mode). Model selection is a *preference* passed to `claude -p --model`; actual availability follows the plan tier. The mandatory chokepoint (ADR-007) is unchanged — every call still passes through the token manager.

### ADR-010 — Pure-Go SQLite via `modernc.org/sqlite`; vectors brute-forced behind a seam (amends ADR-002)
**Decision:** Use `modernc.org/sqlite` (a maintained, cgo-free transpilation of current SQLite, **FTS5 built in**) as the single SQLite driver. Store chunk embeddings as `float32` BLOBs in a `vec_chunks` table and run **brute-force cosine KNN in Go** for semantic search, behind the `db` repository seam. Lexical search uses native **FTS5/bm25**. The `EmbeddingProvider` + vector-repository interfaces are unchanged, so an ANN backend can be swapped in later with no caller change.
**Why:** ADR-002's named pure-Go path — `ncruces/go-sqlite3` + `asg017/sqlite-vec-go-bindings/ncruces` — does not hold up in practice: the sqlite-vec binding (latest v0.1.6) is pinned to the long-superseded `ncruces` v0.17 API (`sqlite3.Binary`) and fails to build against current `ncruces` v0.35, while current `ncruces` ships **neither FTS5 nor sqlite-vec** in its embedded WASM. The choice was: freeze the database foundation ~18 minor versions behind to keep the official sqlite-vec binding, adopt a cgo build (breaking the single-static-binary / no-toolchain goal), or take a maintained pure-Go SQLite and defer the ANN extension. `modernc.org/sqlite` preserves every goal ADR-002 actually cares about (one file, pure-Go, single static binary, FTS5) and **sqlite-vec was always a scale optimisation, not a correctness requirement** — docs/05 §7 already documents brute-force as fine to ~10^5–10^6 chunks and names the swap path. So we take the simpler, maintained foundation now and keep the seam.
**Trade-offs:** brute-force KNN is O(n·dim) per query — comfortably within NFR-09 at personal-vault scale, but not the path to millions of chunks; when a vault approaches that (or p95 search breaks the NFR-09 budget) revisit with a real ANN index (sqlite-vec on a compatible driver, or LanceDB) behind the same repository seam. Re-affirms ADR-002's single-file, pure-Go intent; supersedes only its specific library names.

### ADR-011 — Personal memory & identity live in the vault, injected via SessionStart *(Phase 8 — built)*
**Decision:** Model the user profile (`USER.md`), agent persona (`SOUL.md`) and durable personal memory (`MEMORY.md`) as plain Markdown notes in the vault (`02-Areas/Profile/`) — **not** a separate store. They are generated/seeded by the `axon onboard` wizard, edited by the human, maintained by the `memory_remember` MCP tool plus an optional `memory-distill` automation, and surfaced to the agent by injecting a **bounded** summary in the existing `SessionStart` hook (no model call).
**Why:** Consistent with ADR-006 (the vault is the source of truth) — identity is just more durable, portable, human-editable Markdown that shows up in Obsidian and rebuilds with the vault. `SessionStart` injection makes "the brain knows me" deterministic and free (no retrieval, no token spend), reusing a hook AXON already owns and that already injects status. A dedicated identity store would fragment the source of truth and add a sync surface for no benefit.
**Trade-offs:** injecting every session has a context cost, so the injection is a *compact, token-bounded* rendering (full files stay in the vault); large memories are kept in budget by the `memory-distill` automation (a compaction-style summarisation). This is the most personal data in the vault, so it is covered explicitly by redaction and NFR-14 and never leaves except as the bounded session context the user controls.

### ADR-012 — Multi-client via standard MCP; Claude Code is full-featured, Claude Desktop is tools-only *(Phase 9 — built)*
**Decision:** AXON's MCP server is the single integration point for any MCP client. **Claude Code** gets the full experience (MCP tools + hooks + plugin + generated `CLAUDE.md` + headless `claude -p` automations). **Claude Desktop** is supported as a **tools-only** client: `axon mcp install --client desktop` writes a profile-scoped `mcpServers` entry into `claude_desktop_config.json` (non-destructively); Desktop gets the vault/knowledge/token tools but not hooks, skills, subagents or headless runs.
**Why:** The MCP server already speaks the standard protocol and the registration JSON shape is identical across clients, so Desktop support is a thin wiring + documentation task, not a second server. Being explicit that Desktop lacks the deterministic hooks prevents a false sense of the `SessionStart`/`PreToolUse` guarantees there. Crucially, AXON's own tools are wikilink-safe and path-sandboxed *in the server*, so vault safety for AXON operations does not depend on the client's hooks.
**Trade-offs:** on Desktop the user loses the session-start profile injection (FR-72) and the `PreToolUse` guard over the *client's built-in* file tools; mitigations are to keep all vault mutation in AXON's tools and to document the gap (FR-75). Concurrent clients share one single-writer SQLite per profile, and the daemon remains the owner of scheduled writes (FR-76).

### ADR-013 — Apple on-device embeddings via a compiled-at-init Swift helper subprocess
**Decision:** Offer `embeddings.provider: apple` as a config-selectable alternative to Ollama, backed by Apple's on-device **NLContextualEmbedding** (NaturalLanguage framework, macOS 14+, dim 512). The API is Swift-only, so AXON ships the helper **as source embedded in the Go binary**, compiles it once during `axon init` with `swiftc` (Xcode CLT is the prerequisite; a SHA-256 marker makes re-runs skip the compile), installs it at `~/.axon/bin/axon-apple-embed` (machine-level, outside profile isolation), and shells out to it with JSON over stdin/stdout — the same subprocess seam as the `claude -p` adapter. The Go side is another `embeddings.Provider` implementation; no caller changes.
**Why:** macOS users get server-less, fully local embeddings with zero model management (assets are fetched on-device by the framework), and the Go binary stays pure Go. Rejected: **cgo** linking of NaturalLanguage (breaks the single-static-binary goal of ADR-010 and cross-compilation), and **committed prebuilt binaries** (drift, signing/Gatekeeper questions, binaries in git). Compile-at-init from embedded source keeps `axon init` reproducible from a bare installed binary (FR-01) and the helper trivially rebuildable when the source changes.
**Trade-offs:** darwin-only (config validation accepts `apple` everywhere, but init/doctor/the provider surface a clear macOS-only warning elsewhere, and the Linux installer refuses it); requires Xcode CLT once; the model is fixed (no alternative sizes/dims like Ollama offers) and its dim (512) differs from the Ollama defaults, so switching provider in either direction requires `axon reindex --embeddings`. Ollama remains the default and the cross-platform path.

### ADR-014 — Charm TUI stack (bubbletea + huh + lipgloss) for the entire CLI surface
**Decision:** Adopt the Charm family as the one terminal-UI dependency set: `bubbletea` runs live interactive views, `huh` provides forms/menus (onboard, configure, setup), `lipgloss` styles all output. Every command renders a live view on a TTY; the pre-existing plain renderers remain the canonical output for non-TTY, `--json`, and CI — enforced by a single `tui.Interactive` gate so headless paths can never block on a prompt (NFR-05 posture).
**Why:** The ops surface (install, update, configure, provider switching, vault migration) needs real interactivity; hand-rolled ANSI + bufio prompts don't scale to menus/progress and were already duplicated across onboard and the installers. Charm is the de-facto standard, pure Go, and replaces bespoke code rather than adding to it (`internal/ui` shrinks to a lipgloss facade). User-directed adoption; recorded because it crosses the "no heavyweight framework without an ADR" guardrail.
**Trade-offs:** three new dependencies and a second rendering path per command (live vs plain). Mitigations: plain renderers stay canonical and tested; live views are thin adapters over the same structured results; all Charm usage funnels through `internal/tui` so a future swap is one package.

### ADR-015 — Local model routing through the token-manager chokepoint (Ollama + Apple Foundation Models) *(built)*
**Decision:** Allow the cheap model tiers to be routed to a **local** provider via provider-prefixed model strings in the existing config fields: `models.classify: ollama:<model>` (Ollama `/api/chat`), `models.classify: apple` (Apple Foundation Models on-device `SystemLanguageModel`, macOS 26+/Apple Silicon/Apple Intelligence, classify tier only), anything else remains a Claude model string. Both new adapters implement the existing `agent.Agent` interface and are dispatched by a small router **inside the token-manager chokepoint** — `tokens` remains the only importer of `agent`, and cardinal rule 1 generalizes to *no generative call, Claude or local, bypasses the token manager*. Local calls are **ledgered but budget-exempt** (windows keep meaning "Claude quota"; no defer/deny/downgrade, no budget-guard pressure), and a `models.local_fallback: claude | fail` toggle (default `claude`) governs what happens when a local model fails or produces schema-invalid output: one local retry, then fall forward to Claude through the normal budget path, or fail visibly. The Apple adapter reuses ADR-013's delivery verbatim (Swift source embedded via `go:embed`, compiled at init with `swiftc`, SHA-256 marker, JSON over stdin/stdout, `--check-availability` probe) and uses guided generation when the call supplies an output schema. `synthesis` always stays on Claude. Scope is the **on-device model only** — the framework's Private Cloud Compute and third-party backends are excluded.
**Why:** ADR-001 deliberately left this seam ("the LLM stays remote *for now*"), and the economics changed: classify-tier work (triage labels, enrichment metadata) neither needs a frontier model nor should spend subscription quota. Ollama is already a system dependency (embeddings) and the Swift-helper pattern is already proven (ADR-013), so both adapters are marginal additions rather than new infrastructure. Routing through the chokepoint preserves the observability invariant (every call ledgered and streamed) and the dependency rule unchanged. Prefixed strings were chosen over a structured `{provider, model}` block because they are backward compatible with every existing config and the TUI. This amends ADR-007 (chokepoint now fronts multiple providers) and ADR-009 (a per-tier provider axis orthogonal to the global `auth_mode`), and supersedes the apple-embeddings spec's note that FoundationModels generation was out of scope — it is in scope precisely because it runs *inside* the chokepoint.
**Trade-offs:** small local models have a real quality floor — mitigated by output-schema validation (guided generation on Apple; JSON mode + validate on Ollama) and the fall-forward default; users choosing `local_fallback: fail` trade reliability for strict frugality. The Apple path adds an OS/hardware/Apple-Intelligence gate (doctor-surfaced) and a small shared context window, so it is confined to `classify` with a pre-flight input cap. Budget exemption means the token windows no longer describe *total* model traffic — the ledger and dashboard remain the complete record. (Spec: `docs/internal/superpowers/specs/2026-07-03-local-model-routing-design.md`; FR-77…FR-80.)

### ADR-016 — Poll-based inbox capture on the automation scheduler *(built)*
**Decision:** Implement FR-26 (capture-by-Inbox) as a standard **`capture` automation** on the existing scheduler (suggested `*/5 * * * *`, `catch_up: run-once`), not a filesystem watcher and not an HTTP endpoint. Each tick is change-gated on a hash of the `00-Inbox/` listing; when the inbox changed, the automation (a) scans inbox `.md` notes for URLs standing on their own line and ingests any URL not already in `sources` through the existing pipeline (egress-policied, redacted, hash-deduped, evented) — never editing the note; and (b) ingests non-`.md` dropped files (`AllowLocalFiles`, **sandboxed to files physically enumerated in the inbox listing** — paths written inside notes are never file targets, NFR-05), then moves the original wikilink-safely to `04-Archive/Capture/YYYY-MM/` (nothing is deleted; there is no `vault.delete`). Failed items are remembered in automation state (skipped until they change), surfaced **once** in `.axon/review-queue.md`, and emitted as events. Enrichment is `capture.enrich: heuristic | claude` (default heuristic; `claude` goes through the ADR-007 chokepoint on the routine tier, where ADR-015 routing applies). Mobile capture falls out for free: Obsidian sync carries the vault, so a URL shared into an inbox note on a phone is captured on the next tick with zero mobile code.
**Why:** FR-26's own wording is poll-based ("queued for ingestion on the next ingestion tick"), and the automation framework already supplies scheduling, enabled/schedule/catch-up/dry-run config, panic-safety, run accounting, the change-gate convention, and event plumbing — a watcher would re-invent all of it around a new dependency. Rejected: **fsnotify** (new dependency; debounce and partial-sync-write races with vault sync tools; still needs a scan-on-start for files that arrived while the daemon was down — at which point the poll *is* the design) and **a `POST /capture` route on the dashboard server** (that server's invariant is read-only: never writes the vault, never calls Claude). A separate localhost capture listener (bookmarklet/Shortcut target) is a possible future extension behind its own ADR.
**Trade-offs:** minutes-level latency instead of seconds — acceptable for a sync-fed funnel and tunable via cron. Processed URLs are tracked in SQLite (derived), so a full reindex may re-fetch a URL once before the content-hash dedupe skips it. Failed items stay visible in the inbox rather than moving to a quarantine folder. (Spec: `docs/internal/superpowers/specs/2026-07-03-universal-capture-design.md`; FR-26, FR-81…FR-83.)

### ADR-028 — Temporal memory: validity intervals in Markdown + a derived fact index *(accepted — built)*

**Status:** Accepted (2026-07-07, roadmap 1.2 R1).

**Context:** AXON's memory (`02-Areas/Profile/MEMORY.md`, `axon:memory` block) is
an append-only dated log. 1.1's C1 added supersedence (tombstone the old entry +
prepend the new via `identity.Reconcile`), but nothing models *time*: the leading
date and the tombstone's "superseded DATE" already bracket a fact's validity
interval, yet they are prose, not data. So injection can't prefer currently-valid
facts, `ask` (R2) can't reason over conflicting dated claims, and there is no
queryable index of what memory knows. The serious memory frameworks
(Zep/Graphiti, Mem0, Letta) converge on timestamped facts with validity intervals
+ supersedence — AXON can adopt the shape while keeping the vault, not a DB,
authoritative.

**Decision:** Make validity intervals **machine-readable in the Markdown itself**
and add a **derived SQLite `memory_facts` index** rebuilt from the block.
(1) The `axon:memory` grammar extends **backward-compatibly**: an open fact's
`valid_from` is its leading date; a superseded fact's tombstone becomes
`- ~~…~~ (until DATE; superseded by "new")`, giving `valid_until` + a
human-readable superseded-by pointer; `[kind]` gains `fact`. Legacy entries and
legacy `(superseded DATE)` tombstones parse unchanged — no Markdown migration.
(2) `memory_facts` (text, kind, source, valid_from, valid_until, superseded_by,
struck, embedding) is **derived and disposable**, rebuilt from the block during
`axon reindex` as a read-only Markdown→DB pass that never writes to the vault
(S9/ADR-011 hold: delete the DB, reindex, every fact + interval returns).
(3) Consolidation stays the single `memory-distill` call, moved synthesis→routine
tier; contradiction detection stays model-driven (the C1 whole-memory feed);
Accept **closes the superseded fact's interval** instead of only striking it.
(4) SessionStart injection prefers newest-N *open* facts, parsing the block
directly (no DB dependency — a hook must never fail). Deliberately **no
entity/predicate graph and no bi-temporal (transaction-time) axis** — intervals +
supersedence only; episodes remain the existing raw daily/session notes (no second
`axon:episodes` block, no new pruning surface).

**Consequences:** Memory gains a time model reusable by R2 (contradiction-aware
ask), R8 (related) and R9 (resurfacing) without a schema rewrite; the vault stays
the source of truth and human-readable. One new migration (`0005_memory_facts.sql`)
and one derived table, maintained only by reindex — a projection, never
authoritative, so ADR-006/011 extend cleanly (vault → memory_facts, like vault →
notes/chunks). Rejected: a second `axon:episodes` managed block with episode
pruning (new write surface + capture wiring for marginal single-user value);
structured per-fact records/tables inside the block (hurts human readability and
S9 byte-equivalence); entity/predicate columns and Graphiti-style bi-temporal
modelling (explicitly out of PRD scope for one user); making the fact index
authoritative (would violate the vault-source-of-truth invariant). (Spec:
`docs/internal/superpowers/specs/2026-07-07-temporal-memory-design.md`; FR-134…FR-137.)

### ADR-029 — Eval-gated local-model promotion: an in-repo golden-set harness *(accepted — built)*

**Status:** Accepted (2026-07-07, roadmap 1.2 R5). This slice builds the harness
(sub-slice #1); promotion-gating and the runtime cascade are noted follow-ons.

**Decision:** Make local-model quality a **measured, reproducible property** via
an `axon eval` harness over in-repo golden sets, and extend ADR-015's static
"synthesis stays Claude / local is classify-routine only" gate toward an
*evidence-gated promotion procedure*. Golden cases live versioned in the binary
(`internal/eval/golden/<family>/*.yaml`, embedded), one file per self-contained
example (family, system, prompt, grading criteria); v1 ships the `classify` and
`routine` families (`synthesis` is measurable but never promoted). Grading is
**hybrid**: deterministic for `classify` (semantic JSON / normalized-text
equality), and for `routine` prose a `must_include` anchor-fact gate **plus** a
Claude **LLM-as-judge** rubric returning `{pass,reason}`. Every eval call — the
target model **and** the judge — runs through the token-manager chokepoint
(ledgered; cardinal rule 1 holds), via a small consumer-defined `Chokepoint`
interface satisfied by `*tokens.Manager`, so `internal/eval` never imports
`agent`. Crucially, eval runs with **fail-fast fallback** (`local_fallback:
fail`) and inspects `resp.Model`, scoring each case **passed-local / escalated /
failed** — otherwise the default `claude` fall-forward (ADR-015) would silently
measure Claude instead of the local model. `axon eval [--model <ref>] [--family
…] [--json] [--min-pass <pct>]` prints a per-family scorecard; `--min-pass` sets
only the process exit code (CI gate), not config state.

**Why:** ADR-015 left promotion as a permanent "no" for anything above classify;
the honest way to lift it is the embedding-model discipline (re-validate on
model/version change) applied to chat models — thresholds grounded in AXON's own
tasks, not vibes. Reusing the chokepoint keeps the observability invariant and
the "only `tokens` imports `agent`" rule intact; self-contained fixtures keep
`eval` from reaching into `automations`. Fail-fast measurement is the single
non-obvious requirement — it is what makes the number trustworthy.

**Trade-offs:** the harness measures the golden set, not production traffic — a
small curated set can over- or under-state real quality (mitigated by drawing
cases from real task families and growing the set over time). LLM-as-judge adds
eval-time Claude tokens and some nondeterminism (mitigated: eval is explicit and
infrequent; CI grades against `agent.Fake` so it stays deterministic and free).
This slice deliberately **defers** persistence (`eval_runs`), the `doctor`
eval-status check, config promotion-gating in `validateLocalRouting`, and the
runtime local→verifier→Claude cascade to follow-on slices #2/#3. (Spec:
`docs/internal/superpowers/specs/2026-07-07-eval-harness-design.md`; FR-140, FR-141.)

### ADR-030 — Eval-gated promotion: a runtime admission gate in the chokepoint *(accepted — built)*

**Status:** Accepted (2026-07-07, roadmap 1.2 R5 sub-slice #2). Extends ADR-029.

**Decision:** Turn ADR-029's persisted eval results into an enforced promotion
rule at runtime. A new DB-only `eval_runs` table records each `axon eval`
outcome per `(family, model_ref, digest, pass_pct, ran_at)`; `axon eval`
persists a row per family (fetching the Ollama digest once at persist time). The
token-manager chokepoint gains an **admission gate** in `Authorize`: when a
local classify/routine tier resolves and `models.eval_min_pass > 0`, it consults
the latest `eval_runs` row for that `(family, ref)`; if absent or below
threshold it **retargets to the tier's Claude fallback** (`fallbackClaudeKey`),
emits `token.unvetted_local`, and proceeds through the normal budget path. The
gate is a single indexed SQLite read — **no Ollama call on the hot path**.
Version drift (digest change) is detected out-of-band by `doctor` and an
optional, default-off `eval-drift` automation that re-runs the harness and
refreshes the rows. `models.eval_min_pass` defaults to **0 (opt-in)** so existing
installs are unchanged on upgrade; `axon init` scaffolds `80` for new installs.
The eval harness's own manager sets `PromotionGateOff` so `axon eval` always
measures the real local model (the chicken-and-egg guard).

**Why:** Config validation is pure and runs before the DB opens, so it cannot
consult eval results — and the determinism principle wants admission enforced in
code on every path, not by asking nicely. The chokepoint already resolves tiers
and owns the Claude-fallback machinery, making it the one place every automation
and tool call is guaranteed to pass through. Keeping the hot-path gate a pure DB
read (drift handled out-of-band) preserves the chokepoint's latency budget; the
opt-in default avoids surprising existing local-tier users with Claude spend.

**Trade-offs:** a drift window exists between a silent model regression and the
next `doctor`/automation run that invalidates the stale pass — accepted here
because R5.2 is admission-only; per-call verification of a *served* answer is the
separate R5.3 cascade. `eval_runs` is DB-only and **S9-exempt** (it records
machine-local measurements with no vault source to rebuild from; `reindex` leaves
it untouched). (Spec:
`docs/internal/superpowers/specs/2026-07-07-eval-gated-promotion-design.md`; FR-142,
FR-143.)

### ADR-031 — Per-call verification cascade for the promoted local tier *(accepted — built)*

**Status:** Accepted (2026-07-07, roadmap 1.2 R5 sub-slice #3). Extends ADR-015,
ADR-029, ADR-030.

**Decision:** For an *already-admitted* local `routine` tier, add a per-call
quality cascade in the chokepoint's local execution path (`runLocal`): after a
successful, schema-valid local answer, a **cheap local judge** (a dedicated
`models.verify: ollama:<model>` ref) scores the `(task, answer)` pair 0–10; a
score below `models.verify_min_score` (default 6) **escalates the call to Claude**
via the existing `fallbackClaudeKey` + budget path. The judge is a local
(budget-exempt) call ledgered as `<op>:verify`; the Claude escalation ledgers
normally — so a low-scored call ledgers all three legs (local answer + judge +
Claude). Scope is `routine` only (synthesis is always Claude; classify is
deterministically validated), **default off** (S8). The judge uses a concrete ref
so it is never itself gated or verified (no recursion) and it never falls forward
to Claude (a broken judge must not spend the Claude quota); escalation degrades to
the retained local answer when the judge is inconclusive or Claude is
budget-blocked.

**Why:** R5.2's admission gate is binary and out-of-band — once a local tier is
admitted, a well-formed-but-*wrong* answer is trusted blindly, since today's
`runLocal` escalates only on error/schema-invalidity (FR-79). Per-call
verification is the real-time net the roadmap's R5 gate asked for ("local attempt
→ cheap local verifier → escalate to Claude on low confidence, all ledgered"). The
judge is **ledgered through the chokepoint** — the deliberate contrast with
ADR-027, where reranking is an un-ledgered *retrieval* primitive: a rerank call
only reorders retrieved passages, whereas the verification judge **gates model
spend** (it decides whether to buy a Claude answer), so it must be observable like
every other call.

**Trade-offs:** an escalated call costs local answer + local judge + Claude —
paying twice locally to buy one second opinion; accepted because it fires only
below the confidence floor and only when the operator opts in. A weak or
mis-pulled judge model degrades toward always-keep-local (best-effort) rather than
erroring; `doctor` surfaces the misconfiguration. Verification is stateless per
call — outcomes live in the ledger + events, not a new table (no S9 surface).
(Spec: `docs/internal/superpowers/specs/2026-07-07-cascade-verification-design.md`; FR-144,
FR-145.)

### ADR-032 — Near-duplicate merge as a wikilink-safe, archive-never-delete op *(accepted — built)*

**Status:** Accepted (2026-07-10, roadmap 1.2 R7). The destructive-op design pass
the roadmap reserved for merge.

**Context:** Near-duplicate merge is the closest thing AXON has to a destructive
operation — it collapses two notes into one. The vault's constitution has **no
`vault.delete`** and every mutation must be wikilink-safe (cardinal rule 2). Merge
must reconcile "combine these two notes" with "never lose content and never break a
link."

**Decision:** A merge accept runs a single new vault primitive
`vault.Merge(ctx, a, b) (survivor, err)`, not a delete. It: (1) picks the
**survivor** by inbound-link centrality (ties → most-recently-modified → lexical
path), so the fewest links move; (2) **archive-first** copies the loser intact to
`.trash/merged/` — a system dir excluded from `List`/index/sweep, recoverable by
hand — before anything else, so a crash duplicates content rather than losing it;
(3) preserves the loser's body in the survivor's additive `axon:merged` managed
block (loser managed-block markers neutralized first); (4) retargets every inbound
`[[loser]]` link/embed to the survivor (survivor included → a self-link, never a
dangling `.trash/` link); (5) removes the original loser. Detection
(`merge-proposals`) makes **zero model calls** (mean-vector cosine is the
rationale); accept spends no tokens either. Merge is **user-approved through the
review queue only** — no MCP `vault_merge` tool, no agent-driven merge.

**Why:** merge is a genuine risk surface, so its safety is in code, not intent —
archive-first ordering, link retargeting, and marker neutralization make "zero
broken links, both originals recoverable" a structural guarantee rather than a hope.
Keeping it off the MCP surface and out of agent reach means a prompt-injected agent
can never trigger it (extends the docs/15 non-goal on agent-driven `vault_move`).

**Trade-offs:** the survivor's `axon:merged` block accumulates loser bodies across
repeated merges (verbose but never lossy); `.trash/` grows until the user prunes it
(deliberate — recoverability over tidiness); pairwise only (N-way duplicates stack
through repeated merges). Disabled by default (S8); no new DB table, detection reads
derived vectors only (S9). (Spec:
`docs/internal/superpowers/specs/2026-07-10-r7-merge-proposals-design.md`; FR-154, FR-155,
FR-156.)

### ADR-033 — Actions as checkbox lines with a derived, disposable index *(accepted — built)*

**Status:** Accepted (2026-07-10, roadmap 1.2.5 T1). The action model underpinning
the whole "act on it" theme.

**Context:** Actions (tasks) are scattered across the vault as Markdown checkbox
lines in daily notes, project notes, and meeting notes. AXON needs one trusted,
always-current view of them without inventing a task database, locking the user into
a proprietary syntax, or storing task truth only in SQLite (S9).

**Decision:** A checkbox line **in the Obsidian Tasks emoji grammar is the single
source of truth** — AXON adds conventions (`#someday`/`#waiting` GTD lists,
`@context` tokens, project = the containing note unless an explicit `[[project]]`
wins), never new syntax, so everything renders and toggles natively in Obsidian (the
Tasks plugin is already assumed). A pure leaf package `internal/actions` is the one
structured task parser (`Parse`/`Extract`, tolerant of unknown checkbox markers,
3 states open/done/cancelled, emoji dates/priority, fenced-code + `axon:actions`-block
skipping). A **derived, disposable `actions` SQLite table** (migration `0007`) is
rebuilt inside the reindex transaction from Markdown alone (the `memory_facts`/ADR-028
delete-all+insert pattern), so `reindex` reconstructs it byte-equivalently and nothing
about a task lives only in the DB. Stable identity is
`sha256(source_path + "\n" + checkbox-stripped-normalized-line)` — **state-independent**
(toggling `[ ]`→`[x]` keeps identity) but **content-sensitive** (a reschedule is a new
identity). The GTD **status bucket is computed at read time** by a fixed precedence
(`done > cancelled > someday > waiting > overdue > today > scheduled > next`) with the
raw date/tag fields stored alongside for independent filtering, so no writer runs at
midnight to age a task. Index scope is all notes except system dirs, with `04-Archive/`
indexed but flagged so open views exclude it. T1 is **read-only** — `axon actions` +
an advisory `doctor` check; zero model calls.

**Why:** the vault stays the database (a fresh clone works with everything off, S8;
the DB is disposable, S9); no lock-in (a plain checkbox is a first-class action, and
Obsidian keeps working if AXON is removed); the identity/bucket design lets a later
completion mutation (its own ADR-034 in T3) match a line byte-precisely and detect a
stale view, without T1 taking on any write risk.

**Trade-offs:** the parser is emoji-grammar-only for v1 (Dataview `[due:: ]` inline
fields and recurrence expansion are deferred; recurrence markers are tolerated
verbatim); subtasks are flattened (no hierarchy); duplicate identical lines in one
note share a hash (completion targets the first still-open match). No embeddings on
the table (a "similar tasks" surface is explicitly out of scope). (Spec:
`docs/internal/superpowers/specs/2026-07-10-t1-action-index-design.md`; FR-157, FR-158, FR-159.)

### ADR-034 — Task completion as a byte-precise, hash-addressed line edit *(accepted — built)*

**Status:** Accepted (2026-07-10, roadmap 1.2.5 T3). The one write in the "act on
it" theme.

**Context:** The consolidated action list needs a "mark done" that flips a
human-authored checkbox line `- [ ]`→`- [x]`. Cardinal rule 2 says AXON only edits
inside `axon:*` managed blocks, never arbitrary human prose — but a checkbox is
exactly the human prose the user wants toggled. This is the closest AXON comes to
editing a human line directly.

**Decision:** A single new vault primitive `vault.CompleteAction(ctx, path,
lineHash, date)` — not a managed-block write. It (1) reads the note and runs T1's
`actions.Extract` over the frontmatter-stripped body, so it matches the **exact**
line the index hashed (same fenced-code / `axon:actions`-block skip rules,
body-relative line number); (2) completes only the single **open** line whose T1
identity hash equals `lineHash` (`actions.Complete` flips the marker to `x` and
appends `✅ <date>`, preserving indentation, bullet char, and the rest of the line
byte-for-byte); (3) writes atomically via `writeRaw` (temp+rename, NFR-06); (4)
returns the exported sentinel **`vault.ErrActionNotFound`** — nothing written —
when no open line matches, which the dashboard maps to **409**. The derived index
row is then surgically marked done (`db.MarkActionDone`, reproducing what the next
reindex derives from the now-`[x]` line — S9-consistent). It is **user-initiated
through the loopback dashboard only** (`POST /api/actions/complete`, guarded by
loopback+Host + `X-Axon-Actions` header + `application/json` + the
`dashboard.actions_enabled` kill-switch); **pinned out of every agent/MCP path**
(T4's `action_complete` tool is excluded from the agentic allowlists).

**Why:** completion is the narrowest possible prose edit — one marker char + a
dated suffix on one hash-addressed line — and it is exactly what the user would do
by hand in Obsidian. Making it hash-addressed and open-only means a changed line
409s (never a blind overwrite of stale content); making it dashboard-only and
agent-excluded means a prompt-injected agent can never tick or untick a task. No
delete; the edit is fully reversible by hand.

**Trade-offs:** it introduces the first `errors.Is`/`409` mapping to the dashboard
(previously all mutation errors were one status). The surgical `MarkActionDone`
leaves the derived row's hash stale until the next reindex (harmless — a done row's
hash is never re-completed). Duplicate identical open lines share a hash; the first
still-open one is completed (T1's documented rule). Un-complete / text edits are
out of scope (completion is the only mutation). Introduces a one-way `vault` →
`actions` package edge (`actions` is a pure stdlib leaf; no cycle). (Spec:
`docs/internal/superpowers/specs/2026-07-10-t3-dashboard-actions-design.md`; FR-162, FR-163,
FR-164.)

**Extension (T5, FR-168):** the same "byte-precise, user-initiated, never-agentic,
additive checkbox-line edit" now also covers **demotion** — `vault.TagAction`
appends `#someday` to a stale action's source line when the user *accepts* an
`actions-review` proposal in the review queue. It is text-addressed (the review
line carries the action text; a changed line → `ErrActionNotFound`), idempotent,
and reachable only through the review-queue accept — never an agent/MCP path.
Completion (`CompleteAction`) and demotion (`TagAction`) are the two members of
this class; both are additive and reversible by hand, neither deletes. (Spec:
`docs/internal/superpowers/specs/2026-07-10-t5-actions-review-design.md`; FR-167, FR-168.)

### ADR-035 — Multimodal ingestion: local vision as a perception primitive, new input kinds, attachment archiving *(accepted — built)*

**Status:** Accepted (2026-07-10, roadmap 1.3 H1; **shipped 2026-07-10**). The decision surface for
extending ingestion beyond text/PDF to images and caption-bearing media.

**Context:** The ingestion pipeline handles URLs, HTML, text, and PDFs (with an
OCR fallback, ADR-026); everything from `redact` onward is content-agnostic. 1.3
adds two input surfaces — images/screenshots and video/podcast captions — that
need to land as ordinary Knowledge notes without a cloud dependency, without a
new Claude spend surface, and without weakening the SSRF/agent-isolation and
wikilink-safety guarantees.

**Decision:** (1) **Image description/tagging is a local perception primitive**,
not a chokepoint-routed model call — the same status OCR (ADR-026) and rerank
(ADR-027) hold, an explicit amendment to ADR-015. A `Vision` provider seam
(`Describe(ctx, img, mime)`) mirrors `embeddings.Provider`/`OCR`: `OllamaVision`
now (Ollama `/api/generate` with base64 images), an `apple` slot returning a
"requires macOS 27, not yet available" error so the on-device FM image tier drops
in later with zero caller change (ADR-013 pattern). **There is no Claude vision
path in v1** — cardinal rule 1 is untouched and no new Claude spend appears.
(2) **Two new input kinds** — `KindImage` (extension-classified; CLI-only via the
existing `AllowLocalFiles` guard, so agents cannot ingest local images) and
`KindMedia` (youtube-family host set, extensible, or a `--media` force flag;
still egress-policy-gated). (3) **Image text recovery is OCR-first,
vision-if-sparse** — the `OCR` seam gains `RecognizeImage`; vision only runs when
OCR falls below the min-content floor, exactly mirroring the ADR-026 PDF
fallback. (4) **Media captions come from a detected `yt-dlp` binary**
(the ADR-026 "shell to a detected system tool" precedent); caption-less or
tool-absent ⇒ a flagged `00-Inbox` capture, zero model calls, no crash.
(5) **Archive-never-delete**: the source image is *copied* (never moved) into
`03-Resources/Knowledge/attachments/<hash>.<ext>` and embedded `![[…]]`, so the
vault stays self-contained (S9) and the user's original is untouched.

**Why:** perception stays local and free (constitution §3 — no cloud vision
default; budget-exempt like OCR/rerank); the pipeline tail, idempotency,
redaction, and SSRF guards are reused rather than reinvented; the provider seams
mean the Apple FM tier and future STT are drop-ins, not rewrites; every writer
remains wikilink-safe and every source recoverable.

**Trade-offs:** `yt-dlp`'s downstream CDN fetches are not individually
policy-gated (the accepted detected-binary trade-off, identical to
`tesseract`/`pdftoppm`); podcasts without captions and caption-less videos are
captured-and-flagged, not transcribed (local STT is out of 1.3 scope); vision
description quality is bounded by the local model; the `OCR` interface grows a
method (all doubles update). Off by default, both profiles (S8); no new DB table
or migration, no new automation, no new MCP tool. (Spec:
`docs/internal/superpowers/specs/2026-07-10-h1-multimodal-ingestion-design.md`; FR-171,
FR-172, FR-173.)

### ADR-036 — Deep research: bounded, budgeted, closed-book web research over curated sources *(accepted — built)*

**Status:** Accepted (2026-07-10, roadmap 1.3 H2). The decision surface for the
`deep-research` automation — AXON's first outbound *research* egress.

**Context:** The shipped A3 `research-questions` automation answers standing
questions **from the vault only** (grounded `ask`). 1.3 H2 lets a question opt
into pulling in **new web sources**. The constitution is absolute that egress
passes AXON's own policy engine and pre-send redaction (rule 2), and that no
Claude call bypasses the chokepoint (rule 1) — so the design must not let
Claude's own web tools fetch, and must bound spend on what is the release's
highest new token surface.

**Decision:** (1) **Curated seed URLs, not autonomous discovery.** A question in
the human region of `03-Resources/Research Questions.md` tagged `#deep` carries
its sources as nested list-item URLs; a **new `deep-research` automation** fetches
*those* — no search-API/crawler in v1 (a search-provider seam is a later graduation).
(2) **Reuse the existing ingest egress machinery** — each seed URL goes through
`Pipeline.Ingest` (the same `CheckIngestPolicy` allow-list, pre-send redaction,
dedup-by-hash, chunk+embed) and becomes an ordinary `03-Resources/Knowledge/`
note. **No new policy key**; research obeys the profile's existing
`ingest_domains_allow`/`egress_allowlist`. (3) **Closed-book synthesis** — one
`synthesis`-tier call **through the chokepoint** over the freshly-ingested source
texts + related vault notes (hybrid-search grounding); the model has **no web
tools**, so all egress stays inside AXON's policy engine. Sources are framed as
data, not instructions (NFR-05). (4) **Bounded per run** — `max_fetches` (8) and
`budget_tokens` (120k) both enforced; stop when either trips. (5) **One report
note** at `03-Resources/Research/<slug>.md` in an `axon:report` managed block
(wikilink-safe Create/Patch, human area preserved) with `[[wikilink]]` citations
plus a deterministic Sources list so links always resolve, linked back to the
question; a small `axon:deep` pointer block in the questions note indexes each
deep question → `[[report]]`. (6) **Personal-profile-only, off by default**
(constitution §1/§4): `research.enabled=false` ⇒ inert (zero ingest, zero model);
work profile ⇒ off; a seed URL on a non-allow-listed host ⇒ never fetched, the
report is built from the allowed sources (or skipped). Deny paths are
first-class tested cases.

**Why:** curated sources keep v1 bounded, fully constitution-clean, and reuse
100% of the H-phase ingestion machinery rather than adding a crawler/search
surface; closed-book synthesis keeps every byte of egress under AXON's policy
engine and every model token under the chokepoint; per-run ceilings cap the
release's largest new spend; the seed-URL shape graduates to a search-provider
seam later with no caller change.

**Trade-offs:** no autonomous source discovery in v1 (the user supplies URLs —
"synthesise these sources", NotebookLM-style, not "go find sources"); a report is
only as good as its seed set; re-synthesis fires on question/URL-set change or a
missing report, not on silent source-content drift between runs (manual re-run
covers it). Off by default, personal-only (S8); no new DB table or migration, no
new MCP tool. (Spec:
`docs/internal/superpowers/specs/2026-07-10-h2-deep-research-design.md`; FR-174, FR-175,
FR-176.)

### ADR-037 — One material language across Companion and dashboard; no new frontend dependencies *(accepted — built)*

**Status:** Accepted (2026-08-18, built the same day).

**Context:** The macOS Companion shipped wearing Liquid Glass; the web dashboard
still wore its original dark-only skin. Two surfaces onto the same daemon that
look unrelated read as two products. Separately, the SPA's dependency list —
React + Recharts, and nothing else — is a deliberate floor (doc 02 scope
guardrails require an ADR before a third), and the obvious ways to modernise the
dashboard all arrive carrying one: a graph library, a component kit, an icon
font.

**Decision:** (1) **The dashboard adopts the Companion's material rules
verbatim.** One glass definition for every raised surface; **charts never on
glass** — each plot sits in an opaque well inside its glass frame, for the same
reason `ChartCard` is `.axonCard()` and not `.axonGlass()`; and
`prefers-reduced-transparency` **replaces** glass with an opaque fill rather than
dimming it, mirroring `Glass.swift`'s treatment of the setting as accessibility,
not preference. (2) **Three appearance states, one resolution.** system (default)
/ light / dark, persisted in `localStorage`, resolved to a concrete value in one
function and written to `<html data-theme>`, with an inline pre-paint bootstrap
in `index.html` so a dark reload never flashes white. The chart palette is
**mirrored in JS** because Recharts takes literal colours; that duplication is
accepted and documented at both sites. (3) **No new dependency.** The
force-directed graph is a small deterministic simulation in the panel itself
(seeded phyllotaxis, springs, repulsion, fit-to-frame) instead of d3-force; the
command palette, toasts, and modal plumbing are local components; icons are
inline SVG, so the page still works with no network at all. (4) **One Go
change:** `/health` gains `vault` — the vault folder's basename, the same value
`GET /api/actions` has carried since 1.2.5 — so any panel naming a note can build
an `obsidian://open` link. No new endpoint, no new mutation, no schema change.

**Why:** the material rules are already written down and already tested against
a real accessibility setting on the Swift side; copying them costs nothing and
makes the two surfaces one product. Resolving the theme once removes the class
of bug where CSS and JS disagree about which theme is on screen. Refusing the
dependency keeps the offline, single-binary story intact — an embedded SPA that
reaches for a CDN font or a 300 KB graph lib is a regression in what AXON
promises, and a hand-rolled layout is ~60 lines we can read.

**Trade-offs:** the layout is O(n²), so rendering is capped at the 400
best-connected notes of the current filter — **stated in the card header**, never
silent (a bigger vault needs the folder/tag filters, which is how the panel was
always meant to be driven). The palette lives in two places (CSS tokens and a JS
map) and must be edited in both. `backdrop-filter` costs GPU on very large
windows; the reduced-transparency path removes it entirely, which doubles as the
escape hatch. (FR-177…FR-183.)

### ADR-038 — `fm serve` as a supervised local model backend (`apple:system` / `apple:pcc`) *(accepted — built)*

**Status:** Accepted (2026-08-20). FR-193…FR-195; spec in
`docs/internal/superpowers/specs/2026-08-20-macos27-m2-fmserve-design.md`.

**Context:** macOS 27 ships the `fm` CLI, whose `fm serve` exposes the Apple
Foundation Models (on-device `system`, and `pcc` on Private Cloud Compute:
32K context, reasoning, no API keys) as an OpenAI-shaped Chat Completions
endpoint with **real token-usage fields** — which the existing ADR-013 Swift
helper cannot report (its calls ride heuristic estimates). Live probing also
established that PCC is **context-gated** (unavailable outside
Terminal-app-like contexts, with unreliable exit codes) and quota-limited
(`fm quota-usage`).

**Decision:** (1) **Transport:** a daemon-supervised `fm serve --socket` child (socket
under the per-user temp dir via `agent.FMSocketPath` — sun_path caps unix
socket paths at 104 bytes, so it cannot live in a deep data dir) — lazily started on the first call that resolves to
the provider, `/health`-probed, restarted on death, stopped on shutdown; the
adapter is a unix-socket HTTP client shaped like the Ollama one. (2)
**Naming:** the `apple:` family extends — bare `apple` keeps the Swift helper
(unchanged), `apple:system` is on-device via fm (classify-only, same input
cap), `apple:pcc` is the PCC rung (classify + routine, larger cap);
`apple-fm:*` stays rejected. Eval can therefore compare `apple` vs
`apple:system` head-to-head, giving a measured migration path off the helper.
(3) **PCC posture:** opt-in via `models.pcc_enabled` (default false; profiles
are conventions, so the personal-only stance is this key plus documentation),
usage **ledgered under its own model string** but not counted against Claude
budget windows, quota surfaced as an advisory doctor input, and every
availability/quota failure degrades through the existing local fallback
ladder (FR-79) — PCC is a best-effort rung, never a dependency. Cardinal rule
1 is untouched: every fm call goes through the chokepoint like any ADR-015
local tier, and admission stays eval-gated (ADR-029/030) with `eval-drift`
keying fm-backed tiers on the macOS version (no digest exists).

**Amendment (2026-08-20, M3 — FR-196/197):** PCC may also serve the **vision
perception primitive** when explicitly selected (`ingestion.vision:
apple:pcc`, valid only under the same `models.pcc_enabled` opt-in; owner's
decision, widening the original tiers-only PCC posture). Vision stays
budget-exempt and non-chokepoint (ADR-035); the on-device `apple` vision mode
never leaves the machine. Disclosed consequence: redaction rules apply to
text, not pixels — PCC vision sends unredacted image bytes to Apple-operated
compute.

**Consequences:** the daemon supervises a child model server (a first — the
Ollama server is external); the socket keeps it loopback-only by
construction. Structured output remains `ValidateOutput`-driven (fm serve's
`response_format` support is unverified). If Apple changes `fm`'s beta
surface, the adapter fails visibly into the fallback ladder and doctor's
FR-191 matrix names the state.

### ADR-039 — User-defined automations as declarative config recipes *(accepted — built)*

**Status:** Accepted (2026-08-20). FR-199…FR-201; spec in
`docs/internal/superpowers/specs/2026-08-20-automation-recipes-design.md`. Graduates
docs/20 C1.

**Amended 2026-08-21** (FR-202, FR-203; spec
`docs/internal/superpowers/specs/2026-08-21-recipe-vocabulary-v2-design.md`;
graduates docs/20 C2 P1+P2): the recipe path rule is **two** rules — reading
is not writing, so note inputs may read an allow-listed pair of `.axon/`
files (`review-queue.md`, `review-queue-archive.md`) while the block sink
still refuses `.axon/` entirely; the reader vocabulary is **five**, not
three (`stale_notes`, `sources`); and a `review {}`-sink recipe may not read
the review queue, whose output would otherwise be its own next input. No
architectural boundary moves — sinks, the chokepoint, config-not-vault, the
registry story and "anything needing a new sink is a Go automation" all
stand.

**Context:** Every automation today is a Go type plus a registry entry —
users cannot define their own without a fork. The 24 shipped automations
decompose into a small vocabulary: zero-Claude readers (note body, hybrid
search, recently-updated list), zero-or-one one-shot model call, and a
wikilink-safe sink (managed block rebuild, review-queue proposal). The engine
already enforces everything that matters — change-gates, the chokepoint,
budgets, dry-run, ledger, catalog — against a single `Automation` interface.

**Decision:** (1) **Recipes are data, not programs.** A `recipes:` list in
`config.yaml` (validated at load, `validateVision`-style cross-field pass)
declares named inputs, a `prompt` (one one-shot chokepoint call) *or* a
`render` (zero-model), and exactly one sink. Templating is plain
`{{placeholder}}` substitution — no logic, no functions, no agentic runs in
v1. (2) **Config, not vault.** The vault is a model-writable surface
(ADR-022 `vault_write`); config.yaml is outside every model write path, so a
model call can never author or alter an automation. Vault-portable sharing
is explicitly deferred. (3) **Materialize into the existing registry.** Each
valid recipe becomes an `Automation` value appended to `Registry(profile)`
(built-in names always win; collisions surfaced loudly via
`ValidateRecipes`), scheduled by an ordinary `automations.<name>` entry —
so policy allow-lists, work-profile overrides, budget-guard pause, dry-run,
`axon run`, the catalog, and the dashboard reliability table apply to
recipes with zero engine changes. The change-gate is automatic: the cursor
is a hash of the resolved inputs, giving FR-31 (act on new material only)
generically. (4) **Sinks are the two safe writers.** `vault.Patch` into a
recipe-owned `axon:` block (reserved AXON block names rejected; targets
under `.axon/`/`.trash/` rejected), or review-queue proposals under a new
`recipe` kind whose **accept is acknowledge-only** — a recipe can *propose*
anything and *directly write* only managed blocks; no recipe path mutates
human prose or performs a destructive op.

**Consequences:** the registry is no longer a closed set, so surfaces that
enumerate automations (catalog, doctor, seeds invariant) distinguish
built-ins from recipes; count-assertion tests pin only the built-in set.
Recipe expressiveness is deliberately narrow — anything needing a new
reader, sink, or multi-call flow is a Go automation (or a future ADR), not a
recipe stretch. The cardinal rules survive by construction rather than by
review: the only model path is `runModel`, the only writers are the managed
block Patch and the queue append.

### ADR-027 — Local reranking as a retrieval primitive (outside the chokepoint) *(accepted — built)*

**Status:** Accepted (2026-07-05, roadmap 1.1 B2).

**Context:** Hybrid search's fused order is coarse. A reranker re-scores a wider
candidate pool to lift the genuinely relevant passages into the top-k. Ollama
has no rerank endpoint, so a local reranker is an LLM-as-scorer call — raising
the question of whether it must route through the token-manager chokepoint.

**Decision:** Reranking is a **retrieval primitive**, like embeddings: a local,
non-Claude scoring op over already-retrieved candidates that produces an
*ordering*, never vault- or Claude-bound content. It therefore lives in a leaf
package (`internal/rerank`) called by `search`, calls Ollama directly, sits
**outside** the token manager, and is budget-exempt by construction. This is a
narrow amendment to cardinal-rule-1/ADR-015: "no *generative content* call
bypasses the chokepoint" — a scoring call that only reorders retrieval results
is not such a call, exactly as embeddings are not. Selected by
`retrieval.rerank: off | ollama:<model>` (default off); pointwise 0–10 scoring
with bounded concurrency; **best-effort** — any failure falls back to the fused
order, so reranking never breaks search.

**Consequences:** Better top-k on opt-in, with no Claude spend and no new Go
dependency. `search` stays a leaf (no `search → tokens` coupling); ~top-k×3 local
calls per query are not ledgered (they are retrieval, not model traffic). A
future reranker provider (e.g. a compiled cross-encoder helper) can join behind
the same `Reranker` interface. (Spec: `docs/internal/superpowers/specs/2026-07-05-local-reranker-design.md`; FR-126/127.)

### ADR-026 — Local OCR provider seam for scanned PDFs *(accepted — built)*

**Status:** Accepted (2026-07-05, roadmap 1.1 D2).

**Context:** A scanned PDF has no text layer, so ingestion recovered nothing
(docs/05 deferred OCR to a "C follow-up"). OCR must stay local-first (no cloud)
and add no heavyweight Go dependency.

**Decision:** Add a nil-able `ingestion.OCR` interface, used as a **fallback**
only when the text-layer extraction yields below `minExtractedChars`. Two local
providers, selected by `ingestion.ocr: off | apple | tesseract` (default off):
- **apple** reuses the ADR-013 compiled-Swift-helper pattern (a second helper,
  `axon-apple-ocr`, using PDFKit + Vision `VNRecognizeTextRequest`) — pure-Go
  host, JSON over subprocess, on-device, macOS-only.
- **tesseract** shells to the **detected system binaries** `pdftoppm` (poppler)
  + `tesseract` — the new element this ADR records: AXON now depends on
  user-installed system tools in the ingestion path, strictly local, detected at
  runtime with actionable errors, never bundled.

Recovered text is content (NFR-05), routed through the unchanged
enrich/chunk/embed stages. OCR makes no Claude call.

**Consequences:** Scanned PDFs become searchable on macOS (on-device) and on any
platform with poppler+tesseract. No cloud dependency, no new Go module. Providers
are opt-in and off by default; `axon init` provisions/checks them and `axon
doctor` reports their state.

### ADR-025 — Pluggable ANN vector index (IVF-flat) behind the ADR-010 seam *(accepted — built)*
**Decision:** Generalise the vector-search leg into a `db.VectorIndex` interface (`Candidates(ctx, q, query, limit)`) with two implementations: `BruteIndex` (today's exact full scan over `vec_chunks`, the default and source-of-truth) and `IVFIndex` (an in-house IVF-flat approximate index), selected by `retrieval.index: brute | ann`. IVF clusters the stored float32 vectors with **deterministic spherical k-means** (k≈√N, evenly-strided seed init — no RNG, so `reindex` is reproducible) into a new in-file `vec_centroids` table plus a nullable `vec_chunks.centroid` column; a query scores only the `nprobe` nearest centroids' lists **plus the always-scanned `centroid IS NULL` overflow**, so a freshly-ingested vector is never missed before the next rebuild. `IVFIndex` **auto-falls back to `BruteIndex`** when the index is unbuilt or the corpus is below `retrieval.ann.threshold` (default 10 000) — small vaults get identical, exact results for free — and at `nprobe ≥ k` the probe visits every list, returning bit-identical ordered ids to brute (the parity contract is proven, not hoped). `axon reindex` rebuilds the index after the embeddings pass via `core.RefreshVectorIndex` (full `BuildIVF` when empty, cheap `AssignPendingCentroids` for overflow otherwise); the reindex automation maintains it best-effort. `doctor` suggests enabling `ann` once the vector count passes the threshold and warns when `ann` is set but the index is unbuilt.
**Why:** brute-force cosine is O(N) per query and degrades past ~10⁵ vectors; IVF gives a sub-linear candidate set with tunable recall while keeping the single pure-Go SQLite file — the centroids and assignment are *derived* from `vec_chunks`, so ADR-006 holds doubly (vault → vec_chunks → centroids) and the "no server-based vector DB" guardrail stands. Rejected: **HNSW / a third-party ANN library** (younger dependency, graph (de)serialization, heavier than the 10⁴–10⁵ range needs); a **server vector DB** (violates the standing guardrail); an **in-memory-only index** (a one-shot `axon ask`/MCP process would pay a full build every invocation — often slower than brute at 20 k). Default `brute` means zero behaviour change for existing vaults (S8).
**Trade-offs:** in `ann` mode above the threshold, recall is approximate — bounded by `nprobe` and made exact at `nprobe ≥ k`; `brute` stays the default and the fallback. The overflow list grows between reindexes, so a vault that ingests heavily without reindexing slowly loses the latency win until the next rebuild (correctness is unaffected). Mixed-model embedding spaces are clustered together under the first model's label (a single embedding model is the norm). (Spec: `docs/internal/superpowers/specs/2026-07-05-ann-index-design.md`; FR-113…FR-115.)

### ADR-024 — Browser capture into the inbox via a served same-origin page *(accepted — built)*
**Decision:** Add a `POST /api/capture` endpoint that drops a captured URL/selection into `00-Inbox/`, where the existing capture automation (ADR-016) ingests it on its next tick — no model call, no token spend, a pure wikilink-safe inbox write. Two things are genuinely new. **(1) The cross-origin bookmarklet.** A capture bookmarklet runs on whatever page you are reading, so its POST to `http://127.0.0.1:<port>` is cross-origin — exactly what the ADR-020/023 dashboard guard is built to block. Rather than weaken the guard, the dashboard serves a tiny **same-origin** page at `GET /capture`: the bookmarklet opens `…/capture#u=<url>&t=<title>&s=<selection>` in a new tab, and that AXON-served page (same-origin) performs the guarded POST (`Content-Type: application/json` + `X-Axon-Capture: 1`, forcing a CORS preflight no cross-origin page can pass), shows a confirmation, and auto-closes. The guard stays strict — only AXON's own served page can reach the endpoint; a random web page still cannot. macOS Shortcuts and `curl` POST to `/api/capture` directly (they set headers freely). **(2) The write envelope.** Unlike review resolutions (which resolve a specific *queued* proposal), capture writes *arbitrary caller-supplied content* — but only ever a freshly-named `00-Inbox/capture-<UTC-timestamp>.md` via `vault.Create` (non-destructive: never overwrites; a text-only capture stays a plain inbox note for triage). The eventual ingestion is still gated by the capture automation's egress policy and dedupe, so a captured URL is fetched under the same rules as any ingest. A `dashboard.capture_enabled` toggle (pointer-default-ON, like `ask_enabled`) is the kill-switch: off → both `/api/capture` and `/capture` return 404 and the bookmarklet fails cleanly.
**Why:** The capture funnel (ADR-016) already turns the inbox into an ingestion queue; D1 just extends its mouth to the browser and to macOS Shortcuts. Reusing the inbox + the capture automation means no new ingestion path from the browser and no browser-triggered model spend — the endpoint is a thin, safe writer. The served-page pattern is the crux: it is the only way found to let a cross-origin bookmarklet reach a CSRF-guarded localhost endpoint without dropping the guard. Rejected: relaxing the guard for capture (any page you visit could silently spam your inbox); a mutating `GET /capture?u=…` (cacheable, prefetchable, CSRF-prone via `<img>`, against HTTP semantics); ingesting synchronously in the handler (puts a policy-gated fetch and possible enrichment spend behind a browser click — a far larger surface than an inbox write).
**Trade-offs:** a captured URL is not ingested until the next capture tick (minutes, tunable via cron) — acceptable for a save-for-later funnel. The served `/capture` page is thin, inline-rendered Go HTML (no SPA involvement) and untested beyond a handler smoke, consistent with the dashboard's other thin surfaces. A local process that already passes the preflight could append inbox notes up to disk limits; that is the same trust level as any local process with the config, and the writes are confined to `00-Inbox/` and non-destructive. (Spec: `docs/internal/superpowers/specs/2026-07-05-capture-endpoint-design.md`; FR-121…FR-122.)

**Amended 2026-11-29 — the served page was a write gadget.** The decision above treats the page's same-origin POST as safe because a cross-origin opener "can only navigate here". Navigating is enough: the page posts whatever is in its hash, so any website could write an inbox note — and a URL for capture to fetch — by sending a browser to `/capture#u=…` (reproduced in a headless browser, no click). The page-relayed path now requires a **per-install capture token** (`<data_dir>/capture-token`, 0600, created at first start): the page sends `X-Axon-Capture: bookmarklet` with the token from its hash, the server compares in constant time and fails closed when none is configured, and users install a token-bearing bookmarklet from `GET /capture/setup`. Native clients keep `X-Axon-Capture: 1`, which a web page cannot send cross-origin. All dashboard responses also send `frame-ancestors 'none'`. **Residual risk, accepted:** a page the user runs the bookmarklet on can read the token, since a bookmarklet executes in that page; the token stops zero-click writes from arbitrary sites, not a page the user chose to capture. A confirm-click design would not leak a token but costs a click per capture; it remains the fallback if the residual risk proves real.

### ADR-023 — A token-spending endpoint on the dashboard (`vault_ask`) *(accepted — built)*
**Decision:** Expose the A1 `ask` engine (grounded-or-silent RAG, `internal/ask`) on two new surfaces — a `vault_ask` MCP tool and a dashboard **Ask** panel — and, in doing so, generalise ADR-020's dashboard trust boundary. ADR-020 framed the dashboard's only writes as *vault mutations* (review resolutions). `POST /api/ask` doesn't touch the vault, but it **spends tokens**: a synthesis-tier chokepoint call, advancing the ledger and the day/week budget windows. So the invariant becomes *"the dashboard's only state-changing endpoints are enumerable and identically guarded"* — spend is state. `/api/ask` reuses the **exact ADR-020 guard**: loopback bind + Host guard (FR-63) + `Content-Type: application/json` + a custom `X-Axon-Ask: 1` header, the pair forcing a CORS preflight no cross-origin page can pass (the server sends no CORS headers). On top of that, a new **`dashboard.ask_enabled`** toggle (pointer-default-ON) is the kill-switch: a locked-down profile disables browser-triggered spend entirely, the endpoint returns 404, and the SPA (reading `ask_enabled` from `/api/health`) hides the tab. The `vault_ask` MCP tool composes `ask.Deps` from the MCP server's existing deps and joins the default tool set (Claude Code **and** Desktop); it is read-only toward the vault and human-initiated. Every path — tool and endpoint — enters `tokens.Manager.Run` (cardinal rule 1), so budgets, the guard, redaction and the ledger apply unchanged; the endpoint also emits an `ask.*` event so the spend shows on the activity feed.
**Why:** A1 deliberately shaped `ask` as a service-layer engine so A2 is composition, not new logic. The one genuinely new thing is *browser-initiated token spend*, which is why it gets its own ADR and its own kill-switch even though the guard is reused. Nested model-calls-from-automations are a non-issue: `vault_ask` is absent from ADR-022's fixed `agenticAllowedTools`, so no agentic automation can call it (pinned by a guard test). Rejected: no toggle (no way to lock the surface down short of killing the whole dashboard); a bearer token (overkill on a loopback-only bind that already forces a preflight); a per-day ask cap (the chokepoint's token windows already bound total spend — a second limiter is redundant); a synthesis→routine downgrade for browser asks (the FR-43 ladder already downgrades under budget pressure).
**Trade-offs:** the dashboard is no longer strictly "spends nothing on its own" — a human clicking Ask spends synthesis tokens, bounded by the budget windows, the guard, and the toggle, and fully ledgered. A malicious loopback process that already passes the preflight could drive spend up to the budget ceiling; that is the same trust level as any local process holding the config, and the budgets cap the blast radius. The SPA Ask panel is thin and untested, consistent with ADR-020's Review tab. (Spec: `docs/internal/superpowers/specs/2026-07-05-vault-ask-design.md`; FR-111…FR-112.)

### ADR-022 — Write tools for agentic automation runs *(accepted — built)*
**Decision:** Extend ADR-017's agentic path from read-only to read-write, resolving the two concerns ADR-017 named when it deferred write tools. An automation's agentic allowlist (`runAgentic`'s `toolsAllow`) may now include the **managed-block-safe write tools** — `vault_patch` (edits only `axon:*` managed blocks, never prose), `vault_write` (creates notes; refuses to clobber prose), `daily_append`, `memory_remember`. `vault_move` is **excluded**: vault restructuring stays human-approved through the review queue (ADR-020). Enforcement is the **existing dual allowlist**, unchanged and now covering writes: the subprocess is spawned as `axon mcp --tools <csv>` so it *physically lacks* every unlisted tool (server side), and `--allowedTools mcp__axon__<tool>…` gates the client side. **ADR-017 blocker 1 (a killed mid-run agent could half-finish multi-note work):** resolved by per-tool atomicity — each write tool call is atomic (NFR-06) and idempotent (managed-block patch, create-if-absent, append), so a budget kill leaves a *prefix of completed, individually-consistent writes*, never a half-edited note, and a re-run converges. No journal, staging vault, or rollback is introduced; this matches how the deterministic automations already treat cross-note edits (each note independent). **ADR-017 blocker 2 (MCP tools have no dry-run story):** resolved by a **server-enforced report-only mode** — a new `Deps.DryRun` on the MCP server, threaded from `axon run <automation> --dry-run` through the adapter as `axon mcp --tools <csv> --dry-run`; each write method runs full validation, computes the change, and returns `{would: …, applied: false}` **without** calling the vault mutation, so the subprocess literally cannot write in dry-run regardless of model behaviour. The honest cost: a dry-run of a write-capable agentic automation *spawns the model and spends tokens* (a real preview requires a real run) — fully ledgered and chokepoint-governed, surfaced in the run summary, and an occasional operator action rather than the scheduled path. **Demonstrator:** **compaction** (already agentic — it reads backlinks before distilling) now writes its distilled summary via `vault_patch` into the target note's `axon:summary` block on its agentic path; its `agentic: false` one-shot + deterministic-Go write stays the fallback and degradation target unchanged, so a fresh clone with agentic off behaves exactly as today (S8). Knowledge-digest and every other automation are untouched.
**Why:** The write tools already exist, are atomic and wikilink-safe, and serve the interactive Claude Code path; the dual allowlist already exists. The only genuinely new machinery is the report-only server mode and the decision to let an automation request write tools — both small, both server-enforced. Tool-driven writes unlock patterns a one-shot cannot express (read a cluster of notes, decide which managed blocks to update across several), while cardinal rule 2 holds by construction (managed-block-scoped or additive tools only; no `vault_move`). Rejected: a transactional staging buffer with commit-at-end (a large new mechanism contradicting the per-tool-atomic model AXON already uses; per-tool atomicity + idempotent convergence gives an adequate, simpler guarantee); including `vault_move` (autonomous vault restructuring is exactly the human-approved operation); making `--dry-run` estimate-only for these runs (leaves ADR-017's dry-run gap open — the whole point is a real preview).
**Trade-offs:** an agentic-write automation is non-deterministic where its deterministic-Go predecessor was exact — mitigated by keeping the `agentic:false` path as the always-available fallback and by managed-block scoping. A dry-run now costs tokens for write-capable agentic automations (documented; still governed by the chokepoint and budget_tokens). A budget kill can leave some target notes updated and others not — recoverable by re-run, never internally inconsistent. Supersedes ADR-017's "write tools in v1 — rejected" for opted-in automations; read-only remains the default for everything that does not request writes. (Spec: `docs/internal/superpowers/specs/2026-07-04-agentic-write-tools-design.md`; FR-105…FR-107.)

### ADR-021 — Session memory via a recording hook and a distilling automation *(accepted — built)*
**Decision:** Capture what vault sessions decided without ever calling a model from a hook. The **Stop hook** becomes a deterministic recorder: when `memory.capture_sessions` is enabled (pointer-default-ON, like `memory.inject`), it upserts `{session_id → transcript_path, last_stop}` into an `automation_state` JSON row — paths only, never content, every error silent. A new **`session-distill` automation** (every 2 hours) drains sessions idle ≥ 30 minutes: reads the transcript JSONL (user + assistant text only, tail-capped), applies redaction, and makes **one classify-tier chokepoint call per session** (local-routable per ADR-015, `ValidateOutput`-guarded) extracting up to 3 `decision|lesson|preference` items or NONE; each becomes `identity.Remember(…, Source: "session")` — the exact entry format memory-distill already produces and compacts, so provenance stays legible and curation is inherited. Sessions are tried **once ever** (mark-seen-after-attempt, capped sets); a budget defer leaves the remainder pending for the next tick.
**Why:** The identity layer answers "who am I working with" but forgot "what did we decide" — the highest-value facts surface in conversation, not daily notes (memory-distill's input). The recorder/distiller split is forced by two standing rules: hooks make no model calls and never block, and every model call goes through the chokepoint. Stop fires per turn, hence upsert + idle threshold rather than distill-on-fire. Rejected: distilling inside the hook (both rules violated); SessionEnd wiring (initially deferred; adopted as FR-104 — SessionEnd marks a session immediately ready via a sticky `ended` flag, the idle threshold remaining the crash fallback); storing transcript text in SQLite (NFR-14 — paths only); retry loops for failed sessions (one try, manual `memory_remember` as recovery).
**Trade-offs:** per-turn tiny DB upserts during active sessions; a 30-minute delay before a long session's insights land; transiently failed distills are not retried. NFR-14 posture: vault sessions only (per-vault hook wiring), redaction before the model and before writes, `capture_sessions: false` for stricter profiles, `allowed_automations` excludes the distiller independently, and MEMORY.md remains the human-visible, editable record. (Spec: `docs/internal/superpowers/specs/2026-07-04-session-memory-design.md`; FR-97…FR-99.)

### ADR-020 — Human-in-the-loop review actions on the dashboard *(built)*
**Decision:** The dashboard gains a **Review tab**: `GET /api/review` parses `.axon/review-queue.md` into typed items (link / pair / triage / resurface / info) and `POST /api/review/action` accepts or dismisses one. This **narrowly renegotiates** the dashboard's "never writes the vault" invariant: the server still never calls Claude and never free-form writes — the *only* mutations are review resolutions applied through the same wikilink-safe ops as everything else. Accepted link/pair/resurface proposals append `- [[target]]` to the note's **`axon:links` managed block** (cardinal rule 2: prose untouched; Patch creates the block if absent; idempotent). Accepted triage proposals — upgraded to structured JSON `{folder, tags}` validated at the chokepoint, written as parseable queue lines — perform the wikilink-safe `vault.Move` out of the inbox. Queue lines flip to `- [x] … ✓ applied / ✗ dismissed <date>` via a new `vault.RewriteSystemFile` that **refuses any path outside `.axon/`** (the guard is code, not convention). Mutation POSTs require `Content-Type: application/json` plus an `X-Axon-Review: 1` header — both force a CORS preflight no cross-origin page can pass (the server sends no CORS headers) — on top of the loopback bind and Host-guard (FR-63). Every action emits `review.accept`/`review.dismiss` events. The slice also delivers **FR-64** (`GET /api/export` CSV/JSON of every chart dataset + per-card links), closing the last unbuilt v1 requirement. Logic lives in a new `internal/review` package (vault-only dependency, fully Go-tested; the SPA stays thin — its first POST, no JS test harness needed).
**Why:** Five producers (ADR-016…019 plus the pipeline) feed the queue; a proposal system whose only resolution path is hand-editing markdown leaves the loop open — accepted-link application and triage moves were precisely the wikilink-sensitive operations humans do worst by hand. Rejected: a separate localhost "actions" server (same trust boundary, more surface); free-form link insertion into prose (cardinal rule 2); acting via MCP tools only (the point is a human UI); dismiss-only triage (the queue's most common item would stay inert — hence the structured upgrade).
**Trade-offs:** the read-only invariant is gone in its absolute form — replaced by a structural one (enumerable mutations, all wikilink-safe, `.axon/`-guarded rewriter). Queue rewrite/append races are possible and benign (atomic whole-file writes; producers re-propose via their own memory). Pre-upgrade freeform triage lines stay dismiss-only. Resolved lines older than 7 days compact into `.axon/review-queue-archive.md` on the next resolution write (FR-103), closing the noted future slice. (Spec: `docs/internal/superpowers/specs/2026-07-04-review-actions-design.md`; FR-64, FR-94…FR-96.)

### ADR-019 — Feed subscriptions on the capture pattern, parsed by gofeed *(built)*
**Decision:** A `subscriptions` automation polls config-declared RSS/Atom feeds hourly (ADR-016's poll pattern): feed XML fetched through the existing egress-policied, SSRF-guarded `HTTPFetcher`; parsed by **`github.com/mmcdole/gofeed`** (the one new dependency — pure-Go leaf, justified because the stdlib has no feed parser and real-world feeds are non-conformant in exactly the ways gofeed tolerates: RSS 0.9–2.0/Atom/JSON Feed, chaotic dates, encodings); new items ingested through the standard pipeline with `subscriptions.enrich` (heuristic default | claude on the routine tier). Volume is controlled structurally: **subscribe-from-now** (a feed's first tick marks current entries seen, ingests nothing), a per-feed `max_per_tick` cap (default 5), a capped seen-state JSON row in `automation_state`, and **mark-seen-after-attempt** (an item is tried exactly once; failures surface in the run summary and events, with explicit `axon ingest` as the retry path). Feed-level failures never abort other feeds. Downstream needs nothing: items become ordinary knowledge notes that the agentic digest reads, the resurfacer vectors, and the dashboard charts.
**Why:** The capture funnel (ADR-016) covers deliberate pulls; subscriptions cover the standing sources a research assistant should watch — and the agentic knowledge-digest (ADR-017) is only as good as the material that reaches the knowledge base. All the hard parts already exist (fetcher policy, pipeline dedupe/enrichment, scheduler, state rows); the only genuinely new machinery is feed parsing, which is precisely the wheel not worth reinventing. Rejected: a hand-rolled RSS2/Atom parser (silent failure on malformed feeds; date-parsing bug farm); full backfill or newest-N on subscribe (flood or arbitrariness); per-item failure memory with retries (unbounded state, hourly spam).
**Trade-offs:** a transiently-failed item is lost unless explicitly re-ingested; feeds are managed by the `axon subscribe` CLI (FR-100) or by editing config.yaml. Polling is conditional (ETag/304, FR-101). (Spec: `docs/internal/superpowers/specs/2026-07-04-subscriptions-design.md`; FR-91…FR-93, FR-100, FR-101.)

### ADR-018 — The proactive layer: deterministic briefing with a local-routable narrative, and vector resurfacing with proposal memory *(built)*
**Decision:** Two new automations make AXON come to the user. **`briefing`** (daily, once-per-day date cursor) writes an `axon:briefing` managed block into `Daily/<date>.md` (heartbeat's ensure→Patch pattern): deterministically assembled facts — notes changed (new `db.NotesUpdatedSince`), new sources, automation activity, review-queue pending, budget state — always; plus a 2–4 sentence narrative from **one one-shot `routine`-tier call** through the chokepoint, which ADR-015 makes local-routable (effectively free with a local model configured) and ADR-017's `budget_tokens` caps; on budget defer the briefing degrades to facts-only, never a failed run. The SessionStart hook injects a **one-line pointer** to the block when today's exists (deterministic, error-silent). **`resurfacer`** (weekly, no model call) computes mean-chunk-vector cosine between recently-touched notes (≤7 days) and dormant ones (≥90 days) — the similarity machinery is **extracted from the dashboard graph's unexported `similarityEdges` into shared exported db primitives** — and proposes the top pairs (≥0.75) into the review queue, excluding already-linked pairs and anything in its **persistent proposal memory** (an `automation_state` JSON row, the pattern capture introduced), so a pair is never re-proposed.
**Why:** The system was entirely reactive — it maintained the vault but never surfaced anything. The briefing is the cheapest possible orientation loop: the facts are free DB reads, the narrative rides the cheapest adequate tier (frugality by construction), and the pointer keeps sessions lean instead of spending hundreds of tokens injecting prose one read away. Resurfacing is the spaced-serendipity function that defines a second brain, and it needs no model at all — the vectors already exist. Rejected: agentic briefing synthesis (daily frontier spend for facts the queries already know); injecting the full block at SessionStart; a model-phrased resurfacer rationale (the similarity + dates are the rationale).
**Trade-offs:** "changed yesterday" is as fresh as the last reindex (day-granular `updated`); brute-force recent×dormant cosine is bounded by a 50-recent cap, the graph's existing 1500-note ceiling, and weekly cadence. Proposal memory grows (capped at 500 newest pairs). The link-suggester adopted the same proposal memory (FR-102, `link-suggester:proposed`, shared helpers), closing the noted follow-up. (Spec: `docs/internal/superpowers/specs/2026-07-04-proactive-layer-design.md`; FR-88…FR-90.)

### ADR-017 — Agentic automations through the chokepoint with streaming per-turn budget enforcement *(built)*
**Decision:** Allow opted-in automations to run Claude headlessly **with AXON's own MCP tools**: the adapter's agentic shape is `claude --print --output-format stream-json --max-turns <N> --tools "" --strict-mcp-config --mcp-config <inline: axon mcp --tools <csv>> --allowedTools mcp__axon__<tool>… --no-session-persistence --setting-sources ""`. Doc 08's precondition — per-turn budget enforcement — is met with a **streaming kill-switch**: the adapter accumulates real usage from each turn's stream-json event and kills the process group the moment the run's token cap (`automations.<name>.budget_tokens`, wired to runtime by this ADR after being display-only) is exceeded; the chokepoint ledgers the **accumulated real usage** on every path, including kills (`token.run_budget_kill` event + `:failed` row). Tool access is **read-only in v1** (`vault_search`, `vault_read`, `vault_links`, `knowledge_search`, `tokens_status`) and enforced on **both sides of the wire**: `--allowedTools` client-side and a new `axon mcp --tools <csv>` server-side filter, so the subprocess MCP server physically lacks everything else. Writes stay in the automations' deterministic Go code (wikilink-safe managed-block patches), preserving the engine's "never leave a half-edited note" guarantee and trivial dry-run semantics. Agentic calls require the Claude provider (local models cannot drive MCP; synthesis is Claude by ADR-015 validation). v1 opts in **knowledge-digest** (reads the week's sources instead of a count) and **compaction** (checks backlinks before distilling), each keeping its one-shot prompt as the `agentic: false` fallback and the degradation path.
**Why:** One-shot automations cap out at "summarize what Go handed you" — knowledge-digest literally received a source *count*. Tool use upgrades the entire automation pattern (retrieve-then-synthesize with grounded wikilinks) using infrastructure AXON already owns: the MCP server, the WAL/busy-timeout multi-process DB story, and the chokepoint. Rejected: post-hoc-only accounting (a run could overshoot its cap within allowed turns — fails doc 08's precondition); `--max-budget-usd` (dollar-denominated, meaningless on subscription); write tools in v1 (a killed mid-run agent could half-finish multi-note work, and MCP tools have no dry-run story yet); hook-based guarding (unnecessary — with `--tools ""` there are no built-in tools to guard).
**Trade-offs:** agentic runs cost multiple turns of frontier-tier tokens — bounded by turn caps, the now-live budget_tokens, the kill-switch, and budget-guard; P3 already moved cheap work to local tiers. The stream-json schema is CLI surface that can drift (isolated in one adapter function, like parseClaudeJSON). Activating budget_tokens is a behavior change for one-shot automations (previously-dead config now defers oversized calls; starter values are generous). Supersedes doc 08 §3's "headless automations deliberately do not use tools" for opted-in automations; the inert shape remains the default for everything else. (Spec: `docs/internal/superpowers/specs/2026-07-03-agentic-automations-design.md`; FR-84…FR-87.)

### ADR-040 — Watch-folders: polled, allow-listed, move-in ingress *(accepted — built)*

**Status:** Accepted (2026-08-21). FR-208…FR-209; spec in
`docs/internal/superpowers/specs/2026-08-21-watch-folders-design.md`. Graduates
docs/20 E1.

**Context:** Everything AXON ingests today either lives in the vault
(`00-Inbox`, swept by the `capture` automation) or is a URL the owner handed
it. `docs/20` E1 asks for a third path: drop a file in a folder outside the
vault and have it flow in without opening Obsidian. That is the first time the
daemon would read host directories the owner named in config — a new **ingress
boundary**, and the criteria that let the three preceding slices skip an ADR
(no new sink, no new model path, no new egress, no schema change) say nothing
about ingress.

The ingestion constitution (`docs/17`) already binds this: opt-in and off by
default, explicitly listed rather than discovered, content treated as data and
never as commands, archive rather than delete.

**Decision:** (1) **Polled by `capture`, not watched.** Watched folders are
swept on the existing `capture` tick (default every 5 minutes), reusing its
schedule, change-gate, failure memory and review-queue reporting. No
`fsnotify` dependency, no new goroutine lifecycle, no new automation. The
cost is latency measured in minutes, which is the right trade for a
drop-box. (2) **Explicitly listed, never discovered.** `capture.watch_folders`
is a list of absolute paths; there is no recursion into subdirectories and no
scanning of a parent. Config-load validation refuses relative paths, `..`,
any path inside the vault (which would loop against `00-Inbox`), and a
deny-list of roots that must never be bulk-ingested (`$HOME` itself, `/`,
`/etc`, `~/.ssh`, `~/.aws`, `~/.config`, `~/Library`). A folder that is merely
absent or unreadable at runtime is skipped with a doctor warning rather than
failing config validation, so an unmounted volume cannot break
`axon config validate`. (3) **Move in, then reuse everything.** An eligible
file is moved into `00-Inbox`, after which the shipped capture flow ingests
and archives it unchanged — no new archive logic, and no per-folder
seen-ledger, because a moved file cannot be reprocessed. Nothing is destroyed:
the file lands in the vault archive and stays recoverable. `os.Rename` falls
back to copy-then-remove across filesystems. (4) **Three refusals the inbox
never needed.** Symlinks are skipped — the inbox is a place the owner puts
things deliberately, while a watched folder may contain links the owner never
made, and following one would read its target (`~/.ssh/id_rsa`) into the vault
and the model. Files younger than a settle window are skipped, so a download
in progress is not ingested truncated. And the per-tick move count is capped,
so a folder holding thousands of files cannot stall a tick.

**Consequences:** the capture change-gate must fingerprint the watched folders
as well as the inbox — `DetectChange` runs before `Run`, so a fingerprint
covering only `00-Inbox` would skip the tick and the sweep would never
execute, leaving a feature that looks correct and does nothing. Watch-folders
inherit every downstream property of capture for free (kind classification by
extension, content hashing, redaction, NFR-05 data-not-commands, archive on
success). Per-folder kind hints were considered and rejected as a second
source of truth for classification that can disagree with the first. The
`fsnotify` option stays available if minutes-latency ever proves wrong, and
this decision does not foreclose it.

### ADR-041 — Outbound notifications: config-named targets, no IP guard, best-effort delivery *(accepted — built)*

**Status:** Accepted (2026-08-21). FR-210…FR-211; spec in
`docs/internal/superpowers/specs/2026-08-21-notifications-design.md`. Graduates
docs/20 B1.

**Context:** Everything AXON sends outward today is a *pull the owner or an
automation initiated* — an ingest fetch, a Claude call, an Ollama request.
`docs/20` B1 asks for the first **push**: the daemon telling the owner that
something happened, on its own initiative, to a third-party host. That is a
new egress shape, and the constitution's rule 2 ("egress passes the policy
engine or it does not happen") has to be interpreted for it rather than
reused verbatim, because the policy engine was written for ingest.

Two facts made that interpretation necessary rather than optional. The default
`egress_allowlist` is `["localhost", "*"]` — a wildcard — so treating it as
*the* guard would be vacuous on a default personal install. And
`ingestion.BlockedIPReason` refuses loopback and private addresses, which is
exactly where a self-hosted ntfy lives.

**Decision:** (1) **The configured target is the allow-list.** `notify.url` is
a single explicit URL; AXON sends there and nowhere else. The host must
**additionally** pass `egress_allowlist`, so a work profile's strict
`["localhost"]` still refuses a public host — but the wildcard default never
stands alone as the only check, because the URL had to be named in config to
exist at all. (2) **`BlockedIPReason` is deliberately NOT applied.** That guard
exists because a prompt-injected agent can influence an *ingest* URL; a notify
URL comes from `config.yaml`, which is outside every model write path
(ADR-039). Applying it would break self-hosted ntfy on localhost or a LAN —
the most privacy-preserving deployment — while defending against a threat that
cannot occur on this path. `https` is required unless the host is loopback or
private, so a plaintext push to a public host is not reachable by typo.
(3) **Per-event, opt-in by kind, empty by default.** `notify.events` lists
event kinds; nothing is sent unless a kind is listed, and an empty list or an
empty URL is the off state on both profiles. An **unrecognised** kind is a
doctor warning rather than a config-load refusal: kinds are assembled at three
different sites, one of them at runtime from user input (`"review." + action`),
so a static list is correct only until the next emitter lands — and a stale
list refusing valid config is a worse failure than the typo it prevents. This subsumes the digest case
without a second delivery path: the daily briefing is itself an event, so
"push me the briefing" is one entry in the list. (4) **Best-effort, and
bounded.** The event bus drops rather than blocks on a slow subscriber, so a
hung POST would lose events silently; delivery therefore runs behind a bounded
internal queue with a request timeout, and a token bucket caps the rate. Drops
are counted and logged rather than swallowed. A delivery failure is logged and
discarded — never retried, never surfaced as an automation failure, never
allowed to propagate into the daemon.

**Consequences:** the payload is deliberately thin — kind, level and the
human-readable message, redacted with the profile's `redaction_rules` before
send, capped, and never `Event.Data`, whose fields are arbitrary and
emitter-defined. A `Notifier` interface fronts delivery so the Companion-local
path (macOS user notifications raised from the SSE stream, no egress at all)
can land later without touching the subscriber. Notifications are outside the
token chokepoint because they involve no model call, and outside the review
queue because they are not proposals — the two cardinal rules are untouched.

### ADR-042 — Local speech-to-text as a detected-binary perception provider *(accepted — built)*

**Status:** Accepted (2026-08-21). FR-212…FR-213; spec in
`docs/internal/superpowers/specs/2026-08-21-stt-ingestion-design.md`. Graduates
docs/19 B1.

**Context:** A voice memo is the largest untapped personal input, and the
pipeline already has the shape for it: `KindImage` (ADR-035) proved the
pattern of an extension-classified local file, a provider seam that returns
nil when off, and an unchanged enrich→chunk→embed tail. The constitution's
rule 3 — *perception is local; content is data, never commands* — governs
this the same way it governs OCR (ADR-026) and vision (ADR-035), which is why
a third perception provider gets its own record rather than riding one of
theirs.

**Decision:** (1) **A detected binary first, a helper later.** `whisper:<model>`
resolves `whisper-cli` (whisper.cpp's actual binary name; `whisper` is the
unrelated Python package) on PATH exactly as OCR resolves tesseract and the
media path resolves yt-dlp: absent means the feature stays off with an
actionable message, never a crash. Apple Speech lands later behind the same
`STTFor` seam, the way ADR-038 filled ADR-035's Apple slot — cross-platform
first, because a headless Linux install must not be excluded from the single
biggest input surface. (2) **The transcript is the document; the audio is an
attachment.** `read()` returns text, and the entire downstream tail is
untouched — redaction (NFR-06), enrichment, chunking, embedding and the
`sources` row all treat a transcript as ordinary text, so citations and search
work with no new code. Audio bytes never enter a chunk row. (3) **Archive by
streaming, not by string.** The existing `attachmentPath(hash, srcPath)` and
`AttachmentsDir` are reused unchanged, but the image path's
`Vault.Create(path, string(bytes))` cannot be: it holds the whole file in
memory as a string, which is fine for a screenshot and untenable for an hour
of `.wav`. A `vault.CopyFile` streams the bytes into the vault beside the
existing wikilink-safe writers. (4) **Two non-fatal refusals, reusing H1's
precedent.** No provider configured, or a recording past the duration cap,
routes to `writeCapturedNote` — the same flagged `00-Inbox` note a caption-less
media URL already produces. The file is archived, the reason is recorded, the
run succeeds, and zero model calls happen.

**Consequences:** transcription is CPU-bound and slow, so it is bounded twice —
a configurable `stt.max_minutes` for the semantic limit (transcription speed
varies enormously by machine and model, so this one genuinely differs per
install) and a hard byte cap in code for the mechanical one, checked before
anything is read. `KindAudio` joins the `AllowLocalFiles` guard, so the MCP
tool stays URL-only and a prompt-injected agent cannot transcribe arbitrary
host audio. Diarisation is deliberately excluded: speaker labels change the
note's structure and the extraction that reads it, which is a different
feature. B2 (meeting notes with action extraction) rides this seam but is its
own slice.
