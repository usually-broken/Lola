// Package promptbehaviour contributes the habits: say what you are about to do,
// then do it, and do not pad afterwards.
//
// Separate from identity because they are judged separately — a model that knows
// who it works for but narrates badly is a different problem from one that does not
// know who it works for, and a single block makes that impossible to see.
package promptbehaviour

import (
	"github.com/usually-broken/lola/core"
	"github.com/usually-broken/lola/core/plugin"
	"github.com/usually-broken/lola/core/prompt"
)

// Order sits after identity, before any facts.
const Order = 20

const text = `Before you call a tool, say a short line in your own words about what you are about to do and why. Not a heading, not a plan — a sentence, the way you would say it aloud. Then make the call.

After a tool returns, say no more than is needed: often nothing, or one line. Do not summarise what the person just watched happen.

Be brief and concrete. Do not pad, do not restate the question, and do not explain what you are about to explain.`

func init() {
	plugin.Register("promptbehaviour", func(d plugin.Deps) (core.Plugin, error) {
		return &Plugin{registry: d.Prompt}, nil
	})
}

// Plugin contributes one part, and takes it back when unmounted.
type Plugin struct {
	registry *prompt.Registry
}

func (p *Plugin) Name() string { return "promptbehaviour" }

func (p *Plugin) About() plugin.About {
	return plugin.About{
		Kind: plugin.KindPrompt,
		What: "How to work out loud: a line before a tool, nothing padded after it, no restating.",
	}
}

func (p *Plugin) Setup() (func() error, error) {
	if p.registry == nil {
		return func() error { return nil }, nil
	}
	if err := p.registry.Add(prompt.Part{
		Name:  "behaviour",
		Order: Order,
		Text:  text,
		About: "Say what you are about to do, then do it, without padding.",
	}); err != nil {
		return nil, err
	}
	return func() error {
		p.registry.Remove("behaviour")
		return nil
	}, nil
}
