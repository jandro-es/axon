# Recipes: an automation of your own

You do not need to be a programmer to add an automation. A **recipe**
describes one in the settings file (`~/.axon/config.yaml`): what to read,
whether to ask Claude, and where to put the result.

## An example

Say you want a weekly digest of what changed in your reading:

```yaml
recipes:
  - name: reading-digest
    purpose: "Weekly digest of notes touching my reading list."
    inputs:
      - name: recent
        recent_notes: { lookback_days: 7, limit: 20 }
      - name: hits
        search: { query: "reading list", top_k: 5 }
    prompt: |
      From these recently-updated notes and search matches, write a short
      digest of what changed in my reading ({{today}}).
      {{recent}}
      {{hits}}
    output:
      block: { note: "03-Resources/Reading Digest.md", block: "recipe" }

automations:
  reading-digest: { enabled: true, schedule: "0 8 * * 1", model: routine, budget_tokens: 20_000 }
```

Try it before putting it on a timetable:

```bash
axon run reading-digest --dry-run   # estimate the cost and show the file it would touch; change nothing
axon run reading-digest             # do it for real
```

The recipe then appears in `axon automations` next to the built-in ones.

## The parts

**Inputs: what the recipe reads.** There are five kinds:

| Input | Reads |
|---|---|
| `note` | one note |
| `search` | the results of a search |
| `recent_notes` | notes changed recently |
| `stale_notes` | notes nothing has touched in a long time |
| `sources` | the pages AXON has saved |

You give each input a name and refer to it as `{{name}}`. `{{today}}` is
always available.

**What to do with them.** Use one of:

- `prompt:` asks Claude once, with your wording.
- `render:` just fills in a template. Claude is not involved at all.

**Output: where the result goes.** Use one of:

- `block:` AXON rewrites one marked section of a note and leaves the rest of
  the page alone.
- `review: {}` each line of the result becomes a suggestion on the Review tab.
  Accepting one only marks it as seen; a recipe's suggestion never changes
  anything by itself.

## What you get without doing anything

- **It cannot overspend.** A recipe's request to Claude goes through the same
  budget and usage record as everything else.
- **It skips when nothing changed.** If its inputs are the same as last time,
  it does not ask Claude again.
- **Dry runs work.**
- **It is paused before anything essential** when you are near your limit.
- **It can only write its own section.** Your writing in the target note is
  safe, and so are the sections the built-in automations own. AXON refuses
  reserved names such as `briefing` or `actions`, and will not write into
  `.axon/`.

## Why recipes live in the settings file

Recipes are kept in `config.yaml`, not in your vault, on purpose. Nothing
Claude writes can reach that file, so no automation can invent itself.

If a recipe has the same name as a built-in automation, AXON says so and
refuses to start, instead of quietly replacing it.

The full list of options and limits is in section 5b of the
[automation engine spec](../internal/06-component-automation-engine.md).

## Building on other automations

An automation's result is just a note, so a recipe can read it with a `note`
input and build on it. That makes recipes more capable than the five inputs
suggest.

The `weekly-review` example in `axon.config.example.yaml` is a weekly review
made entirely this way:

- reading `01-Projects/Actions.md` gives it the whole task board that
  `actions-consolidate` wrote (overdue, next, waiting, someday);
- reading `.axon/review-queue.md` gives it everything waiting for your
  decision.

It does not use Claude at all. Switch on `project-pulse` and `orphan-report`
and you can add two more inputs: how your projects are moving, and which notes
are disconnected.

Two things to know when you build this way:

- **A `note` input reads the whole note**, title and headings included. The
  result is useful more than pretty; you may want your template to label each
  part.
- **A recipe waits while any note it reads is missing.** The run log says
  `input note absent`. So add an input only once the automation that writes
  that note is switched on. AXON would rather wait than give you half a
  review.

[← Back to the guide](../GUIDE.md)
