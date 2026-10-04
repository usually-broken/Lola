# Lola

An agent harness written in Go.

Everything is a plugin: the model adapter, the tool registry, the session log, and the agent loop itself are all plugins mounted into one tree. There is no privileged core — you extend Lola by adding a plugin beside the others, and every registration winds back when its plugin unloads.

## Why

The idea is simple: if every part of the harness is a plugin, then nothing has to be designed upfront. The core is small and boring. Personality, tools, memory, and behaviours are all added later as plugins, without ever editing the core.

## Layout

```
core/          the seams — llm, tools, session log, agent loop
plugins/       one directory per plugin, each with a manifest and one Go file
registry/      the loader: mounts plugins, unmounts them in reverse
main.go        boots the tree
```

## Adding a plugin

1. Copy any folder in `plugins/` to a new name.
2. Edit its manifest.
3. Implement two methods: `Name()` and `Setup()`. `Setup` returns the plugin's
   teardown, which the registry calls when the plugin leaves the tree.

That's the whole process. If you can do those three steps, you can extend the harness.

`plugins/greet/` is a complete, working example — read that folder first.

## Status

Early. This repository currently holds the project structure and this document.
