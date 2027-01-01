# MCP servers

The Model Context Protocol is a way for a program to offer tools over a pipe. A
server is started as a child process, speaks JSON-RPC on its stdin and stdout,
one message per line, and answers three questions: say hello, list your tools,
run one.

The harness has a plugin (`mcp`) that mounts these as ordinary tools, so the
tools that already exist out there — a screen driver, a browser, a database —
come in without writing a plugin for each.

## Adding one

```yaml
plugins-settings:
  mcp:
    servers: '{"cua": {"command": "/path/to/cua-driver", "args": ["mcp"]}}'
```

The value is one JSON line (see `config.md` for why): a map of name to
`{command, args, env}`. `env` is optional and is passed to the process.

Tools arrive named `<server>_<tool>`, so two servers offering the same name
cannot collide.

## What the client does

`initialize` with a protocol version and a client name, then a
`notifications/initialized` with no id. `tools/list` to see what is on offer,
`tools/call` to run one with `{name, arguments}`, and the reply's `content` is a
list of blocks whose text is what the model reads.

Three things worth knowing before writing anything against it:

- **Replies can arrive out of order.** Requests run concurrently on the other
  side, so the id is the only thing that pairs answer to question. Never assume
  the order.
- **Two kinds of error, deliberately.** A tool that failed returns a normal
  result with `isError: true` and text the model can read and retry from. A bad
  method returns a JSON-RPC error object, which is the client's problem. The
  first goes to the model, the second to us.
- **Bad JSON gets no reply at all** — silence until the deadline. So there is
  always a deadline.

## What it does not do

stdio only. The HTTP transport and OAuth are not implemented, so a server that
is hosted at a URL, or behind a login, cannot be mounted yet.
