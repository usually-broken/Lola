// Package modechip offers the mode selector to whatever interface is running.
//
// It exists to show the shape of things: a plugin that changes the interface
// rather than the agent, using two seams — the modes it offers a choice of, and
// the contributions where it puts that choice. Everything about how that choice
// looks is the frontend's business, which is why this file says "selector" and
// never says "button".
package modechip

import (
	"github.com/usually-broken/lola/core"
	"github.com/usually-broken/lola/core/plugin"
)

// PlaceAboveComposer is the row of chips above the message box. The name is the
// frontend's; a frontend that does not know it simply does not draw it there.
const PlaceAboveComposer = "above-composer"

func init() {
	plugin.Register("modechip", func(d plugin.Deps) (core.Plugin, error) {
		return &Plugin{modes: d.Modes, out: d.Contributions}, nil
	})
}

// Plugin contributes the mode selector.
type Plugin struct {
	modes plugin.Modes
	out   plugin.Contributions
}

// Name identifies this plugin.
func (p *Plugin) Name() string { return "modechip" }

// Setup offers the selector. If nothing is offering modes, or nothing is
// collecting contributions, it does nothing at all rather than putting a
// control on screen that could not work.
func (p *Plugin) Setup() (func() error, error) {
	if p.modes == nil || p.out == nil {
		return func() error { return nil }, nil
	}

	p.out.Add(plugin.Contribution{
		Place: PlaceAboveComposer,
		Kind:  plugin.KindSelect,
		Name:  "mode",
		Label: "Mode",

		// Asked for on every read, so the selector shows the mode in force now,
		// including in the moment after someone has changed it.
		Current: func() (string, []string) {
			all := p.modes.All()
			names := make([]string, 0, len(all))
			for _, m := range all {
				names = append(names, m.Name)
			}
			return p.modes.Current().Name, names
		},

		// The change comes through the seam rather than through an address, so
		// this plugin knows nothing about the interface drawing the selector.
		Set: func(value string) error { return p.modes.Set(value) },
	})

	return func() error { return nil }, nil
}
