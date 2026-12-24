// Package config reads lola.yaml and builds the plugin tree it describes.
//
// This is the piece that removes the privileged core: main no longer names the
// plugins, the config file does. Adding a plugin is a line in the file.
package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/usually-broken/lola/core"
	"github.com/usually-broken/lola/core/external"
	"github.com/usually-broken/lola/core/home"
	"github.com/usually-broken/lola/core/plugin"
)

// DefaultPath is the config file the harness looks for.
// DefaultPath names the config a person owns. It is a sentinel rather than a real
// file name: LoadResolved turns it into the one in the home folder, so the file in
// force no longer depends on the directory the command happened to run in.
//
// It used to be a plain "lola.yaml", read relative to the working directory, which
// meant starting the harness from the source folder used the repo's copy and
// starting it anywhere else used the person's. Two files, two answers.
const DefaultPath = "lola.yaml"

// Config is the parsed contents of lola.yaml.
type Config struct {
	// Plugins is the list of plugin names to mount, in mount order.
	Plugins []string

	// External is the plugins that are not compiled in: programs the harness
	// starts and talks to over a pipe. They are listed separately from Plugins
	// because a name is not enough — the file has to say what to run.
	External []ExternalSpec

	// Workspace is the list of directories an agent's file tools may touch.
	// Empty means no workspace is configured.
	Workspace []string

	// Guard is the guard policy, if the config supplies one.
	Guard GuardSpec

	// Providers is where model calls can go, in the order listed. The first is
	// the one the harness starts on.
	Providers []ProviderSpec

	// PluginSettings is every plugin's own settings, keyed by plugin name. One
	// section in one file, so "where is that set?" has a single answer and no
	// plugin keeps a private file beside it.
	PluginSettings map[string]map[string]any

	// path is where this config was read from. Kept so a change made in the
	// interface can be written back to the file it came from, rather than to a
	// guess at where that file probably is.
	path string
}

// SettingsFor returns one plugin's settings, or nil when it has none.
func (c Config) SettingsFor(name string) map[string]any {
	return c.PluginSettings[name]
}

// ProviderSpec is one entry in the providers list: an endpoint, a name for it,
// and where its key comes from if it needs one at all.
type ProviderSpec struct {
	// Name is what a person sees: "local", "openrouter".
	Name string

	// URL is the endpoint root, without /chat/completions.
	URL string

	// Kind is the wire format this endpoint speaks. Empty means "openai", which
	// is what a config written before there was a choice means.
	Kind string

	// Key is either the name of an environment variable to read the key from,
	// or the key itself. The variable name is the better habit: then there is
	// nothing secret in this file, and nothing secret can end up in a commit.
	Key string
}

