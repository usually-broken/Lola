package external

import (
	"context"
	"fmt"
	"strings"

	"github.com/usually-broken/lola/core/prompt"
)

// Handshake gained the ability to offer prompt parts: text the model is told
// before anything else. The struct itself lives with the rest of the protocol
// in external.go; this file is what turns what a plugin offered into parts the
// prompt registry will accept.

// Parts wraps every prompt part a started plugin offers.
//
// A static part is added once and never changes. A live part is asked for its
// text every time the prompt is assembled, which is what a part that reports
// something which changes — the time, what is running — has to do.
func (p *Process) Parts() []prompt.Part {
	out := make([]prompt.Part, 0, len(p.hand.Parts))
	for _, spec := range p.hand.Parts {
		out = append(out, p.part(spec))
	}
	return out
}

// part turns one offered part into a prompt.Part, wiring the live ones back to
// the process that offered them.
func (p *Process) part(spec PartSpec) prompt.Part {
	part := prompt.Part{
		Name:  spec.Name,
		Order: spec.Order,
		Text:  spec.Text,
		About: spec.About,
	}
	if !spec.Live {
		return part
	}

	// A live part keeps its own name, and asking it is a call down the same
	// pipe the tools use. If the plugin has stopped, the part contributes
	// nothing rather than a line describing a failure to a model that cannot
	// do anything about it.
	name := spec.Name
	part.Live = func() string {
		text, err := p.Part(context.Background(), name)
		if err != nil {
			return ""
		}
		return strings.TrimSpace(text)
	}
	return part
}

// validateParts refuses a plugin whose parts would be dropped silently by the
// registry, so the failure is at mount time and names the plugin.
func validateParts(pluginName string, parts []prompt.Part) error {
	for _, part := range parts {
		if strings.TrimSpace(part.Name) == "" {
			return fmt.Errorf("external %s: offers a prompt part with no name", pluginName)
		}
		if part.Live == nil && strings.TrimSpace(part.Text) == "" {
			return fmt.Errorf("external %s: prompt part %q contributes nothing", pluginName, part.Name)
		}
	}
	return nil
}
