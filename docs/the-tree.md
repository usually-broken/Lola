# The tree

Everything the harness is made of is a plugin, and they are held together in one
list. The list is called the tree.

Nothing in there is special. The agent loop is a plugin. The page is a plugin.
The thing that talks to the model is a plugin. Mounting one hands it a copy of
the seams it needs and puts it in the list, and unmounting takes it out again.

## Mounting

A plugin is mounted by being named in `plugins:` in `lola.yaml`, in the order the
harness should build them:

```yaml
plugins:
  - standard
  - greet
  - sessions
  - agent_loop
  - web
```

The order matters once. Seams are handed out as the tree is built, so a plugin
that needs something another one provides has to come after it: `agent_loop`
needs the tools registry and the session store, so the plugins that offer those
come earlier.

A plugin is mounted once. Two with the same name is a mistake, not a merge —
the second one replacing the first would mean the config says two things and
only one of them happens.

## What a plugin contributes

Once mounted, a plugin is given the seams in `plugin.Deps` and can offer
whatever it is for. What it offers is taken back out when it is unmounted, so a
plugin that is gone cannot outlive its own contributions.

| It offers | Through | What it becomes |
|---|---|---|
| a tool | `Deps.Tools` | something the model can call, and the guard gates |
| a prompt part | `Deps.Prompt` | lines in the instruction, re-read each run if live |
| a slash command | `Deps.Commands` | something the person types that is not sent to the model |
| a panel | `Deps.Panes` | a section of the interface, in a named slot |
| a chip or a control | `Deps.Contributions` | a small thing placed where the frontend says |
| an HTTP path | `Deps.Routes` | an address something outside can ask |
| a session | `Deps.Sessions` | a saved conversation |
| a frontend | `Frontend()` | something that drives the harness |

## Seams can be nil

Any field of `Deps` can be nil, and nil means nothing is offering that thing. A
plugin should do nothing rather than panic — a plugin mounted into a tree with
no frontend is not broken, there is simply nothing to draw it.

That is the rule that has bitten most often: a page which assumes the composer
exists stops working the moment the composer is unmounted.

## The tree as a plugin

The tree can be inspected and rearranged from inside, through `Deps.Plugins`.
That is how the Plugins screen exists: it is a plugin, asking the tree what is
mounted and switching things on or off.

Switching something off here does not write to the config. It stops for this
run, and it comes back on the next start. A harness that silently rewrote your
config because you pressed a switch would be worse than one that needs a restart.
