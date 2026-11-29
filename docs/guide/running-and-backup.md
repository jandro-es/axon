# Running in the background, and backups

How AXON keeps running without a Terminal window open, and how to take a copy
of what it knows.

## Running in the background

AXON is meant to run all the time, quietly. Your operating system looks after
that: it starts AXON when you log in and restarts it if it stops. The
arrangement is called a *service*.

**If you installed with the quickstart or the install guide, this is already
done.** The rest of this section is for setting it up by hand, or for Linux
and Windows.

```bash
axon service print --env ~/.axon/.env     # show the service file and the exact commands for your system
axon service install --env ~/.axon/.env   # write the service file to its usual place
```

Then tell your system to load it:

```bash
# Mac
launchctl bootstrap gui/$(id -u) ~/Library/LaunchAgents/com.axon.personal.plist
# Linux
systemctl --user enable --now axon-personal.service
```

`axon service print` lists the exact start, stop and enable commands for your
system, and `axon service install` prints the reload command too, so you do
not need to remember them. To remove the service: `axon service uninstall`.

Run these with the installed `axon`, because the service file records where
the program that created it lives.

On Windows the same commands produce a Task Scheduler entry.

Without a service you can simply run `axon start` in a Terminal window and
leave it open (`Ctrl-C` stops it).

### After changing the service, reload it

This catches people out. **Rewriting the service file does not change an AXON
that is already running.** Your system keeps the settings it read when it
first loaded the service, and a plain *restart* just starts AXON again with
those old settings. After any `axon service install` on a machine where AXON
is running, reload it:

```bash
# Mac: replace the loaded service, do not just restart it
launchctl bootout gui/$(id -u)/com.axon.personal 2>/dev/null
launchctl bootstrap gui/$(id -u) ~/Library/LaunchAgents/com.axon.personal.plist

# Linux
systemctl --user daemon-reload && systemctl --user restart axon-personal.service
```

If you have the source code checked out, `make reload` does this for you.

`axon doctor` has a check for exactly this (`service-path`): it asks the
running AXON what it can find, so it notices when the service file is right
but the running copy is still using old settings.

### Why the service file names your profile

Each service belongs to one profile. It records that profile's folders, its
Claude account, and where its settings and secrets files are. That matters
because a service starts with no "current folder", so it could not find those
files by itself. Pass the same `--env` you use elsewhere.

## Backup and export

**Your vault is the backup.** It is ordinary Markdown files; copy the folder
and you have everything that matters.

AXON's own database is only an index built from your notes. To restore on a
new machine, copy the vault back and run `axon init` and then `axon reindex`.

If you also want a snapshot of the things AXON works out (statistics, budget,
recent activity):

```bash
axon export                       # into <data_dir>/exports/<timestamp>/
axon export --out ~/axon-backup   # into a folder you choose
```

This writes three files:

- `manifest.json` — the profile, vault location, counts and budget;
- `core-context.md` — a readable summary;
- `activity.json` — recent activity.

[← Back to the guide](../GUIDE.md)
