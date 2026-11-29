# Changelog

All notable changes to this project are documented here. The format is based on
[Keep a Changelog](https://keepachangelog.com/), and this project adheres to
[Semantic Versioning](https://semver.org/).

## [Unreleased]

## [1.9.3] — 2026-11-29

**Private by default.** A security release with one change: AXON's database
and data dir are closed to other accounts on the machine. It completes the
set started in 1.9.2. No schema change (stays v7), no new FR or ADR number,
no new built-in automation (still 26).

**On upgrade:** nothing to do. The first `axon start` on this version
tightens an existing install and prints what it changed; `axon doctor`'s new
`data-permissions` check confirms it.

### Security

- **The database is no longer readable by other accounts on the machine.**
  `db.sqlite` holds the text of every note. SQLite created it with the
  process umask, so on an ordinary machine it was `0644`, as were the `-wal`
  and `-shm` files beside it (they take the main file's mode), inside a data
  dir created `0755`. Any other account could read the whole index.
  - New installs: the data dir and its `logs`, `exports` and `snapshots`
    folders are created `0700`, and AXON creates the database file itself,
    `0600`, before SQLite can.
  - Existing installs are repaired by `axon start` (and by re-running
    `axon init`), which says what it changed: the data dir to `0700`, the
    three database files to `0600`. Permissions are only ever reduced, never
    as root, and a failure is reported without stopping the daemon.
  - New doctor check **`data-permissions`**: warns, with the `chmod` commands
    as its fix, if the data dir or a database file is still readable by
    others. Because it carries a fix, `self-check` files it for review too.
  - **One case AXON will not repair by itself:** a `data_dir` that is your
    home folder, the root of the disk, or a folder with the vault inside it.
    Closing a folder that holds other things is not AXON's call. The database
    files are still tightened; doctor warns about the folder and suggests
    giving AXON a folder of its own.
  - Not checked on Windows, where these mode bits do not describe who can
    read a file.

## [1.9.2] — 2026-11-29

**Fail closed.** A security release: three settings or inputs whose wrong
values used to be accepted, and quietly left the owner unprotected, are now
refused. Also in this entry: the two Companion wizard fixes that shipped as
`companion-v0.3.1`, and the documentation reorganisation. No schema change
(stays v7), no new FR or ADR number, no new built-in automation (still 26).

**On upgrade:** AXON will not start if `policy.redaction_rules` contains a
pattern that does not compile, or if `dashboard.host` is anything other than
`127.0.0.1`, `localhost` or `::1`. Run `axon config validate` to check; the
message names the setting and the value. A config that has neither problem
needs nothing done.

### Security

Three settings or inputs whose wrong values used to fail open. **Two of these
change what config AXON accepts:** a config that loaded before may now be
refused at start, with a message naming the setting.

- **A redaction rule that does not compile is refused at config load.** It
  used to be dropped where it was used: the token chokepoint skipped the rule,
  and the SessionStart hook and `session-distill` switched redaction off
  altogether, so text the owner had marked as sensitive went to the model with
  nothing said. `Config.Validate` now compiles every `policy.redaction_rules`
  entry and names the one that fails, noting that Go patterns have no
  lookahead or lookbehind (the usual reason a pasted pattern fails). The two
  consumers also fail closed now, should a bad rule ever reach them another
  way: the hook injects no profile, and `session-distill` fails the run and
  leaves its sessions pending.
- **`dashboard.host` must be loopback.** Only `127.0.0.1`, `localhost` and
  `::1` are accepted, the same names the dashboard's own Host-header guard
  answers to. The dashboard has no login; bound to `0.0.0.0` or a LAN address,
  anything on the network that sent `Host: localhost` reached search, Ask and
  the review and capture actions. There was no supported way to expose the
  dashboard before, and there is none now.
- **Capture no longer follows a symbolic link in the inbox.** A vault shared
  through git or a sync service can arrive with one in it; `00-Inbox/notes.txt
  -> ~/.ssh/id_rsa` was read, turned into a knowledge note, indexed, and (with
  enrichment on) sent to a model. The sweep now refuses a link, and anything
  else that is not a regular file, when it lists the inbox: the entry is left
  in place and reported once as a failed capture. The refusal is repeated
  inside the open (`O_NOFOLLOW`) for the hash and for text, PDF and image
  reads, so a file swapped for a link after listing is not read either; the
  watch-folder copy fallback opens its source the same way. `axon ingest
  <path>` is unchanged: a link you name yourself is still followed.
  A recording has to be opened by name by an external transcriber, so the
  sweep first copies it, through a no-follow open, to a private temporary
  file; the transcriber, the hash and the archive copy all work from that, and
  the copy is removed afterwards. This costs one extra copy of each recording
  swept from the inbox.

### Fixed

- **Companion's first-run wizard showed an install command that could not
  work.** The "Install AXON" step offered
  `curl … scripts/install-macos.sh | bash`. That is the from-source installer:
  it locates a sibling file through `BASH_SOURCE`, which is empty when a script
  is piped into bash, so the command failed for exactly the people the wizard
  is for — those without a checkout. It now shows the release installer,
  `install.sh`. A test reads the named script out of the repository and fails
  if it is ever one that cannot be piped. Ships as `companion-v0.3.1`; 0.3.0
  still shows the old command.
- **Companion's wizard started Ollama in a way that did not last.** The
  "Local embeddings" step showed
  `brew install ollama && ollama serve & ollama pull nomic-embed-text`. The
  lone `&` backgrounds everything before it, so the model pull could begin
  before Ollama was installed; and a server started that way stops when the
  Terminal window closes and is not there after a reboot. The step now shows
  `brew install ollama && brew services start ollama && ollama pull
  nomic-embed-text`, matching the install guide. Ships as
  `companion-v0.3.1`.

### Changed

- **Documentation reorganised for people who are not building AXON.**
  - `README.md` is now a short, plain-language page: what AXON does for you,
    what stays true about your notes, what you need, and where to go next. The
    architecture overview and the long document table it used to carry are in
    `docs/internal/README.md`.
  - New **[Mac quickstart](docs/QUICKSTART.md)** and
    **[glossary](docs/GLOSSARY.md)**.
  - The 1,400-line guide is split into task pages under `docs/guide/` —
    capturing, searching and asking, reviewing suggestions and tracking
    tasks, automations, recipes, budgets, the dashboard, the Companion,
    memory, Claude clients, a work profile, setup and settings, running in
    the background, and a new troubleshooting page. `docs/GUIDE.md` is now
    the index to them. **Links to sections of the old guide
    (`GUIDE.md#…`) no longer resolve.** Build-from-source instructions moved
    to `CONTRIBUTING.md`; the guide's copy of the command list is gone in
    favour of `docs/COMMANDS.md`.
  - The guide pages are rewritten in plain language: short sentences, terms
    explained where they first appear or linked to the glossary, internal
    names (hook, table and function names) removed, and every command and
    setting kept. Four statements were corrected in passing: the Companion
    download link, the list of tools Claude gets (it omitted the two task
    tools), the name of the sign-in setting (`CLAUDE_CODE_OAUTH_TOKEN`), and
    a note that nothing in AXON used Apple's `fm` tool.
  - The build contract and plans — docs `00`–`21`, `superpowers/` and
    `archive/` — moved to `docs/internal/`. **Links to those files from
    outside the repository will need the new path.**
  - Corrected statements that had gone stale: the README's automation count
    and Companion version; `SECURITY.md` describing AXON as pre-1.0; the
    guide's automation table missing `orphan-report` and `self-check`; the
    automations reference counting eight no-model automations where its own
    table lists twelve; and three in the install guide — the Companion
    download link (it pointed at the latest AXON release, which does not
    contain the app), a claim that `axon setup` offers to store the Claude
    token (it does not; the step now shows how to paste it), and the log
    folder path.

## [1.9.1] — 2026-11-29

**Clear the queue.** One addition, aimed at a review queue that had grown to
259 proposals because resolving them was one click each: link suggestions can
now be accepted a group at a time. No schema change (stays v7), no new FR or
ADR number, no new built-in automation (still 26). Nothing to do on upgrade.

### Added

- **Accept a whole group of link suggestions at once.** The Review tab now
  groups proposals under the heading each automation run filed them under, and
  a group with two or more link suggestions has an **Accept all** button. One
  confirmed click applies every link suggestion in the group — the same
  wikilink-safe `axon:links` append as accepting each in turn — and resolves
  their queue lines in a single rewrite. A suggestion that cannot be applied
  because its note was moved or deleted since it was proposed is reported and
  left pending; it does not stop the rest. Only link suggestions are batched:
  triage moves, merges, memory reconciliations and the others each keep their
  own click. Also available as `{"action":"accept-section","section":"…"}` on
  `POST /api/review/action`, behind the same guard as the single-item actions.
  The single-item accept now says `note "…" no longer exists` instead of
  echoing a filesystem path. No schema change, no new automation.

## [1.9.0] — 2026-11-29

**Make it true.** A reliability and security release. It comes from evaluating
AXON against five months of one install's real data and fixing the places
where what it reported was not what had happened; the only additions are the
doctor checks that would have caught them. The semantic index had sat
77% empty behind 149 green runs; failed runs recorded no reason; the weekly
digest had never run; `axon doctor` said OK throughout. Four security issues
found in the same review are closed. No schema change (stays v7), no new FR
or ADR number (ADR-024 and FR-122 are amended), no new built-in automation
(still 26).

**Read before upgrading:**

- **Reinstall the capture bookmarklet.** The old one carries no token and
  stops working. Get the new one from `http://127.0.0.1:7777/capture/setup`.
  The Companion share extension is unaffected.
- **Your index may catch up on its own.** If chunks were left unembedded, the
  first `knowledge-reindex` after upgrading embeds them (about a minute for a
  few thousand chunks). `axon doctor` shows coverage; `axon run
  knowledge-reindex` does it now.
- **`knowledge-reindex` now fails when the embeddings provider is not
  running**, instead of reporting `ok` over an index with no vectors.
- **MCP write tools refuse more paths:** anything with a dot-prefixed segment,
  and any file named `CLAUDE.md` / `CLAUDE.local.md`.
- **While over budget, a deferred automation retries each tick.** Each retry
  is refused before reaching the model, so it costs no tokens but adds a run
  row.
- **`axon doctor` may show new warnings** (`automation-<name>`,
  `automations-never-succeeded`, `review-queue`, `embedding-coverage`). They
  report what was already true. The `self-check` automation files them as
  review items, and it remains off by default.
- **Binaries are built with Go 1.26.11.** 1.8.1 and earlier were built with a
  toolchain that has since had advisories published against it.

### Security

Four issues from the 2026-11-29 evaluation. None is known to have been
exploited. Each was reproduced by a test before it was fixed.

- **Any website could write into the vault through `/capture`.** The served
  capture page posts whatever payload is in its URL hash, and being
  same-origin its request always passed the header guard — so navigating a
  browser to `/capture#u=…` wrote an inbox note, which the `capture`
  automation would then fetch. Reproduced in a headless browser with no
  click. A capture relayed by the page must now carry a **per-install token**
  (created at first start in the profile data directory, `capture-token`,
  mode 0600). **Breaking for bookmarklet users:** an installed bookmarklet has
  no token and stops working — install the new one from
  `http://127.0.0.1:7777/capture/setup`. The Companion share extension and
  other native clients are unaffected. All dashboard responses also now send
  `Content-Security-Policy: frame-ancestors 'none'` and `X-Frame-Options:
  DENY`, so the Review and Actions buttons cannot be clickjacked. A page you
  run the bookmarklet on can read the token; see the GUIDE for rotating it.
- **Compaction's write tool was not confined.** The agentic `compaction` run
  held `vault_patch` for any note and block while reading note text that can
  be an ingested web page; a page that steered the model could have patched
  `SOUL.md` (loaded into every session) or planted a URL in an inbox note.
  The run is now confined, by the tool server it spawns, to `axon:summary` in
  the note being compacted (`axon mcp --write-path/--write-marker`). An
  agentic run that asks for a write tool without declaring a scope is refused.
- **Block content could leave its block.** Text patched into a managed block
  was written as given, so content containing a live `axon:` end marker
  closed the block early — the rest landed in the note's own prose, and a
  start marker in it forged a second block. This also let a scoped run write
  outside its one permitted block within the same note. Neutralising such
  markers was each caller's job and only one caller did it; `vault.Patch` now
  does it for every caller, and `daily_append` does it for appended text.
  Found by an automated review of the previous change, after it was pushed.
- **Three ways past the MCP system-path guard.** `daily_append` built its path
  from an unvalidated date (`../.claude/CLAUDE` appended to
  `.claude/CLAUDE.md`); the guard lower-cased names instead of folding them as
  the filesystem does (`.obſidian` resolves to `.obsidian` on APFS); and
  `vault_write` could create a root `CLAUDE.md` or `.mcp.json`. Dates must now
  be calendar dates; names are compared with Unicode case folding; hidden
  files and instruction files are refused at any depth; and the guard checks
  where a path resolves, so a symlink into a system directory is refused too.
  `action_complete`, which also takes a path, is now guarded. **Behaviour
  change:** MCP write tools refuse any path with a dot-prefixed segment and
  any file named `CLAUDE.md` / `CLAUDE.local.md`.

- **Dependency and toolchain updates for published advisories.** CI's two
  vulnerability gates had both gone red since the last release, from
  advisories published in the meantime rather than from any change here.
  `govulncheck` reported 16 reachable findings: the Go toolchain pin moves
  1.26.6 → 1.26.11 (`net/http`, `crypto/tls`, `crypto/x509`, `html/template`)
  and `golang.org/x/net` 0.55.0 → 0.63.0 (HTML parsing, used when extracting
  fetched pages). `npm audit` reported 3 high findings in build-time web
  packages (vite, browserslist, source-map-js); none ships in the binary. The
  binaries of 1.8.1 and earlier were built with the affected toolchain.

### Fixed

- **The weekly knowledge digest never ran.** It is scheduled for Monday 08:00
  and counted sources ingested "this week" — since that same Monday 00:00 —
  so the week that had just ended was never in its window. On one install it
  skipped 23 Mondays out of 23 with "no new sources this week". The window is
  now **everything ingested since the last digest** (the last 7 days on the
  first run, or after upgrading). That holds under any schedule, and a Monday
  the machine was off no longer drops that week: the next digest covers both.
  The note is named for the day it is written
  (`MOCs/Knowledge Digest <date>.md`), and a second digest on the same day
  gets its own file instead of being silently discarded after the tokens were
  spent.
- **A run the budget deferred was recorded as done.** The engine saved an
  automation's change-gate cursor after any run that returned no error. A run
  whose model call was deferred for budget returns no error and does nothing,
  so its material was marked handled and skipped until something else
  changed — an inbox note that arrived while over budget was never triaged.
  Such a run now reports itself as deferred and the cursor stays where it
  was, so the next tick offers the same work again. Applies to daily-log,
  inbox-triage, compaction, knowledge-digest, memory-distill, entity-pages,
  action-extract, session-distill and prompt recipes. Runs where the budget
  only skips an optional step (heartbeat's synthesis line, the briefing and
  project-pulse narratives) are unchanged. **Behaviour change:** while over
  budget, a deferred automation retries on every tick; each retry is refused
  before it reaches the model, so it costs no tokens but adds a run row.
- **`vault_patch` could delete prose.** Patching a managed block replaced from
  the first literal occurrence of its start marker — including one written in
  a sentence, in inline code or in a fenced example — to the real block's end
  marker, deleting everything between with no error. A marker now counts only
  when it is alone on its line and, for the start marker, outside a code
  fence, which is how AXON has always written them. Two start markers for the
  same block are refused rather than guessed between.

- **The semantic index could stall for good while every run reported `ok`.**
  `knowledge-reindex` sent every unembedded chunk to the embeddings provider
  in one request. Ollama rejects an oversized embed request outright (HTTP
  400 after its runner connection resets; observed at 3,634 chunks, 8.3 MB),
  so past some backlog size that request could never succeed, nothing was
  stored, and the backlog only grew — and the error was discarded, so the run
  was recorded as successful. On a real vault this left 3,632 of 4,728 chunks (264 of 468
  notes) invisible to semantic search, related notes and link suggestions for
  about two months. Three changes:
  - Chunks are embedded `embeddings.batch_size` at a time and each batch is
    stored before the next request. That key was required by config validation
    but never read. A batch that fails is skipped, not fatal, and a run stops
    after three consecutive failures.
  - `knowledge-reindex` **fails** when chunks are left without vectors, with
    the provider's own error in the message. The notes mirror and link graph
    are still rebuilt first. **Behaviour change:** a profile whose embeddings
    provider is not running now shows a failed `knowledge-reindex` run instead
    of a green one.
  - The automation's change gate also fires while chunks await embedding, so a
    backlog on an otherwise unchanged vault is retried on the next tick. This
    is what lets an existing stalled index recover after upgrading.

  `axon reindex --embeddings` and `axon configure embeddings` use the same
  batched path. No schema change (stays v7), no new FR — `docs/05` step 10
  already required batching.

- **Failed Claude runs recorded no reason.** The adapter kept the first 1,024
  bytes of the CLI's stdout as the failure message. Current `claude` releases
  lead their JSON result with usage and telemetry fields, so the reason
  (`"result"`, past byte 1,100 in CLI 2.1.332) was cut off and `runs.error`
  held a fragment of JSON. Tool-using (agentic) runs fared worse: in
  stream-json mode the CLI reports a failure only as a result event on stdout
  and leaves stderr empty, and that path passed stderr alone — so those runs
  were recorded as a bare `exit status 1: `. On one install that was 31 failed
  runs with no usable cause, 12 of them compaction.
  The message now carries the reason parsed from the CLI's result object, for
  example `Failed to authenticate. API Error: 401 OAuth access token is
  invalid. (api_error_status 401, authentication_error, terminal_reason
  api_error)`, on both paths. Output that is not a result object (plain-text
  login prompts, crashes) is still included as before, and the message is
  still capped. No schema change, no new FR. Already-recorded failures are not
  rewritten.

### Added

- **Doctor checks outcomes, not only prerequisites.** `axon doctor` could
  report a healthy system while an automation failed most weeks, had never
  once found work, or was filling a review queue nobody read. Three checks
  read what actually happened:
  - **`automation-<name>`** — warns when at least 3 of an automation's last 10
    completed runs, and at least 30% of them, failed within the last 60 days.
    The detail quotes the latest recorded error; the fix is `axon run <name>`.
  - **`automations-never-succeeded`** — lists enabled automations with no
    successful run after 30 days and 4 attempts, each with its latest skip
    reason. One check for all of them, because "enabled but never has work"
    is usually an unused default and one nudge is enough.
  - **`review-queue`** — warns once at least 10 proposals have waited more
    than 30 days, reading each item's age from its section heading.

  Only automations that are enabled and permitted by policy are considered,
  and all three are read-only. Each carries a fix, so the `self-check`
  automation files them as review items with no change to `self-check`
  itself — but **`self-check` is off by default**, so on an install that has
  not enabled it these appear in `axon doctor` only. Extends FR-206/207; no
  new FR number has been assigned. No schema change, no new automation
  (still 26).

- **`embedding-coverage` doctor check.** `axon doctor` compared nothing to
  the index itself: it confirmed Ollama was installed and stayed green over a
  mostly unembedded vault. The new check counts chunks against stored vectors
  and warns below 90% coverage, with `axon run knowledge-reindex` as the fix.
  A few pending chunks between runs are normal and stay `ok`. Because
  `self-check` files a review item for any non-ok check that carries a fix, a
  stalled index now reaches the Review tab without anyone running doctor.

## [1.8.1] — 2026-08-30

**Updates find their way home again.** A patch release: no schema change
(stays v7), no new FR, no new ADR, no new built-in automation (still 26). The
daemon change is one fix, and it is the one that matters — `axon update` had
gone silent for every install as soon as a Companion release became the newest
tag. The Companion entries below shipped separately as `companion-v0.3.0`; the
daemon binary is untouched by them.

### Added

- **macOS share extension (Companion, CFR-96…99)** — "Axon" in the system
  Share sheet: share a page, link or selection from any app into `00-Inbox`.
  A sandboxed `AxonShare.appex` inside `Axon.app` posts to the existing
  guarded `/api/capture` (ADR-024) — **no new daemon surface, no schema
  change**; the daemon binary is untouched by this entry. The panel shows the
  page title and URL with an editable note pre-filled from your selection, and
  says plainly when the daemon is down or the profile has capture switched
  off, keeping your text so you can retry. Enable it under System Settings →
  Login Items & Extensions → Sharing; Companion Settings shows whether it is
  on. Files are not shared this way — watch-folders (FR-208/209) already cover
  those. Ships as `companion-v0.3.0`; graduates `docs/20` E2.
- **A recorded meeting can now become tracked commitments** (`docs/19` B2; no
  code — the chain was already complete once audio ingestion shipped). Enable
  `action-extract` alongside STT and a transcribed standup yields proposals
  like `action "Send the migration plan by Friday"`, each citing the transcript
  it came from; accepting one writes a real checkbox into that note.
  `docs/GUIDE.md` walks through it. *Documentation only — the enabling code
  shipped in v1.8.0, so this entry adds no binary change.*

### Fixed

- **`axon update` went silent once a Companion release was the newest tag.**
  The updater asked GitHub for `/releases/latest`, which picks by creation time
  and not by tag shape, so `companion-v0.3.0` became the answer to "what is the
  newest axon?". `companion-v0.3.0` parses as no version at all, and the guard
  that keeps dev builds from being nagged read that as "up to date" — a 1.5.0
  install was told it was current with 1.6.0, 1.7.0 and 1.8.0 published. Every
  path was affected: `axon update`, `axon version --check`, and the cached
  availability check behind `doctor`'s `update-available`. The updater now reads
  the release list and takes the highest `vX.Y.Z` tag, ignoring GitHub's notion
  of "latest" (and skipping drafts and prereleases); a feed with no axon release
  is an error rather than a quiet "up to date". `apps/companion/appcast/README.md`
  already made restoring the daemon's "Latest" flag a mandatory release step —
  it was missed at the 0.3.0 cut, which is why this is now enforced in code.
  *The flag has also been restored on the repo, so installs predating this fix
  can see updates again without needing it.*
- **Companion's CI could not link the share extension.** Every build since the
  appex landed failed with `Undefined symbols: _AxonShare_main, referenced from
  _main in command-line-aliases-file`, while the same commit built locally on
  Xcode 27 — so the released 0.3.0 app was never affected, only CI. The cause
  was a SwiftPM build-system difference, not an SDK one: the classic build
  system (the default through Xcode 26) links every executable target with
  `-alias _AxonShare_main _main`, a symbol the compiler emits only for a target
  with top-level code or an `@main` type, and an appex deliberately has neither
  because it enters at `NSExtensionMain`. `AxonShare` now defines that symbol in
  a `main.swift` that never runs; `-e _NSExtensionMain` still selects the real
  entry point, verified in `LC_MAIN` on both toolchains. *No Companion version
  bump — the shipped appex behaves identically.*

## [1.8.0] — 2026-08-21

**Say it, and AXON files it.** A minor release: no schema change (stays v7),
no new MCP tool, no new built-in automation. One new **ADR** (042) — local
speech-to-text joins OCR and vision as a third *perception* provider, and like
both of those it runs entirely on your machine and ships switched off.

### Added

- **Voice memos become searchable notes.** (FR-212, FR-213, **ADR-042**; no
  schema change.) Point `ingestion.stt.mode` at a local whisper.cpp model and
  `axon ingest memo.m4a` — or a recording dropped in a watched folder —
  transcribes on your machine and becomes an ordinary source note: searchable,
  citable, redacted like any other text. The recording is archived beside it.
  Off by default; with STT off, or a recording past a cap, the file is archived
  and a flagged inbox note records why, rather than failing. Install with
  `brew install whisper-cpp` (the binary is `whisper-cli`) plus a GGML model
  file; `axon doctor` tells you if either is missing.

### Fixed

- **The eval gate could go stale on Apple's on-device models.** (FR-143.)
  `axon doctor`'s vetting check only looked for model drift on Ollama tiers, so
  an `apple-fm` tier that had passed its evals stayed marked vetted even after
  a macOS update replaced the on-device model underneath it — the gate kept
  admitting a model nobody had evaluated. Drift is now computed the same way
  for every gated provider, by one shared helper used at every point the key is
  written or compared.

## [1.7.0] — 2026-08-21

**Reach out, and take things in.** A minor release: no schema change (stays
v7), no new MCP tool, no new built-in automation. Two new **ADRs** (040, 041)
because both new slices open a boundary the earlier ones did not — an ingress
from folders outside the vault, and the daemon's first *outbound push*. Both
are off by default and stay off until you name a folder or a destination.

### Added

- **A weekly GTD review you can turn on by uncommenting it.** (`docs/19` D3;
  no code, no FR — it is config and prose.) `axon.config.example.yaml` ships a
  `weekly-review` recipe that composes your action board and everything waiting
  on your decision into one dated note, with zero model calls. It works because
  an automation's output is just a note: reading `01-Projects/Actions.md`
  inherits the whole board `actions-consolidate` wrote. `docs/GUIDE.md` walks
  through the pattern, including the two things to know — a `note` input reads
  the whole note, and a recipe idles while any input note is missing.
- The shipped recipe examples are now validated by a test, so a renamed field
  can no longer rot them silently.
- **Drop a file in a folder outside your vault and it flows in.** (FR-208,
  FR-209, **ADR-040**; no schema change.) List absolute paths under
  `capture.watch_folders` and their top-level files are moved into `00-Inbox`
  on the existing capture tick, then ingested and archived exactly as inbox
  drops are. Off by default — an empty list is the off state. Symlinks are
  never followed, files still being written are left until they settle, and
  system and home roots are refused at config load.
- **AXON can now tell you when something happens.** (FR-210, FR-211,
  **ADR-041**; no schema change.) Point `notify.url` at an ntfy topic and list
  the event kinds you care about, and the daemon pushes them — a failed
  automation, a denied budget, the daily briefing. Off by default: nothing is
  sent unless you name both a destination and at least one kind. Only the kind,
  level and message leave the machine, redacted with your `redaction_rules`;
  a self-hosted ntfy on localhost or your LAN works, and https is required for
  anything public. Delivery is best-effort — capped at ten a minute, never
  retried, and never able to break the daemon.

### Fixed

- **The updater never told you about new automations.** The "new config
  settings" check scanned only top-level keys, so it could not see
  `automations.<name>` entries — and because the scheduler iterates *your*
  configured automations, one with no entry is never scheduled while
  `axon automations` shows it as merely "disabled". Upgrading to 1.6.0 would
  have left `orphan-report` and `self-check` invisible. The updater now asks
  the new binary for its automation list and names any your config lacks.
- **A clean update exited non-zero.** Both update scripts ended with a
  conditional whose false branch became the script's exit status under
  `set -e`, so an update with no new config settings reported failure to any
  caller that checked. Pre-existing; found while fixing the above.
- **Watch-folder deny-listing missed the resolved form of a root.** On macOS
  `/etc` is itself a symlink to `/private/etc`, so a deny-list holding only
  literal paths would have accepted `watch_folders: ["/private/etc"]`. Both
  forms are now compared.
- **An egress refusal said "ingest denied".** `PolicyError` was ingest-worded,
  so a blocked notification destination reported the wrong direction in
  `axon doctor` and the daemon log.

## [1.6.0] — 2026-08-21

**Second brain, self-maintaining.** A minor release: no schema change (stays
v7), no new MCP tool, no new ADR. Three slices that all cost nothing to run —
every addition is zero-model — and two of them are off by default. Built-in
automations go 24 → 26.

### Added

- **Recipes can read the review queue, and reach note staleness and ingested
  sources.** (FR-202, FR-203; **ADR-039 amended**, no new ADR, no schema
  change; graduating `docs/20` C2 Priorities 1–2.) The recipe path rule is now
  **two** rules: the block sink still refuses `.axon/` entirely, but a note
  *input* may read `.axon/review-queue.md` and `.axon/review-queue-archive.md`
  — reading is not writing, and a weekly-review recipe needs the queue.
  Nothing else under `.axon/` opened up. Two new zero-model readers join the
  three existing ones: `stale_notes {older_than_days, limit}` (notes untouched
  before a cutoff, up to 10 years back — a sibling of `recent_notes`, which
  keeps its honest 90-day cap) and `sources {older_than_days, limit}`
  (`[[note]] — url (fetched DATE, kind, status)` from the ingest table, status
  rendered and never filtered). One combination is refused: a `review {}`-sink
  recipe may not read its own queue, because its output would be its next
  input and the change-gate could never skip — read the archive instead.

- **Orphaned and dormant notes now have a place in the vault.** (FR-204,
  FR-205; no ADR, no schema change; graduating `docs/19` E1 and closing
  `docs/20` C2 P3 by composition.) A new zero-model automation,
  `orphan-report` (the 25th, disabled by default), maintains an `axon:orphans`
  block in `03-Resources/Vault Health.md` listing notes with no links in or
  out plus notes untouched for 180 days. It proposes nothing and spends
  nothing — dormant-note proposals stay with the resurfacer.

- **AXON now files its own maintenance work.** (FR-206, FR-207; no ADR, no
  schema change; graduating `docs/20` G1.) A new zero-model automation,
  `self-check` (the 26th, disabled by default), turns any `axon doctor` finding
  that carries a remediation into a review-queue item with the exact command
  attached. **Accepting one only acknowledges it** — AXON never runs a system
  change on your behalf. Each distinct remediation proposes once, not weekly.
  The daemon and the CLI now assemble the doctor report through one path, so
  they cannot disagree about what is wrong.

### Fixed

- **`link-suggester` now visits orphans first.** (FR-205.) It previously
  scanned the vault alphabetically and stopped at its proposal budget, so the
  notes most in need of links — those with none at all — were the least likely
  to receive suggestions. Same budget, same proposals, spent where the graph is
  actually broken.

- **The daemon and the CLI could have disagreed about `axon doctor`.** (FR-206.)
  The full report was assembled in `cmd/axon/doctor_cmd.go`, which appended
  `update-available` and `recipes` *after* `core.Doctor` returned — so anything
  calling `core.Doctor` in-process saw a smaller report than the one you read.
  Nothing did yet, which is why this surfaced as a latent problem rather than a
  bug; `self-check` would have been the first. Both paths now assemble through
  one helper, pinned by a regression test.

## [1.5.0] — 2026-08-21

**Write your own automations.** A minor release: no schema change (stays v7),
no new MCP tool, no new built-in automation. The `recipes:` config key is
additive — an absent or empty list changes nothing, and every existing config
keeps working untouched.

### Added

- **User-defined automations as declarative recipes.** (FR-199…FR-201,
  **ADR-039**, graduating `docs/20` C1.) Until now a new automation meant a Go
  type and a registry entry. A **recipe** declares one as data in
  `config.yaml`: a name and purpose, 1–8 named zero-model **inputs** (`note`
  reads a note body, `search` runs hybrid search, `recent_notes` lists
  recently-updated notes), exactly one of **`prompt`** (one one-shot call
  through the token chokepoint) or **`render`** (no model call at all), and
  exactly one **sink** — rebuild an `axon:<block>` managed block in a note, or
  propose lines into the review queue. Templating is plain `{{input-name}}` /
  `{{today}}` substitution: recipes are data, not programs (no logic, no
  agentic runs, no shell, no egress).

  Each valid recipe becomes an ordinary `Automation` appended to the registry
  and is scheduled by a normal `automations.<name>` entry, so it inherits the
  entire engine with **no engine changes**: the change-gate, budget
  enforcement and the ledger, `--dry-run`, `axon run`, `axon automations`,
  `policy.allowed_automations`, budget-guard pausing, and the dashboard
  reliability table. The change-gate is automatic — the cursor is a hash of
  the resolved inputs, so a run whose inputs haven't moved makes no model call
  (FR-31, held generically instead of hand-rolled per automation).

  Both cardinal rules hold by construction: the only model path is the
  chokepoint, and the only writers are the managed-block patch and the
  review-queue append. Block sinks refuse reserved built-in block names
  (`briefing`, `actions`, `memory`, …) and any target under `.axon/` or
  `.trash/`; the new `recipe` review kind is **acknowledge-only**, so
  accepting a proposal records "✓ noted" and mutates nothing. A recipe whose
  name collides with a built-in is refused loudly at `axon start`, `axon run`
  and in `axon doctor` — built-ins always win, never silently shadowed.
  Recipes live in `config.yaml` rather than the vault on purpose: the vault is
  a model-writable surface, config is not, so no model call can author or
  alter an automation.

  Worked example in `docs/GUIDE.md` §8, full vocabulary in
  `docs/internal/06-component-automation-engine.md` §5b, a commented block in
  `axon.config.example.yaml`, and an advisory `recipes` check in `doctor`.

### Fixed

- **Untrusted text could break out of a managed block.** `vault.Patch` does
  not neutralize `<!-- axon:*:… -->` markers — by design, the caller owns that
  (as `vault.Merge` already did) — so a recipe whose output derived from a
  note body, a search snippet or a model reply could terminate its own block
  early and strand injected content in the note's **human region**, where a
  later run could no longer rewrite it. `vault.NeutralizeMarkers` is now
  exported (the same zero-width-space helper, not a second copy) and applied
  at the recipe block sink, with a regression test that fails without it. The
  review sink was already safe — quotes are sanitized, `%q` escapes newlines,
  and every review-kind pattern is anchored — and is now covered by a test
  that tries to forge a mutating `triage`/`merge` item.

- **`axon start` leaked its profile resources when a guard refused.**
  (`docs/ISSUES.md` #10.) `start` registers `deps.close()` inside its
  shutdown closure — ordered `cancel → wg.Wait() → bus.Close() → close` so the
  dashboard and persister goroutines never race a closed database — which left
  the guards returning *before* it (recipe-collision, root, double-start)
  leaking the SQLite handle and the `fm` supervisor. Harmless for a real
  process that exits immediately, but in-process callers leaked a handle per
  refused start. A plain `defer deps.close()` now sits right after the load;
  defers are LIFO, so it runs after the closure and the ordering is preserved,
  and the second close is a no-op. The recipe-collision check also moved up
  beside the other refusals, so a bad config now costs nothing and leaves no
  pidfile behind.

## [1.4.0] — 2026-08-20

**AXON meets macOS 27.** A minor release: no schema change (stays v7), no new
MCP tool. New config keys are additive with safe defaults (`models.pcc_enabled`
false, `dashboard.search_enabled` absent-means-on); reserved `apple:`/
`apple-fm:` model strings that previously misrouted now fail validation.
Pairs with the separately-released Companion 0.2.0 (Siri & Shortcuts verbs).

### Added

- **Siri and Shortcuts can talk to the vault.** (FR-198 + Companion
  CFR-92…95, docs/21 M4 — reframed: Apple's MCP-in-App-Intents is not public
  API yet, so these are plain App Intents, the layer that bridge will attach
  to.) The daemon gains `GET /api/search` — a guarded, read-only hybrid
  search endpoint (`/api/related`'s exact trust boundary, `search_enabled`
  kill-switch, zero generative spend, `search_enabled` on `/health`,
  CONTRACT §8b). The Companion (0.2.0) ships four App Intents with Siri
  phrases: **Search Vault**, **Ask Vault** (through the existing guarded ask
  endpoint and the chokepoint), **Check Tasks**, and **Capture Thought**
  (the additive inbox funnel — creates, never edits). All pure-REST; a
  stopped daemon answers with a calm "Axon isn't running" dialog; nothing is
  indexed into Spotlight — the vault answers on demand only. Packaging now
  extracts `Metadata.appintents` explicitly (Swift Build backend +
  `appintentsmetadataprocessor`), without which Siri would silently see no
  intents.

- **Apple vision for image ingestion: `ingestion.vision: apple` and
  `apple:pcc`.** (FR-196/FR-197, ADR-038 amended.) The ADR-035 vision seam's
  `apple` slot — which since 1.3 returned "requires macOS 27, not yet
  available" — now works: a bounded per-call `fm respond --image` subprocess
  describes images with the on-device model (same transcribe-then-describe,
  image-as-data prompt as the Ollama provider; temp file 0600 and always
  removed). A separate, explicit `apple:pcc` mode uses Private Cloud Compute
  — it validates only with `models.pcc_enabled: true` and is disclosed
  plainly: redaction applies to text, not pixels, so PCC vision sends the
  unredacted image bytes to Apple-operated compute. Vision stays a
  budget-exempt local perception primitive; a failed describe defers to any
  OCR text, or fails the CLI-only ingest loudly with the provider's actual
  error when there is none (the established FR-172 contract); `doctor`'s `vision` check reports the fm states
  (ready / licence-pending with its fix / unavailable → OCR-only).

- **Apple's macOS 27 models as chokepoint tiers: `apple:system` and
  `apple:pcc`.** (FR-193…FR-195, ADR-038.) The daemon supervises an
  `fm serve --socket` child (lazy start, health-gated, restarted on death,
  stopped on shutdown) and serves the new refs through the same token-manager
  path as every local tier — with, for the first time on a local tier,
  **measured token usage** from the endpoint landing in the ledger instead of
  heuristic estimates. `apple:system` is the on-device model (classify tier,
  same input cap as `apple`); `apple:pcc` is the Private Cloud Compute rung
  (classify + routine, 28K pre-flight cap), **opt-in** via
  `models.pcc_enabled` and deliberately not for deny-by-default profiles —
  its usage is ledgered under its own ref, `doctor` reports `fm quota-usage`
  when it's enabled, and any PCC unavailability (it is context-gated on real
  machines) degrades through the normal local-fallback ladder without
  failing the run. Admission stays eval-gated; `eval-drift` re-checks
  fm-backed tiers when the macOS version changes. Bare `apple` (the Swift
  helper) is unchanged.

- **`doctor` knows about macOS 27's `fm` CLI.** (FR-191, docs/21 M1.) A new
  advisory `apple-fm` check (macOS only) reports the Foundation Models CLI
  posture: needs macOS 27 / not found / **licence not agreed** (the one
  warning, with `↳ fix: sudo fm license` — a privileged machine-wide
  agreement AXON never runs itself) / ready, with a capped summary of
  `fm available`. The probe is bounded and parses ANSI-stripped output with
  licence markers checked before the exit code, because `fm`'s pre-licence
  exit codes are inconsistent (observed on 27.0: `available` exits 0 while
  refusing). Nothing consumes `fm` yet — this is the detection groundwork for
  the Apple-tier work.

### Fixed

- **Reserved Apple model refs fail validation instead of misrouting.**
  (FR-192.) A tier string like `apple:pcc` or `apple-fm:x` used to parse as a
  Claude model string and would have been sent to `claude -p` verbatim.
  Validation now rejects the colon-suffixed forms with an error naming
  docs/21 M2, where their meaning gets decided. Bare `apple` (the shipped
  on-device tier) is unchanged.

- **`inbox-triage` runs on the classify tier, as documented.** The starter
  config seeded `model: routine` while the example config — and the
  automation's classify-shaped purpose — said `classify`, so fresh installs
  spent routine-tier tokens on a classification task. Both sources now say
  `classify`, and the seed-consistency test asserts model and schedule match
  between the starter and the example's personal profile so they cannot
  drift again. Existing configs keep whatever they have.
- **`axon reindex --embeddings` help no longer claims to be a no-op.** The
  flag has performed a real forced full re-embed (every chunk and memory
  fact, plus a vector-index refresh) for some time; its help text still said
  "currently a no-op with a notice", and the command reference repeated it.
  The text now describes what actually happens. No behaviour change.

## [1.3.10] — 2026-08-20

**The sudo lockout, and an automation that could never run.** A patch: no
schema change (stays v7), no new MCP tool. Two config seeds added
(disabled-by-default automations — existing configs are unaffected; re-run
`axon setup`/copy the example block to pick them up).

### Fixed

- **`eval-drift` can now actually be scheduled.** It shipped in 1.1 (FR-143)
  in the automation registry and catalog — but with no entry in the starter
  config or the example config, and an automation with no config entry is
  never scheduled, so on every install to date it could not run at all. Both
  sources now seed it (`enabled: false`, weekly Monday 05:00, `model: none` —
  its eval calls run against the concrete local model only and spend no
  Claude tokens). A new invariant test asserts every registered automation is
  seeded in both config sources, which also caught and fixed
  `merge-proposals` missing from the example yaml's personal profile.
- **A daemon started with `sudo` no longer locks you out of your own vault.**
  Root writes never fail, so a stray `sudo axon start` quietly created every new
  note, review-queue file and Claude config entry owned by `root` and mode
  `0600` — after which the real daemon could not read them, and the dashboard's
  Review tab and the `heartbeat` automation both died on "permission denied".
  Three things allowed it, all now closed:
  - `axon start` refuses to run as root when the data dir or vault belongs to
    another user, naming the directory and its owner.
  - The single-instance guard no longer mistakes a daemon owned by another user
    for a dead one. Signal 0 returns `EPERM` for a live process that is not
    yours, and that was being read as "not running", so a second daemon started
    alongside the first.
  - A dashboard bind failure is now fatal instead of a warning. A taken port
    means another daemon already holds it; carrying on left an invisible second
    scheduler writing the vault with no dashboard to notice it by. Use
    `--no-dashboard` to run headless deliberately.
- **The Review tab reports what actually went wrong.** Any failure used to read
  "The daemon isn't answering", including a `500` carrying a precise, fixable
  message. The daemon's own text is now shown when it answers; the unreachable
  wording is kept for when it truly is.

## [1.3.9] — 2026-08-18

**Level cards.** A patch on 1.3.8: presentation only — no Go change, no schema
change, no config key.

### Fixed

- **Cards in a row now share a height.** 1.3.8's grid let every card keep its
  natural height, so side-by-side cards ended at different points and the page
  read as ragged — Vault against Token Budget, Token spend against Recent
  automations, Ingestion against Activity, and the same on Tokens, Actions,
  Knowledge and Graph. Cards in a row now stretch to match, and the spare height
  goes *into* the content rather than being left as a void: chart wells hand
  their height to the plot, the Activity feed and the graph fill their card, and
  a tile grid centres its rows instead of growing 240px-tall tiles.

## [1.3.8] — 2026-08-18

**The dashboard catches up with the app.** A minor release: no schema change
(stays v7), no new config key, no new MCP tool. One additive field on `/health`.

The macOS Companion shipped wearing Liquid Glass; the web dashboard was still
the dark-only skin it was born with in June. Two surfaces onto one daemon that
look unrelated read as two products — so the dashboard now uses the same
material, and gained the appearance control it should always have had. Opening
it up also made obvious how much of what the daemon already knows was never on
screen: half of `/health`, what is actually waiting on a human, which
automation is quietly failing, which notes nothing links to.

### Added

- **The dashboard wears the same glass as the Companion, and now has a light
  mode.** (ADR-037, FR-177…FR-183.) The web UI was a 2026-06 dark-only skin
  sitting next to a menu-bar app built on Liquid Glass; two surfaces onto one
  daemon looked like two products.
  - **Appearance: system (default), light, dark** — persisted, resolved in one
    place, and applied *before first paint* so a dark reload never flashes
    white. While set to system it follows the OS live.
  - **One material language.** Translucent layered surfaces over a tinted
    canvas, one corner radius, the teal→violet signal accent in both themes.
    Two rules copied verbatim from Companion's `Glass.swift`: charts never sit
    on glass (every plot gets an opaque well), and reduced transparency
    *replaces* glass with an opaque fill rather than dimming it. Reduced motion
    and increased contrast are honoured too.
  - **One time range** (24h/7d/30d/All) across every series, client-side, with
    exports still whole-series and saying so.
  - **`⌘K` command palette** plus `1`–`9`, `/`, `R`, `T`, `?` shortcuts — none
    of which is the only route to anything.
  - **Daemon status sheet**: version and available update, uptime, database,
    embeddings provider/model/dim, the daemon's resolved `claude` path, vault,
    guard state, and copy-diagnostics — all of it already in `/health` and none
    of it previously shown.
  - **A "Needs you" panel** on the Overview: pending proposals, failed runs, a
    paused guard, inbox backlog, embed queue, available update — each row
    deep-linking to the tab that resolves it.
  - **The knowledge graph is a map now**: a deterministic force layout (so a
    polled refresh doesn't reshuffle it), wheel zoom, drag pan, neighbourhood
    highlighting, click-to-open in Obsidian, and a **Hubs & orphans** panel for
    what a force map answers badly. Rendering is capped at the 400
    best-connected notes of the current filter, stated in the header.
  - **Panel upgrades**: per-automation reliability (runs, skips, mean duration,
    tokens, success rate, last run) and runs-per-day by status; a newest-first
    Activity feed with level/text filters and a pause that keeps the backlog
    count; Focus/All/Someday views and a filter on Actions; note-path
    autocomplete and walk-the-neighbourhood on Related; a cache-hit rate on
    Tokens; toasts for errors on the live stream; skeletons on first load; and
    empty states that name the command that fills them.
  - Built with **no new frontend dependency** — the graph, palette, toasts and
    icons are local, so the embedded SPA still needs no network.

### Changed

- **`GET /health` carries `vault`**, the vault folder's basename (never its
  path, absent when no vault is wired) — the same value `GET /api/actions` has
  carried since 1.2.5. It is what lets any panel that names a note link it into
  Obsidian.
- **`npm run dev` honours `AXON_DASHBOARD_PORT`**, so the dev server can be
  aimed at a scratch profile instead of the live daemon on :7777.
- **`docs/GUIDE.md` no longer teaches the command that caused the bug.** §13
  still said `launchctl load <plist>`, which exits 0 having done nothing when
  the label is already loaded. It now uses the `bootstrap` domain form, states
  outright that rewriting a unit does not change a daemon already running it,
  and carries the reload sequence for both supervisors. The `exec: "claude":
  executable file not found` and `dashboard-port` troubleshooting rows were
  brought in line with what those checks actually do now.

## [1.3.7] — 2026-08-17

**The rest of the same bug.** A patch: no schema change (stays v7), no config
change, no new MCP tool.

1.3.6 fixed the seam where it had actually bitten. Sweeping for the pattern
found it in the two commands a user runs *immediately after* a unit is
rewritten — which is the worst place for it, because that is the moment the
advice is most likely to be followed and least likely to work.

### Fixed

- **The remaining three places that restarted the daemon instead of reloading
  it.** 1.3.6 fixed `doctor` and the install/update scripts; a sweep for the
  same pattern found it still living in `make reload` — the command `axon
  update` points you at when a new binary needs to take effect — and in the
  lifecycle hints `axon service install` prints, which said `launchctl load
  <plist>`. That command exits 0 having done nothing when the label is already
  loaded, so the advice printed directly beneath a freshly rewritten unit was
  advice that could not apply it.

  `Unit.ReloadCmd` now carries the re-read command for each supervisor, so
  `internal/service` — which generates the units — owns the one true answer, and
  `doctor` stops hand-rolling `launchctl` strings for a file it did not write.
  The launchd lifecycle commands moved to the modern `bootstrap`/`bootout`
  domain form, and `axon service install` now says outright that a running
  daemon keeps the old unit until reloaded.

## [1.3.6] — 2026-08-17

**The daemon could not find `claude`, and every check said it could.** A patch:
no schema change (stays v7), no config change, no new MCP tool.

Two automations failed overnight with `exec: "claude": executable file not
found in $PATH` on a machine where `axon doctor` reported a clean bill of
health, the plist named the right directory, and `claude --version` answered
instantly in the shell. Everything you could inspect said it should work. The
cause was a seam none of those checks looked at, and 1.3.4's fix for the same
class of bug had been sitting on disk, correct and inert, for a day.

launchd and systemd keep the job definition they parsed at load time. Correcting
a unit file changes what the daemon *would* get on a fresh load and nothing
about what it currently has, so a machine can carry a right plist and a wrong
daemon indefinitely. The Claude Code native installer moving the CLI to
`~/.local/bin` was enough to open that gap.

### Fixed

- **`doctor`'s `service-path` check asks the running daemon instead of reading
  the unit file.** Reading the file made it structurally unable to see the
  failure it exists to catch: it reported `service unit PATH resolves claude`
  on the machine whose every automation was dying on exec. The daemon is the
  only party that knows the PATH it actually got, so when one is up, `doctor`
  asks it — and says so plainly when the file and the loaded job disagree:

  > the running daemon cannot resolve claude — every automation it runs will
  > fail with `exec: "claude": executable file not found`; …com.axon.personal.plist
  > already carries a PATH that would resolve it, so the loaded job is stale and
  > needs a reload (not just a restart)

  The unit file remains the fallback when there is no daemon to ask. A daemon
  older than the new `/health` field reports nothing rather than an empty
  string, so it falls back too instead of warning about a healthy machine.

- **The remediation for a stale unit now reloads it.** The command `doctor`
  offered was `launchctl kickstart -k`, which restarts the process from the
  definition already loaded — following it would rewrite an already-correct
  plist, restart the daemon into the same broken environment, and report
  success. Now `bootout` + `bootstrap`. The Linux path had the identical flaw: a
  bare `systemctl --user restart` does not re-read unit files either, so it
  gained the `daemon-reload` it always needed.

- **`install-macos.sh` and `update-macos.sh` replace the loaded launchd job
  rather than restarting it.** Both ran `launchctl unload … || true` followed by
  `launchctl load -w`, a pair whose failures are invisible in exactly the case
  that matters: the `|| true` swallows a failed unload, and `load` onto a
  still-loaded label exits 0 having done nothing. That is how a corrected plist
  came to sit beside a daemon still running the old one. They now share a
  `launchd_reload` helper in `_common.sh` that boots the old job out, waits for
  the label to actually go away (bootout is asynchronous — bootstrapping onto a
  dying job fails with EBUSY), bootstraps the file, and returns non-zero with
  launchd's own error when the daemon does not come up.

### Added

- **`claude_path` on `GET /health`** — the `claude` binary the daemon resolves
  on its own PATH, or `""` when it resolves none. This is the fact no external
  observer can determine: a service unit corrected on disk does not reach a job
  already loaded, so the daemon's own answer is the only reliable one. It is a
  single resolved path, never the surrounding environment.

## [1.3.5] — 2026-08-16

**One check that was always wrong.** A patch: no schema change (stays v7), no
config change, no new MCP tool.

### Fixed

- **`doctor`'s `dashboard-port` check no longer warns about the healthy state.**
  It reported `127.0.0.1:7777 is in use (a daemon may already be running)` on
  every machine where the daemon *was* running — warning about exactly the thing
  the user wants, and the only warning with nothing to act on. A busy port is
  only a problem when something other than AXON holds it, so the check now asks:
  an AXON daemon answers `/health`, and that is a pass naming the serving
  profile. A foreign listener still warns, and now carries the `lsof` command to
  find it.

  The probe is loopback-only with a 1.5s timeout and a capped read, so `doctor`
  cannot hang on a socket that accepts but never speaks HTTP, and cannot be fed
  an unbounded body by whatever is listening.

## [1.3.4] — 2026-08-16

**`axon doctor` now tells you how to fix things.** A patch: no schema change
(stays v7), no config change, no new MCP tool, no behaviour change to any
existing command.

### Added

- **Every actionable doctor check carries the command that fixes it.** `doctor`
  said what was wrong but rarely what to do about it — "ollama not found on
  PATH" left the reader to go and find the install command themselves. `Detail`
  now says what is wrong and a new `Check.Fix` says what to do: rendered by the
  CLI as a dim `↳ fix:` line under the check, and emitted as `remediation` by
  `--json` so a GUI can offer it as a copyable command rather than making the
  user parse prose.

  Populated for every warning a user can act on: a missing `claude`, `ollama`,
  `yt-dlp`, `tesseract`/`poppler` (with the right command per platform), an
  unreachable or unpulled Ollama model, an Apple helper needing `axon init`, an
  unusable vision provider, and a service unit whose PATH cannot resolve
  `claude`.

- **`path_env` on `axon service status --json`** — the PATH the installed unit
  hands the daemon, resolved from the installing shell at install time.

  This exists because of a real, reproducible bug. A GUI client is started by
  LaunchServices with `PATH=/usr/bin:/bin:/usr/sbin:/sbin` — no Homebrew, no
  `~/.local/bin` — so a child `axon doctor` reported `claude`, `ollama` and
  `yt-dlp` missing on a machine whose login shell finds all three. That is worse
  than no report: it sends the user to reinstall tools they already have. It is
  the same failure the *daemon* hit under launchd in 1.3.2, and the fix is the
  same PATH, now readable by anything that needs it.

### Changed

- The service-unit PATH parser moved from `internal/core` to `internal/service`,
  where the units are generated, so `doctor` and `service status` share one
  implementation instead of two regexes drifting apart.

## [1.3.3] — 2026-08-16

**Machine-readable seams for GUI clients.** A patch by version number but
additive in content: four new read-only surfaces, no schema change (stays v7),
no config change, no new MCP tool, no behaviour change to any existing command.

Every one of these exists because the new macOS menu bar app
([Axon Companion](https://github.com/jandro-es/axon/releases/tag/companion-v0.1.0),
`apps/companion/`) needed to ask the daemon something it could not answer.
The rule was that the daemon grows the seam rather than the client working
around it — so each is a general capability, useful to any client, not a
Companion special case.

### Added

- **`axon doctor --json`.** Only the styled TTY renderer existed, so no program
  could read the report. Emits `{profile, status, checks[{name, status, detail}]}`
  on stdout and keeps the existing non-zero exit on a failing check. Note the
  daemon folds remediation advice into `detail` — there is no separate field;
  render `detail` verbatim.
- **`axon service status [--json]`.** `service` could install, uninstall and
  print a unit but not say whether one was installed, leaving a client to stat
  a plist or shell to `launchctl` — duplicating semantics the CLI owns. Reports
  `{profile, kind, path, installed, supported}`, including where the unit
  *would* go when absent.
- **`started_at` on `GET /health`.** Clients showing uptime had to keep their
  own "first seen" clock, which resets on client restart and lies across a
  daemon restart. Stamped at the top of `axon start`, so it measures the whole
  process lifetime rather than the time the dashboard bound.
- **Dashboard tabs are addressable.** The SPA had no routing at all — `tab` was
  plain `useState`, so no tab could be linked to. `#review`, `#actions`,
  `#tokens` and the rest now open that tab on load, are written on every tab
  change, and follow `hashchange`, making Back/Forward and copy-link work. An
  unknown fragment falls back to Overview.

### Fixed

- **Security advisories in the toolchain and dependencies.** Go directive
  1.26.5 → 1.26.6, clearing five stdlib advisories (`net/url` GO-2026-6218,
  `crypto/tls` GO-2026-6090, `net/http` GO-2026-6089, `encoding/xml`
  GO-2026-6088, `encoding/asn1` GO-2026-5972); `golang.org/x/text` 0.38.0 →
  0.39.0 (GO-2026-5970); and `postcss`/`nanoid` patch bumps under Vite. Both
  ecosystems report zero vulnerabilities.
- **`make release` and the rest of the Makefile.** A regression introduced while
  adding the Companion build targets replaced the root Makefile wholesale,
  removing the release cross-compile matrix, `doctor`/`setup`/`update`/`reload`/
  `uninstall`/`install` and the quality gates. Restored, with the Companion
  targets re-applied as their own section. `.github/workflows/release.yml` runs
  `make release`, so this was load-bearing for tagging any release at all.

## [1.3.2] — 2026-07-12

**Supervised daemon finds its tools; failed runs show why.** A service/observability
patch — no schema change (stays v7), no config change, no new MCP tool.

### Fixed

- **Every Claude-backed automation failed under launchd with
  `exec: "claude": executable file not found in $PATH`.** launchd (and systemd)
  start daemons with a minimal system PATH, so a `claude` installed in
  `~/.local/bin` is visible to the user's shell but not to the supervised daemon.
  Service units generated by `axon service install` now embed a `PATH` resolved at
  generation time: the directories of the daemon's external tools (`claude`,
  `yt-dlp`, `ollama`) as found on the installing shell's PATH, plus the standard
  system dirs (`service.DaemonPathEnv`).

### Added

- **`axon doctor` `service-path` check.** Parses the installed launchd/systemd
  unit and warns when its PATH cannot resolve `claude` — catching the
  "works in my shell, dead under the service" case with a remediation hint
  (re-run `axon service install` and reload). An absent unit passes: the daemon
  then runs manually with the shell's own PATH.
- **Failed runs surface their error on the dashboard.** `GET /api/runs` now
  carries `runs.error`; the Runs list renders the failure reason inline on failed
  rows (truncated, full text on hover), so a red badge is no longer a dead end.

## [1.3.1] — 2026-07-11

**Actions dashboard: fix, polish, and open-in-Obsidian.** A dashboard-only patch —
no schema change (stays v7), no config change, no new MCP tool.

### Fixed

- **Actions tab showed "0 shown" despite a non-zero open count.** `GET /api/actions`
  serialised the derived `db.Action` rows with Go's default PascalCase field names,
  but the SPA filtered and rendered on snake_case (`a.state`, `a.source_path`,
  `a.hash`), so every row was dropped from the "Open actions" list while the count
  tiles (a separate server-side map) still read correctly. Added snake_case JSON
  tags to `db.Action`; the dashboard is the only consumer of its raw JSON (the MCP
  path uses its own view type).

### Changed

- **Redesigned the Actions "Open actions" list** to match the console: sticky
  per-bucket headers with a semantic urgency dot and a count, hairline rows with a
  hover lift, wikilink/emphasis stripped from task text for scannability, source
  notes collapsed to their bare name (full path on hover), and a quiet `done`
  affordance that surfaces on row hover/focus.

### Added

- **Open-in-Obsidian links.** Each action's source-note chip is now an
  `obsidian://open?vault=…&file=…` deep link that opens the note holding the task.
  `GET /api/actions` carries the vault name (its folder basename) when a vault is
  wired; the link degrades to plain text otherwise.

## [1.3] — 2026-07-11

**"Perceive & research."** 1.2 deepened what AXON *knows*; 1.3 widens what it can
*take in and reason over*. Two slices land together: **images and screenshots**
become understood, searchable, tagged notes (read locally — OCR first, on-device
vision when the text is sparse), **long-form video and podcast URLs** become
linked transcript notes, and a question flagged for depth triggers **bounded,
budgeted, cited web research** that lands as a synthesised vault note. Same
constitution as always: local-first, every model call through the chokepoint,
every write wikilink-safe, everything toggleable, all-off still useful, the vault
rebuilds the DB and never the reverse. No migration (schema stays v7); no new MCP
tool. Both new input surfaces are opt-in, allow-listed, redacted, and off on the
work profile by default.

### Added

- **Multimodal ingestion (H1, FR-171…173, ADR-035).** Images/screenshots ingest
  via **OCR-first** (Apple on-device / tesseract, incl. a Swift `--image` helper
  mode) then a **local Vision seam** (`ollama:<model>` now, Apple image tier
  behind the same seam) when OCR text is sparse; the source image is archived to
  `03-Resources/Knowledge/attachments/<hash>.<ext>` and embedded `![[…]]`
  (archive-never-delete). Media URLs (YouTube family + `--media` + `media_hosts`)
  become transcript notes via a detected `yt-dlp`; caption-less URLs land as a
  flagged `00-Inbox` capture with zero model calls. Vision is a **local
  perception primitive** — budget-exempt, not chokepoint-routed (no Claude vision
  path). Images are CLI-only (the `AllowLocalFiles`/SSRF guard). Config:
  `ingestion.vision`/`media_hosts`/`caption_langs`; advisory `vision`+`media`
  doctor checks.
- **Deep-research automation (H2, FR-174…176, ADR-036).** A new `deep-research`
  automation (off by default, personal-first): a `#deep`-tagged question in
  `03-Resources/Research Questions.md` carrying curated seed URLs fetches each
  through the existing `Pipeline.Ingest` (egress policy + pre-send redaction +
  dedup + chunk/embed) into `03-Resources/Knowledge/`, then one **closed-book
  `synthesis`-tier chokepoint call** (no web tools; sources are data, NFR-05)
  writes a wikilink-safe `axon:report` note under `03-Resources/Research/<slug>.md`
  with a deterministic **Sources** list, plus an `axon:deep` pointer block in the
  questions note. Bounded by `research.max_fetches` (8) + `research.budget_tokens`
  (120k); a current report + no fresh content + unchanged question ⇒ currency
  skip; a denied host is never fetched. Config: `research.enabled`/`max_fetches`/
  `budget_tokens` + the `deep-research` automation seed; advisory `research`
  doctor check.

### Changed

- **1.3 rescoped before build.** The release was narrowed from seven slices under
  a "reach" theme to the **two** shipped above under **"perceive & research"**.
  **Removed from 1.3** (not currently scheduled, may return on their own merits in
  a later roadmap): channel delivery & capture-back, the meeting & voice pipeline,
  calendar & email read-only context, continuous-capture import, and Obsidian
  CLI / Bases integration.

## [1.2.5] — 2026-07-10

**"Act on it."** 1.2 made the vault remember and reason; 1.2.5 makes it **act** —
every action ("task") scattered across the knowledge base is collected into one
trusted, always-current view, its state (open / due / overdue / waiting / someday
/ done) visible at a glance on the dashboard and inside the vault, with a
one-click way to deal with each. Simple to use, GTD-robust underneath: frictionless
capture, one trusted system, next-actions separated from someday/waiting, and a
weekly-review loop that keeps the lists honest. Same constitution: local-first,
every model call through the chokepoint (only T6 spends tokens, and it's off by
default), every write wikilink-safe, everything toggleable, all-off still useful
(S8), the vault rebuilds the DB and never the reverse (S9). Net-new slate: T1–T6
(FR-157…170, ADR-033/034, migration 0007).

### Added

- **Action index — grammar, derived table, CLI (FR-157…FR-159, ADR-033)** — a
  checkbox line anywhere in the vault, in the **Obsidian Tasks emoji grammar**
  (📅 due, ⏳ scheduled, 🛫 start, ✅ done, priority, `@context`, `#someday`/`#waiting`),
  is the single source of truth. A new pure `internal/actions` package is the one
  structured task parser; a **derived, disposable `actions` SQLite table**
  (migration 0007) is rebuilt inside the reindex transaction from Markdown
  byte-equivalently (S9); `axon actions` lists/filters/counts (`--status`,
  `--project`, `--context`, `--json`). The GTD **status bucket is computed at read
  time** (overdue/today/scheduled/next/waiting/someday), so nothing ages at
  midnight. Zero model calls.
- **Consolidation automation (FR-160/161)** — a zero-model `actions-consolidate`
  automation (daily, **enabled by default**) renders the whole index into the
  `axon:actions` managed block of `01-Projects/Actions.md` in GTD engage order
  (Overdue · Today · This week · Next by project → context · Waiting · Someday ·
  Done-this-week) as plain `[[source]]` references — never duplicate checkboxes.
  Change-gated on the rendered projection (an unchanged day writes nothing). The
  essential `heartbeat` gains a deterministic `tasks: N open (M overdue)` counter
  from the index.
- **Dashboard Actions tab + completion (FR-162…FR-164, ADR-034)** — `GET /api/actions`
  (list + GTD counts + a 30-day completion trend) and an **Actions** SPA tab
  (stat tiles, trend chart, filterable list with per-row **done** buttons). The
  one write in the theme: `POST /api/actions/complete` → **`vault.CompleteAction`**,
  a byte-precise, hash-addressed checkbox toggle (`[ ]`→`[x]` + `✅ date`) — a
  stale hash refuses with 409, nothing written. Guarded like the other browser
  mutations (loopback + Host + `X-Axon-Actions` header + `dashboard.actions_enabled`
  kill-switch); an `action.done` SSE event.
- **MCP action tools + SessionStart pointer (FR-165/166)** — `actions_list` (read,
  zero-spend, in the agentic read allowlist) and `action_complete` (interactive
  completion, **structurally excluded from every agentic subprocess** — the same
  containment as `vault_ask`, so ADR-034's "never headless-agent-driven" holds).
  SessionStart injects one deterministic pointer line — `Actions: N open (M due
  today, K overdue) → [[Actions.md]]` — from the index, no model call.
- **Stale-action sweep & Someday demotion (FR-167/168)** — a zero-model
  `actions-review` automation (weekly, off by default) proposes open, undated
  actions in notes untouched for > `actions.stale_after_days` (default 30) to the
  review queue; **accepting demotes the task to Someday/Maybe** — `vault.TagAction`
  appends `#someday` to the source line (additive, never completes, never deletes).
- **Implicit action extraction (FR-169/170)** — the only 1.2.5 token spender: an
  opt-in routine-tier `action-extract` automation (off by default, chokepoint,
  local-routable per ADR-015, change-gated, budget-bounded, NFR-05) extracts
  implicit commitments ("I should email John…") from recent notes to the review
  queue; **accepting appends a real checkbox** to the source note's `axon:tasks`
  managed block, which the parser indexes as a genuine, completable action.

### Notes

- **ADR-033** (checkbox lines as the source of truth + the derived, disposable
  index) and **ADR-034** (task completion — and, by extension, `#someday`
  demotion — as a byte-precise, user-initiated, never-agentic additive
  checkbox-line edit) are the two new architecture decisions. Migration 0007 adds
  the `actions` table. Twenty-three standard automations.

## [1.2.0] — 2026-07-10

**"Remember & reason, cheaply."** 1.0 built the self-maintaining vault; 1.1 made
it answer; 1.2 gives it a real memory architecture (temporal facts with validity
intervals and supersedence), the intelligence that exploits it
(contradiction-aware answers, scheduled resurfacing, near-duplicate merges), an
ambient related-notes surface off the embeddings already present, and an
eval-gated local-model tier so Claude is reserved for what deserves it. Same
constitution: local-first, every model call through the chokepoint, every write
wikilink-safe, all-off still useful (S8), the vault rebuilds the DB and never the
reverse (S9). Net-new slate: R1, R2, R5, R7, R8, R9 (FR-134…156, ADR-028…032).

### Added

- **Temporal memory layer (FR-134…FR-137, ADR-028)** — memory evolves from an
  append-only dated log into episodic entries + **semantic facts with validity
  intervals**. `MEMORY.md`'s `axon:memory` block gains a backward-compatible
  interval grammar (`valid_from`, tombstoned supersedence — nothing deleted); a
  derived `memory_facts` SQLite table (migration 0005) is rebuilt byte-equivalently
  by `axon reindex` (S9). Consolidation extends `memory-distill`; a life-change
  ("moved London → Tokyo") flows through the C1 reconcile review-queue flow, closing
  the old fact's interval on accept. SessionStart injection prefers currently-valid
  facts.
- **Local synthesis validation & routine-tier promotion + `axon eval` (FR-140…FR-145,
  ADR-029/030/031)** — an eval harness (`axon eval`) with golden sets drawn from
  AXON's own tasks, graded pass/fail by rubric against any `(provider, model)` pair;
  an eval-gated admission gate so `models.routine: ollama:<model>` is supported only
  once it passes thresholds on this machine (`doctor` reports status; an `eval-drift`
  automation re-runs evals when a model's Ollama digest changes); and a per-call
  verification cascade — a schema-valid local `routine` answer is scored by a cheap
  local judge (`models.verify`) and escalates to Claude below `models.verify_min_score`,
  all ledgered. Default off.
- **Contradiction-aware ask (FR-146/FR-147)** — when retrieval surfaces sources that
  disagree, the grounded answer flags it: both claims cited with their dates,
  newest-valid preferred, no silent averaging. One clause on the synthesis prompt
  emits a leading `CONFLICT` sentinel, stripped into an additive `Answer.Conflicted`
  flag (grounding gate, `NOT_FOUND`, and citation contract unchanged). Surfaced on
  `vault_ask` (`⚠ Sources conflict`) and the dashboard `/api/ask` response. One
  chokepoint call, no extra tokens.
- **Ambient related-notes surface (FR-148/FR-149/FR-150)** — the embeddings already
  present exposed as a live "related to what I'm looking at" surface: `axon related
  <note>`, a `vault_related` MCP tool (default set + agentic read allowlist —
  zero-spend), and a dashboard **Related** tab backed by `GET /api/related` (gated by
  `dashboard.related_enabled`). Pure vector math over the ANN seam — **no model
  call**, <100 ms warm.
- **Resurfacing with review scheduling (FR-151/FR-152/FR-153)** — the resurfacer
  upgrades from "propose once, silence forever" to a light FSRS-flavoured review
  queue: per-pair `{rung, due, last}` schedule (interval ladder
  `resurfacing.intervals_weeks`, default `[1,2,4,8,16]`) persisted in
  `automation_state`, fed by the pair's own queue+archive outcomes (dismiss +1 rung,
  accept +2 — intervals lengthen on acceptance). An opt-in routine-tier contradiction
  check (gated on `budget_tokens > 0`) reclassifies genuine clashes into a new
  `contradicts` review kind.
- **Near-duplicate merge proposals (FR-154/FR-155/FR-156, ADR-032)** — a weekly
  zero-model `merge-proposals` sweep proposes near-duplicate note pairs (mean-vector
  cosine ≥ `merge.threshold`, default 0.92) to the review queue. Accepting runs the
  wikilink-safe `vault.Merge` (the destructive-op design pass): the more inbound-linked
  note survives, keeps its prose and gains the loser's body in an additive
  `axon:merged` block, all inbound links retarget to the survivor, and the loser is
  archived intact to `.trash/merged/` — **never deleted** (zero broken links, both
  originals recoverable). No MCP tool, no agent-driven merge; disabled by default.

## [1.1.0] — 2026-07-06

**"Now it answers."** Grounded-or-silent `ask` on three surfaces with wikilink
citations, ANN retrieval, a local reranker, standing research questions, entity
pages, project pulse, a capture endpoint, OCR, and contradiction-aware memory
distillation (FR-108…FR-133, ADR-023…ADR-027).

### Added

- **`axon ask` (FR-108…FR-110)** — grounded-or-silent answers from the vault:
  hybrid retrieval builds a bounded context, a deterministic gate refuses
  unanswerable questions for free, one synthesis-tier call answers with
  `[[wikilink]]` citations, and a code-enforced contract guarantees every citation
  resolves to a retrieved note — hallucinated or missing citations surface as
  refusals listing the sources.
- **`vault_ask` + dashboard Ask panel (FR-111/FR-112, ADR-023)** — the grounded
  `ask` engine on two more surfaces: a `vault_ask` MCP tool (Claude Code + Desktop)
  and a dashboard **Ask** panel backed by `POST /api/ask` (the dashboard's first
  token-spending action), guarded identically to review actions and gated by a
  `dashboard.ask_enabled` kill-switch. `vault_ask` is excluded from the agentic
  allowlist by construction.
- **Pluggable ANN vector index (FR-113…FR-115, ADR-025)** — a `db.VectorIndex` seam
  with an in-house IVF-flat approximate index behind `retrieval.index: ann` (default
  `brute`). Deterministic spherical k-means into an in-file `vec_centroids` table;
  auto-falls back to exact brute below `retrieval.ann.threshold` (default 10 000) and
  is bit-identical to brute at `nprobe ≥ k`. Single-file SQLite promise intact — no
  server, no new dependency.
- **Standing research questions (FR-116/FR-117)** — a weekly `research-questions`
  automation answers questions in `03-Resources/Research Questions.md` from your vault
  (grounded `ask` per question) into an `axon:answers` block with citations and a
  confidence marker. Never edits your prose; disabled by default.
- **Contradiction-aware memory distillation (FR-118…FR-120)** — `memory-distill`
  detects when a new memory entry conflicts with an existing fact and proposes a
  `reconcile` review-queue item; accepting tombstones the old fact (never deletes)
  and holds the new one until confirmed.
- **Browser capture endpoint (FR-121/FR-122, ADR-024)** — `POST /api/capture` and a
  served same-origin `/capture` page drop a URL/selection into `00-Inbox/` for the
  `capture` automation, guarded like review/ask actions and gated by
  `dashboard.capture_enabled`. Ships a bookmarklet + macOS Shortcuts recipe.
- **OCR for scanned PDFs (FR-123…FR-125, ADR-026)** — fallback OCR when a PDF's text
  layer is too thin: an on-device Apple Vision helper (macOS) or a tesseract pipeline,
  wired into the ingestion extract path; `axon init`/`doctor` provision and report it.
- **Local reranker (FR-126/FR-127, ADR-027)** — an optional Ollama pointwise reranker
  behind `retrieval.rerank` that re-scores an overfetched candidate pool, best-effort
  (falls back to the fused order on error). A retrieval primitive outside the
  chokepoint (like embeddings).
- **Entity pages (FR-128…FR-130)** — an `entity-pages` automation extracts named
  people/projects from new notes into an auto-maintained `Entities/` index with
  wikilink-safe mention lists. Disabled by default.
- **Project pulse (FR-131…FR-133)** — a weekly `project-pulse` automation reads
  `01-Projects/` + USER goals into an `axon:pulse` block (progress, stalls, next
  actions) and nudges stale projects to the review queue. Disabled by default.

## [1.0.0] — 2026-07-04

The v1 contract is complete: every requirement in FR-01…FR-107 / NFR-01…NFR-14
is implemented, audited (see `docs/PRODUCTION-READINESS.md`), and documented.
Cardinal rule 1 is generalized by ADR-015 (no generative call — Claude or
local — bypasses the token manager); the vault contract is unchanged.

### Added

- **Agentic write tools (ADR-022, FR-105…FR-107)** — opted-in agentic
  automations may now call the managed-block-safe write tools (`vault_patch`,
  `vault_write`, `daily_append`, `memory_remember`; never `vault_move`),
  enforced by the same dual allowlist as reads (client `--allowedTools` +
  server `axon mcp --tools`). `axon run <name> --dry-run` spawns the agent
  with **server-enforced report-only** write tools — each validates and
  reports what it would change without mutating (a real preview at real token
  cost). A mid-run budget kill leaves a prefix of per-tool-atomic, idempotent
  writes — never a half-edited note; a re-run converges. Compaction is the
  first user: its agentic path writes `axon:summary` via `vault_patch`
  (archive-first and the `agentic:false` deterministic write unchanged).
  Closes ADR-017's two reasons for deferring write tools.
- **Heartbeat synthesis (opt-in)** — setting `automations.heartbeat.model`
  (e.g. `classify`, local-routable per ADR-015) adds one budget-checked,
  single-line synthesis to the heartbeat block when something is noteworthy
  (inbox items, pending review proposals, or an active budget guard);
  budget defer or model error degrades absolutely to the plain status line.
  Default remains zero model work.
- **ADR follow-up slices (FR-102…FR-104)** — the link-suggester now remembers
  what it proposed (`link-suggester:proposed`, shared proposal-memory helpers
  with the resurfacer): a dismissed suggestion stays dismissed and embedding
  growth stops re-queuing the same pairs. Resolved review-queue lines older
  than 7 days compact into `.axon/review-queue-archive.md` whenever a
  resolution rewrites the queue (archive-append before rewrite; emptied
  section headers dropped; pending lines untouched). And the generated hook
  settings wire `SessionEnd`: cleanly-ended sessions distill on the next
  tick via a sticky `ended` flag instead of waiting out the 30-minute idle
  heuristic, which stays as the crash fallback. Closes the last ADR-noted
  follow-ups (ADR-018/020/021).
- **Conditional feed polling (FR-101)** — the subscriptions automation now
  stores each feed's `ETag`/`Last-Modified` and polls with
  `If-None-Match`/`If-Modified-Since`; a `304 Not Modified` is a free skip
  (no download, no parse, no state churn), reported as "N unchanged (304)"
  in the run summary. Validators live in `automation_state` and prune
  automatically when feeds are removed. Closes ADR-019's remaining
  optimization note.
- **`axon subscribe` CLI (FR-100)** — manage feed subscriptions without
  hand-editing config: `axon subscribe <url>` fetches the feed through the
  egress-policied fetcher, parses it (gofeed), and appends it to
  `subscriptions.feeds` via the comment-preserving editor with re-validation
  and an atomic write (`--no-verify` skips the fetch); a host outside the
  ingest policy is refused with guidance unless `--allow` explicitly opts it
  into `ingest_domains_allow`. `subscribe list` shows each feed's seen-state;
  `subscribe remove <url>` drops the feed and its seen entry so
  re-subscribing re-baselines (subscribe-from-now). Closes ADR-019's noted
  follow-up slice.
- **Session memory capture (ADR-021, FR-97…FR-99)** — AXON now remembers
  what your sessions decided. The Stop hook records finished vault sessions
  (paths only, silently, gated by `memory.capture_sessions` — on by default,
  off for stricter profiles); the new `session-distill` automation distills
  each idle session once with a single classify-tier call (local-routable)
  into decision/lesson/preference entries in MEMORY.md (`source: session`),
  where the SessionStart injection already surfaces them to every future
  session and memory-distill's compaction curates them over time. Redaction
  applies before the model sees any transcript text (NFR-14).
- **Review-queue actions on the dashboard (ADR-020, FR-94…FR-96)** — a new
  Review tab lists every pending proposal (link suggestions, structured
  inbox-triage moves, resurfaced connections, capture records) with one-click
  accept/dismiss. Accepts are wikilink-safe by construction: links land in
  the note's `axon:links` managed block, triage moves go through the
  link-rewriting `vault.Move`, and the queue file itself is only touched by
  the new `.axon/`-guarded rewriter. The dashboard's mutation surface is
  exactly these resolutions (JSON + custom-header guard forcing a CORS
  preflight; loopback + Host-guard unchanged). Inbox-triage now emits
  structured JSON proposals so its accepts actually move notes. Also ships
  **FR-64** — every chart's data exports as CSV/JSON — closing the final
  open requirement of the original v1 contract.
- **RSS/feed subscriptions (ADR-019, FR-91…FR-93)** — declare feeds in
  `subscriptions.feeds` and AXON polls them hourly through the same
  egress-policied fetcher as every ingest, feeding new items into the
  standard pipeline (deduped, redacted, ledgered, optionally enriched on the
  routine tier). Volume is structural: subscribe-from-now (no backfill
  floods), at most `max_per_tick` items per feed per tick, one attempt per
  item. The agentic weekly digest now synthesizes across your subscriptions.
  New dependency: `mmcdole/gofeed` (feed parsing; ADR-justified).
- **Proactive layer (ADR-018, FR-88…FR-90)** — AXON now comes to you. A daily
  `briefing` automation writes an `axon:briefing` block into the daily note
  (notes changed, new sources, automation activity, review queue, budget)
  plus a short narrative on the routine tier — local-routable, budget-capped,
  degrading to facts-only under pressure — and every Claude session opens
  with a one-line pointer to it. A weekly `resurfacer` proposes review-queue
  connections between what you're working on now and notes dormant for 90+
  days, by mean-chunk-vector similarity (shared with the graph view), with
  persistent proposal memory so nothing is suggested twice. Zero model calls.
- **Agentic automations (ADR-017, FR-84…FR-87)** — knowledge-digest and
  compaction now run Claude headlessly **with AXON's read-only MCP tools**
  (vault/knowledge search, note reads, backlinks): the digest actually reads
  the week's sources instead of being told a count, and compaction checks
  backlinks before distilling. Enforcement is structural: no built-in tools,
  a per-call `--allowedTools` list **and** a server-side `axon mcp --tools`
  filter, bounded turns, and a streaming kill-switch that terminates a run
  the moment `automations.<name>.budget_tokens` is exceeded — with the real
  accumulated usage ledgered on every path, including kills
  (`token.run_budget_kill`). `agentic: false` per automation restores the
  one-shot behavior, which also remains the automatic degradation path.
  Note: `budget_tokens` was previously display-only and is now enforced for
  all automations (one-shot calls defer when the estimated input exceeds it).
- **Universal capture (ADR-016, FR-26 + FR-81…FR-83)** — the new `capture`
  automation turns `00-Inbox/` into a capture funnel: paste a URL on its own
  line in any inbox note, or drop a PDF/file into the folder, and AXON ingests
  it within minutes through the standard pipeline (egress-policied, deduped,
  ledgered), files the result under `03-Resources/Knowledge/`, and moves the
  original wikilink-safely to `04-Archive/Capture/YYYY-MM/` — nothing is ever
  deleted, and inbox notes are never modified. Ticks are change-gated on the
  inbox listing; failures are remembered (no retry spam) and surfaced once in
  the review queue. Mobile capture works with zero mobile code via vault sync.
  New optional config: `capture.enrich` (heuristic default | claude via the
  chokepoint) and `capture.archive_dir`.
- **Local model routing (ADR-015, FR-77…FR-80)** — the `classify` and
  `routine` tiers can now be served by local providers via provider-prefixed
  model strings: `models.classify: "ollama:qwen3:8b"` (local Ollama chat) or
  `models.classify: "apple"` (Apple Foundation Models on-device model;
  macOS 26+, Apple Silicon, Apple Intelligence, classify tier only — delivered
  with the same compiled-at-init Swift helper pattern as Apple embeddings).
  Local calls run through the token-manager chokepoint and are fully ledgered
  (provider-prefixed model strings, `cost_usd` null) but **budget-exempt**:
  they never consume the day/week windows or trigger defer/deny/downgrade —
  budgets keep meaning Claude quota. On local failure or schema-invalid
  output, `models.local_fallback` (default `claude`) retries locally once and
  then falls forward to Claude through the normal budget path, or fails
  visibly when set to `fail`. `axon configure models` gained a provider step
  with convergence probes, and `axon doctor`/`axon init` report and converge
  the configured local providers. New optional config: `models.ollama_host`,
  `models.local_fallback`, `models.apple_helper`.

- **Build versioning you can check** — `axon version` reports the version,
  commit, build date, and Go/OS/arch, with `--short` for scripts; `axon --version`
  works too. Every build is stamped: `make build`/`make release` inject the exact
  `git describe` version, commit, and date via `-ldflags`, and a plain
  `go build`/`go install` falls back to Go's embedded VCS commit — so no build is
  ever an anonymous `0.0.0-dev`.
- **`axon automations` [--json]** — list every automation with its enabled state
  (config + policy), purpose, schedule, and last run (status, when, tokens, and
  the skip/error reason).
- **`axon health` [--json]** — a 0–100 vault health score with a letter grade and
  per-dimension breakdown: index & link integrity, automation reliability, and
  knowledge freshness. Read-only; no model call.
- **`axon ingest --enrich`** — opt into Claude-backed metadata enrichment routed
  through the token-manager chokepoint; the ingest result now reports how the
  metadata was produced and the tokens it cost (deterministic heuristic remains
  the default, at zero tokens).
- **Professional install/update system** — a self-documenting `Makefile`
  (`make` lists everything): `doctor`, `install`, `setup`, `update`, `reload`,
  `uninstall`, and `release` (cross-compiled macOS/Linux × amd64/arm64 binaries).
  A cross-platform dependency **preflight** (`scripts/preflight.sh`, `make doctor`)
  checks the build + runtime toolchain and prints the exact install command for
  your package manager. New Linux (`systemd --user`) install/update/uninstall
  scripts sit alongside the macOS ones, and an `update` flow rebuilds, swaps the
  binary (reporting the version delta), converges the profile (`axon init` — DB
  migrations, scaffold, wiring, dashboards), restarts the daemon, and lists newly
  shipped config settings. See [INSTALL.md](INSTALL.md).

### Changed

- **Clearer console output** — a shared `internal/ui` styler gives commands
  consistent colour + status glyphs, auto-disabled for pipes/non-TTY and honouring
  `NO_COLOR`/`FORCE_COLOR`. Errors now render as a clear block with an actionable
  fix hint (e.g. a missing config points you at `axon init`).
- **Descriptive budget-guard messaging** — when the token guard pauses a
  non-essential automation, the skip reason now names the window and threshold
  (e.g. "budget guard active — daily 82% ≥ 80% …") instead of a bare "budget",
  and `axon status` shows the same reason.
- `make uninstall` replaces `make uninstall-macos` (now OS-aware); `make setup`
  works on Linux as well as macOS.

## [0.10.0] — 2026-06-28

Completed the remaining deferred requirements, so every M/S requirement in the
contract (`docs/03`) is now implemented.

### Added

- **PDF ingestion (FR-21)** — PDFs go through the same fetch→extract→enrich→
  chunk→embed pipeline as URLs and text files (`internal/ingestion`, via
  `ledongthuc/pdf`); malformed PDFs surface a clear error, never a crash.
- **`config get` / `config set` (FR-04)** — read and update config values by
  dotted key (resolved relative to the active profile). `set` preserves comments
  and formatting and re-validates before writing; invalid changes are refused.
- **`stop` (FR-04)** — gracefully stops the daemon for the active profile via a
  per-profile pidfile (`start` now writes one); stale pidfiles are cleaned up.
- **`metrics_query` MCP tool (FR-50)** — token-ledger aggregates (by day/
  operation/model) plus current budget windows, for dashboards and agents.
- **Obsidian MCP interop (FR-54)** — `profiles.<p>.interop.obsidian_mcp` registers
  a community Obsidian MCP server alongside AXON's own when running
  `axon mcp install`; AXON's server stays the default vault contract.
- **`api_key` direct-API adapter (FR-33/FR-40/FR-41)** — in `auth_mode: api_key`
  AXON calls the Anthropic API directly (`anthropic-sdk-go`) with **exact
  `count_tokens`** pre-flight and per-token cost; subscription/enterprise still
  use Claude Code. Still mediated by the token-manager chokepoint.
- **Keychain secrets** — `keychain:NAME` references resolve from the OS keychain
  (`zalando/go-keyring`), alongside `env:NAME`.

### Notes / optional future polish (not contract requirements)

- ~~Heartbeat one-line model synthesis~~ — built (opt-in via
  `automations.heartbeat.model`; see Unreleased).
- ~~Resolved-IP pinning across the dial~~ — closed as covered: the dialer's
  `Control` hook validates the concrete resolved IP on every connection
  attempt, so DNS-rebinding to internal ranges is already refused at dial
  time; pinning adds no security value (evaluated 2026-07-04).

## [0.9.0] — 2026-06-28

Phase 9 — multi-client integration (Claude Desktop) (FR-74…FR-76, ADR-012,
Component 13). With this, the full spec pack (`docs/00`–`13`) is implemented.

### Added

- **`axon mcp install --client code|desktop`** — registers the AXON MCP server
  with a Claude client. `desktop` merges a profile-scoped entry into
  `claude_desktop_config.json` **non-destructively** (other servers preserved;
  an unparseable existing file is refused, not clobbered); `code` (re)generates
  the project `.claude/` wiring. `--print` previews the registration JSON.
- **`internal/clients`** — OS-specific Claude Desktop config-path resolution,
  the non-destructive merge, and registration detection.
- **Per-client `doctor` checks** — `client:claude-code` and
  `client:claude-desktop` report whether AXON is registered (and for which
  profile) and state Claude Desktop's reduced guarantees honestly: tools only,
  no hooks/skills/profile injection.

### Notes

- Claude Desktop receives AXON's **tools** but not hooks, skills, subagents or
  headless automations (those remain Claude Code). AXON's own tools stay
  wikilink-safe and path-sandboxed **in the server**, so vault safety does not
  depend on the client.

## [0.8.0] — 2026-06-28

Phase 8 — the personal memory & identity layer (FR-70…FR-73, NFR-14, ADR-011,
Component 12).

### Added

- **Identity layer** (`internal/identity`) — a first-class set of vault notes
  under `02-Areas/Profile/`: `USER.md` (profile), `SOUL.md` (assistant persona &
  boundaries) and `MEMORY.md` (durable entries in an `axon:memory` managed
  block). Generated wikilink-safely and never clobbering human edits.
- **`axon onboard`** — an interactive, idempotent wizard (no model call) that
  interviews the user, writes the identity layer, and (re)ensures the Claude Code
  wiring. Supports `--non-interactive`, `--from <file>` (YAML/JSON answers) and
  `--json` (secret-free report). `axon init` now nudges to run it.
- **SessionStart identity injection** — the hook injects a token-bounded snapshot
  of USER + SOUL + recent `MEMORY` into each Claude Code session with **no model
  call**; governed by `profiles.<p>.memory` (`inject`, `session_tokens`,
  `recent_entries`) and disablable per profile.
- **`memory_remember`** MCP tool — appends a dated durable entry to the
  `axon:memory` block, wikilink-safe, never touching human prose.
- **`memory-distill`** automation — distils recent daily-note activity into new
  memory entries and compacts an over-long block, through the token manager,
  change-gated and dry-run aware.

### Security

- **Personal-data privacy (NFR-14)** — the identity layer never reaches logs,
  events, the token ledger or exports; redaction (`policy.redaction_rules`) is
  applied to the injected block before any egress.

## [0.7.0] — 2026-06-28

The initial feature-complete build, implemented in phases against
[`docs/internal/11-build-roadmap.md`](docs/internal/11-build-roadmap.md).

### Added

- **CLI & bootstrap** — `axon init` (idempotent, verbose), `config validate`,
  `doctor`, profile resolution and a single self-contained binary.
- **Vault core** — wikilink-safe filesystem (`read`/`write`/`patch`/`move`,
  atomic, sandboxed), frontmatter parsing, `axon:*` managed blocks, link-graph
  builder, vault scaffold + note templates, and `reindex`.
- **Knowledge ingestion & search** — fetch → extract → clean → redact → hash →
  enrich → write → chunk → embed (Ollama) → index; hybrid FTS5 + vector search;
  `ingest`/`search` commands. (Vectors use a brute-force cosine store behind a
  repository seam — see ADR-010.)
- **Token & context manager** — the mandatory chokepoint (`Authorize`/`Run`/
  `BuildContext`/`Status`): local pre-flight estimate, day/week token windows,
  model selection + downgrade, ledger, and `status`.
- **Automation engine** — portable scheduler (cron + jitter + locks + catch-up),
  the run lifecycle (change-gate → budget pre-check → dry-run → record), the real
  `claude -p` adapter, the nine standard automations, and `run`/`start`.
- **Agent bridge** — the AXON MCP server (wikilink-safe vault tools, hybrid
  search, token/automation tools), Claude Code hooks (SessionStart/PreToolUse/
  PostToolUse/Stop), and a plugin (skills + subagents + `CLAUDE.md`).
- **Dashboard & observability** — a localhost HTTP API + SSE, an embedded
  Vite/React/Recharts SPA (tokens, usage, runs, ingestion, vault growth,
  knowledge graph, activity feed), `/health`, and in-vault Dataview dashboards.
- **Multi-profile, policy & hardening** — full profile isolation, policy
  enforcement everywhere, OS service units (`service`), portable `export`,
  `profiles` inspection, and docs.

### Security

- Vault path-traversal sandbox; SSRF protection (per-redirect egress
  re-validation, link-local/metadata IP block); agent-path local-file ingestion
  refused; provenance-field redaction; dashboard `Host`-header (anti
  DNS-rebinding) guard; hardened `PreToolUse` denylist.

### Notes / not yet implemented (at 0.7.0)

- PDF ingestion, the optional `auth_mode: api_key` in-process adapter, heartbeat
  model synthesis, richer `/health`, DNS-rebinding IP pinning on ingest, and
  `config get/set`. *(PDF ingestion, the api_key adapter and `config get/set`
  were implemented in 0.10.0.)*

[Unreleased]: https://github.com/jandro-es/axon/compare/v1.9.3...HEAD
[1.9.3]: https://github.com/jandro-es/axon/releases/tag/v1.9.3
[1.9.2]: https://github.com/jandro-es/axon/releases/tag/v1.9.2
[1.9.1]: https://github.com/jandro-es/axon/releases/tag/v1.9.1
[1.9.0]: https://github.com/jandro-es/axon/releases/tag/v1.9.0
[1.8.1]: https://github.com/jandro-es/axon/releases/tag/v1.8.1
[1.8.0]: https://github.com/jandro-es/axon/releases/tag/v1.8.0
[1.7.0]: https://github.com/jandro-es/axon/releases/tag/v1.7.0
[1.6.0]: https://github.com/jandro-es/axon/releases/tag/v1.6.0
[1.5.0]: https://github.com/jandro-es/axon/releases/tag/v1.5.0
[1.4.0]: https://github.com/jandro-es/axon/releases/tag/v1.4.0
[1.3.10]: https://github.com/jandro-es/axon/releases/tag/v1.3.10
[1.3.9]: https://github.com/jandro-es/axon/releases/tag/v1.3.9
[1.3.8]: https://github.com/jandro-es/axon/releases/tag/v1.3.8
[1.3.7]: https://github.com/jandro-es/axon/releases/tag/v1.3.7
[1.3.6]: https://github.com/jandro-es/axon/releases/tag/v1.3.6
[1.3.5]: https://github.com/jandro-es/axon/releases/tag/v1.3.5
[1.3.4]: https://github.com/jandro-es/axon/releases/tag/v1.3.4
[1.3.3]: https://github.com/jandro-es/axon/releases/tag/v1.3.3
[1.3.2]: https://github.com/jandro-es/axon/releases/tag/v1.3.2
[1.3.1]: https://github.com/jandro-es/axon/releases/tag/v1.3.1
[1.2.5]: https://github.com/jandro-es/axon/releases/tag/v1.2.5
[1.2.0]: https://github.com/jandro-es/axon/releases/tag/v1.2.0
[1.1.0]: https://github.com/jandro-es/axon/releases/tag/v1.1.0
[1.0.0]: https://github.com/jandro-es/axon/releases/tag/v1.0.0
[0.10.0]: https://github.com/jandro-es/axon/releases/tag/v0.10.0
[0.9.0]: https://github.com/jandro-es/axon/releases/tag/v0.9.0
[0.8.0]: https://github.com/jandro-es/axon/releases/tag/v0.8.0
[0.7.0]: https://github.com/jandro-es/axon/releases/tag/v0.7.0
