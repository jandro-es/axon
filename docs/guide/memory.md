# Memory

AXON keeps a first-class **identity layer** in the vault so the assistant knows
who you are in every Claude Code session ([Component 12](../internal/12-component-personal-memory-and-onboarding.md)).

![AXON personal memory & identity layer](../diagrams/personal-memory.svg)

Set it up once:

```bash
axon onboard            # interactive interview — no model call, idempotent
axon onboard --from me.yaml --non-interactive   # unattended (CI / scripted)
```

This writes three editable notes under `02-Areas/Profile/`:

- **`USER.md`** — who you are (name, role, timezone, communication style, current
  goals, key people/projects/tools).
- **`SOUL.md`** — the assistant's persona: name, tone and the boundaries it must
  respect.
- **`MEMORY.md`** — durable decisions/lessons/preferences, newest-first inside an
  `axon:memory` managed block.

Onboarding never clobbers files you have edited — re-run it any time; existing
notes are kept. Edit the notes directly in Obsidian whenever you like.

**How it reaches the assistant.** The `SessionStart` hook injects a compact,
token-bounded snapshot of USER + SOUL + your most recent memory into every Claude
Code session — with **no model call**. Tune or disable it per profile:

```yaml
memory:
  inject: true          # set false (e.g. work profile) to suppress injection
  session_tokens: 1500  # ceiling for the injected block
  recent_entries: 10    # how many newest MEMORY entries to include
```

**Growing memory.** During interactive work the assistant can call the
`memory_remember` MCP tool to append a durable entry (wikilink-safe, into the
managed block). The optional `memory-distill` automation periodically distils
recent daily notes into new entries and compacts an over-long block — through the
token manager, like every other model call.

**Session memory.** AXON also remembers what your sessions *decided*. The
Stop/SessionEnd hooks record finished vault sessions (transcript paths only —
never content, and only when `memory.capture_sessions` is on, the default);
the `session-distill` automation then makes one cheap classify-tier call per
session (redaction applied before the model sees any text) extracting up to
three `decision` / `lesson` / `preference` entries into `MEMORY.md`, where the
SessionStart injection surfaces them to every future session. A cleanly-ended
session distills on the next tick; an abandoned one after a 30-minute idle
threshold. Set `memory.capture_sessions: false` on stricter profiles.

**Privacy.** The identity layer is local Markdown; it reaches the model
only as the bounded session block (with `policy.redaction_rules` applied) and is
never written to logs, events, the token ledger or `axon export` bundles.

[← Back to the guide](../GUIDE.md)
