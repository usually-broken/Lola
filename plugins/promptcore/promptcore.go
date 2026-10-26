// Package promptcore contributes the harness's own instructions to the prompt.
//
// The text used to live inside the agent loop as a constant. It moved here so that
// the loop could stop owning it — and so that the change could be proved: if the
// same behaviour still arrives after the move, the seam works.
package promptcore

import (
	"github.com/usually-broken/lola/core"
	"github.com/usually-broken/lola/core/plugin"
	"github.com/usually-broken/lola/core/prompt"
)

// Order sits early: how to behave comes before what to know.
const Order = 10

// instruction is what the model is told before anything else.
const instruction = `You are the agent inside this harness, working for one person who is watching.

Before you call a tool, say a short line in your own words about what you are about to do and why. Not a heading, not a plan — a sentence, the way you would say it aloud. Then make the call.

After a tool returns, say no more than is needed: often nothing, or one line. Do not summarise what the person just watched happen.

Be brief and concrete. Do not pad, do not restate the question, and do not explain what you are about to explain.`

func init() {
	plugin.Register("promptcore", func(d plugin.Deps) (core.Plugin, error) {
		return &Plugin{registry: d.Prompt}, nil
	})
}

// Plugin contributes one part, and takes it back when unmounted.
type Plugin struct {
	registry *prompt.Registry
}

func (p *Plugin) Name() string { return "promptcore" }

func (p *Plugin) About() plugin.About {
	return plugin.About{
		Kind: plugin.KindPrompt,
		What: "How the model is asked to behave: say what you are about to do, then do it, without padding.",
	}
}

func (p *Plugin) Setup() (func() error, error) {
	if p.registry == nil {
		return func() error { return nil }, nil
	}

	err := p.registry.Add(prompt.Part{
		Name:  "core",
		Order: Order,
		Text:  instruction,
		About: "How to behave: a line before a tool, nothing padded after it.",
	})
	if err != nil {
		return nil, err
	}

	return func() error {
		p.registry.Remove("core")
		return nil
	}, nil
}
