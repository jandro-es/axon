# Memory

AXON keeps a small set of notes about you, so that Claude knows who you are
and what you have already decided at the start of every session, without you
repeating it.

![The notes AXON keeps about you, and how they reach Claude](../diagrams/personal-memory.svg)

## Set it up once

```bash
axon onboard            # a short interview in Terminal
axon onboard --from me.yaml --non-interactive   # from a file, with no questions
```

The interview does not use Claude, and you can run it again whenever you like.
It writes three ordinary notes under `02-Areas/Profile/`:

- **`USER.md`** — who you are: name, role, timezone, how you like to be spoken
  to, current goals, and the people, projects and tools that matter.
- **`SOUL.md`** — how the assistant should behave: its name, its tone, and the
  limits it must respect.
- **`MEMORY.md`** — decisions, lessons and preferences worth keeping, newest
  first. AXON keeps these in a marked section of the note (`axon:memory`).

These are your notes. Edit them in Obsidian at any time. Running the interview
again never overwrites what you have changed.

## How Claude gets to know it

When you open Claude Code in your vault, AXON hands it a short summary: your
`USER` and `SOUL` notes and your most recent memories. This happens
automatically, uses no Claude tokens, and is capped in size.

You can adjust or switch it off per profile:

```yaml
memory:
  inject: true          # false stops AXON telling Claude about you (e.g. at work)
  session_tokens: 1500  # the most space the summary may take
  recent_entries: 10    # how many of the newest memories to include
```

## How memory grows

- **While you work.** Claude can save something worth keeping with the
  `memory_remember` tool. It is added to the marked section of `MEMORY.md`.
- **From your daily notes.** The optional `memory-distill` automation reads
  recent daily notes from time to time, adds what is worth keeping, and tidies
  the section when it gets too long. It uses Claude, within your budget.
- **From your Claude sessions.** AXON also keeps what a session *decided*.
  When a session in your vault ends, AXON notes where its transcript is (the
  location only, never the content). The `session-distill` automation then
  reads the transcript once, with sensitive text removed first, and saves up to
  three items, each marked as a `decision`, a `lesson` or a `preference`. A
  session you closed properly is handled the next time the job runs (every two
  hours by default); one you simply walked away from, once it has been idle for
  30 minutes.

  This is on by default. To switch it off, for example on a work profile, set
  `memory.capture_sessions: false`.

## Privacy

These notes are plain files on your computer. They reach Claude only as the
short, size-capped summary described above, after your redaction rules
(`policy.redaction_rules`) have been applied. They are never written to AXON's
logs, its activity feed, its usage records, or the bundles `axon export`
produces.

The design behind this is described in the
[memory component spec](../internal/12-component-personal-memory-and-onboarding.md).

[← Back to the guide](../GUIDE.md)
