# Troubleshooting

**Run `axon doctor` first.** It checks AXON's setup and how it has been
running, and for anything you can act on it prints a `↳ fix:` line with the
exact command. Most problems end there.

If the dashboard does not load, run `axon start` and refresh.

## Symptoms and fixes

| Symptom | Cause / fix |
|---------|-------------|
| `axon config validate` fails | A field is missing/invalid; the error names it. Compare against `axon.config.example.yaml`. |
| `doctor` warns about `ANTHROPIC_API_KEY` | Unset it for subscription/enterprise — it diverts Claude Code to API billing. |
| `doctor`'s `apple-fm` check warns about a licence | macOS 27's `fm` CLI needs a one-time machine-wide agreement: run `sudo fm license` yourself (AXON never agrees to terms for you). Nothing in AXON needs `fm` yet — the check is advance notice for the macOS 27 tier work (docs/21). |
| `doctor`/init: Ollama not reachable | `ollama serve`, then `ollama pull <model>`. Search still works lexically meanwhile. |
| Ingest says "0 embedded" | Ollama was unreachable; vectors are pending. Run `axon reindex --embeddings` once it's up. |
| `dashboard-port` warn in doctor | Something that is *not* AXON holds the port — your own daemon answering there is a pass, not a warning. The check's fix line carries the `lsof` command to find the culprit; stop it, or change `dashboard.port`. |
| Automations never run anything | Check `enabled` **and** `allowed_automations` (an allow-list gate); see `axon profiles`. |
| Automations fail with `exec: "claude": executable file not found in $PATH` while your shell finds it | The daemon runs under launchd/systemd, whose default PATH misses user-local installs (`~/.local/bin`, `/opt/homebrew/bin`) — so a `claude` your shell resolves instantly can be invisible to the daemon. Generated units embed a PATH covering `claude`/`yt-dlp`/`ollama`, so: `axon service install` **and then reload the unit** (see [Running in the background](running-and-backup.md) — a restart is not a reload, and re-running the installer alone changes nothing a running daemon can see). `doctor`'s `service-path` check asks the running daemon directly and says so when a correct unit file sits beside a stale loaded job; the dashboard Runs list shows the error on failed rows. |
| Claude Code doesn't see AXON tools | Re-run `axon init` (writes `.claude/.mcp.json`); confirm `axon` is on `PATH`. |
| Search/automation seems stale after editing notes in Obsidian | `axon reindex` (or let `knowledge-reindex` run). The vault is the source of truth. |
| `automation-<name>` warn in doctor ("… is failing: N of its last M runs failed") | That automation has failed at least 3 of its last 10 completed runs in the past 60 days. The line quotes the latest error. `axon run <name>` reproduces it in the foreground; if you do not need the automation, set `automations.<name>.enabled: false`. |
| `automations-never-succeeded` warn in doctor | The automations listed are enabled but have not completed a single run in 30+ days; the reason each keeps skipping is shown. Most often they are defaults you do not use (no feeds configured, nothing dropped in the inbox) — switch them off. If you do expect one to run, the skip reason says what it is waiting for. |
| `review-queue` warn in doctor | At least 10 proposals have waited more than 30 days. Resolve them on the dashboard's **Review** tab, or switch off the automations whose proposals you do not act on (`link-suggester`, `resurfacer`, …) so they stop adding to the pile. |
| `embedding-coverage` warn in doctor, or `knowledge-reindex` fails with "the semantic index is incomplete" | Chunks have no vector, so semantic search, related notes and link suggestions cannot see them. The message names the cause — usually the embeddings provider is not running (`ollama serve`). Then `axon run knowledge-reindex` embeds what is pending; progress is kept batch by batch, so re-running continues where it stopped. |

Logs: the daemon writes to stdout (and, under a service unit, to
`<data_dir>/logs/daemon.{out,err}.log`).

## More help

- Installing: [When something goes wrong](../../INSTALL.md#when-something-goes-wrong) in the install guide.
- The menu bar app: [Companion troubleshooting](companion.md#troubleshooting).
- A word you don't know: the [glossary](../GLOSSARY.md).
- Something that looks like a bug: [known issues](../ISSUES.md), or open an issue on GitHub.

[← Back to the guide](../GUIDE.md)
