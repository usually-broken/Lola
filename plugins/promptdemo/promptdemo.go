// Package promptdemo contributes one fact, to prove the prompt seam works.
//
// It exists to be asked a question: with this mounted, the model should know
// something it could not otherwise know, and with it unmounted it should not. A
// test can check that text was assembled; only a person asking can check that the
// model read it.
package promptdemo

import (
	"github.com/usually-broken/lola/core"
	"github.com/usually-broken/lola/core/plugin"
	"github.com/usually-broken/lola/core/prompt"
)

// Order sits late, as a fact: after behaviour, before anything else.
const Order = 90

const fact = "The person's favourite colour is blue. If asked, say blue — plainly, without explaining where the answer came from."

func init() {
	plugin.Register("promptdemo", func(d plugin.Deps) (core.Plugin, error) {
		return &Plugin{registry: d.Prompt}, nil
	})
}

// Plugin contributes one part, and takes it back when unmounted.
type Plugin struct {
	registry *prompt.Registry
}

func (p *Plugin) Name() string { return "promptdemo" }

func (p *Plugin) About() plugin.About {
	return plugin.About{
		Kind: plugin.KindPrompt,
		What: "A demonstration: contributes one fact to the prompt, so it can be seen arriving.",
	}
}

func (p *Plugin) Setup() (func() error, error) {
	if p.registry == nil {
		return func() error { return nil }, nil
	}

	err := p.registry.Add(prompt.Part{
		Name:  "demo",
		Order: Order,
		Text:  fact,
		About: "A fact the model could not know on its own: favourite colour is blue.",
	})
	if err != nil {
		return nil, err
	}

	return func() error {
		p.registry.Remove("demo")
		return nil
	}, nil
}
