// Package promptidentity contributes who the model is working for.
//
// The first thing in the prompt, and the only part that says nothing about how to
// behave: those are separate contributions so they can be switched, read and
// judged separately.
package promptidentity

import (
	"github.com/usually-broken/lola/core"
	"github.com/usually-broken/lola/core/plugin"
	"github.com/usually-broken/lola/core/prompt"
)

// Order puts identity before instructions.
const Order = 10

const text = "You are the agent inside this harness, working for one person who is watching."

func init() {
	plugin.Register("promptidentity", func(d plugin.Deps) (core.Plugin, error) {
		return &Plugin{registry: d.Prompt}, nil
	})
}

// Plugin contributes one part, and takes it back when unmounted.
type Plugin struct {
	registry *prompt.Registry
}

func (p *Plugin) Name() string { return "promptidentity" }

func (p *Plugin) About() plugin.About {
	return plugin.About{
		Kind: plugin.KindPrompt,
		What: "Who the model is working for. One sentence, and the first thing it reads.",
	}
}

func (p *Plugin) Setup() (func() error, error) {
	if p.registry == nil {
		return func() error { return nil }, nil
	}
	if err := p.registry.Add(prompt.Part{
		Name:  "identity",
		Order: Order,
		Text:  text,
		About: "Who the model is working for.",
	}); err != nil {
		return nil, err
	}
	return func() error {
		p.registry.Remove("identity")
		return nil
	}, nil
}
