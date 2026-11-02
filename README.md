# Lola

An agent harness: a program that gives a model tools, keeps the conversation, and lets
you watch it work. Written in Go, with a page you open in a browser.

Nothing in it is fixed except the idea that nothing is fixed. The agent loop, the model
adapter, the tools, the settings screen, the interface itself — each is a plugin, listed
in a config file, and each can be removed, replaced, or added while the harness runs. What
you end up with is a harness shaped like what you actually do, rather than the one its
author imagined.

## Run it

You need [Go](https://go.dev/dl/) 1.27 or newer, and something to talk to: a local
[Ollama](https://ollama.com), or any OpenAI-compatible endpoint.

```sh
git clone https://github.com/usually-broken/Lola.git
cd Lola
make install
```

That builds the binary into `~/.lola/bin`, and writes a starting config to
`~/.lola/lola.yaml` if you haven't got one. Then:

```sh
lola --frontend web
```

Open <http://127.0.0.1:8765>.

It listens on loopback only. If you'd rather not install, `make build` leaves `./lola` in
the repo.

## The page

A sidebar with your conversations and settings, the conversation in the middle, and a
column on the right that stays out of the way until something needs showing there.

Type a task and the agent gets to work: what it says appears as it says it, what it runs
appears as it runs, and anything that needs your permission asks in the transcript, where
you can say yes or no. The answer arrives when it's finished.

Settings is a screen, not a pile of flags. Each section — General, Permissions, Plugins,
Providers — is a plugin too, and switching one off takes its tab with it. The plugins
screen lists everything available with a switch beside it, so you can change a running
harness without editing a file or restarting.

## The tree

`lola.yaml` is what the harness is made of:

```yaml
plugins:
  - agent_loop      # the loop: model, tools, approvals, answers
  - openai          # one wire format, spoken to any OpenAI-shaped endpoint
  - llmrouter       # where calls go, and which endpoint is in force
  - read_file
  - write_file
  - run_shell
  - sessions        # where conversations are kept
  - web             # the page
```

Add a line to have it. Delete a line to lose it. Nothing in the binary names a plugin: it
asks the tree for a capability — the thing that can drive a task, the thing that can build
a provider — and uses whatever answers. That is what lets one plugin be swapped for
another without touching the program, and what lets one plugin use another without either
knowing the other's name.

A plugin can also be switched on and off from the plugins screen while the harness is
running. That changes the session in front of you; the file is what starts next time.

## Voice

Speech is local. `speak` turns a sentence into audio through an endpoint — Ollama's
`/v1/audio/speech` by default — and `listen` turns recorded audio into text with a
recogniser that stays loaded rather than starting up for every sentence. `voice` is the
mode that puts them together: a control above the composer, a small ball that swells as
you talk and as it answers, your words appearing in the box as you speak them, and one
extra line in the prompt while the microphone is open.

```bash
curl -s -X POST http://127.0.0.1:8765/api/voice/speak \
  -H 'Content-Type: application/json' \
  -d '{"text":"This is what the harness sounds like."}' --output speech.wav
```

The page never learns what a microphone is. The ball, its styles and the code that
animates it arrive from the plugin as a contribution, and the page draws what it's handed.

Talking over it works. Speaking belongs to the plugin, so when you send a message it stops
where it is, drops everything still queued, and remembers the sentence it was cut off in
— the next turn knows an answer was interrupted and roughly where. Sentences still being
generated when you cut in are thrown away rather than played late.

Endpoint, model, voice and the colours of the ball live in `~/.lola/voice.json`, edited in
Settings, read fresh for every sentence.

## From the terminal

Everything the page does is reachable without it.

```sh
lola --task "How many Go files are in this project?"
lola --sessions
lola --resume <id> --task "Where were we?"
```

`--then` adds a follow-up in the same conversation. `--debug` prints exactly what the
model saw. `--frontend tui` gives you a full-screen terminal interface instead of the page,
with the same `/` commands: `/new`, `/sessions`, `/resume`, `/model`, `/workspace`,
`/help`.

Commands are themselves contributions — a plugin can add one and it appears in `/help`
and works, with nothing else changed.

## Providers

A provider is a name, a URL, and where its key comes from:

```yaml
providers:
  - name: local
    url: http://127.0.0.1:11434/v1
  - name: cloud
    url: https://openrouter.ai/api/v1
    key: OPENROUTER_API_KEY
```

If `key` looks like an environment variable name, that's where it's read from when a call
is made — no secret in the file, and the file stays safe to commit. Anything else is taken
as the literal key, which belongs in your own config and nowhere else.

Only the *source* of a key is ever reported — the variable's name, or `config` — so a key
can't arrive in a page or a log by accident. Providers added from Settings are saved to
`~/.lola/providers.yaml`, not to anything you might commit.

## Workspace and guard

The file tools can only touch the directories you've allowed:

```yaml
workspace:
  - ~/.lola/workspace
  - ~/some-project
```

Anything outside them is refused, symlinks included. The shell is not bounded by this,
which is what the guard is for: before any tool runs, the harness checks it in code, not by
asking the model nicely. The harness's own state — sessions, profiles — is refused
outright. Dangerous commands and edits to the config need your approval; on a plain command
line, where nobody can answer, they're refused.

Both lists live in the config, so the policy is edited like everything else.

## Writing a plugin

A plugin is a Go package that registers a factory and returns something implementing
`Name()` and `Setup()`, where `Setup` hands back the teardown for when it's unmounted.
What it can plug into is the seams it's given: the tool registry, the panes, the prompt,
the commands, the routes.

```go
func init() {
    plugin.Register("mything", func(d plugin.Deps) (core.Plugin, error) {
        return &Plugin{}, nil
    })
}
```

Add the package to `catalog/all.go` so the compiler includes it, and its name to
`lola.yaml` so it mounts. `plugins/greet/` is the smallest complete example;
`plugins/readfile/` is a complete tool.

[`docs/writing-a-plugin.md`](docs/writing-a-plugin.md) covers the rest, including the
things that came out of getting them wrong.

## Layout

```
core/      the seams — model, tools, agent, frontend, plugin contract — and the
           machinery around them: guard, workspace, sessions, config
plugins/   one directory per plugin; this is where capability lives
catalog/   blank-imports them so they register
main.go    boots the tree
```

```
~/.lola/
  bin/lola        the binary
  lola.yaml       what the harness is made of
  providers.yaml  providers added from the page
  sessions/       saved conversations, one JSON file each
  workspace/      the default place the agent may write
```

## Updating

```sh
make update   # pull, rebuild, replace the binary — never your config
make check    # gofmt, vet, every test, and a Windows build
```

`make update` refuses to run over uncommitted work, and it does not touch
`~/.lola/lola.yaml`. Your config is the thing you've been shaping; an upgrade that rewrote
it would be the worst thing this could do.

## Where the shape came from

The idea — everything in the tree is a plugin, right down to the agent loop, and an
interface is a frame with named places in it — comes from [DeepSeek
Harness](https://github.com/deepseek-ai/deepseek-harness), which is TypeScript on Cordis.
The proportions of the interface are its proportions too.

The code here is not: this is Go, written from scratch, and only the shape is shared.

## Licence

Apache 2.0. See `LICENSE`, and `NOTICE` for attribution. Use it, change it, ship it —
keep the notice with it.
