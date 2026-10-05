# Lola

An agent harness written in Go.

Everything the tree holds is a plugin: the model adapter, the tools, and the
agent loop itself are all mounted into one tree, and the tree is chosen by a
config file. You extend Lola by adding a plugin beside the others, and every
registration winds back when its plugin unloads.

What is not a plugin is the root: the factory registry that mounts plugins, and
the entry point that starts the binary. Something has to be the bottom. That is
the same shape as the harness this one is modelled on — a plugin framework
underneath, everything above it pluggable.

## What it is

Lola takes a task, sends it to a model, runs whatever tools the model asks for,
feeds the results back, and repeats until the model is done. That is the agent
loop. It is small on purpose — the point is what you mount into it.

Out of the box it ships with one model adapter (for any OpenAI-compatible
endpoint), three tools (`read_file`, `write_file`, `run_shell`), the agent loop,
and an example plugin. Everything else is something you add.

## Requirements

- Go 1.27 or newer
- A model to talk to: local [Ollama](https://ollama.com), or any
  OpenAI-compatible API

## Install

Everything Lola needs at runtime lives under one folder: `~/.lola` (or
`$LOLA_HOME` if you set it). The binary, the config, and the saved sessions all
live there, the same way other harnesses keep their state together.

```sh
git clone https://github.com/usually-broken/Lola.git
cd Lola
make install
```

That builds the binary, installs it to `~/.lola/bin/lola`, and puts a default
config at `~/.lola/lola.yaml` (without overwriting one you already have).

Add `~/.lola/bin` to your PATH to run `lola` from anywhere:

```sh
export PATH="$HOME/.lola/bin:$PATH"
```

To just build in the repo without installing:

```sh
make build     # produces ./lola
```

## Where things live

```
~/.lola/
  bin/lola       the binary
  lola.yaml      the plugin config
  sessions/      saved sessions, one JSON file each
```

## Use

Give it a task and let it run:

```sh
lola --task "Find out how many Go files are in this project." --model gpt-oss:20b-cloud
```

The loop prints each step as it thinks and acts, then prints the final answer.

List the tools the harness has:

```sh
lola --tools
```

List every plugin available to mount:

```sh
lola --plugins
```

Ask a model a single question, with no tools:

```sh
lola --prompt "What is a plugin architecture, in one sentence?" --model gemma4:cloud
```

Follow up in the same conversation, so the agent remembers what was said:

```sh
lola --task "My favourite number is 47." \
       --then "What is my favourite number?" \
       --model gpt-oss:20b-cloud
```

`--then` can be repeated, and each one continues the same conversation.

Sessions are saved to a `sessions/` folder beside the config, one readable JSON
file each. List them, then resume one to carry on where it left off:

```sh
lola --sessions
lola --resume <id> --task "Where were we?"
```

Start fresh at any time:

```sh
lola --new --task "Something unrelated"
```

See exactly what the model saw, after a run:

```sh
lola --task "..." --model gpt-oss:20b-cloud --debug
```

### Flags

| Flag | What it does |
|---|---|
| `--task` | Run the agent loop on a task, to completion |
| `--then` | A follow-up task in the same conversation (repeatable) |
| `--prompt` | Ask the model one question, no tools |
| `--model` | Which model to use (default `gemma4:cloud`) |
| `--base-url` | Point at a different OpenAI-compatible endpoint |
| `--config` | Which plugin config to load (default `lola.yaml`) |
| `--sessions` | List saved sessions and exit |
| `--resume` | Resume a saved session by id |
| `--new` | Start a new session |
| `--tools` | List the registered tools and exit |
| `--plugins` | List every plugin available to mount and exit |
| `--tool` / `--tool-args` | Run a single tool directly |
| `--debug` | Print the full conversation after an agent run |

## The tree

Which plugins mount is decided by `lola.yaml`, not by the code:

```yaml
plugins:
  - greet
  - openai
  - agent_loop
  - read_file
  - write_file
  - run_shell
```

Add a line to mount a plugin. Delete a line to drop it. The config decides.

## Layout

```
core/             the seams — llm, tools, agent, plugin registry, frontends
plugins/          one directory per plugin
plugins/all/      blank-imports every plugin so it registers (the catalog)
registry/config/  reads lola.yaml and builds the tree
main.go           boots the tree
```

## Adding a plugin

1. Create a package under `plugins/`, e.g. `plugins/mything`.
2. Register a factory in an `init()`:

   ```go
   func init() {
       plugin.Register("mything", func(d plugin.Deps) (core.Plugin, error) {
           return &Plugin{}, nil
       })
   }
   ```

3. Implement the contract: `Name()` and `Setup()`. `Setup` returns the plugin's
   teardown, which the tree calls when the plugin unmounts.
4. Add the package to `plugins/all/all.go` so the compiler includes it.
5. Add its name to `lola.yaml` so it mounts.

A tool plugin also implements `Description()`, `Schema()`, and `Run()` so the
model can call it. See `plugins/greet/` for the smallest complete plugin, and
`plugins/readfile/` for a complete tool.

## Tests

```sh
go test ./...
```

## Status

The core works: the agent loop, the model seam, the tool registry, and the
config-driven tree. You can give it a task and watch it use tools to answer, a
conversation carries across tasks so the agent remembers what was said, and
sessions save to disk so a conversation can be resumed later.

Next up is a terminal frontend. A first attempt was reverted: its full-screen
mode had no scrollback. The other thing it got wrong — no conversation history —
is now fixed, in the loop and on disk.
