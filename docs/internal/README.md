# docs/internal — how AXON is built

These are the documents the project is built from: the contract, the design
decisions, and the plans. They are written for whoever is changing AXON, human
or agent, and they assume you know the codebase. **If you want to use AXON,
start with the [README](../../README.md) and the [guide](../GUIDE.md)
instead.**

## The design in one screen

The vault (plain Markdown) is the durable memory; the `axon` daemon is the
runtime around it; Claude does the reasoning and Ollama the embeddings. The
daemon owns one SQLite file per profile — derived from the vault and fully
rebuildable with `axon reindex` — plus the ingestion pipeline, the scheduler,
the token chokepoint, an MCP server of wikilink-safe tools, and the embedded
dashboard.

![AXON system architecture](../diagrams/architecture.svg)

The principles every change is held to:

- **Local-first.** All state on the user's disk.
- **The vault is the source of truth.** Databases are derived and disposable.
- **Token frugality is a feature.** Measured, budgeted, justified; local
  models for the cheap work.
- **Deterministic where it matters.** Budgets, redaction, egress allow-lists
  and wikilink integrity are enforced by code and hooks, never by asking the
  model nicely.
- **Observable.** Nothing happens silently.

The two rules no change may break are in [`CLAUDE.md`](../../CLAUDE.md): no
model call bypasses the token manager, and no vault change bypasses the
wikilink-safe helpers. More diagrams are in [`../diagrams/`](../diagrams/).

## The documents

Read in this order:

| Doc | What it is |
|---|---|
| [00 — Research & best practices](00-research-and-best-practices.md) | The "why" behind the decisions. |
| [01 — PRD](01-prd.md) | Vision, goals (G1–G7), users, success criteria (S1–S9). |
| [02 — Architecture](02-architecture.md) | Module boundaries, data flow, and every ADR. |
| [03 — Requirements](03-requirements.md) | The numbered contract (FR / NFR). When anything conflicts, this wins. |
| [04 — Data model & config](04-data-model-and-config.md) | Vault layout, database schema, frontmatter, config reference. |
| [05 — Knowledge ingestion](05-component-knowledge-ingestion.md) | Fetch → extract → redact → chunk → embed → index. |
| [06 — Automation engine](06-component-automation-engine.md) | The run lifecycle, the change gate, the built-in set. |
| [07 — Context & token manager](07-component-context-token-manager.md) | The chokepoint every model call passes through. |
| [08 — Agent bridge & MCP](08-component-agent-bridge-mcp.md) | The tools Claude clients get, and the hooks. |
| [09 — Dashboard & observability](09-component-dashboard-observability.md) | The local web dashboard and its event stream. |
| [10 — Installer & bootstrap](10-component-installer-bootstrap.md) | `axon init`, prerequisite checks, profiles. |
| [11 — Build roadmap](11-build-roadmap.md) | The original 1.0 plan and its acceptance gates. Complete. |
| [12 — Personal memory & onboarding](12-component-personal-memory-and-onboarding.md) | The identity layer (USER / SOUL / MEMORY). |
| [13 — Multi-client & Claude Desktop](13-component-multi-client-claude-desktop.md) | Wiring more than one Claude client. |
| [14](14-roadmap-1.1.md) · [15](15-roadmap-1.2.md) · [16](16-roadmap-1.2.5.md) · [17](17-roadmap-1.3.md) | The 1.1, 1.2, 1.2.5 and 1.3 plans. All shipped; kept as the record of what was decided. |
| [18 — Companion](18-component-companion.md) | The macOS menu-bar app: pointers to its PRD and contract. |
| [19 — Roadmap: second brain](19-roadmap-second-brain.md) · [20 — Roadmap: AI OS](20-roadmap-ai-os.md) | Forward candidates. Nothing in them is scheduled until it graduates. |
| [21 — Roadmap: macOS 27](21-roadmap-macos27.md) | The macOS 27 adoption plan. |

Also here:

- [`superpowers/`](superpowers/README.md) — the per-slice design specs the ADRs cite, and recent execution plans.
- [`archive/`](archive/) — superseded planning notes, kept for history.

Elsewhere, and still internal in nature: [known issues and triage](../ISSUES.md),
the [Companion PRD](../Axon%20Companion%20%E2%80%94%20PRD.md), and the
[production-readiness audit](../PRODUCTION-READINESS.md) from July 2026.
