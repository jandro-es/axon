# AXON

[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)
[![CI](https://github.com/jandro-es/axon/actions/workflows/ci.yml/badge.svg)](.github/workflows/ci.yml)

**AXON keeps your Obsidian notes organised, searchable and connected, so you
don't have to.** It is a small program that runs in the background on your own
computer, next to your notes. It uses the Claude plan you already pay for, and
it shows you how much of it it has used.

## What it does for you

- **Saves things properly.** Give it a link, a PDF or a screenshot and it
  becomes a clean, searchable note in your vault.
- **Answers from your own notes.** Ask a question and the answer comes only
  from what you have written or saved, with links to the notes it used. If
  your notes don't contain the answer, it says so.
- **Finds connections.** It suggests links between related notes and brings
  back old notes that matter to what you are working on now.
- **Keeps a to-do list for you.** Every checkbox in your notes is gathered
  into one list you can tick off.
- **Remembers what you decided.** Decisions and preferences from your Claude
  sessions are kept, so the next session starts knowing them.
- **Does the housekeeping on a timetable.** A morning briefing, a daily log,
  inbox sorting and more. Each job runs only when there is something new, and
  you can switch any of them off.

## Your notes stay yours

- Your vault stays ordinary Markdown files. Stop using AXON and you still have
  a normal Obsidian vault.
- AXON never deletes a note on its own and never rewrites your own writing.
  What it adds goes into clearly marked sections. (If you accept a suggestion
  to merge two notes, the one folded in is kept in the vault's trash.)
- Suggestions wait for you. Links, moves and merges are proposed in a review
  list, and nothing is applied until you accept it.
- Your notes and their index stay on your machine. Text goes to Claude, on
  your own login, only for the jobs that need it. Beyond that, AXON fetches
  the web pages you ask it to save and checks GitHub for new versions.
- Every use of Claude is counted against a budget you set, and shown to you.

## What you need

- A Mac with Apple silicon, or a Linux machine. Windows is possible; see the
  install guide.
- A Claude subscription (Pro or Max) or a Claude enterprise login.
- An Obsidian vault, or none: AXON can create one.
- About 15 minutes, and a willingness to paste a few commands into Terminal.
  There is no click-through installer yet.

## Get started

**[Quickstart for Mac](docs/QUICKSTART.md)** takes you from nothing to a
running AXON, step by step.

On Linux or Windows, or if you want every step explained, use the full
**[install guide](INSTALL.md)**.

## Where to go next

| If you want to… | Read |
|---|---|
| Install on a Mac in 15 minutes | [Quickstart](docs/QUICKSTART.md) |
| Install on Linux or Windows, update, or uninstall | [Install guide](INSTALL.md) |
| Learn how to use each feature | [Guide](docs/GUIDE.md) |
| Fix something that is not working | [Troubleshooting](docs/guide/troubleshooting.md) |
| Look up a word you don't know | [Glossary](docs/GLOSSARY.md) |
| See every command | [Command reference](docs/COMMANDS.md) |
| See what each background job does, and doesn't do | [Automations](docs/AUTOMATIONS.md) |
| Keep personal and work notes apart | [Profiles](docs/PROFILES.md) |
| See what changed in each release | [Changelog](CHANGELOG.md) |
| Report a security problem | [Security policy](SECURITY.md) |
| Change AXON itself, or read how it is designed | [Contributing](CONTRIBUTING.md) and [the internal docs](docs/internal/README.md) |

On a Mac there is also **Axon Companion**, an optional menu-bar app that shows
AXON's status and budgets at a glance. Download it from the
[releases page](https://github.com/jandro-es/axon/releases) (look for the
newest "Axon Companion" release).

## License

AXON is released under the [MIT License](LICENSE) — © 2026 jandro-es.

AXON is an independent tool. "Claude" and "Claude Code" are products of
Anthropic; "Obsidian" and "Ollama" belong to their respective owners. AXON
works with them but is not affiliated with or endorsed by them.
