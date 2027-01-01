# lola.yaml

The config is the plugin tree, written down. main does not name the plugins — the
file does. Adding a plugin is a line in the file, and removing one is deleting
that line.

Two files can look like the config: the copy in the source tree, which is a
template, and your own at `~/.lola/lola.yaml`, which is the one in force. When
the harness is started with no path given it reads yours, wherever the command
happened to be run from.

## The sections

```yaml
plugins:
  - standard
  - greet
  - sessions
  - agent_loop
  - web

providers:
  - name: local
    url: http://127.0.0.1:11434/v1

workspace:
  - ~/.lola/workspace

guard:
  protected:
    - ~/.lola/sessions
  gated:
    - ~/.lola/lola.yaml
  dangerous:
    - rm
    - sudo

external:
  - name: echoer
    command: /path/to/echoer
    args: --config something

plugins-settings:
  web:
    addr: "127.0.0.1:8765"
```

`plugins` is the tree, in the order the harness builds it. Order matters once:
seams are handed out as the tree is built, so a plugin that needs something
another provides comes after it.

`providers` is where model calls go. The first entry is the one the harness
starts on. `key:` holds the *name of an environment variable*; the key is read
from the environment when a call is made, so nothing secret has to live in the
file. Anything that is not a valid variable name is taken as the key itself,
which works — and puts a secret in a file, so don't.

`workspace` is the directories the file tools may touch. Anything outside them
is refused.

`guard` is the policy. Each list, when set, replaces the built-in default — so
you can see exactly what applies. Leave one out to keep the default. `protected`
paths can never be touched, whatever the answer; `gated` paths need approval
before a write; `dangerous` shell commands need approval before they run.

`external` is plugins that are not compiled in. A name is not enough to start a
program, so an entry has a `command`, optional `args`, and optional `env`. One
field per line, no shorthand.

`plugins-settings` is each plugin's own settings, keyed by the plugin's name.
A key with an empty value is `key: ""`; a bare `name:` on its own opens a block.

## The format is small on purpose

It is not YAML in general. It is a very short parser for a very short file:

- comments start with `#`
- lists are `- value`, one per line
- a plugin setting under `plugins-settings` is one flat `key: value` — a string,
  a number, or `true`/`false`

Nesting is three levels deep, and there is no fourth. A plugin that needs a list
of things writes them as one JSON line and parses it itself:

```yaml
plugins-settings:
  mcp:
    servers: '{"notes": {"command": "python3", "args": ["/path/to/server.py"]}}'
```

That is ugly, and it is the smaller change than teaching the parser a fourth
level for one plugin.

## A setting that is not in the file

Some settings are kept between runs in `~/.lola/settings.json` rather than here —
the model, the mode, anything a plugin asks to be remembered. They are scoped
`global`, or `session:<id>` for one conversation. Change one in the interface and
it is written there.

That means the file above is not always the whole truth: a mode set in the
interface lives in settings.json, and the next start reads it from there.
