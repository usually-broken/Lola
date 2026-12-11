# Compaction

A long conversation eventually fills the window. Compaction keeps it going: it asks a
model to rewrite the older part of the conversation as a summary, and the summary stands
in for that stretch so there is room to carry on.

Nothing is deleted. A summary hides a stretch from the model, and undo shows it again.

## The chip

A chip appears above the composer once the conversation passes a threshold of tokens.
Below the threshold there is no chip — a button that is always there means nothing.

The chip reads the real token count the provider reports for the conversation it was
sent. When the provider does not report one, it counts with a small local model; when
neither can answer, it falls back to an estimate and says **about** before the number, so
a guess is never shown as a measurement.

Pressing it summarises. Pressing it again summarises again — it never silently undoes.

## Settings

Under **Settings → Compaction**:

- **Model** — which model writes the summary. Only called when you press the chip.
- **Threshold** — how many tokens before the chip appears.
- **Keep recent messages** — how many of the newest messages are never summarised. The
  model needs to know what was just said; this is how much of that counts as "just".

These are kept in `compact.json` beside the sessions database, so a restart does not
forget them.

## The list

Every summary the harness holds is listed under the settings, newest first, with when it
was made, roughly how many tokens it replaced, and the start of the text. Click a line to
read the summary in full.

Each has an **Undo**, which brings that stretch of conversation back.

Summaries belong to a session. Opening a different session shows that session's list, and
deleting a session takes its summaries with it.

## What the model sees

A summary goes in as a system note, not as something you typed, and it carries the date it
was made:

```
[conversation summarised Fri 11 Dec 2026, 19:31]

- built the compaction plugin
- decided the chip should hide below the threshold
```

The conversation above it is kept on disk and hidden from the model. Because nothing is
moved or rewritten, undoing two summaries in a row cannot put the conversation back in the
wrong order — undo is deleting a note, not splicing messages into a list whose positions
have moved.

The chat shows a line where the gap is, so a conversation that starts part-way through
explains itself.

## A summary that is not shorter

The summary must be shorter than what it replaces, or it has made the conversation bigger.
A summary that comes back longer is thrown away and the chip says so, rather than being
applied quietly.

## In the prompt

Once the conversation is over the threshold, the model is told so, once, in its own voice —
enough to mention that compacting might be worth it, without it turning into a running
commentary on token counts.

## Turning it on

```yaml
plugins:
  ...
  - agent_loop
  - compact
```

It needs `agent_loop` (the conversation) and a provider (the model that writes summaries).
With `sessions` mounted, the list and its undo survive a restart.
