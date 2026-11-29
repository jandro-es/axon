# Glossary

The words AXON's documentation uses, in plain language. Terms are in
alphabetical order.

**Agentic run** — A job in which Claude is allowed to look things up for
itself (search your notes, read one) over several steps, instead of answering
from a single prompt. Only a few automations work this way, and each is told
exactly which tools it may use.

**Automation** — A job AXON does by itself on a timetable: sorting the inbox,
writing a morning briefing, suggesting links. Each one checks first whether
anything is new, and does nothing if not. See [Automations](AUTOMATIONS.md).

**Budget** — The limit you set on how much of your Claude plan AXON may use
per day and per week. When spending gets close to it, AXON pauses everything
that is not essential.

**Change gate** — The check an automation makes before doing any work: "has
anything changed since last time?" If not, it skips, and uses none of your
Claude allowance.

**Chunk** — A passage of a note, usually a few paragraphs. AXON splits notes
into chunks so that a search can point at the relevant part of a long note.

**Claude Code / the `claude` tool** — Anthropic's command-line program. AXON
uses it to talk to Claude on your own account, so there is no separate bill
and no API key.

**Companion** — Axon Companion, an optional Mac menu-bar app that shows AXON's
status and budgets. It only displays what AXON reports.

**Daemon** — A program that runs quietly in the background rather than in a
window. AXON is one: it starts when you log in and keeps working.

**Dashboard** — AXON's web page on your own computer, at
`http://127.0.0.1:7777`. It shows what AXON is doing and is where you accept
or dismiss its suggestions. It is not reachable from the internet.

**Doctor** — `axon doctor`, a command that checks AXON's setup and how it has
been running, and prints the command that fixes each problem it finds.

**Dry run** — Running a job to see what it *would* do, without changing
anything.

**Egress allow-list** — The list of websites AXON is allowed to fetch from.
"Egress" means traffic leaving your machine. Mostly relevant to work profiles,
where fetching is off unless a site is listed.

**Embedding** — A numerical fingerprint of what a passage *means*. AXON
computes one for every chunk, on your machine, so it can find notes about the
same idea even when they use different words.

**Frontmatter** — The optional block at the very top of a Markdown note,
between two `---` lines, holding details such as title and tags.

**Headless** — Running without a window or anyone at the keyboard. AXON's
scheduled jobs call Claude headlessly, which is why they need their own
sign-in token.

**Hybrid search** — Search that combines matching the words you typed with
matching by meaning (see *Embedding*), so either kind of match can find a
note.

**Inbox** — The `00-Inbox` folder in your vault. Anything dropped there — a
link, a PDF, a rough note — is picked up and filed properly.

**Ingest** — To take in a source (a web page, a PDF, an image) and turn it
into a clean, indexed note.

**Ledger** — AXON's record of every call it made to a model and what it cost.
You can see it on the dashboard.

**Managed block** — A section of a note that AXON owns, marked by a pair of
hidden comments such as `<!-- axon:summary:start -->` and
`<!-- axon:summary:end -->`. AXON writes only inside these blocks and leaves
the rest of the note — your writing — alone.

**MCP** — Model Context Protocol, the standard way a Claude app is given extra
tools. AXON provides tools this way so that Claude Code or Claude Desktop can
search and update your vault safely.

**Model tier** — Which Claude model a job uses. AXON has three: *classify*
(smallest and cheapest, for sorting), *routine* (everyday writing) and
*synthesis* (the most capable, for summarising and reasoning). Each job uses
the cheapest tier that does it well.

**OAuth token** — A long code that proves to Claude that a program is acting
for you. `claude setup-token` creates one for AXON's background jobs. Treat it
like a password.

**Ollama** — A free program that runs AI models on your own computer. AXON
uses it to compute embeddings, so that step never leaves your machine.

**PARA** — The folder layout AXON sets up in a new vault: *Projects*, *Areas*,
*Resources*, *Archive* (plus an inbox). It is a common way to organise notes;
you are free to use your own.

**Profile** — One self-contained AXON setup: its own vault, settings, Claude
account and budget. Most people have one, `personal`. A second, `work`, keeps
work notes entirely separate. See [Profiles](PROFILES.md).

**Recipe** — An automation you define yourself in the settings file, by
saying what to read, what to ask, and where the result goes. No programming.

**Redaction** — Removing sensitive text (a password, an account number)
before it is stored or sent to a model, according to rules you set.

**Reindex** — Rebuilding AXON's index from your notes. Always safe: the index
is derived from the notes and never the other way round.

**Review queue** — The list of things AXON proposes but will not do on its own:
adding a link, moving a note, merging two. You accept or dismiss each on the
dashboard's Review tab.

**Schedule (cron)** — When an automation runs, written in a compact five-part
form such as `0 6 * * *` ("at 06:00 every day"). The settings file has
examples; you rarely need to write one from scratch.

**Service** — The arrangement with your operating system that starts AXON when
you log in and restarts it if it stops. On a Mac this is called a launchd
agent.

**Token** — The unit Claude's usage is measured in; roughly three-quarters of
a word. Budgets and the ledger are counted in tokens. (Not the same thing as
an *OAuth token*.)

**Vault** — Obsidian's name for a folder of notes. Your vault is the real
store of everything; AXON's own database is only an index built from it.

**Wikilink** — A link between notes written `[[Note name]]`, as Obsidian does.

**Wikilink-safe** — How AXON changes your vault: when it moves or renames a
note it updates every link that points to it, so nothing is left broken.
