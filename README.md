# Lola

An AI agent that runs on your machine, and takes the shape you want it to.

## What this is

Most AI tools decide what you get. A fixed box, a fixed set of abilities, a fixed idea of
how you should work. You learn it, or you don't use it.

Lola is the other way round. The agent loop, the tools, the model, the interface, the
settings screen — every piece of it is a plugin, and the list of plugins is a file you can
edit. Take out what you don't want. Add what you do. Nothing in the program is wedged in
place.

So: an agent for coding, one for research, one that just answers questions with no tools at
all. Same program, different file. It bends to you, not the other way round.

It's a single Go binary, running where you are, with whatever model you point it at — a
local one if you want nothing leaving your machine, a hosted one if you want more brain. It
speaks and listens locally too, and you can talk over it mid-sentence and it stops.

## Install

```sh
brew tap usually-broken/tap
brew install lola
```

On Windows, Scoop does the same job without needing admin rights:

```powershell
scoop bucket add usually-broken https://github.com/usually-broken/scoop-bucket
scoop install lola
```

Then:

```sh
lola --frontend web
```

Open <http://127.0.0.1:8765>. It listens on your machine only.

You'll need a model to talk to — a local [Ollama](https://ollama.com), or any
OpenAI-compatible endpoint. Point it at one from Settings.

## Five minutes in

Type something. Watch what it does: what it says as it says it, what it runs as it runs,
and a yes/no in the transcript before anything that needs your permission.

Then open the plugins screen. Everything the harness can do is listed there with a switch
next to it. Turn off the shell and the agent can no longer run commands. Turn off the page
and there's nothing to look at, which is your own fault. Turn off the tools entirely and
you have a chat window with a memory.

That screen is the product. Everything else is detail.

## Make it yours

The list of plugins is `~/.lola/lola.yaml`:

```yaml
plugins:
  - agent_loop      # the loop: model, tools, approvals, answers
  - openai          # one wire format, spoken to any OpenAI-shaped endpoint
  - read_file
  - write_file
  - sessions
  - web             # the page
```

Add a line to have it. Delete a line to lose it. Nothing in the binary knows any plugin's
name — it asks for a capability and uses whatever answers — which is why a plugin can be
swapped for another, or written for a need nobody had when this was built.

You can mount and unmount while it's running, from the plugins screen. Keeping the change is
editing the file.

## Voice

Local speech in, local speech out, and a small ball that swells while you talk and while it
answers. Your words appear in the box as you say them.

Talk over it and it stops — properly: the sentence it was in the middle of is abandoned,
everything queued behind it is dropped, and the next turn knows it was interrupted and
where. Nothing leaves your network unless you point it somewhere that leaves.

## If you want the source

```sh
git clone https://github.com/usually-broken/Lola.git
cd Lola
make install
```

`make build` leaves the binary in the repo. `make check` runs gofmt, vet, every test and a
Windows build — the same as CI. `make update` pulls, rebuilds and replaces the binary
without touching your config, because your config is the thing you've been shaping.

Go 1.27 or newer.

Plugins are Go packages that register a factory and get handed seams — the tool registry,
the page's places, the prompt, the commands. `plugins/greet/` is the smallest example,
`plugins/readfile/` is a complete tool, and
[`docs/writing-a-plugin.md`](docs/writing-a-plugin.md) covers the rest.

## Where it comes from

The shape — everything a plugin, down to the loop itself, and an interface as a frame with
named places — comes from [DeepSeek Harness](https://github.com/deepseek-ai/deepseek-harness),
which is TypeScript on Cordis. The code here is not: this is Go, written from scratch.

## Licence

Apache 2.0. See `LICENSE` and `NOTICE`.
