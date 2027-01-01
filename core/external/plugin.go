package external

import (
	"fmt"

	"github.com/usually-broken/lola/core"
	"github.com/usually-broken/lola/core/plugin"
	"github.com/usually-broken/lola/core/prompt"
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
	proc    *Process
	reg     *tools.Registry
	prompt  *prompt.Registry
	panes   plugin.Panes
	contrib plugin.Contributions
}

// New wraps a started process as a plugin that registers into reg and prompt.
//
// A nil registry is allowed for either: the plugin offers that kind of thing
// and nothing collects it, rather than crashing the harness, which is the same
// forgiving shape a compiled plugin handed no registry has.
func New(p *Process, reg *tools.Registry, prompts *prompt.Registry, panes plugin.Panes, contrib plugin.Contributions) *Plugin {
	return &Plugin{proc: p, reg: reg, prompt: prompts, panes: panes, contrib: contrib}
}

// Name is the plugin's name, as it gave it in its handshake.
func (p *Plugin) Name() string { return p.proc.Name() }

// About says what kind of thing this is, so the plugins screen can group it.
//
// The kind is worked out from what the plugin actually offered rather than
// assumed: a plugin that only adds a line to the prompt is a prompt plugin, not
// a tool, and filing it under tools made the screen lie about it.
func (p *Plugin) About() plugin.About {
	tools, parts := len(p.proc.hand.Tools), len(p.proc.hand.Parts)

	kind := plugin.KindTool
	switch {
	case tools == 0 && parts > 0:
		kind = plugin.KindPrompt
	case tools > 0 && parts > 0:
		// It does both, so it is not honestly one or the other. Tool is the
		// kinder lie of the two, because the tools are what a person can call.
		kind = plugin.KindTool
	}

	return plugin.About{
		Kind: kind,
		What: p.describe(tools, parts),
	}
}

// describe is the one line a person reads in the list.
//
// It prefers what the plugin said about itself — a part's own about line, or a
// tool's description — because that is written by whoever knows what the thing
// is for. Only when it said nothing does this fall back to counting.
func (p *Plugin) describe(tools, parts int) string {
	if parts > 0 && p.proc.hand.Parts[0].About != "" {
		return p.proc.hand.Parts[0].About
	}
	if tools > 0 && p.proc.hand.Tools[0].Description != "" {
		return p.proc.hand.Tools[0].Description
	}

	switch {
	case tools > 0 && parts > 0:
		return fmt.Sprintf("An external plugin offering %d tools and %d prompt parts.", tools, parts)
	case parts > 0:
		return fmt.Sprintf("An external plugin adding %d prompt parts.", parts)
	case tools > 0:
		return fmt.Sprintf("An external plugin offering %d tools.", tools)
	default:
		return "An external plugin that offers nothing yet."
	}
}

// Setup registers the tools the process offered, and returns a teardown that
// takes them away again and stops the process.
//
// Stopping the process on unmount is the important half: a plugin gone from the
// tree but still running would be a process nobody can see and nobody can stop.
func (p *Plugin) Setup() (func() error, error) {
	// Parts first: they are text in a prompt, and a prompt assembled before
	// its parts were added would be missing them for the first turn.
	//
	// The names added are remembered so the teardown can take them out again.
	// Leaving them behind made unmounting a one-way door: the part stayed in
	// the prompt and the mount that followed was refused as a duplicate.
	var addedParts []string
	if p.prompt != nil {
		parts := p.proc.Parts()
		if err := validateParts(p.proc.Name(), parts); err != nil {
			_ = p.proc.Stop()
			return nil, err
		}
		for _, part := range parts {
			if err := p.prompt.Add(part); err != nil {
				for _, added := range addedParts {
					p.prompt.Remove(added)
				}
				_ = p.proc.Stop()
				return nil, err
			}
			addedParts = append(addedParts, part.Name)
		}
	}

	// Panes next: they are what the interface draws, and drawing happens after
	// mounting, so this has to be in place before the tree says it is up.
	//
	// The titles are remembered, because a pane outliving its plugin is a
	// section on screen describing something that is no longer there.
	var addedPanes []string
	if p.panes != nil {
		for _, pane := range p.proc.Panes() {
			p.panes.Add(pane)
			addedPanes = append(addedPanes, pane.Title)
		}
	}

	// Contributions: chips, fragments, selectors. Offered after panes because a
	// fragment's markup is fetched lazily and the page asks for the list when it
	// draws, by which time everything is in place.
	if p.contrib != nil {
		for _, c := range p.proc.Contributions() {
			p.contrib.Add(c)
		}
	}

	if p.reg == nil {
		// Nothing is collecting tools, so there is nothing to add. The process
		// stays running and its teardown still stops it.
		return func() error {
			for _, added := range addedParts {
				p.prompt.Remove(added)
			}
			for _, title := range addedPanes {
				p.panes.Remove(title)
			}
			if p.contrib != nil {
				p.contrib.Remove(p.proc.Name())
			}
			return p.proc.Stop()
		}, nil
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
		if p.prompt != nil {
			for _, added := range addedParts {
				p.prompt.Remove(added)
			}
		}
		if p.panes != nil {
			for _, title := range addedPanes {
				p.panes.Remove(title)
			}
		}
		if p.contrib != nil {
			p.contrib.Remove(p.proc.Name())
		}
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