// ExternalSpec is one plugin that is not compiled into the harness: a program
// the harness starts and talks to over a pipe.
//
// It is written in the config as:
//
//	external:
//	  - name: echoer
//	    command: /Users/me/plugins/echoer
//	    args: --config something
//
// The name is what appears in logs and in the tree. The command is the program
// to run, and args is anything it needs to be told.
type ExternalSpec struct {
	// Name identifies the plugin. Two entries may not share one.
	Name string

	// Command is the program to run. A bare name is looked up on PATH, which is
	// what "python3" means; an absolute path is used as given.
	Command string

	// Args are the arguments the program is started with.
	Args []string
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
	cfg, err := Parse(data)
	if err != nil {
		return nil, err
	}
	cfg.path = path
	return cfg, nil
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
	// The default is the person's own config, always, whatever folder the command
	// was run in. An explicitly named path still wins, so a test or a second
	// profile can point somewhere else on purpose.
	if path == DefaultPath {
		path = home.ConfigPath()
	}

	// The file it actually read is recorded, not the one it was asked for, so a
	// plugin that saves writes back to where the settings came from.
	if data, err := os.ReadFile(path); err == nil {
		cfg, err := Parse(data)
		if err != nil {
			return nil, err
		}
		cfg.path = path
		return cfg, nil
	}

	return nil, fmt.Errorf("config: read %s: no such file", path)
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

	// The provider entry being read, and the indentation of the line that opened
	// it. A field line indented further than its "- " belongs to that entry.
	open, openIndent := -1, 0

	for n, raw := range strings.Split(string(data), "\n") {
		line := strings.TrimRight(raw, " 	\r")
		line = stripInlineComment(line)
		trimmed := strings.TrimSpace(line)

		if trimmed == "" {
			continue
		}

		indent := len(line) - len(strings.TrimLeft(line, " 	"))

		switch {
		case strings.HasPrefix(trimmed, "plugins:"):
			section, sub, open = "plugins", "", -1

		case strings.HasPrefix(trimmed, "workspace:"):
			section, sub, open = "workspace", "", -1

		case strings.HasPrefix(trimmed, "guard:"):
			section, sub, open = "guard", "", -1

		case strings.HasPrefix(trimmed, "providers:"):
			section, sub, open = "providers", "", -1

		case strings.HasPrefix(trimmed, "external:"):
			section, sub, open = "external", "", -1

		case strings.HasPrefix(trimmed, "plugins-settings:"):
			section, sub, open = "plugins-settings", "", -1
			if cfg.PluginSettings == nil {
				cfg.PluginSettings = map[string]map[string]any{}
			}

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

			if section == "providers" {
				// An entry can be written out in full, one field per line:
				//
				//	providers:
				//	  - name: openrouter
				//	    url: https://openrouter.ai/api/v1
				//	    key: OPENROUTER_API_KEY
				//
				// or as a shorthand, which is handy for a one-off:
				//
				//	providers:
				//	  - local=http://127.0.0.1:11434/v1
				if field, rest, ok := splitField(value); ok {
					cfg.Providers = append(cfg.Providers, ProviderSpec{})
					open, openIndent = len(cfg.Providers)-1, indent
					if err := setProviderField(&cfg.Providers[open], field, rest, n+1); err != nil {
						return nil, err
					}
					continue
				}

				entry, err := parseShorthand(value)
				if err != nil {
					return nil, fmt.Errorf("config: line %d: %w", n+1, err)
				}
				cfg.Providers = append(cfg.Providers, entry)
				open = -1
				continue
			}

			if section == "external" {
				// An external plugin is written one field per line:
				//
				//	external:
				//	  - name: echoer
				//	    command: /path/to/echoer
				//	    args: --port 0
				//
				// A name is not enough to start a program, so unlike plugins
				// there is no shorthand and nowhere to hide a mistake.
				if field, rest, ok := splitField(value); ok {
					cfg.External = append(cfg.External, ExternalSpec{})
					open, openIndent = len(cfg.External)-1, indent
					if err := setExternalField(&cfg.External[open], field, rest, n+1); err != nil {
						return nil, err
					}
					continue
				}
				return nil, fmt.Errorf("config: line %d: an external plugin needs a name and a command", n+1)
			}

			open = -1

			switch {
			case section == "plugins":
				cfg.Plugins = append(cfg.Plugins, value)
			case section == "workspace":
				cfg.Workspace = append(cfg.Workspace, value)
			case sub == "protected":
				cfg.Guard.Protected = append(cfg.Guard.Protected, value)
			case sub == "gated":
				cfg.Guard.Gated = append(cfg.Guard.Gated, value)
			case sub == "dangerous":
				cfg.Guard.Dangerous = append(cfg.Guard.Dangerous, value)
			}

		case section == "plugins-settings":
			// Three levels: the plugin, then its keys.
			field, rest, ok := splitField(trimmed)
			if !ok {
				return nil, fmt.Errorf("config: line %d: unexpected %q under plugins-settings", n+1, trimmed)
			}
			// A plugin block opens with a bare `name:` on its own; a key with an
			// empty value is `key: ""`, which trims to nothing and used to be
			// mistaken for a plugin name — silently ending the block it was in
			// and dropping every setting below it.
			if rest == "" && !strings.Contains(trimmed, ": ") && !strings.HasSuffix(trimmed, ":\"\"") && !strings.HasSuffix(trimmed, ":''") {
				sub = field
				if cfg.PluginSettings[sub] == nil {
					cfg.PluginSettings[sub] = map[string]any{}
				}
				continue
			}
			if sub == "" {
				return nil, fmt.Errorf("config: line %d: %q is not inside a plugin block", n+1, trimmed)
			}
			cfg.PluginSettings[sub][field] = typedValue(rest)

		case open >= 0 && indent > openIndent:
			// A field of the entry above it — a provider, or an external
			// plugin. Which one is decided by where `open` was set.
			field, rest, ok := splitField(trimmed)
			if !ok {
				return nil, fmt.Errorf("config: line %d: unexpected %q", n+1, trimmed)
			}
			if section == "external" {
				if err := setExternalField(&cfg.External[open], field, rest, n+1); err != nil {
					return nil, err
				}
				continue
			}
			if err := setProviderField(&cfg.Providers[open], field, rest, n+1); err != nil {
				return nil, err
			}

		default:
			return nil, fmt.Errorf("config: line %d: unexpected %q", n+1, trimmed)
		}
	}

	// Check the providers once everything is read, so the error can name one.
	for i, p := range cfg.Providers {
		if p.Name == "" {
			return nil, fmt.Errorf("config: provider at position %d has no name", i+1)
		}
		if p.URL == "" {
			return nil, fmt.Errorf("config: provider %q has no url", p.Name)
		}
	}

	// Same for external plugins: a name to call it, and a program to run.
	seenExternal := make(map[string]bool, len(cfg.External))
	for i, e := range cfg.External {
		if e.Name == "" {
			return nil, fmt.Errorf("config: external plugin at position %d has no name", i+1)
		}
		if e.Command == "" {
			return nil, fmt.Errorf("config: external plugin %q has no command", e.Name)
		}
		if seenExternal[e.Name] {
			return nil, fmt.Errorf("config: two external plugins are called %q", e.Name)
		}
		seenExternal[e.Name] = true
	}

	return cfg, nil
}

