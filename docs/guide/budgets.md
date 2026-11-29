# Budgets

How AXON limits and reports its use of your Claude plan.

Every Claude call passes through the token manager — and there is exactly one
path to Claude:

![AXON token chokepoint and automation lifecycle](../diagrams/token-chokepoint.svg)

- **Pre-flight estimate** (local; exact counting only in `api_key` mode) → checked
  against the per-call budget and the day/week token windows.
- **Decision:** proceed · downgrade (to a cheaper model tier) · defer · deny.
- **Post-hoc accounting:** the reported usage is written to the `token_ledger`,
  the day/week windows advance, and a live event hits the dashboard.

Inspect remaining budget:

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

When usage crosses `guard_pause_at_pct`, `budget-guard` pauses non-essential
automations until the window resets. On subscription/enterprise these are *token*
windows (guarding plan rate-limit / Agent-SDK credit); `cost_usd` is populated
only in `api_key` mode.

**Local model routing.** The cheap tiers can route to local models instead of
Claude — `models.classify: "ollama:qwen3:8b"` (any Ollama chat model) or
`"apple"` (Apple Foundation Models on-device — the choice for machines where
Ollama is unavailable or restricted; classify tier, macOS 26+). See
"Providers" in [Setup and settings](setup-and-settings.md) for the full matrix
and ready-made setups.
Local calls go through the same chokepoint and are fully ledgered (`cost_usd`
null) but are **budget-exempt**: they never consume the day/week windows and
never trigger the guard. On a local failure the call falls forward to Claude
(`models.local_fallback: claude`, the default) or fails visibly (`fail`).
Synthesis is always Claude; agentic runs require Claude (local models cannot
drive MCP tools). Switch any tier with `axon configure models <tier> <model>`.

[← Back to the guide](../GUIDE.md)
