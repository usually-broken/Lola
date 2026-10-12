# Lola

An agent harness written in Go.

Everything the tree holds is a plugin: the model adapter, the tools, and the
agent loop itself are all mounted into one tree, and the tree is chosen by a
config file. You extend Lola by adding a plugin beside the others, and every
registration winds back when its plugin unloads.

What is not a plugin is the root: the factory registry that mounts plugins, and
the entry point that starts the binary. Something has to be the bottom, and this
is where the line is drawn: a small framework underneath, everything above it
pluggable.

## Where the shape came from

The idea this is built on — that everything in the tree is a plugin, right down
to the agent loop, and that an interface is a frame with named places in it —
comes from [DeepSeek Harness](https://github.com/deepseek-ai/deepseek-harness),
a TypeScript harness built on Cordis. The interface's proportions are its
proportions as well: the width of the sidebar and where it clamps, the rail it
folds to below a certain size, the width of the middle column.

The code is ours. This is Go, written from scratch, and only the shape is
shared: the tree is loaded from a config file rather than patched while it runs,
modes and tools are mounted as plugins in exactly the way the agent loop is, and
there is rather less of everything.

Whoever worked that shape out first did a good job of it. Worth saying so out
loud rather than leaving it to be noticed.

## What it is

Lola takes a task, sends it to a model, runs whatever tools the model asks for,
feeds the results back, and repeats until the model is done. That is the agent
loop. It is small on purpose — the point is what you mount into it.

Out of the box it ships with one model adapter (for any OpenAI-compatible
endpoint), three tools (`read_file`, `write_file`, `run_shell`), the agent loop,
a full-screen terminal interface (the `tui` plugin), and an example plugin.
Everything else is something you add.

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
  providers.yaml providers added from the interface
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

### The terminal interface

For a full-screen interface instead of command-line flags:

```sh
lola --frontend tui --model gpt-oss:20b-cloud
```

You get a header, a status bar showing the mounted plugins and the model, a
transcript you can scroll (arrows, Page Up/Down, or the mouse wheel), and a live
view of what the agent is doing. Tab moves focus between the input and the
transcript; Ctrl+C quits.

Inside it, a line starting with `/` is a command:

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

These are registered, not baked into the interface: a plugin can contribute its
own command and it shows up in `/help` and works, with nothing else changed to
make it appear.

### The browser interface

The same harness in a web page:

```sh
lola --frontend web --model gpt-oss:20b-cloud
```

Then open http://127.0.0.1:8765. Same agent, same tools, same sessions, same
guard, and it talks over Server-Sent Events, so a run's steps appear as they
happen rather than all at the end. It listens on loopback only, so it is for
this machine and not the network.

The page is a frame with three places in it: a sidebar holding the brand, the
sessions and Settings; the conversation in the middle with its own composer; and
a details column on the right. The sidebar folds to a narrow rail. The details
column stays closed unless there is something to put in it — a plugin can
contribute a panel, and it appears in the place it asked for.

Settings is a screen rather than a set of flags: the model is chosen from a
list, the workspace and the guard's lists are edited as rows you add to and
remove from, every plugin is listed with a switch, and the providers are listed
with the ones added from there. Switching a plugin takes it out of the running
harness. The config file is not rewritten, so it is back on the next start
unless you change the file too.

The model is also switchable from the composer, where you already are, and so is
the provider: the chip beside it names the endpoint in use, and switches between
the ones you have.

A line starting with `/` is a command, through the same registry the TUI uses —
`/help`, `/model`, `/workspace`, `/source`.

When the guard needs approval, the question appears in the transcript with a yes
and a no. Nothing answers and it refuses.

The theme is a single block of CSS variables at the top of
`plugins/web/index.html`. Change those and the whole interface follows.

### Flags

| Flag | What it does |
|---|---|
| `--task` | Run the agent loop on a task, to completion |
| `--then` | A follow-up task in the same conversation (repeatable) |
| `--prompt` | Ask the model one question, no tools |
| `--frontend` | Run a frontend plugin by name, e.g. `tui` or `web` (see `--plugins`) |
| `--addr` | Where a frontend that listens does so (default `127.0.0.1:8765`) |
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
  - standard
  - greet
  - openai
  - agent_loop
  - read_file
  - write_file
  - run_shell
  - tui
```

Add a line to mount a plugin. Delete a line to drop it. The config decides.

Nothing in the binary names a plugin. It asks the tree for a capability — the
thing that can drive a task, the thing that can build a provider — and uses
whatever it gets. So a plugin can be replaced, or a new one written, without
touching the program, and one plugin can find another without either knowing the
other's name. The one name that comes from code is a frontend, because choosing
which one to run is a person's decision rather than the program's.

A running harness can also be changed without touching the file: the browser
interface's plugins screen mounts and unmounts a plugin while it runs. That
affects the run in front of you only — the config is still what starts next
time.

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

The browser interface switches modes from the chip above the composer, and the
config still decides where the next start begins. `creator` deliberately cannot
unmount itself: an agent should not be able to take apart the harness it is
running in.

## Providers

Model calls go to one endpoint at a time. The list is a block in `lola.yaml`,
and an entry is a name, a url, and — if it needs one — where its key comes from:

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

In the browser interface the chip above the composer names the endpoint in use
and switches between the ones you have. Providers can be added from Settings,
which asks for a name, a url, and the name of the variable its key lives in
rather than the key itself. Those are saved to `~/.lola/providers.yaml` — the
harness home, not the repo — so nothing a button writes can end up in a commit.

## The workspace

The agent's file tools can only touch certain directories. What they can reach
is set in `lola.yaml`, overridable per run:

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
out entirely and the default workspace (`~/.lola/workspace`) is used, so the
agent cannot touch anything else by accident.

**Note:** this bounds the file tools (`read_file`, `write_file`). It does not
bound `run_shell` — a shell command can reach wherever a shell can reach. That
is governed by the guard below.

## The guard

Before any tool call runs, the harness checks it. This is a check in code, not
an instruction to the model — the call is stopped before it happens, so it
cannot be reasoned around.

Two kinds of check:

- **Refused outright.** The harness's own private state: `sessions/` and
  `profiles/` in the home directory. Nothing writes these, ever, however it is
  asked.
- **Needs approval.** Editing the config or a plugin, and dangerous shell
  commands (`rm`, `sudo`, `dd`, and anything that redirects a file). In the TUI
  a prompt appears and you answer with `y` or `n`. On the command line there is
  nobody to ask, so it refuses by default.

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

Your source tree stays gated even if you set your own `gated` list — editing
your own source is not something to lose the guard on by accident.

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
4. Add the package to `catalog/all.go` so the compiler includes it.
5. Add its name to `lola.yaml` so it mounts.

A tool plugin also implements `Description()`, `Schema()`, and `Run()` so the
model can call it. A plugin with something to show the interface can add a pane
to `deps.Panes` during `Setup`, and a panel appears in the place it named.

See `plugins/greet/` for the smallest complete plugin, and `plugins/readfile/`
for a complete tool.

## Tests

```sh
go test ./...
```

CI runs the same thing — gofmt, vet, build, and the tests with the race
detector — on Linux, macOS and Windows for every pull request.

## Status

The core works: the agent loop, the model seam, the tool registry, and the
config-driven tree. You can give it a task and watch it use tools to answer, a
conversation carries across tasks so the agent remembers what was said, sessions
save to disk so a conversation can be resumed later, there is a full-screen
terminal interface with its own session management, and the file tools are
bounded to a workspace you set.

There is also a browser interface: a frame with a sidebar, a conversation and a
details column, a settings screen for the model, the workspace, the guard and the
providers, and a plugins screen that mounts and unmounts while the harness runs.
A plugin can contribute a panel to it.

Modes are plugins too, so `standard` and `creator` are mounted the same way as
anything else — and the mode can be switched from the interface while it runs.
Where model calls go is a list rather than a single endpoint, switchable from the
composer, with providers addable from Settings and saved outside the repo.

The guard's policy is edited in `lola.yaml` alongside the plugin list, and the
interface's own commands are registered rather than hardcoded, so a plugin can
contribute one. Pushing a version tag builds binaries for macOS, Linux and
Windows and attaches them to a release.

## Licence

Apache 2.0. See `LICENSE` for the full text, and `NOTICE` for the attribution.

You may use, change and redistribute this — including commercially — as long as
the copyright notice and the `NOTICE` file stay with it.