// splitField reads "field: value". Only a plain field name counts, so a URL is
// never mistaken for one: "name: local" is a field, "local=http://…" is not.
// typedValue reads a setting as the thing it looks like. A threshold is a
// number and a toggle is a boolean; handing plugins their settings as strings
// would make every one of them parse its own numbers, differently.
func typedValue(raw string) any {
	text := strings.Trim(raw, `"'`)
	if n, err := strconv.Atoi(text); err == nil {
		return n
	}
	if b, err := strconv.ParseBool(text); err == nil {
		return b
	}
	return text
}

func splitField(line string) (field, value string, ok bool) {
	field, value, found := strings.Cut(line, ":")
	if !found {
		return "", "", false
	}

	field = strings.ToLower(strings.TrimSpace(field))
	value = strings.Trim(strings.TrimSpace(value), `"'"`)

	if field == "" {
		return "", "", false
	}
	for _, r := range field {
		switch {
		case r >= 'a' && r <= 'z', r == '_':
		default:
			return "", "", false
		}
	}
	return field, value, true
}

// setProviderField fills one field of a provider entry being read.
func setProviderField(p *ProviderSpec, field, value string, line int) error {
	switch field {
	case "name":
		p.Name = value
	case "url":
		p.URL = value
	case "key":
		p.Key = value
	default:
		return fmt.Errorf("config: line %d: %q is not a provider field (name, url, key)", line, field)
	}
	return nil
}

// setExternalField sets one field of an external plugin entry.
//
// Args is a list, written either inline as `args: --port 0` or not at all. It
// splits on spaces, which is enough for the arguments a plugin program is
// started with and keeps the tiny format tiny.
func setExternalField(e *ExternalSpec, field, value string, line int) error {
	switch field {
	case "name":
		e.Name = value
	case "command":
		e.Command = value
	case "args":
		e.Args = strings.Fields(value)
	default:
		return fmt.Errorf("config: line %d: %q is not an external plugin field (name, command, args)", line, field)
	}
	return nil
}

// parseShorthand reads "name=url". The key, if the endpoint needs one, is looked
// for in an environment variable named after the provider — NAME_API_KEY — so
// the shorthand never carries a secret either.
func parseShorthand(spec string) (ProviderSpec, error) {
	name, url, found := strings.Cut(spec, "=")
	name, url = strings.TrimSpace(name), strings.TrimSpace(url)

	if !found || name == "" || url == "" {
		return ProviderSpec{}, fmt.Errorf("%q is not name=url, or name: over a url: line", spec)
	}
	return ProviderSpec{Name: name, URL: url, Key: keyEnvFor(name)}, nil
}

