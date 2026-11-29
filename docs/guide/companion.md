# The Mac menu bar app (Companion)

**Axon Companion** is an optional app for macOS 26 or later that lives in your
menu bar. It shows at a glance whether AXON is running and how much of your
budget is used, and gives you start and stop buttons, charts, a health check
and a guided first run.

## You do not need it

AXON works completely without the Companion. Removing the Companion leaves
nothing behind: no settings, no files, nothing AXON remembers.

The Companion only displays what AXON reports, and makes changes only by
running the same `axon` commands you could type. It never edits AXON's
settings file itself, never manages the background service directly, and
never opens the file your Claude sign-in is stored in.

Everything it does, you can do without it:

| In the Companion | Without it |
|---|---|
| Status and budget in the menu bar | `axon status` |
| Start / Stop / Restart | `axon start` / `axon stop` |
| "Run AXON at login" switch | `axon service install` / `uninstall` |
| Review and Actions counts | the dashboard's Review and Actions tabs |
| Charts | the dashboard, which has more of them |
| Chart downloads | the download links on the dashboard's charts |
| Doctor window | `axon doctor` |
| Editing budgets | `axon config set limits.daily_tokens …` |
| Switching automations on and off | `axon config set automations.<name>.enabled …` |
| Diagnostics for a bug report | `axon doctor`, plus the dashboard's Copy diagnostics |
| First-run guide | `axon setup` |

## Installing

1. On the [releases page](https://github.com/jandro-es/axon/releases), find
   the newest release named **Axon Companion** and download its
   `Axon-<version>.zip`.
2. Unzip it and drag **Axon.app** into **Applications**.
3. Open it.

The app is signed and checked by Apple, so it opens normally the first time.
If macOS ever does complain, the download was damaged or altered: download it
again, and do not work around the warning.

**Updates.** The Companion updates itself. It checks once a day, and
**Settings → About → Check Now** checks immediately. AXON itself updates
separately, with `axon update`. Neither updates the other, and the Companion
never updates AXON behind your back.

## What it shows

- **Menu bar icon.** Running, needs attention, stopped, or not installed.
  "Needs attention" means AXON reports a problem, the budget guard has paused
  jobs, or an AXON update is available. If AXON stops unexpectedly, the icon
  changes within about five seconds.
- **The panel under the icon.** Your profile, AXON's version and how long it
  has been running, today's and this week's budget, how many suggestions and
  tasks are waiting, token use over the last 24 hours, and the start and stop
  buttons.
- **Insights** (⌘-click the tile). Charts of token use by automation or model,
  budget, automation runs, what has been saved, and how your vault has grown.
  Each can be downloaded.
- **Settings** (⌘,). The two "at login" switches, how often it refreshes,
  which notifications you want, budgets, automations on and off, and your
  profile and search-model details to read.
- **Doctor.** The same checks as `axon doctor`, each with what to do about it,
  and a **Copy Diagnostics** button for bug reports. What it copies contains
  version numbers and the check results, never anything from your notes, and
  it is scanned for anything that looks like a password or sign-in code before
  it is copied.

## Notifications

Deliberately quiet. You are told when:

- an automation fails (at most once an hour for each automation);
- the budget guard pauses jobs (once each time it happens);
- AXON stops unexpectedly.

Stopping AXON yourself never produces a notification, and nothing is sent when
things simply work.

## Two "at login" switches

Settings → General has two, and they do different things:

- **Open Axon Companion at login** starts only the menu bar app. Quitting the
  Companion never stops AXON.
- **Run AXON at login** sets up the background service, so automations run
  whether or not the app is open. It is exactly `axon service install`.

If the background service is set up and you press Stop, AXON stops and your
Mac starts it again straight away. The confirmation says so before you press
it.

## Privacy

The Companion talks to AXON on your own Mac, and to one address on the
internet: the place it checks for its own updates,
`raw.githubusercontent.com/jandro-es/axon/main/apps/companion/appcast/companion-appcast.xml`.
That address is also shown in Settings → About. It stores no passwords and
reads none.

## Troubleshooting

**The icon shows a "?".**
The Companion cannot find the `axon` program. Open Settings → General and
choose **Run Setup Again**, or tell it where `axon` is.

**Doctor says AXON provides no machine-readable report.**
Your AXON is older than this Companion expects. Run `axon update`. (`axon
doctor` in Terminal works on every version.)

**There is no "running for…" label.**
Same cause, same fix: run `axon update`.

**The Actions count is missing.**
Tasks are switched off for this profile (`actions_enabled` is false).

**Charts are empty, but the dashboard shows data.**
Two of the Companion's charts (what has been saved, and vault growth) only
cover a fixed period. Choose a wider range.

Building the app from source is covered in
[CONTRIBUTING](../../CONTRIBUTING.md#building-the-companion-app).

[← Back to the guide](../GUIDE.md)
