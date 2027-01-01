# External plugins

A plugin can be its own program, in any language, instead of being compiled into
the harness. The harness starts it, asks what it offers, and then calls it.

The whole protocol is JSON, one object per line, on stdin and stdout.

## The handshake

The very first line your program writes on stdout must be a handshake:

```json
{"protocol": 1, "name": "dice", "tools": [...], "parts": [...], "panes": [...]}
```

| field | meaning |
|---|---|
| `protocol` | `1`. Anything else is refused rather than guessed at. |
| `name` | what the tree calls it. Unique. |
| `tools` | tools the model can call. Optional. |
| `parts` | text to add to the prompt. Optional. |
| `panes` | sections to draw in the interface. Optional. |

Everything after the handshake is a reply, one per line. **stdout is the protocol
and nothing else.** Anything you print for debugging goes to stderr, or it
corrupts the conversation.

## Tools

```json
{
  "name": "roll",
  "description": "Roll dice.",
  "schema": {"type": "object", "properties": {"dice": {"type": "string"}}}
}
```

The harness sends:

```json
{"id": "1", "method": "call", "tool": "roll", "args": {"dice": "2d6"}}
```

And you reply:

```json
{"id": "1", "result": "9"}
```

Errors go back as `{"id": "1", "error": "..."}`, and the model is told what went
wrong rather than being left with silence.

## Prompt parts

```json
{"name": "today", "order": 500, "text": "Today is the 24th of December."}
```

`order` decides where it sits: lower comes first. A part with `"live": true` is
asked for its text each time the prompt is assembled:

```json
{"id": "2", "method": "part", "tool": "today"}
```

So a part that describes something changing — the time, what is mounted — stays
true instead of freezing at the moment you connected.

## Panes

A pane is a section of the interface. It is plain data, not HTML: the frontend
lays it out however suits it, so the same pane reads properly in a web page, a
terminal or a window.

```json
"panes": [
  {
    "slot": "details",
    "title": "Battery",
    "order": 10,
    "rows": [
      {"label": "Voltage", "value": "8.2 V"},
      {"label": "State", "value": "charged"}
    ]
  }
]
```

| field | meaning |
|---|---|
| `slot` | where it goes. `"details"` for now. |
| `title` | what the interface labels it. Must be unique — it is how the pane is removed again. |
| `order` | where it sits among panes in the same slot. Lower first. |
| `rows` | label and value pairs. |

Panes are added when the plugin mounts and removed when it unmounts, keyed by
title. **A pane outliving its plugin is a section on screen describing something
that is no longer there**, which is why the removal is by title and not by
handle.

A pane is a *panel*: a titled box that holds rows, markup or form fields. It is
not a chip and not a button. If you want something small and pressable above the
message box, that is a contribution, below.

## Contributions

Chips, selectors, toggles and fragments — the smaller pieces of interface.

```json
"contributions": [
  {
    "place": "above-composer",
    "kind": "chip",
    "name": "sharkchip",
    "label": "Shark",
    "note": "Makes the reply end with a shark."
  }
]
```

| field | meaning |
|---|---|
| `place` | where it goes. `"above-composer"` sits just over the message box. |
| `kind` | `chip`, `toggle`, `select`, `text`, `panel`, or `fragment`. |
| `name` | identifies it. Unique, and how it is sent a change. |
| `label` | what a person reads. |
| `note` | optional one-line help. |
| `value` | what it is currently set to. |
| `options` | the choices, for a `select`. |

**A `chip` is usually the right answer for a button.** It is small, it sits where
people already look, and it does not take a chunk of the page to say three words.

### Fragments

A fragment is markup, and markup is the one thing a program knows how to write
that the harness does not. So a fragment names itself in the handshake and then
answers when asked for its text:

```json
{"id": "7", "method": "part", "tool": "sharkchip"}
```

That is the same request a live prompt part uses. It is asked **each time the
page is drawn**, so a fragment says what is true now rather than what was true
when the plugin started.

### The trap with fragments

Anything a fragment draws has to actually do something. A fragment of plain words
in a large box is worse than nothing: it takes the space and gives nobody a way
to act. Before offering one, ask what the person does with it. If the answer is
"reads it", make it a row in a pane instead — panes are for reading, chips are
for pressing.

## A complete example

A tool and a pane, in Python, that you can copy and change:

```python
import json
import sys

def reply(obj):
    sys.stdout.write(json.dumps(obj) + "\n")
    sys.stdout.flush()

reply({
    "protocol": 1,
    "name": "clockpane",
    "tools": [{
        "name": "shout",
        "description": "Repeat a word in capitals.",
        "schema": {"type": "object", "properties": {"word": {"type": "string"}},
                   "required": ["word"]}
    }],
    "panes": [{
        "slot": "details",
        "title": "Clockpane",
        "rows": [{"label": "Status", "value": "waiting"}]
    }]
})

for line in sys.stdin:
    req = json.loads(line)
    if req.get("method") != "call":
        continue
    if req.get("tool") == "shout":
        word = (req.get("args") or {}).get("word", "")
        reply({"id": req["id"], "result": word.upper()})
    else:
        reply({"id": req["id"], "error": "no such tool"})
```

## The trap that catches everyone

The config stores `args` as words separated by spaces, and **throws the quotes
away**. So this does not work:

```yaml
args: -c "python3 /path/to/plugin.py"
```

It becomes three arguments — `-c`, `"python3`, `/path/to/plugin.py"` — and the
shell tries to run a command called `"python3`, fails, and prints an error that
the harness reads as a broken handshake.

Run the program directly instead:

```yaml
command: python3
args: /path/to/plugin.py
```

**Never make a plugin build itself on start.** A build prints to stdout, and
stdout is the protocol. Build it before it is written into the config.