// keyEnvFor is the environment variable a provider's key is looked for in: the
// name, upper-cased, with anything that is not a letter or a digit turned into
// an underscore, and _API_KEY on the end.
func keyEnvFor(name string) string {
	var b strings.Builder
	for _, r := range strings.ToUpper(name) {
		switch {
		case r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
			b.WriteRune(r)
		default:
			b.WriteRune('_')
		}
	}
	return b.String() + "_API_KEY"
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

	// settings is what plugins-settings said, kept so a plugin mounted later
	// gets its section too. Without it, mounting one at runtime was the only
	// way to get a plugin with no settings at all.
	settings map[string]map[string]any

	// path is the file the settings came from, so a mount at runtime can tell a
	// plugin where to write a change back to.
	path string

	// externalPlans is every external plugin the config named, kept so one can
	// be mounted again after being taken out. Without it, unmounting an
	// external plugin was a one-way door: the config knew how to start it, and
	// the running tree had forgotten.
	externalPlans []ExternalSpec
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
	tree := &Tree{settings: c.PluginSettings, path: c.path, externalPlans: c.External}
	for _, name := range c.Plugins {
		// Each plugin is handed its own section and nothing else: a plugin that
		// could read another's settings would start depending on them.
		deps.Config = c.PluginSettings[name]
		deps.ConfigPath = c.path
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

	// Then the ones that are not compiled in: start each program and mount
	// whatever it says it offers. These come after the compiled ones because a
	// compiled plugin may be what an external one's tools register against.
	for _, spec := range c.External {
		p, err := external.Start(spec.Name, spec.Command, spec.Args...)
		if err != nil {
			_ = tree.Unmount()
			return nil, err
		}

		ext := external.New(p, deps.Tools, deps.Prompt, deps.Panes, deps.Contributions)
		teardown, err := ext.Setup()
		if err != nil {
			_ = tree.Unmount()
			return nil, fmt.Errorf("config: setup external %s: %w", spec.Name, err)
		}

		tree.mounted = append(tree.mounted, mountedPlugin{name: ext.Name(), plugin: ext, teardown: teardown})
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

// ExternalNames lists the external plugins the config named, so an interface
// can offer to mount one that is not currently in the tree. Without this,
// unmounting an external plugin left it with no way back.
func (t *Tree) ExternalNames() []string {
	names := make([]string, len(t.externalPlans))
	for i, spec := range t.externalPlans {
		names[i] = spec.Name
	}
	return names
}

// AddExternal records a new external plugin in the running tree, so it can be
// mounted now rather than after a restart.
//
// It refuses a name that is already known: a second entry with one name would
// leave the tree unable to tell which program to start.
func (t *Tree) AddExternal(name, command string, args []string) error {
	name = strings.TrimSpace(name)
	command = strings.TrimSpace(command)
	if name == "" || command == "" {
		return fmt.Errorf("config: an external plugin needs a name and a command")
	}
	for _, spec := range t.externalPlans {
		if spec.Name == name {
			return fmt.Errorf("config: %q is already a known external plugin", name)
		}
	}
	t.externalPlans = append(t.externalPlans, ExternalSpec{Name: name, Command: command, Args: args})
	return nil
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

	deps.Config = t.settings[name]
	deps.ConfigPath = t.path

	// An external plugin is not in the compiled registry, so it is started from
	// the plan the config left behind rather than built by name.
	for _, spec := range t.externalPlans {
		if spec.Name != name {
			continue
		}
		proc, err := external.Start(spec.Name, spec.Command, spec.Args...)
		if err != nil {
			return err
		}
		ext := external.New(proc, deps.Tools, deps.Prompt, deps.Panes, deps.Contributions)
		teardown, err := ext.Setup()
		if err != nil {
			return fmt.Errorf("config: setup external %s: %w", name, err)
		}
		t.mounted = append(t.mounted, mountedPlugin{name: name, plugin: ext, teardown: teardown})
		return nil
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

// WebAddr is the address the interface should listen on, or empty for the
// built-in default. It is read from the web plugin's own settings, because the
// web plugin is the thing that listens: the port is its business, and every
// plugin's settings live in the same place.
func (c *Config) WebAddr() string {
	if c == nil {
		return ""
	}
	if addr, ok := c.PluginSettings["web"]["addr"].(string); ok {
		return addr
	}
	return ""
}
