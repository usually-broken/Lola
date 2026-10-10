// Package config reads lola.yaml and builds the plugin tree it describes.
//
// This is the piece that removes the privileged core: main no longer names the
// plugins, the config file does. Adding a plugin is a line in the file.
package config

import (
	"fmt"
	"os"
	"strings"

	"github.com/usually-broken/lola/core"
	"github.com/usually-broken/lola/core/home"
	"github.com/usually-broken/lola/core/plugin"
)

// DefaultPath is the config file the harness looks for.
const DefaultPath = "lola.yaml"

// Config is the parsed contents of lola.yaml.
type Config struct {
	// Plugins is the list of plugin names to mount, in mount order.
	Plugins []string

	// Workspace is the list of directories an agent's file tools may touch.
	// Empty means no workspace is configured.
	Workspace []string

	// Guard is the guard policy, if the config supplies one.
	Guard GuardSpec

	// Providers is where model calls can go, as "name=url" items. The first is
	// the one the harness starts on.
	Providers []string
}

// GuardSpec is the guard policy a config can set. Each list, when non-empty,
// replaces the corresponding built-in default.
type GuardSpec struct {
	Protected []string
	Gated     []string
	Dangerous []string
}

// Load reads and parses the config at path.
func Load(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("config: read %s: %w", path, err)
	}
	return Parse(data)
}

// LoadResolved loads the config, searching sensible places when path is the
// default name and the file is not found where asked:
//
//  1. the path as given (so ./lola.yaml wins if you are in the repo)
//  2. the Lola home directory (default ~/.lola), so an installed lola finds
//     the config that lives with it
//
// An explicit path that does not exist is an error, not a search.
func LoadResolved(path string) (*Config, error) {
	if data, err := os.ReadFile(path); err == nil {
		return Parse(data)
	}

	if path == DefaultPath {
		if data, err := os.ReadFile(home.ConfigPath()); err == nil {
			return Parse(data)
		}
	}

	return nil, fmt.Errorf("config: read %s: no such file (looked in the current directory and in %s)", path, home.Dir())
}

// Parse reads a Config from raw YAML.
//
// The format is deliberately tiny — a `plugins:` list and an optional
// `workspace:` list — so the file stays obvious to edit and there is no hidden
// behaviour:
//
//	plugins:
//	  - greet
//	  - read_file
//
//	workspace:
//	  - ~/.lola/workspace
func Parse(data []byte) (*Config, error) {
	cfg := &Config{}
	section, sub := "", "" // the list block, and inside a guard block its sub-list

	for n, raw := range strings.Split(string(data), "\n") {
		line := strings.TrimRight(raw, " 	\r")
		line = stripInlineComment(line)
		trimmed := strings.TrimSpace(line)

		if trimmed == "" {
			continue
		}

		switch {
		case strings.HasPrefix(trimmed, "plugins:"):
			section, sub = "plugins", ""

		case strings.HasPrefix(trimmed, "workspace:"):
			section, sub = "workspace", ""

		case strings.HasPrefix(trimmed, "guard:"):
			section, sub = "guard", ""

		case strings.HasPrefix(trimmed, "providers:"):
			section, sub = "providers", ""

		case strings.HasPrefix(trimmed, "protected:"),
			strings.HasPrefix(trimmed, "gated:"),
			strings.HasPrefix(trimmed, "dangerous:"):
			if section != "guard" {
				return nil, fmt.Errorf("config: line %d: %q is only valid inside a guard: block", n+1, trimmed)
			}
			sub = strings.TrimSuffix(trimmed, ":")

		case strings.HasPrefix(trimmed, "- "):
			if section == "" || (section == "guard" && sub == "") {
				return nil, fmt.Errorf("config: line %d: list item outside a list block", n+1)
			}
			value := strings.TrimSpace(strings.TrimPrefix(trimmed, "- "))
			value = strings.Trim(value, `"'"`)
			if value == "" {
				return nil, fmt.Errorf("config: line %d: empty value", n+1)
			}
			switch {
			case section == "plugins":
				cfg.Plugins = append(cfg.Plugins, value)
			case section == "workspace":
				cfg.Workspace = append(cfg.Workspace, value)
			case section == "providers":
				cfg.Providers = append(cfg.Providers, value)
			case sub == "protected":
				cfg.Guard.Protected = append(cfg.Guard.Protected, value)
			case sub == "gated":
				cfg.Guard.Gated = append(cfg.Guard.Gated, value)
			case sub == "dangerous":
				cfg.Guard.Dangerous = append(cfg.Guard.Dangerous, value)
			}

		default:
			return nil, fmt.Errorf("config: line %d: unexpected %q", n+1, trimmed)
		}
	}

	return cfg, nil
}

