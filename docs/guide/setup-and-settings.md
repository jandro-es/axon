# Setup and settings

What `axon setup` does, where AXON's settings live, and how to change them.
If you have not installed AXON yet, start with the
[quickstart](../QUICKSTART.md) (Mac) or the [install guide](../../INSTALL.md).

## What setup does

```bash
axon doctor                      # check prerequisites (claude, ollama, ports, vault writable, stray API key)
axon init                        # provision everything — idempotent and verbose
```

> Settings are read from `~/.axon/config.yaml` and secrets from `~/.axon/.env`
> automatically. Use `--config` or `--env` only to point at files kept
> somewhere else.

`axon init` performs, printing ✓/↻/⚠/✗ for each step:

1. **Resolve & validate** config + the active profile.
2. **Prerequisite checks** (shared with `doctor`).
3. **Data dir** — create `~/.axon/profiles/<name>/{logs,exports,snapshots,claude}`.
4. **Database** — create `db.sqlite` and run migrations.
5. **Embedding model** — verify the model is available in Ollama.
6. **Vault scaffold** — create the PARA layout, folder READMEs and note templates
   **only where missing** (never clobbers your notes).
7. **Claude Code wiring** — write `.claude/CLAUDE.md`, `.mcp.json`, hooks
   (`settings.json`) and the plugin (skills + subagents).
8. **In-vault dashboards** — generate Dataview dashboard notes in `.axon/dashboards/`.
9. **First index** — build the notes mirror + link graph.
10. **Summary** — report what was created vs already present.

Re-running `axon init` is safe: it converges and reports "no changes".

### What the vault looks like after init

```
<vault>/
  00-Inbox/         01-Projects/   02-Areas/   03-Resources/{,Knowledge/}   04-Archive/
  Daily/  MOCs/  Templates/
  .axon/            logs, exports, snapshots, dashboards, review-queue.md
  .claude/          CLAUDE.md, .mcp.json, settings.json, agents/, skills/, plugins/axon/
```

## Where settings live

All behaviour comes from two files: the **config** at `~/.axon/config.yaml` and
the **secrets** file `.env`.

### `config.yaml`

AXON reads `~/.axon/config.yaml` by default (more precisely `$AXON_HOME/config.yaml`,
so it follows an `AXON_HOME` override). It does **not** depend on your working
directory — you can run `axon` from anywhere. Pass `--config <path>` to point at
a different file.

Copy the annotated example out of the cloned repo into that location and edit a
handful of values:

```bash
mkdir -p ~/.axon                               # the AXON home dir
cp axon.config.example.yaml ~/.axon/config.yaml
```

> Prefer a different location? Put the file anywhere and pass `--config <path>`
> to every command (or set `AXON_HOME` to move the whole `~/.axon` tree).

The **≤ 6 values** you typically set per profile:

```yaml
profiles:
  personal:
    vault_path: "~/Notes/Personal"        # 1. your Obsidian vault
    data_dir:   "~/.axon/profiles/personal" # 2. where the DB/logs/exports live (outside the vault)
    claude:
      auth_mode: subscription              # 3. subscription | enterprise | api_key
      config_dir: "~/.axon/profiles/personal/claude"
      oauth_token: env:CLAUDE_CODE_OAUTH_TOKEN_PERSONAL  # 4. secret reference (resolved from .env)
    embeddings:
      model: nomic-embed-text              # 5. must match the Ollama model + its dim
      dim: 768
    limits:
      daily_tokens:  1_500_000             # 6. your token budget (guards plan rate-limit burn)
      weekly_tokens: 8_000_000
```

Everything else (dashboard port, retrieval depth, policy, automations) has sane
defaults in the example file. Validate before you run:

```bash
axon config validate
axon config get limits.daily_tokens          # read a value (profile-relative dotted key)
axon config set models.synthesis claude-opus-4-8   # update one (comment-preserving, re-validated)
```

`config set` edits only the target key, preserves the file's comments and
formatting, and refuses to write a change that would make the config invalid.

### `.env` (secrets only)

Secrets never live in the YAML — they're referenced by name (`env:NAME`, or
`keychain:NAME` for the OS keychain) and resolved at runtime (`env:` from `.env`
or the real environment), never logged or sent to the model.

`.env` is read from `~/.axon/.env` by default (next to the config, and found
regardless of the working directory); pass `--env <path>` to read it from
elsewhere — the service unit records whatever path was in effect at
`axon service install` time.

```bash
cp .env.example ~/.axon/.env
# then edit:
CLAUDE_CODE_OAUTH_TOKEN_PERSONAL=sk-ant-oat01-…   # from `claude setup-token`
```

### Providers: Ollama, Apple on-device, or Claude-only

Two subsystems can run on local models, and each has an Apple on-device
alternative for machines where Ollama is unavailable or not allowed
(corporate policy, no local servers, no model downloads):

