package external

import (
	"github.com/usually-broken/lola/core"
	"github.com/usually-broken/lola/core/plugin"
	"github.com/usually-broken/lola/core/tools"
)

// Plugin makes a started external process look like a plugin to the tree.
//
// This is the last piece of the lie, and the useful one: an external plugin
// mounts, unmounts, and appears in the tree exactly like a compiled one,
// because everything above this line only ever sees core.Plugin.
//
// Setup takes no arguments — that is the shape of the plugin interface — so the
// tool registry has to be handed in when the plugin is made, not when it mounts.
type Plugin struct {
	proc *Process
	reg  *tools.Registry
}

// New wraps a started process as a plugin that registers into reg.
//
// A nil registry is allowed: the plugin mounts and offers nothing rather than
// crashing the harness, which is the same forgiving shape a compiled plugin
// that was handed no registry has.
func New(p *Process, reg *tools.Registry) *Plugin {
	return &Plugin{proc: p, reg: reg}
}

// Name is the plugin's name, as it gave it in its handshake.
func (p *Plugin) Name() string { return p.proc.Name() }

// About says what kind of thing this is, so the plugins screen can group it.
func (p *Plugin) About() plugin.About {
	return plugin.About{
		Kind: plugin.KindTool,
		What: "An external plugin: a program the harness started and talks to over a pipe.",
	}
}

// Setup registers the tools the process offered, and returns a teardown that
// takes them away again and stops the process.
//
// Stopping the process on unmount is the important half: a plugin gone from the
// tree but still running would be a process nobody can see and nobody can stop.
func (p *Plugin) Setup() (func() error, error) {
	if p.reg == nil {
		// Nothing is collecting tools, so there is nothing to add. The process
		// stays running and its teardown still stops it.
		return p.stopOnly, nil
	}

	teardowns := make([]func() error, 0, len(p.proc.Tools()))
	for _, t := range p.proc.Tools() {
		teardown, err := p.reg.Register(t)
		if err != nil {
			// One tool refused means the plugin is half in the tree, which is
			// worse than not in it. Take back whatever went in and say why.
			for i := len(teardowns) - 1; i >= 0; i-- {
				_ = teardowns[i]()
			}
			_ = p.proc.Stop()
			return nil, err
		}
		teardowns = append(teardowns, teardown)
	}

	return func() error {
		var firstErr error
		for i := len(teardowns) - 1; i >= 0; i-- {
			if err := teardowns[i](); err != nil && firstErr == nil {
				firstErr = err
			}
		}
		if err := p.proc.Stop(); err != nil && firstErr == nil {
			firstErr = err
		}
		return firstErr
	}, nil
}

// stopOnly is the teardown for a plugin with no registry: just stop it.
func (p *Plugin) stopOnly() error { return p.proc.Stop() }

var _ core.Plugin = (*Plugin)(nil)
