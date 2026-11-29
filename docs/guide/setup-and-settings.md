# Setup and settings

What setup does, where AXON keeps its settings, and how to change them. If
you have not installed AXON yet, start with the
[quickstart](../QUICKSTART.md) (Mac) or the [install guide](../../INSTALL.md).

## What setup does

Installing runs setup for you. You can run it again at any time; it only adds
what is missing and never overwrites your notes or settings.

```bash
axon doctor     # check that everything AXON needs is in place
axon init       # set everything up; safe to repeat
```

`axon init` works through these steps, marking each ✓ (done), ↻ (already
there), ⚠ (warning) or ✗ (failed):

1. Reads your settings and checks they are valid.
2. Checks what AXON needs is installed (the same checks as `axon doctor`).
3. Creates AXON's own folder, `~/.axon/profiles/<name>/`, for its database,
   logs and exports.
4. Creates the database.
5. Checks the model used for search is available.
6. Adds the standard folders, folder notes and templates to your vault, but
   **only where they are missing**.
7. Prepares the vault for Claude Code (a `.claude/` folder; see
   [Using AXON from Claude](claude-clients.md)).
8. Adds dashboard notes you can open inside Obsidian, in `.axon/dashboards/`.
9. Builds the index of your notes and the links between them.
10. Reports what it created and what was already there.

Settings are read from `~/.axon/config.yaml`, and secrets from `~/.axon/.env`,
whichever folder you run `axon` from. Use `--config` or `--env` only to point
at files kept somewhere else.

### What your vault looks like afterwards

```
<vault>/
  00-Inbox/         01-Projects/   02-Areas/   03-Resources/{,Knowledge/}   04-Archive/
  Daily/  MOCs/  Templates/
  .axon/            AXON's working files: exports, dashboards, the review queue
  .claude/          what Claude Code needs to work with this vault
```

The two folders starting with a dot are hidden in Finder and in Obsidian.

## Changing settings the easy way

`axon configure` changes the common settings for you. Run by itself it shows a
menu. Or name the change:

```bash
axon configure                                   # a menu
axon configure limits daily 2000000              # the daily token limit
axon configure automations knowledge-digest off  # switch an automation off
axon configure models synthesis claude-opus-4-8  # which model a tier uses
axon configure embeddings apple --reindex        # use Apple's on-device model for search
axon configure embeddings ollama --model nomic-embed-text --dim 768 --reindex
```

Changing the model used for search means every note has to be processed
again. `axon configure` does the whole job in one go: it saves the setting,
prepares the new model, and re-processes your notes (it asks first; `--reindex`
says yes in advance).

## The two settings files

Everything AXON does is controlled by two files in `~/.axon/`.

### `config.yaml`: the settings

Setup creates this file. It is plain text; open it in any editor. (To keep
your whole AXON folder somewhere other than `~/.axon`, set `AXON_HOME`.)

Most people only ever touch a handful of values:

```yaml
profiles:
  personal:
    vault_path: "~/Notes/Personal"          # 1. where your Obsidian vault is
    data_dir:   "~/.axon/profiles/personal" # 2. where AXON keeps its own files (outside the vault)
    claude:
      auth_mode: subscription               # 3. subscription | enterprise | api_key
      config_dir: "~/.axon/profiles/personal/claude"
      oauth_token: env:CLAUDE_CODE_OAUTH_TOKEN  # 4. the NAME of a secret kept in .env
    embeddings:
      model: nomic-embed-text               # 5. the model used for search; must match what Ollama has
      dim: 768
    limits:
      daily_tokens:  1_500_000              # 6. your daily and weekly limits
      weekly_tokens: 8_000_000
```

