# Troubleshooting

**Run `axon doctor` first.** It checks how AXON is set up and how it has been
running. For anything you can act on, it prints a `↳ fix:` line with the exact
command to run. Most problems end there.

If the dashboard does not load, run `axon start` and refresh the page.

## Symptoms and fixes

**`axon config validate` fails.**
A setting is missing or not valid; the message names it. Compare your settings
file with the example, `axon.config.example.yaml`.

**AXON will not start after an update, and names a `redaction_rules` entry or
`dashboard.host`.**
From AXON 1.9.2, two settings that used to be accepted are
refused, because a wrong value left you unprotected without saying so:

- *A redaction rule that is not a valid pattern.* It used to be ignored, so
  the text it was meant to remove was not removed. The message shows the rule.
  The usual cause is a pattern copied from another tool: AXON's patterns
  cannot use lookahead or lookbehind (`(?=…)`, `(?!…)`, `(?<=…)`, `(?<!…)`).
  Rewrite the rule without them, or remove it.
- *A `dashboard.host` other than `127.0.0.1`, `localhost` or `::1`.* The
  dashboard has no login, so it must only be reachable from your own
  computer. Set it back to `127.0.0.1`.

**`axon doctor` warns about `ANTHROPIC_API_KEY`.**
You have an API key set on your machine. On a subscription or enterprise
sign-in, remove it: while it is set, Claude Code bills that key instead of
using your plan.

**`axon doctor`'s `apple-fm` check warns about a licence.**
On macOS 27, Apple's `fm` tool needs a one-time agreement for the whole
machine. Run `sudo fm license` yourself; AXON never agrees to terms on your
behalf. This only matters if you use Apple's built-in models through `fm`.

**Ollama cannot be reached** (in `axon doctor`, or during setup).
Start it with `ollama serve` (or `brew services start ollama`), then
`ollama pull <model>`. Until then, search still works by matching words.

**Saving a page reports "0 embedded".**
Ollama was not reachable, so the note has not been processed for
search-by-meaning yet. Once Ollama is running, `axon reindex --embeddings`
catches up.

**`embedding-coverage` warns, or `knowledge-reindex` fails with "the semantic
index is incomplete".**
Some notes have not been processed for search-by-meaning, so that kind of
search, the Related tab and link suggestions cannot see them. The message
names the cause; usually the local model is not running (`ollama serve`). Then
run `axon run knowledge-reindex`. It saves its progress as it goes, so running
it again carries on where it stopped.

**`dashboard-port` warns.**
Another program is using the dashboard's port. (If it is your own AXON
answering there, that is a pass, not a warning.) The fix line gives the `lsof`
command that names the program. Stop it, or change `dashboard.port`.

**Automations never do anything.**
Check that the automation is `enabled` **and**, if your profile has an
`allowed_automations` list, that it is on it. `axon profiles` shows both.

**Automations fail with `exec: "claude": executable file not found in $PATH`,
although `claude` works in Terminal.**
AXON runs in the background as a service, and services do not see everything
your Terminal does: they miss programs installed in `~/.local/bin` or
`/opt/homebrew/bin`. The service AXON installs is told where to find `claude`,
`yt-dlp` and `ollama`, so run `axon service install` **and then reload the
service** (see [Running in the background](running-and-backup.md)). Restarting
is not enough, and neither is re-running the installer by itself: the running
service keeps its old settings until it is reloaded. `axon doctor`'s
`service-path` check asks the running AXON directly and tells you when the
installed settings are right but the running copy is stale. The dashboard's
list of runs shows the error on each failed run.

**Claude Code does not show AXON's tools.**
Run `axon init` again (it rewrites `.claude/.mcp.json` in your vault), and
check that `axon` can be found from Terminal.

**Search or automations seem out of date after editing notes in Obsidian.**
Run `axon reindex`, or wait for the nightly `knowledge-reindex`. Your notes are
always the real thing; the index is rebuilt from them.

**`automation-<name>` warns ("… is failing: N of its last M runs failed").**
That automation has failed at least 3 of its last 10 completed runs in the
past 60 days. The line quotes the most recent error. `axon run <name>` runs it
now so you can watch it. If you do not need it, set
`automations.<name>.enabled: false`.

**`automations-never-succeeded` warns.**
The automations listed are switched on but have not completed a single run in
30 days or more; the reason each keeps skipping is shown. Usually they are
defaults you do not use (no feeds set up, nothing ever dropped in the inbox),
so switch them off. If you do expect one to run, the reason shown says what it
is waiting for.

**`review-queue` warns.**
Ten or more suggestions have waited over 30 days. Deal with them on the
dashboard's **Review** tab (see
[Reviewing suggestions](review-and-tasks.md)), or switch off the automations
whose suggestions you do not act on (`link-suggester`, `resurfacer`, and so
on) so they stop adding to the pile.

**`data-permissions` warns.**
AXON's own folder, or the database in it, can be read by other accounts on
your computer. The database holds the text of your notes, so it should be
private to you. AXON fixes this by itself each time it starts, so a warning
means it could not. Run the command shown under `↳ fix:`. If the warning says
`data_dir` is your home folder or the folder your vault is in, AXON leaves
that folder alone on purpose; give AXON a folder of its own instead, such as
`~/.axon/profiles/personal`.

## Where the logs are

AXON's log files are in `<data_dir>/logs/`: `daemon.out.log` and
`daemon.err.log`. For the default profile that is
`~/.axon/profiles/personal/logs/`.

## More help

- Installing: [When something goes wrong](../../INSTALL.md#when-something-goes-wrong) in the install guide.
- The menu bar app: [Companion troubleshooting](companion.md#troubleshooting).
- A word you do not know: the [glossary](../GLOSSARY.md).
- Something that looks like a bug: [known issues](../ISSUES.md), or open an issue on GitHub.

[← Back to the guide](../GUIDE.md)