// stripInlineComment removes a trailing "# comment" from a line, respecting
// quotes so a "#" inside quotes is kept.
func stripInlineComment(line string) string {
	inSingle, inDouble := false, false
	for i, r := range line {
		switch r {
		case '\'':
			if !inDouble {
				inSingle = !inSingle
			}
		case '"':
			if !inSingle {
				inDouble = !inDouble
			}
		case '#':
			if !inSingle && !inDouble {
				return line[:i]
			}
		}
	}
	return line
}

// Tree is a set of plugins mounted from a config, in order.
type Tree struct {
	mounted []mountedPlugin
}

type mountedPlugin struct {
	name     string
	plugin   core.Plugin
	teardown func() error
}

// Build mounts every plugin the config lists, in order, using the factories
// registered in the plugin package.
//
// Build is all-or-nothing: if any plugin is unknown or fails to set up, the
// plugins already mounted are unmounted and the error is returned.
func (c *Config) Build(deps plugin.Deps) (*Tree, error) {
	tree := &Tree{}
	for _, name := range c.Plugins {
		p, err := plugin.Build(name, deps)
		if err != nil {
			_ = tree.Unmount()
			return nil, err
		}

		teardown, err := p.Setup()
		if err != nil {
			_ = tree.Unmount()
			return nil, fmt.Errorf("config: setup %s: %w", name, err)
		}

		tree.mounted = append(tree.mounted, mountedPlugin{name: name, plugin: p, teardown: teardown})
	}
	return tree, nil
}

// Unmount unmounts every plugin in reverse mount order, attempting all of them
// even if one teardown fails.
func (t *Tree) Unmount() error {
	var firstErr error
	for i := len(t.mounted) - 1; i >= 0; i-- {
		if td := t.mounted[i].teardown; td != nil {
			if err := td(); err != nil && firstErr == nil {
				firstErr = err
			}
		}
	}
	t.mounted = nil
	return firstErr
}

// Names returns the mounted plugin names in mount order.
func (t *Tree) Names() []string {
	names := make([]string, len(t.mounted))
	for i, m := range t.mounted {
		names[i] = m.name
	}
	return names
}

// MountOne adds a single plugin to a running tree, built by name.
//
// It deliberately does not behave like Build. Build is all-or-nothing because
// it runs at startup, where a half-built tree is no use. This runs while the
// harness is up, so an unknown name, or one already mounted, must leave the
// tree exactly as it was rather than tearing down what is working.
func (t *Tree) MountOne(deps plugin.Deps, name string) error {
	for _, m := range t.mounted {
		if m.name == name {
			return fmt.Errorf("config: %s is already mounted", name)
		}
	}

	p, err := plugin.Build(name, deps)
	if err != nil {
		return err
	}

	teardown, err := p.Setup()
	if err != nil {
		return fmt.Errorf("config: setup %s: %w", name, err)
	}

	t.mounted = append(t.mounted, mountedPlugin{name: name, plugin: p, teardown: teardown})
	return nil
}

// UnmountOne removes a single plugin by name and leaves the rest mounted.
func (t *Tree) UnmountOne(name string) error {
	for i, m := range t.mounted {
		if m.name != name {
			continue
		}

		var err error
		if m.teardown != nil {
			err = m.teardown()
		}
		t.mounted = append(t.mounted[:i], t.mounted[i+1:]...)
		return err
	}
	return fmt.Errorf("config: %s is not mounted", name)
}

// Get returns the mounted plugin built under the given name, so a caller can
// reach a capability a plugin contributed. Returns false if it is not mounted.
func (t *Tree) Get(name string) (core.Plugin, bool) {
	for _, m := range t.mounted {
		if m.name == name {
			return m.plugin, true
		}
	}
	return nil, false
}
