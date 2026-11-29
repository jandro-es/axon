# Automations

The jobs AXON does by itself on a timetable, and how to run, switch off and
tune them. For what each one does and deliberately does not do, see the
[automations reference](../AUTOMATIONS.md). To define one of your own, see
[recipes](recipes.md).

`axon start` runs the in-daemon scheduler (cron, with jitter and per-automation
locks) and serves the dashboard. Each automation **gates on new material** — with
nothing changed it logs a skip and makes **no Claude call**.

Run any automation manually (same code path as the scheduler):

```bash
axon run knowledge-reindex
axon run daily-log --dry-run   # print intended edits + token estimate, write nothing
```

The standard automations (each toggleable in config, gated by `allowed_automations`):

| Automation | Model? | What it does |
|------------|--------|--------------|
| `budget-guard` | no | Pauses non-essential automations near the budget cap; essential, never paused. |
| `heartbeat` | no* | Writes a compact status line (inbox, budget) into today's daily note. *Setting its `model:` adds an opt-in one-line synthesis when something is noteworthy. |
| `knowledge-reindex` | no | Rebuilds notes/links and re-embeds pending chunks when the vault changes. |
| `context-export` | no | Writes a portable snapshot bundle to `.axon/exports/`. |
| `link-suggester` | no | Vector-similarity sweep proposing Zettelkasten links to the review queue; remembers what it proposed, so a dismissed suggestion stays dismissed. |
| `capture` | no* | The inbox funnel: ingests URLs pasted into inbox notes and files dropped into `00-Inbox/` (archives the originals). *`capture.enrich: claude` is optional. |
| `resurfacer` | no* | Weekly vector sweep proposing connections between recently-touched and dormant notes, scheduled at lengthening (FSRS-flavoured) intervals so a declined item returns later, not next week. *An opt-in routine-tier contradiction check (set `budget_tokens > 0`) reclassifies genuinely contradictory pairs. |
| `subscriptions` | no* | Hourly RSS/Atom polling into the ingestion pipeline ([Capturing things](capture.md)). *`subscriptions.enrich: claude` is optional. |
| `briefing` | yes | Morning orientation block in the daily note: deterministic facts + one short narrative (degrades to facts-only under budget pressure). |
| `daily-log` | yes | Synthesises today's note into its `axon:summary` block. |
| `inbox-triage` | yes | Classifies inbox items into PARA, proposes structured moves/tags to the review queue. |
| `compaction` | yes | Distils oversized notes into durable summaries (agentic by default: checks backlinks, writes via `vault_patch`). |
| `knowledge-digest` | yes | Weekly digest of everything ingested since the last digest (agentic by default: reads the new sources for grounded wikilinks). |
| `memory-distill` | yes | Distils recent activity into durable entries in `MEMORY.md`'s managed block (see [Memory](memory.md)). |
| `session-distill` | yes | Distils finished Claude Code sessions (recorded by the Stop/SessionEnd hooks) into MEMORY entries — decisions, lessons, preferences (see [Memory](memory.md)). |
| `research-questions` | yes | Weekly: answers standing questions in `03-Resources/Research Questions.md` from your vault (grounded), into an `axon:answers` block. Off by default. |
| `entity-pages` | yes | Extracts named people/projects from new notes into auto-maintained `Entities/` index pages with wikilink-safe mention lists. Off by default. |
| `project-pulse` | yes | Weekly: reads `01-Projects/` + USER goals into an `axon:pulse` block (progress, stalls, next actions); nudges stale projects to the review queue. Off by default. |
| `eval-drift` | no† | Re-runs `axon eval` for a gated local tier when its Ollama model digest changes, keeping promotion evidence-based. Off by default. †Local (budget-exempt) eval calls only. |
| `merge-proposals` | no | Weekly near-duplicate sweep (mean-vector cosine ≥ 0.92): proposes note merges to the review queue. Accepting runs the wikilink-safe `vault.Merge` — the survivor keeps its prose and gains the loser's content, inbound links retarget, and the loser is archived to `.trash/merged/`, never deleted. Off by default. |
| `actions-consolidate` | no | Daily zero-model render of every open GTD task in the vault into `01-Projects/Actions.md` (overdue / today / this week / next / waiting / someday) as wikilinked references — never duplicate checkboxes. |
| `actions-review` | no | Weekly sweep for open, undated actions in notes untouched for `actions.stale_after_days` (30): proposes each to the review queue once; accepting tags it `#someday`. Off by default. |
| `action-extract` | yes | Extracts implicit commitments ("I'll send the deck Friday") from recent notes to the review queue; accepting writes a real checkbox into the source note's `axon:tasks` block, which the actions index parses. Off by default — the only token spender in the actions feature. |
| `deep-research` | yes | Weekly: a `#deep`-tagged question with seed URLs in `03-Resources/Research Questions.md` has its sources fetched through the normal ingestion pipeline (egress policy, redaction, dedup), then one closed-book synthesis call writes a cited report under `03-Resources/Research/`. Bounded by `research.max_fetches`/`research.budget_tokens`; denied hosts are never fetched. Off by default, personal-profile only. |
| `orphan-report` | no | Weekly report of disconnected notes (no links in or out) and notes untouched for 180 days, written to `03-Resources/Vault Health.md`. Reports only — it proposes nothing. Off by default. |
| `self-check` | no | Weekly: turns `axon doctor` findings that come with a fix into review-queue items. Accepting one only acknowledges it — AXON never applies a system change itself. Off by default. |