| Subsystem | Config key | Ollama | Apple on-device | Neither available |
|-----------|-----------|--------|-----------------|-------------------|
| **Embeddings** (semantic search) | `embeddings.provider` | `ollama` + any embedding model | `apple` — macOS on Apple silicon; a tiny Swift helper compiled once at `axon init`; no server, nothing listening | search degrades to lexical-only (FTS5); vectors back-fill later |
| **Cheap model tiers** (classify / routine) | `models.classify`, `models.routine` | `"ollama:<chat model>"` on either tier | `"apple"` — **classify tier only**; macOS 26+ with Apple Intelligence enabled (`axon doctor` checks availability). On macOS 27+, `"apple:system"` serves classify through the `fm` CLI with measured token usage, and `"apple:pcc"` (requires `models.pcc_enabled: true`) adds a Private Cloud Compute rung that can also serve routine — opt-in, quota-advised, and it degrades to your fallback when PCC is unreachable | leave the tiers on Claude model strings (the default) |

Rules that hold in every setup: **synthesis is always Claude**, agentic runs
require Claude (local models cannot drive MCP tools), and every local call
still passes the token chokepoint — fully ledgered (`cost_usd` null) but
**budget-exempt**. `models.local_fallback` decides what happens when a local
call fails: `claude` (default) falls forward through the normal budget-checked
path; `fail` surfaces the error instead. `models.apple_helper` overrides the
compiled helper's path if you manage binaries centrally.

**Ready-made setups** (`axon configure` drives all of this interactively):

```yaml
# 1) Default — Ollama for embeddings, Claude for all model tiers
embeddings: { provider: ollama, model: nomic-embed-text, dim: 768 }
models:     { classify: claude-haiku-4-5, routine: claude-sonnet-5, synthesis: claude-opus-4-8 }

# 2) Frugal — Ollama also serves the cheap tiers (free, offline, budget-exempt)
models:
  classify: "ollama:qwen3:8b"
  routine:  "ollama:qwen3:8b"
  synthesis: claude-opus-4-8

# 3) Apple-only — no Ollama anywhere (Apple silicon; classify needs macOS 26+
#    with Apple Intelligence). Nothing is downloaded, no server runs.
embeddings: { provider: apple, model: apple-nlcontextual-v1, dim: 512 }
models:
  classify: "apple"
  routine:  claude-sonnet-5
  synthesis: claude-opus-4-8

# 4) Restricted box, no local models at all — lexical-only search, Claude tiers.
#    Simply don't install Ollama; AXON degrades gracefully and doctor says so.
```

Switching the embeddings provider re-embeds the index — run it as one flow:

```bash
axon configure embeddings apple --reindex     # switch + compile helper + re-embed
axon configure models classify apple          # classify tier on-device
axon doctor                                   # verifies Apple FM availability / Ollama reachability
```

### Resolution & precedence

For any setting: **CLI flag → `AXON_*` env → `profiles.<active>` → built-in
default.** Pick the active profile with `--profile <name>` or `AXON_PROFILE=…`.

## Changing settings

`axon configure` is the simple way to change common settings — on a terminal it
opens an interactive menu; in scripts use the subcommands:

```bash
axon configure                                   # interactive menu
axon configure embeddings apple --reindex        # switch to Apple on-device embeddings, re-embed now
axon configure embeddings ollama --model nomic-embed-text --dim 768 --reindex
axon configure models synthesis claude-opus-4-8
axon configure limits daily 2000000
axon configure automations knowledge-digest off
```

Switching the embeddings provider runs the whole chain in one flow: persist
the config, converge (compile the Apple helper or verify the Ollama model),
and re-embed the index (confirmed interactively, `--reindex` in scripts).

## Letting background jobs use Claude

The daemon runs Claude headlessly (`claude -p`) for automations, so it needs a
non-interactive credential:

```bash
claude login          # interactive login for your plan (Max / Enterprise SSO)
claude setup-token    # prints a ~1-year CLAUDE_CODE_OAUTH_TOKEN — copy it into .env
```

> **Never set `ANTHROPIC_API_KEY`** on a subscription/enterprise install — Claude
> Code would prioritise it and bill the API account instead of your plan. `axon
> doctor` warns if it finds one.

## Moving your vault

One command relocates the vault and updates every reference AXON owns —
`vault_path` in the config and the `.claude/` wiring inside the vault; the
search index needs nothing because it stores vault-relative paths:

```bash
axon vault move ~/Documents/NewVaultLocation
```

It refuses while the daemon runs (offers to stop it; `--stop-daemon` in
scripts), verifies cross-filesystem copies before deleting the source, and
reminds you of the one thing it cannot update: Obsidian's own vault bookmark —
use "Open folder as vault" once at the new location.

[← Back to the guide](../GUIDE.md)