Everything else (the dashboard's port, search depth, site rules, automations)
has sensible defaults. `axon.config.example.yaml` in the source code shows
every setting with a comment.

You can read and change single values without opening the file:

```bash
axon config validate                               # check the file is valid
axon config get limits.daily_tokens                # read one value
axon config set models.synthesis claude-opus-4-8   # change one value
```

`axon config set` changes only that value, keeps your comments and layout, and
refuses a change that would make the file invalid.

### `.env`: the secrets

Passwords and sign-in codes never go in `config.yaml`. That file only holds
their *names*, written `env:NAME` (kept in `.env`) or `keychain:NAME` (kept in
your Mac's keychain). AXON looks the real value up when it needs it, and never
writes it to a log or sends it to a model.

`~/.axon/.env` is a plain text file with one secret per line:

```
CLAUDE_CODE_OAUTH_TOKEN=sk-ant-oat01-…   # from `claude setup-token`
```

### Which setting wins

If the same setting is given in more than one place, this is the order, first
wins: an option on the command line, then an `AXON_…` environment variable,
then your profile's entry in `config.yaml`, then AXON's built-in default.

To choose a profile, use `--profile <name>` or set `AXON_PROFILE`.

## Letting background jobs use Claude

AXON's scheduled jobs run with nobody at the keyboard, so they need a
long-lived sign-in of their own:

```bash
claude login          # your normal sign-in (once)
claude setup-token    # prints a code that lasts about a year
```

Paste the code into `~/.axon/.env`, after `CLAUDE_CODE_OAUTH_TOKEN=`. The
[quickstart](../QUICKSTART.md) shows how, step by step.

> **Do not set `ANTHROPIC_API_KEY`** if you sign in with a subscription or an
> enterprise login. While it is set, Claude Code uses that key and bills it,
> instead of using your plan. `axon doctor` warns you if it finds one.

## Choosing which models do the work

Two parts of AXON can run on a model on your own computer instead of using
Claude. For each there is an Ollama option and an Apple option, for machines
where Ollama is not available or not allowed.

**Search by meaning** (`embeddings.provider`):

| Option | What it needs |
|---|---|
| `ollama` | Ollama, with any embedding model. The default. |
| `apple` | A Mac with Apple silicon. Nothing to download and nothing left running; setup builds a small helper once. |
| neither | Search still works by matching words. Search by meaning catches up when a model becomes available. |

**The simpler jobs** (`models.classify` and `models.routine`):

| Option | What it needs |
|---|---|
| a Claude model name | Nothing extra. The default. |
| `"ollama:<chat model>"` | Ollama, with a chat model. Works for both tiers. |
| `"apple"` | macOS 26 or later with Apple Intelligence switched on. **Classify tier only.** `axon doctor` checks it is available. |
| `"apple:system"` | macOS 27 or later. Classify tier, through Apple's `fm` tool, with real usage figures. |
| `"apple:pcc"` | Apple's Private Cloud Compute. Needs `models.pcc_enabled: true`. Can also do the routine tier. You opt in; it has its own usage allowance; if it cannot be reached, AXON uses your fallback. |

True in every setup:

- **The most demanding tier, synthesis, always uses Claude.** So do the jobs
  where Claude looks things up for itself, because local models cannot use
  AXON's tools.
- **Local use is recorded but free.** It shows in your usage history with no
  cost, and never counts against your limits.
- **If a local model fails**, `models.local_fallback` decides what happens:
  `claude` (the default) uses Claude instead, within your budget; `fail`
  reports the error.
- `models.apple_helper` lets you point at Apple's helper in another place, if
  your organisation manages such things centrally.

### Ready-made setups

```yaml
# 1) Default: Ollama for search, Claude for everything else
embeddings: { provider: ollama, model: nomic-embed-text, dim: 768 }
models:     { classify: claude-haiku-4-5, routine: claude-sonnet-5, synthesis: claude-opus-4-8 }

# 2) Frugal: Ollama also does the simpler jobs (free, works offline)
models:
  classify: "ollama:qwen3:8b"
  routine:  "ollama:qwen3:8b"
  synthesis: claude-opus-4-8

# 3) Apple only: no Ollama anywhere (Apple silicon; classify needs macOS 26+
#    with Apple Intelligence). Nothing is downloaded, nothing is left running.
embeddings: { provider: apple, model: apple-nlcontextual-v1, dim: 512 }
models:
  classify: "apple"
  routine:  claude-sonnet-5
  synthesis: claude-opus-4-8

# 4) No local models at all: search matches words only; Claude does the rest.
#    Just do not install Ollama. AXON carries on, and `axon doctor` says so.
```

To switch:

```bash
axon configure embeddings apple --reindex     # change the search model and re-process your notes
axon configure models classify apple          # do the classify tier on your Mac
axon doctor                                   # check the choice is available
```

## Rebuilding the index

AXON's database is only an index of your notes. You can rebuild it from the
notes at any time, and nothing is lost by doing so.

```bash
axon reindex               # notes and the links between them
axon reindex --embeddings  # also re-process every note for search by meaning
```

Use the second form after changing the search model, or if `axon doctor` says
notes are still waiting to be processed.

## Moving your vault

```bash
axon vault move ~/Documents/NewVaultLocation
```

This moves the vault and updates everything of AXON's that refers to it: the
`vault_path` setting and the Claude Code files inside the vault. The index
needs no change.

- It will not run while AXON is running. It offers to stop AXON first
  (`--stop-daemon` does that without asking).
- If the new location is on another disk, it checks the copy before removing
  the original.
- The one thing it cannot update is Obsidian's own record of where the vault
  is. In Obsidian, choose "Open folder as vault" once at the new location.

[← Back to the guide](../GUIDE.md)
