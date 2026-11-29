# Budgets

AXON uses the Claude plan you already pay for. This page explains how it
keeps that use within limits you set, and how to see what it has spent.

Usage is measured in *tokens* (roughly three-quarters of a word each; see the
[glossary](../GLOSSARY.md)).

## How the limit works

Every request AXON makes to a model goes through one checkpoint, and there is
no way around it:

1. **Before the request**, AXON estimates how many tokens it will use and
   compares that with what is left of your daily and weekly limits.
2. **It then decides** to go ahead, to use a cheaper model instead, to wait for
   later, or to refuse.
3. **Afterwards**, the real usage is recorded and shown on the dashboard.

![How every model call is checked and recorded](../diagrams/token-chokepoint.svg)

## See what is left

```bash
axon status
axon status --json
```

```
axon status — profile "personal" (auth: subscription)
  day : 412,300 / 1,500,000 tokens used (27.5%), 1,087,700 remaining
  week: 2,140,000 / 8,000,000 tokens used (26.8%), 5,860,000 remaining
budget-guard: ok
```

The dashboard shows the same figures, with a history.

## What happens near the limit

When usage passes a set percentage of a limit (the `guard_pause_at_pct`
setting, 80 by default), the `budget-guard` automation pauses every job that is
not essential until the day or week starts again. Essential jobs carry on.

To change a limit:

```bash
axon configure limits daily 2000000
```

If you sign in with a Claude subscription or an enterprise login, the limits
are counted in tokens, and they protect you from hitting your plan's own usage
caps. Costs in dollars (`cost_usd`) are only recorded if you have set AXON up
with an API key instead (`api_key` mode), where exact token counts are also
available.

## Doing the cheap work on your own computer

The simpler jobs do not need Claude. You can send them to a model running on
your own machine, which costs nothing and does not count against your limits:

- `models.classify: "ollama:qwen3:8b"` uses a model in Ollama (any Ollama chat
  model works).
- `models.classify: "apple"` uses Apple's built-in on-device model. This is the
  choice where Ollama is unavailable or not allowed. It covers the *classify*
  tier and needs macOS 26 or later.

Change a tier with `axon configure models <tier> <model>`. The full list of
combinations, with ready-made setups, is under "Providers" in
[Setup and settings](setup-and-settings.md).

Things to know about local models:

- Their use is still recorded (with no cost), so you can see it. It never
  counts towards the daily or weekly limit and never triggers the guard.
- If a local model fails, AXON falls back to Claude by default
  (`models.local_fallback: claude`). Set it to `fail` if you would rather the
  job fail visibly than use Claude.
- The most demanding tier, *synthesis*, always uses Claude. So do the jobs
  where Claude looks things up for itself (see *agentic run* in the glossary),
  because local models cannot use AXON's tools.

[← Back to the guide](../GUIDE.md)
