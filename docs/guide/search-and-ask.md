# Searching and asking

Two ways to get something back out of your vault: **search** for notes, or
**ask** a question and get an answer written from them.

## Search

Search looks through everything in your vault. It matches the words you typed
and also the meaning, so a note about the same idea in different words can
still turn up.

```bash
axon search "reciprocal rank fusion"
axon search "vector databases" --top-k 5 --json
```

`--top-k` sets how many results to show.

On the dashboard, press `⌘K` to search from anywhere. The **Related** tab
shows the notes most similar to one you pick; `axon related <note>` does the
same from Terminal. None of these uses Claude. See
[The dashboard](dashboard.md).

Matching by meaning needs every note to have been processed by the local
model. If search seems to miss things, run `axon doctor` and look at the
`embedding-coverage` line.

## Ask your notes a question

`axon ask` answers a question **from your notes only**. If your notes do not
contain the answer, it says so instead of making one up.

```bash
axon ask "what did we decide about vector index sizing?"
axon ask "summarise what I know about RRF" --json
```

The **Ask** tab on the dashboard does the same thing.

How it works, and what you can rely on:

- **It finds the relevant passages first.** If nothing in your vault is
  relevant, AXON declines straight away, without using any of your Claude
  allowance.
- **Then Claude writes the answer once**, using the most capable model tier,
  and names the notes it used as `[[links]]`.
- **Every link is checked.** AXON verifies that each note named in the answer
  is one it actually handed to Claude. An answer that cannot be verified is
  shown as a refusal, with the passages it found listed so you can read them
  yourself.
- **`NOT_FOUND`** means your notes really do not answer the question.
- **If your notes disagree with each other**, the answer starts with a
  "Sources conflict" warning and cites both, preferring the newer one.
- **If you are over budget**, a cheaper model answers instead of the question
  being refused. Every question is recorded in the usage history as `ask`.

Two settings control how much of your vault is handed to Claude for one
question: `retrieval.top_k` (how many passages) and
`retrieval.max_context_tokens` (the most text in total).

Getting material *into* the vault so that it can be searched and asked about
is covered in [Capturing things](capture.md).

[← Back to the guide](../GUIDE.md)
