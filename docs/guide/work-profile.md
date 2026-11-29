# A work profile

A *profile* is one complete AXON setup: its own vault, settings, Claude
account and budget. This page is about keeping work notes entirely separate
from personal ones. The full list of differences, and where each is enforced,
is in [Profiles](../PROFILES.md).

## Separate machines, nothing shared

Personal and work are meant to be **separate installations on separate
machines**. Each runs one profile, and they share nothing: not notes, not
settings, not the Claude account.

To see what a profile keeps to itself:

```bash
axon profiles            # readable summary
axon profiles --json
```

```
▸ personal (auth: subscription)
    vault:      ~/Notes/Personal
    data dir:   ~/.axon/profiles/personal
    config dir: ~/.axon/profiles/personal/claude
    oauth:      env:CLAUDE_CODE_OAUTH_TOKEN
    automations: *
  work (auth: enterprise)
    …  (different folders, a different account, stricter rules)
```

## Setting up the work profile

On the work machine:

```bash
AXON_PROFILE=work axon init
```

## What is usually stricter at work

- **Fewer background jobs.** `allowed_automations` is a list of the automations
  permitted to run. One that is not on the list never runs, even if it is
  switched on.
- **No fetching from the web unless a site is listed.** `ingest_domains` starts
  empty, so AXON fetches nothing until you add the sites you trust.
- **Sensitive text is removed.** `redaction_rules` strip things like account
  numbers before anything is stored or sent to a model. If a rule is written
  in a way AXON cannot use, AXON refuses to start and names the rule, instead
  of quietly running without it.

You can also stop AXON telling Claude about you at work; see
[Memory](memory.md).

[← Back to the guide](../GUIDE.md)
