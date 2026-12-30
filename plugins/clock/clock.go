// Package clock puts the current time in the prompt.
//
// A model has no clock. Without one it knows roughly what day it is from the
// conversation and nothing more, so "in an hour" and "yesterday" are guesses. This
// hands it the real time, every turn, in as few words as will do.
package clock

import (
	"fmt"
	"time"

	"github.com/usually-broken/lola/core"
	"github.com/usually-broken/lola/core/plugin"
	"github.com/usually-broken/lola/core/prompt"
)

// part is the name this plugin's line goes under, so it can be found and
// replaced rather than piling up.
const part = "clock.now"

func init() {
	plugin.Register("clock", func(d plugin.Deps) (core.Plugin, error) {
		return &Plugin{prompt: d.Prompt}, nil
	})
}

// Plugin adds one line saying what the time is.
type Plugin struct {
	prompt *prompt.Registry
}

// Name identifies this plugin in the registry.
func (p *Plugin) Name() string { return "clock" }

// About says what this is, so the plugins screen can group it and say what
// it is for rather than only what it is called.
func (p *Plugin) About() plugin.About {
	return plugin.About{
		Kind: "prompt",
		What: "Tells the model what the time and date are, so it never has to guess.",
	}
}

// Setup adds the time to the prompt.
func (p *Plugin) Setup() (func() error, error) {
	if p.prompt == nil {
		return nil, fmt.Errorf("clock: nothing to add the time to")
	}

	// Live, not fixed: a fixed line would say whatever the time was when the
	// harness started, which is worse than no line at all.
	if err := p.prompt.Add(prompt.Part{
		Name:  part,
		Order: 10,
		Live:  now,
		// Beside the task, not in the system message: the time changes every
		// minute, and at position 0 that would break the provider's cache on
		// every single turn.
		Tail: true,
	}); err != nil {
		return nil, err
	}

	// Take the part out again on unmount. This used to do nothing, which left
	// the time in the prompt after the plugin was gone and made mounting it
	// again fail as a duplicate.
	return func() error {
		p.prompt.Remove(part)
		return nil
	}, nil
}

// now is the line itself. It is deliberately short: the model needs the fact, not
// the format, and every word here is paid for on every turn.
func now() string {
	t := time.Now()
	return fmt.Sprintf("The time is %s, %s %s.", t.Format("15:04"), t.Format("Monday"), t.Format("2 January 2006"))
}

// Assert at compile time that Plugin satisfies the contract.
var _ core.Plugin = (*Plugin)(nil)
