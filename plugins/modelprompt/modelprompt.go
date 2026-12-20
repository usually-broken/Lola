// Package modelprompt tells the model which model it is.
//
// A model has no way of knowing what it is running as. Asked, it will guess from
// its training and be confidently wrong, claiming to be something it is not. This
// states it plainly instead.
package modelprompt

import (
	"sync"

	"github.com/usually-broken/lola/core"
	"github.com/usually-broken/lola/core/agent"
	"github.com/usually-broken/lola/core/llm"
	"github.com/usually-broken/lola/core/plugin"
	"github.com/usually-broken/lola/core/prompt"
)

// part is the name this line goes under, so it can be found and replaced rather
// than piling up.
const part = "model.name"

func init() {
	plugin.Register("model_prompt", func(d plugin.Deps) (core.Plugin, error) {
		return &Plugin{prompt: d.Prompt, plugins: d.Plugins}, nil
	})
}

// Plugin adds one line saying what is answering, and marks the spot in the
// conversation where that answer changed.
type Plugin struct {
	prompt  *prompt.Registry
	plugins plugin.Plugins

	mu   sync.Mutex
	seen string

	// note writes the change into the conversation. Set at mount; overridden in
	// tests so the marking can be checked without a live one.
	note func(llm.Message) error
}

// Name identifies this plugin in the registry.
func (p *Plugin) Name() string { return "model_prompt" }

// About says what this is, so the plugins screen can group it and say what
// it is for rather than only what it is called.
func (p *Plugin) About() plugin.About {
	return plugin.About{
		Kind: "prompt",
		What: "Tells the model which model it is, so it never has to guess.",
	}
}

// Setup adds the line to the prompt.
func (p *Plugin) Setup() (func() error, error) {
	if p.prompt == nil {
		return nil, nil
	}

	// Live, not fixed: the model can be changed mid-conversation, and a line that
	// kept naming the old one would be worse than saying nothing.
	if err := p.prompt.Add(prompt.Part{
		Name:  part,
		Order: 11,
		Live:  p.which,
	}); err != nil {
		return nil, err
	}

	// Take the part out again on unmount: a part left behind keeps telling the
	// model which model it is after the plugin that said so has gone.
	return func() error {
		p.prompt.Remove(part)
		return nil
	}, nil
}

// which is the line itself. Empty when nothing has been chosen yet, so the line
// is never a lie.
//
// It also watches for the model changing, because this is the one place that is
// asked on every turn and therefore the one place guaranteed to notice. A change
// gets a line in the conversation so both the person and the model can see where
// the answers started coming from someone else.
func (p *Plugin) which() string {
	name := p.prompt.Model()
	if name == "" {
		return ""
	}

	p.mu.Lock()
	before := p.seen
	p.seen = name
	p.mu.Unlock()

	// Nothing on the first read: at the start there is nothing to have changed
	// from, and a note saying "changed to the model you started on" is noise.
	if before != "" && before != name {
		p.mark(before, name)
	}

	return "You are running as " + name + "."
}

// mark writes the change into the conversation.
//
// The conversation is looked up here rather than at mount: asking the tree what
// it holds before it has finished being built is a nil dereference, and this is
// the first moment the tree is whole.
func (p *Plugin) mark(from, to string) {
	note := p.note
	if note == nil {
		loop, ok := plugin.Find[agent.Noter](p.plugins)
		if !ok {
			return
		}
		note = loop.Note
	}
	_ = note(llm.Message{
		Role:    llm.RoleSystem,
		Content: "[model changed from " + from + " to " + to + "]",
	})
}

// Assert at compile time that Plugin satisfies the contract.
var _ core.Plugin = (*Plugin)(nil)
