# Using AXON from Claude

AXON gives Claude apps tools for searching and safely updating your vault.
This page covers the two apps it can be wired into.

## Claude Code

`axon init` wires the vault's `.claude/` so Claude Code (opened in the vault) gets:

- **MCP tools** (server `axon`, launched via `.claude/.mcp.json`):
  `vault_search`, `vault_read`, `vault_write`, `vault_patch`, `vault_move`
  (wikilink-safe rename), `vault_links`, `vault_related` (most-similar notes by
  embedding, read-only/zero-token), `daily_append`, `memory_remember`,
  `knowledge_ingest`, `knowledge_search`, `vault_ask` (grounded RAG answer
  with citations), `tokens_status`, `metrics_query`, `automations_list`,
  `automations_run`. There is no `vault_delete` and no `vault_merge` (merge is
  user-approved through the review queue only).
- **Hooks** (`settings.json`, each a thin `axon hook` call):
  - `SessionStart` injects a budget + inbox + review-queue status block (no model
    call).
  - `PreToolUse` **blocks** raw deletes and link-breaking renames/edits, steering
    you to `vault_move`/`vault_patch`.
  - `PostToolUse` / `Stop` are advisory.
- **A plugin** — skills (`ingest-url`, `run-daily-log`, `triage-inbox`,
  `suggest-links`, `weekly-review`) and subagents (`librarian`, `summariser`,
  `triager`), plus a `CLAUDE.md` encoding the vault schema and the wikilink-safety
  rules.

You generally don't run `axon mcp` yourself — Claude Code launches it. To test the
server manually it speaks JSON-RPC over stdio.

## Claude Desktop

AXON ships one MCP server (`axon mcp`); any MCP client can launch it. Register it
with Claude Desktop ([Component 13](../internal/13-component-multi-client-claude-desktop.md)):

![AXON multi-client wiring](../diagrams/multi-client.svg)

```bash
axon mcp install --client desktop          # merge into claude_desktop_config.json
axon mcp install --client desktop --print  # preview the JSON, write nothing
axon mcp install --client code             # (re)generate the project .claude/ wiring
```

- The merge is **non-destructive** — other MCP servers and unknown keys are
  preserved; AXON only adds/updates its own `axon` entry. An unparseable existing
  config is refused (use `--print` and merge by hand) rather than overwritten.
- The entry is **profile-scoped**: it carries `--profile`, the absolute config
  path and the profile's `CLAUDE_CONFIG_DIR`/`AXON_HOME`. Restart Claude Desktop
  to load the tools.
- **Be aware of the reduced guarantees.** Claude Desktop gets AXON's **tools**
  (vault, knowledge, tokens, automations, memory) but **not** the `SessionStart`
  profile injection, the `PreToolUse` guard over Desktop's built-in file editing,
  the skills/subagents, or the headless `claude -p` automations — those are Claude
  Code only. Because every AXON tool is wikilink-safe **in the server**, vault
  safety for AXON operations still holds; the guidance is simply: **do all vault
  edits through the AXON tools.**

`axon doctor` reports each client: whether AXON is registered (and for which
profile), and Desktop's tools-only note.

The config path is resolved per OS (macOS `~/Library/Application Support/Claude/`,
Windows `%APPDATA%/Claude/`, Linux `~/.config/Claude/`); set `AXON_DESKTOP_CONFIG`
to override it (e.g. for testing).

---

*For design rationale and component specs, see the rest of [`docs/`](.) — the PRD
(01), architecture + ADRs (02), requirements (03), data model & config (04), and
the built component specs (05–10, 12, 13).*

[← Back to the guide](../GUIDE.md)
