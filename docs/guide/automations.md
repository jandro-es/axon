# Automations

Automations are the jobs AXON does by itself on a timetable: sorting your
inbox, writing a morning briefing, suggesting links between notes. This page
covers how to see them, run one, switch one off, and change when it runs.

- For exactly what each one does, and what it deliberately does not do, see
  the [automations reference](../AUTOMATIONS.md).
- To define one of your own, see [Recipes](recipes.md).

## Why they are safe to leave on

- **Each job first checks whether anything has changed.** If nothing has, it
  skips, and uses none of your Claude allowance.
- **Any job can be rehearsed.** A *dry run* shows what it would do without
  changing anything.
- **They work within your budget.** See [Budgets](budgets.md).
- **AXON still works with every one of them off.** You can still save pages,
  search, ask, and use the dashboard.

## Run one now

AXON runs its automations while it is running in the background (`axon start`
starts it by hand; see
[Running in the background](running-and-backup.md)). You can also run any of
them yourself, whenever you like:

```bash
axon run knowledge-reindex
axon run daily-log --dry-run   # show what it would change and estimate the cost; change nothing
```

`axon automations` lists them all with their current state.

## Switch one on or off, or change its timetable

The quick way:

```bash
axon configure automations knowledge-digest off
```

Each automation also has a line in the settings file
(`~/.axon/config.yaml`):

```yaml
automations:
  daily-log:    { enabled: true, schedule: "30 21 * * *", model: routine, budget_tokens: 120_000 }
  inbox-triage: { enabled: true, schedule: "*/30 * * * *", model: classify, budget_tokens: 80_000 }
```

- `enabled` switches it on or off.
- `schedule` is when it runs, in the compact *cron* form (see the
  [glossary](../GLOSSARY.md)). `30 21 * * *` means 21:30 every day.
- `model` is which size of Claude model it uses (`classify`, `routine` or
  `synthesis`), or `none`.
- `budget_tokens` is the most it may spend in one run.

On a profile with an `allowed_automations` list (typical at work), an
automation must also be on that list to run.

## The built-in automations

"Uses Claude" says whether the job spends any of your Claude allowance.
"Optional" means it does not unless you turn on an extra.

| Automation | On by default | Uses Claude | What it does |
|---|---|---|---|
| `budget-guard` | yes | no | Pauses the non-essential jobs when you are close to your limit. Never paused itself. |
| `heartbeat` | yes | optional | Writes a one-line status (inbox, tasks, budget) into today's daily note. |
| `knowledge-reindex` | yes | no | Keeps AXON's index in step with your notes. |
| `context-export` | yes | no | Saves a portable snapshot to `.axon/exports/` each week. |
| `capture` | yes | optional | Saves links pasted into inbox notes and files dropped into `00-Inbox/`. |
| `link-suggester` | yes | no | Suggests links between related notes. A suggestion you dismiss stays dismissed. |
| `resurfacer` | yes | optional | Each week, suggests connections between what you are working on and older notes. One you decline comes back later, not next week. |
| `subscriptions` | yes | optional | Checks the feeds you subscribed to and saves new items. |
| `briefing` | yes | yes | Writes a morning orientation into the daily note. Under budget pressure it writes the facts without the commentary. |
| `daily-log` | yes | yes | Summarises the day's note each evening. |
| `inbox-triage` | yes | yes | Suggests where each inbox note belongs. |
| `compaction` | yes | yes | Writes a summary at the top of very long notes. |
| `knowledge-digest` | yes | yes | Each week, writes a digest of what you saved since the last one. |
| `memory-distill` | yes | yes | Keeps `MEMORY.md` up to date from recent activity. See [Memory](memory.md). |
| `session-distill` | yes | yes | Saves the decisions and lessons from finished Claude sessions. See [Memory](memory.md). |
| `actions-consolidate` | yes | no | Gathers every open task into `01-Projects/Actions.md` each morning. |
| `actions-review` | no | no | Suggests moving long-untouched, undated tasks to "someday". |
| `action-extract` | no | yes | Suggests tasks from things you wrote you would do. |
| `research-questions` | no | yes | Each week, answers the questions in `03-Resources/Research Questions.md` from your notes. |
| `deep-research` | no | yes | For a question tagged `#deep` with links you chose, fetches those pages and writes a report with its sources under `03-Resources/Research/`. Limited by `research.max_fetches` and `research.budget_tokens`. Personal profiles only. |
| `entity-pages` | no | yes | Keeps a page for each person and project your notes mention, under `Entities/`. |
| `project-pulse` | no | yes | Each week, summarises progress and stalls across `01-Projects/`. |
| `merge-proposals` | no | no | Suggests merging notes that say nearly the same thing. |
| `orphan-report` | no | no | Lists notes with no links, and notes untouched for 180 days, in `03-Resources/Vault Health.md`. |
| `self-check` | no | no | Turns `axon doctor` findings into suggestions on the Review tab. |
| `eval-drift` | no | no | Re-runs `axon eval` on a local model when it is updated. Only relevant if you use local models for the cheap jobs. |

The four marked "optional" use Claude only if you ask them to:

- `heartbeat`: set a `model:` on its line, and it adds one sentence when
  something is worth noticing.
- `capture`: `capture.enrich: claude` has Claude tidy each saved page.
- `subscriptions`: `subscriptions.enrich: claude` does the same for feed items.
- `resurfacer`: give it a `budget_tokens` above zero, and it also checks
  whether two notes it pairs actually contradict each other.

## Jobs where Claude looks things up for itself

Two automations, `knowledge-digest` and `compaction`, let Claude search and
read your notes over several steps instead of answering from a single prompt.
This is called an *agentic run*. It is tightly bounded:

- Claude gets a short, fixed list of AXON's own tools and nothing else. The
  tools it is not given do not exist in that run.
- `compaction` can write, but only one thing: the summary section of the note
  it is summarising.
- The run has a limit on steps, and it is stopped the moment it goes over its
  `budget_tokens`.

To make either one answer from a single prompt instead, set
`automations.<name>.agentic: false`. AXON also falls back to that by itself if
a run is stopped for budget.

A dry run of `compaction` (`axon run compaction --dry-run`) really does run
Claude, with its writing tool switched to "report only", so you see exactly
what it would have written. That preview costs real tokens.

## Get told when something happens

Normally AXON waits for you to open it. If you would rather be told, it can
send notifications through [ntfy](https://ntfy.sh), a free notification
service with phone and desktop apps. Give AXON an ntfy address and list the
events you care about:

```yaml
notify:
  url: "https://ntfy.sh/axon-pick-something-unguessable"
  events:
    - "automation.fail"     # something broke
    - "token.deny"          # a request was refused on budget
    - "automation.briefing" # your daily briefing, pushed
```

- **Off unless you set both.** Nothing is sent until `url` and `events` are
  both filled in. That is the default on every profile.
- **Little leaves your machine.** Only the kind of event, its level, and a
  one-line message are sent, never the details behind it, and your redaction
  rules (`policy.redaction_rules`) are applied first.
- **Best effort.** At most ten a minute, never retried. A notification that
  fails is noted in the log and does not count as a broken automation.
- **The address is the only protection**, so choose one nobody could guess.
- **Your own ntfy server** on `localhost` or your home network may use
  `http://`; public addresses need `https://`.

`axon doctor` tells you if the address is blocked by your profile's rules, or
if you listed a kind of event that never happens.

[← Back to the guide](../GUIDE.md)
