// Package mcp mounts Model Context Protocol servers as tools.
//
// A server is a program that speaks JSON-RPC over its own stdin and stdout,
// which is the same conversation the external-plugin seam has, so the harness
// already knows how to have it. What this adds is the one thing those servers
// have that a plugin does not: a published tool list to ask for.
//
// The point: the tools that exist out there — a browser, a screen driver, a
// database — come in without writing a plugin for each.
package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"sync"

	"github.com/usually-broken/lola/core"
	"github.com/usually-broken/lola/core/plugin"
	"github.com/usually-broken/lola/core/routes"
	"github.com/usually-broken/lola/core/tools"
)

func init() {
	plugin.Register("mcp", func(d plugin.Deps) (core.Plugin, error) {
		return &Plugin{
			tools:    d.Tools,
			config:   d.Config,
			panes:    d.Panes,
			routes:   d.Routes,
			stopped:  map[string]bool{},
			removers: map[string][]func() error{},
		}, nil
	})
}

// Plugin starts the configured servers and registers what they offer.
type Plugin struct {
	tools  *tools.Registry
	config map[string]any
	panes  plugin.Panes
	routes *routes.Registry

	running []*Server

	// mu guards running, stopped and removers: the pane flips a server while a
	// run may be reading the tool list.
	mu sync.Mutex

	// stopped remembers servers switched off from the pane, so the list can
	// show them without starting them again.
	stopped map[string]bool

	// removers holds each server's Register teardowns: the only way to take a
	// tool back out of the registry.
	removers map[string][]func() error
}

// Name identifies this plugin.
func (p *Plugin) Name() string { return "mcp" }

// About says what this is.
func (p *Plugin) About() plugin.About {
	return plugin.About{
		Kind: "tool",
		What: "Mounts Model Context Protocol servers as tools, so the ones that already exist come in without a plugin each.",
	}
}

// Setup starts every configured server and registers its tools.
//
// One server failing does not stop the others: a broken entry in a config is a
// missing tool, not a dead tree. What went wrong is printed rather than
// swallowed.
func (p *Plugin) Setup() (func() error, error) {
	// The pane first, so a server that fails to start can still be seen and
	// switched.
	if p.panes != nil {
		p.panes.Add(plugin.Pane{
			Slot:  paneSlot,
			Title: paneTitle,
			Order: paneOrder,
			Body:  paneBody(),
		})
	}
	if p.routes != nil {
		if err := p.routes.Handle(panePath, http.HandlerFunc(p.servePane)); err != nil {
			return nil, err
		}
		if err := p.routes.Handle(scriptPath, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/javascript")
			_, _ = w.Write([]byte(paneScript()))
		}); err != nil {
			return nil, err
		}
	}

	var teardowns []func() error

	for name, raw := range p.servers() {
		command, args, env := parse(raw)
		if command == "" {
			fmt.Printf("mcp: %s has no command — skipped\n", name)
			continue
		}

		server, err := Start(context.Background(), name, command, args, env)
		if err != nil {
			fmt.Printf("mcp: %s — %v\n", name, err)
			continue
		}
		p.running = append(p.running, server)

		for _, spec := range server.Tools() {
			t := &Tool{server: server, spec: spec, name: name + "_" + spec.Name}
			if p.tools == nil {
				continue
			}
			remove, err := p.tools.Register(t)
			if err != nil {
				fmt.Printf("mcp: %s_%s not registered — %v\n", name, spec.Name, err)
				continue
			}
			teardowns = append(teardowns, remove)
		}
		fmt.Printf("mcp: %s — %d tool(s)\n", name, len(server.Tools()))
	}

	return func() error {
		for _, t := range teardowns {
			_ = t()
		}
		for _, s := range p.running {
			_ = s.Close()
		}
		p.running = nil
		// The pane and its routes come back out with the plugin, or an unmounted
		// MCP would leave a settings section that answers nobody.
		if p.panes != nil {
			p.panes.Remove(paneTitle)
		}
		if p.routes != nil {
			p.routes.Remove(panePath)
			p.routes.Remove(scriptPath)
		}
		return nil
	}, nil
}

// servers reads the configured servers.
//
// The config's plugin sections are flat — a string, a number or a true/false —
// so a list of servers cannot be written as YAML nesting. It is written as one
// JSON line instead:
//
//	mcp:
//	  servers: {"car": {"command": "python3", "args": ["/path/to/server.py"]}}
//
// which is ugly and works, and was the smaller change than teaching the config
// parser a fourth level for one plugin.
func (p *Plugin) servers() map[string]any {
	out := map[string]any{}
	if p.config == nil {
		return out
	}

	raw, ok := p.config["servers"]
	if !ok {
		return out
	}

	switch v := raw.(type) {
	case map[string]any:
		return v
	case string:
		if strings.TrimSpace(v) == "" {
			return out
		}
		if err := json.Unmarshal([]byte(v), &out); err != nil {
			fmt.Printf("mcp: the servers line is not valid JSON — %v\n", err)
			return map[string]any{}
		}
	}
	return out
}

// parse reads one server's entry: a command, its arguments, and environment.
func parse(raw any) (string, []string, map[string]string) {
	m, ok := raw.(map[string]any)
	if !ok {
		return "", nil, nil
	}

	command, _ := m["command"].(string)

	var args []string
	if list, ok := m["args"].([]any); ok {
		for _, a := range list {
			if s, ok := a.(string); ok {
				args = append(args, s)
			}
		}
	}

	env := map[string]string{}
	if list, ok := m["env"].(map[string]any); ok {
		keys := make([]string, 0, len(list))
		for k := range list {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			if s, ok := list[k].(string); ok {
				env[k] = s
			}
		}
	}

	return strings.TrimSpace(command), args, env
}

var _ core.Plugin = (*Plugin)(nil)
