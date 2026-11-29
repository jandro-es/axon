# The dashboard

While AXON is running, its dashboard is at **<http://127.0.0.1:7777>** (the
address and port are the `dashboard.host` and `dashboard.port` settings). The
page is served by your own computer, cannot be reached from anywhere else, and
holds no passwords or tokens.

What each view shows (all update live, within seconds):

- **Tokens** — spend over time, stacked by automation × model.
- **Usage & budget** — day/week gauges + guard state (matches `axon status`).
- **Runs** — automation timeline with status/skip-reasons.
- **Review** — every pending proposal (link suggestions, structured triage
  moves, resurfaced connections, contradiction flags, and near-duplicate merge
  proposals) with one-click **accept / dismiss**, grouped under the heading
  each automation run filed them under. A group with two or more link
  suggestions also has **Accept all**: one confirmed click applies every link
  suggestion in that group. It takes link suggestions only — moves, merges and
  the rest keep their own click — and a suggestion whose note has since been
  moved or deleted is reported and left in the queue rather than stopping the
  others. Accepts are wikilink-safe by
  construction: links land in the note's `axon:links` managed block, triage
  moves go through the link-rewriting `vault_move`, and an accepted merge runs
  `vault.Merge` (survivor keeps its prose + gains the loser's content, links
  retarget, the loser is archived to `.trash/merged/` — never deleted). This is
  the dashboard's only mutation surface; resolved entries compact into
  `.axon/review-queue-archive.md` after a week.
- **Ask** — ask a question answered only from your notes: grounded-or-silent
  with `[[wikilink]]` citations (the same engine as `axon ask`). When your notes
  disagree, the answer leads with a **⚠ Sources conflict** flag and cites both
  dated claims (newest-valid preferred) rather than silently averaging. This is
  the one dashboard action that spends tokens; disable it per profile with
  `dashboard.ask_enabled: false`.
- **Related** — for a selected note, the most similar notes by embedding
  similarity (pure vector math over the ANN seam — **no model call, zero
  tokens**; the same engine as `axon related` and the `vault_related` MCP tool).
  Disable it per profile with `dashboard.related_enabled: false`.
- **Ingestion** — sources and embedding-queue depth.
- **Vault growth** — notes, links, words, inbox backlog.
- **Knowledge graph** — notes + wikilinks, filterable by folder/tag. Scroll to
  zoom, drag to pan, hover to light up a note's neighbourhood, click to open it
  in Obsidian. Beside it, **Hubs & orphans** lists your most-linked notes and
  every note nothing links to. Big vaults render the 400 best-connected notes of
  the current filter — the header says so; narrow with the folder/tag filters.
- **Actions** — your open tasks in GTD buckets, with Focus / All open / Someday
  views and a **Done** button that ticks the checkbox in the source note.
- **Activity feed** — the live event log, newest first, filterable by level and
  text, and pausable while you read.

The Overview leads with **Needs you**: pending proposals, failed runs, a paused
budget guard, inbox backlog, embedding queue, and any available update — each
row jumping to the tab that resolves it.

Every chart's dataset exports as CSV/JSON via per-card download links. Exports
are always the **whole series the daemon holds**, not the range on screen.

## Getting around

- **Appearance** — the switch at the top right picks **system** (the default,
  which follows macOS or your browser), **light**, or **dark**. Your choice is
  remembered per browser. Turn on Reduce Transparency and every translucent
  surface becomes opaque; Reduce Motion stops the animations.
- **Range** — one control (24h / 7d / 30d / All) sets the window for every chart
  on every tab.
- **Keyboard** — `⌘K` (`Ctrl-K` on Linux) opens the command palette; `1`–`9`
  jump to tabs, `/` focuses the current view's filter, `R` cycles the range, `T`
  cycles appearance, `?` lists the shortcuts, `Esc` closes whatever is open.
  Everything the palette does is also a click somewhere.
- **Status** — the profile pill opens a sheet with version and available update,
  uptime, database, embeddings model, the daemon's resolved `claude` path, and
  vault name, plus **Copy diagnostics** for when you file an issue.
- **Deep links** — every note name on the dashboard opens the note in Obsidian.
  `#review`, `#actions`, `#graph` and the other tab names work as URL fragments,
  so you can bookmark a tab (this is how the Companion app opens one).

There are also **in-vault Dataview dashboards** (`.axon/dashboards/`) you can open
inside Obsidian for inbox/projects/knowledge/link-suggestions.

[← Back to the guide](../GUIDE.md)
