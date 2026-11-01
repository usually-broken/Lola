# Lola

An agent harness written in Go, with a browser interface and a plugin tree.

You run it, it gives you a page. Give it a task and watch it use tools, keep the
conversation, change the model or the endpoint, switch parts of the harness on
and off — from the page rather than a wall of flags. The command line is there
too, for scripting and one-shot work.

Underneath, everything the tree holds is a plugin: the model adapter, the tools,
and the agent loop itself. Which plugins are mounted is decided by a config file,
and nothing in the binary names them. So a part can be replaced, split in two, or
written while the harness is running.

The shape of this — everything in the tree being a plugin, and an interface being
a frame with named places in it — comes from [DeepSeek
Harness](https://github.com/deepseek-ai/deepseek-harness). There is a longer
version of that at the end of this file.

## What it is

Lola takes a task, sends it to a model, runs whatever tools the model asks for,
feeds the results back, and repeats until the model is done. That is the agent
loop, and it is small on purpose: the interesting part is what you mount into it.

Out of the box it ships with one model adapter, for any OpenAI-compatible
endpoint, three tools (`read_file`, `write_file`, `run_shell`), the agent loop, a
browser interface, a terminal interface, and one example plugin. Everything else
is something you add.

## Quick start

You need Go 1.27 or newer, and a model to talk to: local
[Ollama](https://ollama.com), or any OpenAI-compatible API.

```sh
git clone https://github.com/usually-broken/Lola.git
cd Lola
make install
```

That builds the binary, installs it to `~/.lola/bin/lola`, and writes a default
config to `~/.lola/lola.yaml` without overwriting one you already have. Put the
binary on your PATH:

```sh
export PATH="$HOME/.lola/bin:$PATH"
```

Then start it with the browser interface:

```sh
lola --frontend web
```

Open http://127.0.0.1:8765 and you are looking at the whole thing. To build in
the repo without installing anything, `make build` produces `./lola`.

## Keeping up, and building it yourself

```bash
make check    # gofmt, vet, all tests, and a Windows build — what CI runs
make install  # build and put the binary in ~/.lola/bin
make update   # pull the latest, rebuild, replace the binary, leave your config alone
```

`make update` refuses if you have uncommitted changes, and it never touches
`~/.lola/lola.yaml`: your config is the thing you have been shaping, and an upgrade
that rewrote it would be the worst thing this could do.

## The page

That page is the harness rather than a wrapper around it: the same agent, tools,
sessions and guard. It talks over Server-Sent Events, so a run's steps appear as
they happen instead of all at the end, and it listens on loopback only, so it is
for this machine and not the network.

It is a frame with three places in it: a sidebar holding the brand, the sessions
and Settings; the conversation in the middle with its own composer; and a details
column on the right. The sidebar folds to a narrow rail, and the details column
stays closed unless there is something to put in it — a plugin can contribute a
panel, and it appears in the place it asked for.

Settings is a screen rather than a set of flags, and each of its sections — General,
Permissions, Plugins, Providers — is a plugin that can be switched off, taking its
tab with it. The model is chosen from a list,
the workspace and the guard's lists are edited as rows you add to and remove
from, every plugin is listed with a switch, and the providers are listed with the
ones added from there. Switching a plugin takes it out of the running harness;
the config file is not rewritten, so it is back on the next start.

The composer carries its controls rather than hiding them behind a settings
screen. Above the card: the directory the agent may write in, the mode the
harness is in, and the endpoint model calls go to. Along the bottom of the card:
the permission in force — what has to be approved before it runs — beside the
model, so the model can be changed without leaving the conversation.

A line starting with `/` is a command, through the same registry the terminal
frontend uses — `/help`, `/model`, `/workspace`, `/source`.

When the guard needs approval, the question appears in the transcript with a yes
and a no. Nothing answers, and it refuses.

The theme is a single block of CSS variables at the top of
`plugins/web/index.html`. Change those and the whole interface follows.

## The command line

Everything the page does is also reachable without it, which is what makes the
harness scriptable.

Give it a task and let it run:

```sh
lola --task "Find out how many Go files are in this project." --model gpt-oss:20b-cloud
```

The loop prints each step as it thinks and acts, then prints the final answer.

Follow up in the same conversation, so the agent remembers what was said:

```sh
lola --task "My favourite number is 47." \
       --then "What is my favourite number?" \
       --model gpt-oss:20b-cloud
```

`--then` can be repeated, and each one continues the same conversation. Sessions
are saved to a `sessions/` folder beside the config, one readable JSON file each.
List them, then resume one to carry on where it left off:

```sh
lola --sessions
lola --resume <id> --task "Where were we?"
```

See exactly what the model saw, after a run: `--debug`. Ask the model one
question with no tools: `--prompt`. List the tools or the plugins the harness has:
`--tools` and `--plugins`.

### The terminal interface

For a full-screen interface in the terminal rather than flags:

```sh
lola --frontend tui
```

You get a header, a status bar showing the mounted plugins and the model, a
scrollable transcript, and a live view of what the agent is doing. Tab moves
focus between the input and the transcript; Ctrl+C quits. The same `/` commands
work, including session management:

| Command | What it does |
|---|---|
| `/help` | List the commands |
| `/new` | Start a new session |
| `/sessions` | List saved sessions |
| `/resume` | Pick a session to continue, from a list |
| `/pin [id]` | Pin the current or named session |
| `/archive [id]` | Archive the current or named session |
| `/delete <id>` | Delete a session |
| `/model [name]` | Show or change the model |
| `/workspace [dir ...]` | Show or change where the agent may write |
| `/source [dir]` | Show or change where the harness's own source lives |

These are registered rather than baked into the interface: a plugin can
contribute its own command and it shows up in `/help` and works, with nothing
else changed to make it appear.

### Flags

| Flag | What it does |
|---|---|
| `--frontend` | Run a frontend plugin by name, e.g. `tui` or `web` (see `--plugins`) |
| `--addr` | Where a frontend that listens does so (default `127.0.0.1:8765`) |
| `--task` | Run the agent loop on a task, to completion |
| `--then` | A follow-up task in the same conversation (repeatable) |
| `--prompt` | Ask the model one question, no tools |
| `--workspace` | A directory the file tools may touch (repeatable) |
| `--source` | Where the harness's own source lives, so editing it is gated |
| `--model` | Which model to use (default `gemma4:cloud`) |
| `--base-url` | Point at a different OpenAI-compatible endpoint |
| `--config` | Which plugin config to load (default `lola.yaml`) |
| `--sessions` | List saved sessions and exit |
| `--resume` | Resume a saved session by id |
| `--new` | Start a new session |
| `--tools` | List the registered tools and exit |
| `--plugins` | List every plugin available to mount and exit |
| `--tool` / `--tool-args` | Run a single tool directly |
| `--version` | Print the version and exit |
| `--debug` | Print the full conversation after an agent run |

## The tree

Which plugins mount is decided by `lola.yaml`, not by the code:

```yaml
plugins:
  - standard          # what the harness is: which tools the model may use
  - greet             # a plugin written to show the shape of things
  - openai            # one wire format, spoken to any OpenAI-shaped endpoint
  - llmrouter         # where calls go, and which endpoint is in force
  - sessions          # where conversations are kept
  - agent_loop        # the loop: model, tools, approvals, answers
  - read_file
  - write_file
  - delete_file
  - run_shell
  - web_search
  - web_fetch
  - modechip          # the mode selector, as a contribution
  - guardchip         # how much is asked before acting, as a contribution
  - health            # a chip showing that the harness is alive
  - composer          # the box you type into
  - tree              # the plugins screen, including its own switches
  - sessionlist       # the list of conversations
  - speak             # turns a sentence into audio
  - listen            # turns recorded audio into text, with a resident worker
  - voice             # voice mode: the control, the ball, and the prompt line
  - settingsscreen    # the settings panel's shell
  - settingsgeneral
  - settingspermissions
  - settingsproviders
  - promptpersona     # who this is, read from ~/.lola/persona.md
  - promptpretool     # say what you are about to do, then do it
  - promptaftertool   # do not narrate what just happened
  - promptmode        # which mode is in force, said plainly
  - keep              # keeps one conversation's context across restarts
  - tui               # a second frontend, for the same harness
  - web               # the page
```

Each line has a one-sentence reason beside it, because a config where every entry
needs an explanation is one nobody will edit.

Add a line to mount a plugin. Delete a line to drop it. The config decides.

Nothing in the binary names a plugin. It asks the tree for a capability — the
thing that can drive a task, the thing that can build a provider — and uses
whatever it gets. So a plugin can be replaced, or a new one written, without
touching the program, and one plugin can find another without either knowing the
other's name. The one name that comes from code is a frontend, because which
interface to run is a person's decision rather than the program's.

A couple of the plugins are there to be found rather than used directly.
`sessions` owns the folder sessions live in and hands out the store; the loop and
both frontends ask the tree for it, which is how one plugin comes to be using
another. Unmount it and nothing is saved, which is what a config without it says.

A running harness can also be changed without touching the file: the page's
plugins screen mounts and unmounts a plugin while it runs. That affects the run
in front of you only — the config is still what starts next time.

## Voice

Voice is three plugins and a page that has stopped knowing what a microphone is.

`speak` is the mouth: POST a sentence to `/api/voice/speak` and get a WAV back. `listen`
is the ear: POST audio to `/api/voice/listen` and get text. `voice` is the mode: the
control, the ball, and the line the model is told while it is listening.

```bash
curl -s -X POST http://127.0.0.1:8765/api/voice/speak \
  -H 'Content-Type: application/json' \
  -d '{"text":"This is what the harness sounds like."}' --output speech.wav

curl -s -X POST http://127.0.0.1:8765/api/voice/listen \
  -H 'Content-Type: audio/wav' --data-binary @speech.wav
```

The ear keeps a resident worker: loading a recogniser costs a couple of seconds, so one
stays up and is replaced every forty sentences, because a process that runs for hours is
a process that grows. Both paths are settings — `LOLA_LISTEN_PYTHON` and
`LOLA_LISTEN_SCRIPT` — since not every machine can run a model.

Speech endpoint, model, voice and the colours of the ball live in `~/.lola/voice.json`,
edited in Settings → Voice and read fresh on every sentence.

**The ball belongs to the plugin.** Its markup, its styles and the code that animates it
arrive as a contribution, and the page runs what it is handed. That needed one new thing
in the page: a fragment or section may name a script, and the page loads it once. Markup
alone is inert, which is why a picture with behaviour was impossible before.

While voice is on, the prompt gains a part: expect recognition errors, say plainly what
you are about to do before anything destructive, answer in one to three sentences. Off,
and the prompt is byte-identical to text mode.

### Talking over it

Speaking belongs to the plugin: it splits the reply into sentences, queues them, plays
them one at a time and marks which one is playing. Where a sentence ends is asked of the
harness (`/api/voice/sentences`), so what is played and what is recorded cannot disagree.

When a message is sent, whatever is being spoken stops, the queue is emptied, and the
sentence it landed in is posted to `/api/voice/interrupt`. Sentences still being generated
are discarded by generation number, so nothing arrives late and gets said anyway. The
answer to what was said becomes the only thing left to play.

The interruption is then remembered: the last three live in the prompt, and stay there
whether or not the microphone is open when the next turn is written. An answer that stops
mid-thought stays explainable, which is the whole point of marking where it stopped. It
lives in the plugin's memory, so restarting the harness forgets it.

## Modes

A mode is what the harness *is*, rather than what it may do. It is defined like
everything else: a plugin registers a mode's definition at startup, so the
harness knows what modes exist before either is mounted, and the mode's
capability is the tools its own plugin puts in the tool registry while it is
mounted. Switching is mounting one and unmounting the other in a single step, so
the harness is never both and never neither.

Two ship:

| Mode | What it adds |
|---|---|
| `standard` | Nothing. The harness with the plugins you listed, and nothing else. |
| `creator` | `list_plugins` and `mount_plugin`, so the agent can see what else there is and mount it. |

The starting mode is a line in the config like any other plugin:

```yaml
plugins:
  - standard
  ...
```

The page switches modes from the chip above the composer, and the config still
decides where the next start begins. `creator` deliberately cannot unmount
itself: an agent should not be able to take apart the harness it is running in.

## Providers

Model calls go to one endpoint at a time. The list is a block in `lola.yaml`, and
an entry is a name, a url, and — if it needs one — where its key comes from:

```yaml
providers:
  - name: local
    url: http://127.0.0.1:11434/v1
  - name: cloud
    url: https://openrouter.ai/api/v1
    key: OPENROUTER_API_KEY
```

The `key` field is read two ways, and the shape decides which. A value that is a
valid environment variable name — letters, digits, underscores — is read from the
environment when a call is made, so no secret is in the file and the file can be
committed. Anything else is taken as the literal key, which means it belongs in
your own config in the harness home and never in a tracked one.

Only the *source* of a key is ever reported — the name of the variable, or
`config` — so a key cannot arrive in a page, a log or a summary by accident.

Providers can be added from Settings in the page, which asks for a name, a url,
and the name of the variable its key lives in rather than the key itself. Those
are saved to `~/.lola/providers.yaml` — the harness home, not the repo — so
nothing a button writes can end up in a commit.

## The workspace

The agent's file tools can only touch certain directories. What they can reach is
set in `lola.yaml`, overridable per run:

```yaml
workspace:
  - ~/.lola/workspace
  - ~/some-project
```

Or on the command line:

```sh
lola --workspace ~/lola-arcade --task "fix the bug in traffic"
```

Anything outside those roots is refused, including through a symlink. Leave it
out entirely and the default workspace (`~/.lola/workspace`) is used, so the agent
cannot touch anything else by accident.

**Note:** this bounds the file tools (`read_file`, `write_file`). It does not
bound `run_shell` — a shell command can reach wherever a shell can reach. That is
governed by the guard below.

## The guard

Before any tool call runs, the harness checks it. This is a check in code, not an
instruction to the model — the call is stopped before it happens, so it cannot be
reasoned around.

Two kinds of check:

- **Refused outright.** The harness's own private state: `sessions/` and
  `profiles/` in the home directory. Nothing writes these, ever, however it is
  asked.
- **Needs approval.** Editing the config or a plugin, and dangerous shell
  commands (`rm`, `sudo`, `dd`, and anything that redirects a file). In the page
  or the terminal a prompt appears and you answer yes or no. On a plain command
  line there is nobody to ask, so it refuses by default.

Tell the harness where your source lives so that editing it is gated too:

```sh
lola --source ~/lola-harness --task "..."
```

If you never set it, that particular rule simply isn't armed.

The policy itself can live in the config, so it is edited like the plugin list
rather than being hardcoded. Each list, when set, replaces the built-in default:

```yaml
guard:
  protected:          # never touched, whatever the answer
    - ~/.lola/sessions
    - ~/.lola/profiles
  gated:              # needs approval before a write
    - ~/.lola/lola.yaml
  dangerous:          # needs approval before it runs
    - rm
    - sudo
```

Your source tree stays gated even if you set your own `gated` list — editing your
own source is not something to lose the guard on by accident.

## Building on it

A plugin registers a factory in an `init()` and implements the contract: `Name()`
and `Setup()`, where `Setup` returns the teardown the tree calls when the plugin
unmounts.

```go
func init() {
    plugin.Register("mything", func(d plugin.Deps) (core.Plugin, error) {
        return &Plugin{}, nil
    })
}
```

What a plugin can plug into is the seams it is handed on `Deps`. A tool adds
itself to the tool registry. A plugin with something to show the interface adds a
pane. A mode contributes the tools its plugin puts in the registry. A plugin can
contribute commands, offer a frontend, or supply the model adapter. Adding a seam
to `Deps` is how a new kind of plugin gets what it needs, without changing the
registry.

So the steps are: create a package under `plugins/`, register a factory, implement
the contract, add the package to `catalog/all.go` so the compiler includes it, and
add its name to `lola.yaml` so it mounts.

See `plugins/greet/` for the smallest complete plugin, and `plugins/readfile/`
for a complete tool.

## Layout

```
core/              the seams — llm, tools, agent, frontend, the plugin contract —
                   and the machinery around them: the guard, the workspace, the
                   session store, the command registry, the mode and pane
                   registries, the provider list, and the config that builds the
                   tree (core/registry/config)
plugins/           one directory per plugin. This is where capabilities live.
catalog/           blank-imports every plugin so it registers. Not a plugin.
.github/workflows/ CI on every push and pull request; releases on a tag
main.go            boots the tree
```

## Where things live

```
~/.lola/
  bin/lola       the binary
  lola.yaml      the plugin config
  providers.yaml providers added from the page
  sessions/      saved sessions, one JSON file each
```

## Tests

```sh
go test ./...
```

CI runs the same thing — gofmt, vet, build, and the tests with the race detector —
on Linux, macOS and Windows for every pull request.

## Status

Working: the agent loop, the model seam, the tool registry, the config-driven
tree, sessions that save to disk and resume, the workspace bounding, and the guard
with its policy in the config. Tools, commands, panes, modes and providers are all
contributions a plugin makes.

Where model calls go is a plugin — `llmrouter` — rather than part of the harness,
so which endpoints exist and what shape each speaks is something you extend rather
than something you patch. The settings screen is four plugins, one per section, and
the page holds no settings markup at all.

The page is the main interface: sessions, a settings screen for the model, the
workspace and the guard, a plugins screen that mounts and unmounts while the
harness runs, a mode chip, provider switching, and approvals in the transcript. A
plugin can contribute a panel to it. The terminal frontend does the same job in a
terminal.

Voice is four plugins — the mouth, the ear, the mode and the settings section — with
speech in, speech out, and interrupting. All of it local: an Ollama speech endpoint and a
Parakeet worker that stays resident rather than loading a model per sentence.

Pushing a version tag builds binaries for macOS, Linux and Windows and attaches
them to a release.

Not yet: anything that writes a plugin for you, and a compacted conversation when
one gets long. There are no sub-agents and no MCP.

## Writing a plugin

[`docs/writing-a-plugin.md`](docs/writing-a-plugin.md) covers the two methods a
plugin has, the seams it can ask for, the two ways to build a settings section, and
the rules that came out of getting it wrong — taking back what you offered, doing
nothing when a seam is nil, and describing rather than drawing when the frontend
already knows how.

## Where the shape came from

The idea this is built on — that everything in the tree is a plugin, right down
to the agent loop, and that an interface is a frame with named places in it —
comes from [DeepSeek Harness](https://github.com/deepseek-ai/deepseek-harness), a
TypeScript harness built on Cordis. The interface's proportions are its
proportions as well: the width of the sidebar and where it clamps, the rail it
folds to below a certain size, the width of the middle column.

The code is ours. This is Go, written from scratch, and only the shape is shared:
the tree is loaded from a config file rather than patched while it runs, modes and
tools are mounted as plugins in exactly the way the agent loop is, and there is
rather less of everything.

Whoever worked that shape out first did a good job of it. Worth saying so out loud
rather than leaving it to be noticed.

## Licence

Apache 2.0. See `LICENSE` for the full text, and `NOTICE` for the attribution.

You may use, change and redistribute this — including commercially — as long as
the copyright notice and the `NOTICE` file stay with it.
