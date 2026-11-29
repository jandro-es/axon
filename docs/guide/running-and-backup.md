# Running in the background, and backups

How AXON keeps running without a Terminal window open, and how to take a copy
of what it knows.

## Running as a background service

On macOS, `make setup` already installs and loads the launchd agent for you — this
section is for doing it by hand or on Linux/Windows.

For OS-supervised operation (auto-start, restart on failure), emit a service unit
for your platform — launchd (macOS), systemd `--user` (Linux), Task Scheduler
(Windows):

```bash
axon service print --env ~/.axon/.env     # preview the generated unit + its exact lifecycle commands
axon service install --env ~/.axon/.env   # write it to the conventional location
# then load it, e.g. on macOS:
launchctl bootstrap gui/$(id -u) ~/Library/LaunchAgents/com.axon.personal.plist
# or on Linux:
systemctl --user enable --now axon-personal.service

axon service uninstall   # remove the unit
```

`axon service print` lists the exact enable / start / stop commands for your
platform, and `axon service install` prints the reload command as well, so you
never have to remember them. Run either from the **installed** `axon` — a unit
records the path of the binary that generated it.

> **Rewriting a unit does not change a daemon that is already running it.**
> launchd and systemd keep the job definition they parsed at load time, so a
> regenerated unit sits on disk with no effect — and a *restart* re-runs the
> daemon under the old environment, which is not the same thing as a reload.
> After any `axon service install` on a machine where the daemon is up:
>
> ```bash
> # macOS — replace the loaded job, don't restart it
> launchctl bootout gui/$(id -u)/com.axon.personal 2>/dev/null
> launchctl bootstrap gui/$(id -u) ~/Library/LaunchAgents/com.axon.personal.plist
> # Linux — systemd only re-reads unit files after daemon-reload
> systemctl --user daemon-reload && systemctl --user restart axon-personal.service
> ```
>
> From a source clone, `make reload` does this for you. `axon doctor`'s
> `service-path` check asks the *running* daemon what it can resolve, so it
> catches the case where a correct unit file sits beside a stale loaded job.

Units are profile-scoped and carry the isolated `AXON_HOME` / `CLAUDE_CONFIG_DIR`
plus the `--config` and `--env` paths, so the supervised daemon uses the right
account, data dir **and secrets** even though launchd/systemd start it with an
empty working directory (where a bare `.env` wouldn't be found). Pass the same
`--env` you use elsewhere. Without a service, just run `axon start` in a terminal
(Ctrl-C to stop).

## Backup and export

The vault is already a portable, plain-Markdown backup. For a self-describing
snapshot of *derived* state (stats, budget, recent activity):

```bash
axon export                       # → <data_dir>/exports/<timestamp>/
axon export --out ~/axon-backup   # custom location
```

Produces `manifest.json` (profile, schema version, vault path, counts, budget),
`core-context.md` (a human summary) and `activity.json` (recent events). Because
the vault is the source of truth, a full restore is: copy the vault back and run
`axon init` + `axon reindex`.

[← Back to the guide](../GUIDE.md)
