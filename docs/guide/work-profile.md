# A work profile

How to keep work notes entirely separate from personal ones. The full list of
differences, and where each is enforced, is in [Profiles](../PROFILES.md).

Personal and work are **separate installations on separate machines**, each
running one active profile, sharing nothing. Inspect the isolation surface:

```bash
axon profiles            # human-readable
axon profiles --json
```

```
▸ personal (auth: subscription)
    vault:      ~/Notes/Personal
    data dir:   ~/.axon/profiles/personal
    config dir: ~/.axon/profiles/personal/claude
    oauth:      env:CLAUDE_CODE_OAUTH_TOKEN_PERSONAL
    automations: *
  work (auth: enterprise)
    …  (disjoint paths, different account, restrictive policy)
```

Provision the work profile on the work machine:

```bash
AXON_PROFILE=work axon init
```

The work profile is typically **more constrained**: a restrictive
`allowed_automations` list (an automation not on it never schedules, even if
`enabled`), deny-by-default `ingest_domains`, and active `redaction_rules`.

[← Back to the guide](../GUIDE.md)
