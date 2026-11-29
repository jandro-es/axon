# Using AXON from Claude

AXON gives Claude apps a set of tools for searching your vault and changing
it safely. This page covers the two apps it can be connected to: Claude Code
and Claude Desktop.

(The standard way a Claude app is given extra tools is called *MCP*; you will
see that name in file names and commands below. See the
[glossary](../GLOSSARY.md).)

## Claude Code

Setup (`axon init`) prepares your vault so that Claude Code, opened in the
vault's folder, gets three things.

**1. Tools.** Claude can:

| To… | It uses |
|---|---|
| search your notes | `vault_search`, `knowledge_search` |
| read a note, or see what links to it | `vault_read`, `vault_links` |
| find notes similar to one | `vault_related` (uses no Claude tokens) |
| answer a question from your notes, naming its sources | `vault_ask` |
| create a note | `vault_write` |
| update a marked section of a note | `vault_patch` |
| rename or move a note, updating every link to it | `vault_move` |
| add to today's daily note | `daily_append` |
| remember something about you | `memory_remember` |
| save a web page | `knowledge_ingest` |
| list your tasks, or tick one off | `actions_list`, `action_complete` |
| see your budget and usage | `tokens_status`, `metrics_query` |
| list or run automations | `automations_list`, `automations_run` |

There is deliberately **no tool to delete a note**, and none to merge two
notes: merges only happen when you accept one on the Review tab. The writing
tools also refuse to touch AXON's and Obsidian's own folders, hidden files,
and files named `CLAUDE.md`.

**2. Safeguards that run automatically.** These are called *hooks*:

- At the start of a session, AXON gives Claude a short status: your budget,
  your inbox, what is waiting for review, and who you are (see
  [Memory](memory.md)). This uses no Claude tokens.
- Before Claude deletes a file, or renames or edits one in a way that would
  break links, AXON **stops it** and points it to `vault_move` or
  `vault_patch` instead.
- After a tool runs, and when a session ends, AXON only takes notes; it does
  not interfere.

**3. Ready-made helpers.**

- *Skills*, which are prepared routines you can ask for: `ingest-url`,
  `run-daily-log`, `triage-inbox`, `suggest-links`, `weekly-review`.
- *Subagents*, which are assistants for one kind of job: `librarian`,
  `summariser`, `triager`.
- A `CLAUDE.md` file in the vault that tells Claude how your vault is laid out
  and the rules for keeping links intact.

You do not normally run `axon mcp` yourself; Claude Code starts it when
needed.

## Claude Desktop

Claude Desktop can use the same tools. To connect it:

```bash
axon mcp install --client desktop          # add AXON to Claude Desktop's settings
axon mcp install --client desktop --print  # show what would be added; change nothing
axon mcp install --client code             # rebuild the Claude Code setup in your vault
```

Then restart Claude Desktop.

![How one AXON serves several Claude apps](../diagrams/multi-client.svg)

Things to know:

- **Your other settings are left alone.** AXON only adds or updates its own
  entry in Claude Desktop's settings file. If that file cannot be read
  properly, AXON refuses to touch it; use `--print` and add the entry by hand.
- **The connection is tied to one profile.** It records which profile, which
  settings file and which Claude account to use.
- **Claude Desktop gets the tools but not the rest.** It does **not** get the
  session-start status, the safeguard that blocks link-breaking edits made
  with Desktop's own file editing, the skills and subagents, or the scheduled
  automations. Those are Claude Code only. AXON's own tools are safe wherever
  they are used, so the advice is simple: **in Claude Desktop, make all
  changes to your vault through the AXON tools.**

`axon doctor` reports, for each app, whether AXON is connected and to which
profile.

Claude Desktop's settings file is found automatically
(`~/Library/Application Support/Claude/` on a Mac, `%APPDATA%/Claude/` on
Windows, `~/.config/Claude/` on Linux). Set `AXON_DESKTOP_CONFIG` to point
somewhere else.

The design is described in the
[multi-client spec](../internal/13-component-multi-client-claude-desktop.md).

[← Back to the guide](../GUIDE.md)
