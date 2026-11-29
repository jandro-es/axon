# The dashboard

While AXON is running, its dashboard is at **<http://127.0.0.1:7777>**. The
page is served by your own computer, cannot be reached from anywhere else, and
holds no passwords or tokens. (The address and port are the `dashboard.host`
and `dashboard.port` settings. Because the dashboard has no login, AXON only
accepts `127.0.0.1`, `localhost` or `::1` as the host, and will not start with
anything else.)

Everything on it updates by itself within a few seconds.

## What you can do on it

**See what needs you.** The Overview opens with **Needs you**: suggestions
waiting, runs that failed, a paused budget guard, items in your inbox, notes
still waiting to be processed for search, and any update. Each line takes you
to the tab that deals with it.

**Review.** Every suggestion AXON has made, each with **Accept** and
**Dismiss**, grouped by the run that made them. A group of link suggestions
also has **Accept all**. Nothing is applied until you accept it. See
[Reviewing suggestions and tracking tasks](review-and-tasks.md) for what each
kind of suggestion does. This tab and the Done button on Actions are the only
places the dashboard changes your vault.

**Actions.** Your open tasks, grouped by when they are due, with Focus, All
open and Someday views. **Done** ticks the checkbox in the note the task came
from.

**Ask.** Ask a question and get an answer written only from your notes, naming
the ones it used. If your notes disagree, the answer says so and cites both.
This is the one thing on the dashboard that uses your Claude allowance; switch
it off for a profile with `dashboard.ask_enabled: false`. See
[Searching and asking](search-and-ask.md).

**Related.** Pick a note and see the notes most similar to it. This uses no
Claude at all. Switch it off for a profile with
`dashboard.related_enabled: false`.

**Graph.** A map of your notes and the links between them. Scroll to zoom,
drag to move, hover over a note to light up its neighbours, click to open it
in Obsidian. You can filter by folder or tag. Beside it, **Hubs & orphans**
lists your most-linked notes and every note nothing links to. In a big vault
the map shows the 400 best-connected notes for the current filter, and says
so.

## What you can watch on it

- **Tokens** — what AXON has spent over time, by automation and by model.
- **Usage and budget** — how much of today's and this week's limit is used,
  and whether the guard has paused anything. Same figures as `axon status`.
- **Runs** — every automation run: whether it worked, was skipped (and why),
  or failed (and why).
- **Knowledge** — what has been saved, how many notes are waiting to be
  processed for search, and how your vault has grown (notes, links, words,
  inbox).
- **Activity** — a live list of everything AXON does, newest first. You can
  filter it by level or text, and pause it while you read.

Every chart has download links for its data as CSV or JSON. A download always
contains everything AXON holds for that chart, not only the range on screen.

## Getting around

- **Appearance.** The switch at the top right chooses **system** (the default,
  which follows your Mac or browser), **light** or **dark**. Your choice is
  remembered in that browser. The dashboard respects Reduce Transparency and
  Reduce Motion.
- **Range.** One control (24h / 7d / 30d / All) sets the period for every
  chart on every tab.
- **Keyboard.** `⌘K` (`Ctrl-K` on Linux) opens a search-and-commands box.
  `1`–`9` switch tabs, `/` jumps to the current view's filter, `R` changes the
  range, `T` changes the appearance, `?` lists the shortcuts, and `Esc` closes
  whatever is open. Everything it does can also be done by clicking.
- **Status.** The pill showing your profile's name opens a panel with the
  version and any update, how long AXON has been running, its database, the
  model used for search, where it found the `claude` tool, and your vault's
  name. **Copy diagnostics** copies all of that, for when you report a
  problem.
- **Links.** Any note name on the dashboard opens that note in Obsidian. You
  can bookmark a tab: the address ends in the tab's name, such as `#review`,
  `#actions` or `#graph`.

## Dashboards inside Obsidian

AXON also keeps a few dashboard notes in `.axon/dashboards/` that you can open
inside Obsidian: inbox, projects, knowledge and link suggestions. They need
the Dataview plugin.

[← Back to the guide](../GUIDE.md)