The complete per-automation reference — including what each automation
deliberately does *not* do — is `docs/AUTOMATIONS.md`.

**Agentic runs.** `knowledge-digest` and `compaction` run *agentically* by
default: Claude runs headlessly with a small allowlist of AXON's own MCP tools
(read tools plus, for compaction, the managed-block-safe `vault_patch`),
bounded turns, and a streaming kill-switch that terminates the run the moment
its `budget_tokens` is exceeded. The allowlist is enforced on both sides of
the wire — the subprocess MCP server physically lacks every unlisted tool.
`automations.<name>.agentic: false` restores the plain one-shot path, which is
also the automatic degradation on a budget kill. For a write-capable agentic
automation, `axon run <name> --dry-run` spawns the agent with **report-only**
write tools: every write validates and reports what it *would* change without
mutating (a real preview at real token cost).

Configure schedules and budgets per automation:

```yaml
automations:
  daily-log:    { enabled: true, schedule: "30 21 * * *", model: routine, budget_tokens: 120_000 }
  inbox-triage: { enabled: true, schedule: "*/30 * * * *", model: classify, budget_tokens: 80_000 }
```

**Dry-run and the change-gate mean automations are safe to leave on.** Disabling
all of them still leaves a working system (manual ingest/search + dashboard).

## Get told when something happens

By default AXON waits to be opened. If you would rather it told you, point it
at an [ntfy](https://ntfy.sh) topic and list the events you care about:

```yaml
notify:
  url: "https://ntfy.sh/axon-pick-something-unguessable"
  events:
    - "automation.fail"     # something broke
    - "token.deny"          # a call was refused on budget
    - "automation.briefing" # your daily briefing, pushed
```

Nothing is sent unless you set **both** keys — that is the off state, and it
is the default on both profiles. Only the event's kind, level and one-line
message leave your machine; never the event's data, and your
`policy.redaction_rules` apply before anything is sent. Delivery is
best-effort: capped at ten per minute, never retried, and a failure is logged
rather than surfaced as a broken automation.

Your topic name is the only thing protecting it, so pick something
unguessable. If you run your own ntfy server, `http://` to `localhost` or a
LAN address is accepted — https is only required for public hosts. `axon
doctor` tells you if the destination is blocked by your egress policy, or if
you subscribed to an event kind that will never fire.

[← Back to the guide](../GUIDE.md)
