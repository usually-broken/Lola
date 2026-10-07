// Package plugin defines the runtime side of the plugin system: the factory
// registry that turns a plugin name into a mounted plugin.
//
// A plugin package registers a factory in its init():
//
//	func init() { plugin.Register("greet", func(d plugin.Deps) (core.Plugin, error) {
//		return &Plugin{}, nil
//	}) }
//
// The config loader then builds the tree by name, so no code decides what is
// mounted — the config file does.
package plugin

import (
	"fmt"
	"sort"
	"sync"

	"github.com/usually-broken/lola/core"
	"github.com/usually-broken/lola/core/commands"
	"github.com/usually-broken/lola/core/tools"
	"github.com/usually-broken/lola/core/workspace"
)

// Deps is what a factory is handed when it builds a plugin. It carries the
// seams a plugin might need to register against. Adding a seam here is how a
// new kind of plugin gets what it needs, without changing the registry.
type Deps struct {
	// Tools is the tool registry, for plugins that contribute tools.
	Tools *tools.Registry

	// Workspace is the roots a plugin's file tools may touch. Nil means no
	// bounding is configured.
	Workspace *workspace.Roots

	// Commands is the command registry, for plugins that contribute commands
	// the interface can offer.
	Commands *commands.Registry
}

// Factory builds one plugin from Deps.
type Factory func(Deps) (core.Plugin, error)

var (
	mu        sync.RWMutex
	factories = map[string]Factory{}
)

// Register adds a factory under a name. Called from a plugin package's init().
// It panics on a duplicate name, because two packages claiming the same plugin
// name is a programming error, not a runtime condition.
func Register(name string, f Factory) {
	mu.Lock()
	defer mu.Unlock()

	if name == "" {
		panic("plugin: Register called with an empty name")
	}
	if f == nil {
		panic("plugin: Register called with a nil factory for " + name)
	}
	if _, exists := factories[name]; exists {
		panic("plugin: duplicate registration for " + name)
	}
	factories[name] = f
}

// Build looks up a factory by name and builds the plugin.
func Build(name string, deps Deps) (core.Plugin, error) {
	mu.RLock()
	f, ok := factories[name]
	mu.RUnlock()

	if !ok {
		return nil, fmt.Errorf("plugin: unknown plugin %q (known: %v)", name, Names())
	}
	return f(deps)
}

// Names returns every registered plugin name, sorted.
func Names() []string {
	mu.RLock()
	defer mu.RUnlock()

	names := make([]string, 0, len(factories))
	for name := range factories {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}
