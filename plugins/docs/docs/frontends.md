# Frontends

A frontend is a plugin that drives the harness. It is not a screen necessarily:
the web page is one, the terminal interface is one, and something that answers an
iMessage or takes an HTTP request is one too.

The seam is two methods. `Frontend()` returns the thing that runs, and that thing
has `Run(ctx, rt)`, which blocks until the context is cancelled.

```go
func (p *Plugin) Frontend() frontend.Frontend { return p }
func (p *Plugin) Run(ctx context.Context, rt frontend.Runtime) error { ... }
```

`rt` is what the frontend is handed: the agent, the provider, the tool registry,
the sessions store, the settings, the guard. It is the same runtime whichever
frontend is running, so nothing has to be assembled per interface.

Only one frontend runs per process — the one named by `--frontend`. Two at once
is two processes, each with its own copy of the conversation in memory, and each
opening the session from disk when it first needs it.

## Asking a person

The guard stops and asks before a gated tool runs. If the frontend can put that
question to a person, it offers `Approver()` and main hands it to the guard:

```go
func (p *Plugin) Approver() guard.Approver { return p.ask }
```

That method is the difference between a frontend that can be told yes and one
that can only be refused. A frontend with no approver leaves the guard's
refuse-all default in place, which is the safe direction.

Two shapes exist:

- **Wait for the answer.** The page does this, and so does iMessage: the question
  is put, and the run blocks until it is answered. iMessage can do it because it
  can push a message out mid-run.
- **Refuse, and be asked again.** The gateway does this, because an HTTP request
  either returns with words or hangs — a question held inside it is invisible to
  whoever is typing.

The first is the better experience and the second is what is available when the
only channel is the request itself.

## Two processes, one conversation

Every frontend keeps the conversation in memory as well as on disk. Two
frontends running at once will drift apart unless the one answering re-reads the
session first — which is what the iMessage frontend does before each message.
Without that, it answers from whatever it saw when it started, and everything
said elsewhere is invisible to it.
