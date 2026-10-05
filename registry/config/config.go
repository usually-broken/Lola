// Package config reads lola.yaml and builds the plugin tree it describes.
//
// This is the piece that removes the privileged core: main no longer names the
// plugins, the config file does. Adding a plugin is a line in the file.
package config

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/usually-broken/lola/core"
	"github.com/usually-broken/lola/core/plugin"
)

// DefaultPath is the config file the harness looks for.
const DefaultPath = "lola.yaml"

// Config is the parsed contents of lola.yaml.
type Config struct {
	// Plugins is the list of plugin names to mount, in mount order.
	Plugins []string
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
// default name and the current directory has no such file:
//
//  1. the path as given (so ./lola.yaml wins if you are in the repo)
//  2. next to the running binary (so an installed `lola` finds its config)
//
// An explicit path that does not exist is an error, not a search.
func LoadResolved(path string) (*Config, error) {
	if data, err := os.ReadFile(path); err == nil {
		return Parse(data)
	}

	if path == DefaultPath {
		if exe, err := os.Executable(); err == nil {
			beside := filepath.Join(filepath.Dir(exe), DefaultPath)
			if data, err := os.ReadFile(beside); err == nil {
				return Parse(data)
			}
		}
	}

	return nil, fmt.Errorf("config: read %s: no such file (looked in the current directory and beside the binary)", path)
}

// Parse reads a Config from raw YAML.
//
// The format is deliberately tiny — a single `plugins:` list — so the file
// stays obvious to edit and there is no hidden behaviour:
//
//	plugins:
//	  - greet
//	  - read_file
func Parse(data []byte) (*Config, error) {
	cfg := &Config{}
	inPlugins := false

	for n, raw := range strings.Split(string(data), "\n") {
		line := strings.TrimRight(raw, " 	\r")
		line = stripInlineComment(line)
		trimmed := strings.TrimSpace(line)

		if trimmed == "" {
			continue
		}

		switch {
		case strings.HasPrefix(trimmed, "plugins:"):
			inPlugins = true

		case strings.HasPrefix(trimmed, "- "):
			if !inPlugins {
				return nil, fmt.Errorf("config: line %d: list item outside a plugins: block", n+1)
			}
			name := strings.TrimSpace(strings.TrimPrefix(trimmed, "- "))
			name = strings.Trim(name, `"'`)
			if name == "" {
				return nil, fmt.Errorf("config: line %d: empty plugin name", n+1)
			}
			cfg.Plugins = append(cfg.Plugins, name)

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
