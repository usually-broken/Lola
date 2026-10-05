# Lola

An agent harness written in Go.

Everything is a plugin: the model adapter, the tool registry, and the agent loop
itself are all plugins mounted into one tree. You extend Lola by adding a plugin
beside the others, and every registration winds back when its plugin unloads.

## What it is

Lola takes a task, sends it to a model, runs whatever tools the model asks for,
feeds the results back, and repeats until the model is done. That's the agent
loop. It is small on purpose — the point is what you mount into it.

The harness ships with three tools — `read_file`, `write_file`, and `run_shell` —
and one model adapter, for any OpenAI-compatible endpoint. Everything else is
something you add.

## Requirements

- Go 1.27 or newer
- A model to talk to: local [Ollama](https://ollama.com), or any
  OpenAI-compatible API

## Install

```sh
git clone https://github.com/usually-broken/Lola.git
cd Lola
go build -o lola .
```

That produces a `lola` binary in the repo folder.

## Use

List the tools the harness has:

```sh
./lola --tools
```

Give it a task and let it run:

```sh
./lola --task "Find out how many Go files are in this project." --model gpt-oss:20b-cloud
```

The loop prints each step as it thinks and acts, then prints the final answer.

Ask a model a single question, with no tools:

```sh
./lola --prompt "What is a plugin architecture, in one sentence?" --model gemma4:cloud
```

See exactly what the model saw, after a run:

```sh
./lola --task "..." --model gpt-oss:20b-cloud --debug
```

### Flags

| Flag | What it does |
|---|---|
| `--task` | Run the agent loop on a task, to completion |
| `--prompt` | Ask the model one question, no tools |
| `--model` | Which model to use (default `gemma4:cloud`) |
| `--base-url` | Point at a different OpenAI-compatible endpoint |
| `--tools` | List the registered tools and exit |
| `--tool` / `--tool-args` | Run a single tool directly |
| `--debug` | Print the full conversation after an agent run |

## Layout

```
core/          the seams — llm, tools, agent loop
plugins/       one directory per plugin, each with a manifest and one Go file
registry/      mounts plugins in order, unmounts them in reverse
main.go        boots the tree
```

## Adding a plugin

1. Copy any folder in `plugins/` to a new name.
2. Edit its manifest.
3. Implement the contract: `Name()` and `Setup()`. `Setup` returns the plugin's
   teardown, which the registry calls when the plugin leaves the tree.

That's the whole process. A tool plugin also implements `Description()`,
`Schema()`, and `Run()` so the model can call it.

`plugins/greet/` is a complete, working example — read that folder first.

## Tests

```sh
go test ./...
```

## Status

Early, and moving. The loop, the model seam, and the tool registry work. Next up
is loading the plugin tree from a config file, so that nothing is privileged.
