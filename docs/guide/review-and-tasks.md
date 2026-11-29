# Reviewing suggestions and tracking tasks

AXON proposes; you decide. This page covers the two lists that wait for
you: the **review queue** of things AXON suggests, and the **task list** it
gathers from the checkboxes in your notes.

## The review queue

Automations do not change your notes on their own judgement. When one finds a
link worth making, a note that belongs in another folder, or two notes that say
the same thing, it adds a proposal to the review queue and stops there.

Open the dashboard's **Review** tab to see them. Each proposal has **Accept**
and **Dismiss**. Nothing is applied until you accept it.

What accepting does depends on the kind of proposal:

| Proposal | Accepting it… |
|---|---|
| Link suggestion, resurfaced connection, contradiction flag | adds a link to the note, in its `axon:links` block. Your own writing is not touched. |
| Inbox triage | moves the note to the proposed folder and updates every link that points to it. |
| Merge of two near-duplicate notes | folds one note into the other, repoints its links, and keeps the folded-in note in the vault's `.trash/merged/` folder. |
| Stalled task | tags the task `#someday` in its note. It does not complete, delete or move it. |
| Extracted task | writes a real checkbox into the source note's `axon:tasks` block. |
| Fix (from `self-check`) or recipe proposal | only records that you have seen it. AXON never runs a system change for you. |

**Accept a whole group at once.** Proposals are grouped under the heading each
automation run filed them under. A group with two or more link suggestions has
an **Accept all** button: one confirmed click applies every link suggestion in
the group. It takes link suggestions only; moves, merges and the rest keep
their own click. A suggestion whose note has since been moved or deleted is
reported and left in the queue rather than stopping the others.

The queue itself is a plain file in your vault, `.axon/review-queue.md`.
Resolved entries move to `.axon/review-queue-archive.md` after a week.

If proposals pile up faster than you resolve them, switch off the automations
whose suggestions you do not act on (see [Automations](automations.md)).
`axon doctor` warns once ten or more have waited over a month.

## Tasks

Every checkbox in your vault — a line starting `- [ ]` — is a task, wherever it
is written. AXON gathers them into one list; the checkbox in the note stays the
real thing.

There are three places to see the list:

- **The dashboard's Actions tab** — your open tasks in groups (overdue, today,
  this week, next, waiting, someday), with Focus / All open / Someday views. The
  **Done** button ticks the checkbox in the source note.
- **`01-Projects/Actions.md`** — a note in your vault, refreshed each morning
  by the `actions-consolidate` automation. It lists references to your tasks,
  not copies, so there is still only one checkbox per task.
- **`axon actions`** in Terminal — the same list, with filters: `--status`,
  `--project`, `--context`, `--all` (include the archive) and `--json`.

Two optional automations, both off by default:

- **`actions-review`** looks each week for open tasks with no date in notes you
  have not touched for 30 days (the `actions.stale_after_days` setting), and
  proposes moving each to "someday".
- **`action-extract`** reads recent notes for things you said you would do
  ("I'll send the deck Friday") and proposes them as tasks. This is the only
  part of the task features that uses Claude.

Turning a meeting recording into tasks is covered in
[Capturing things](capture.md#from-a-meeting-recording-to-a-to-do-list).

[← Back to the guide](../GUIDE.md)
