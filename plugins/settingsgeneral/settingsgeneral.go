// Package settingsgeneral is the General section of the settings panel.
//
// It describes its fields and the panel draws them in its own style. That is the
// whole point: a section that supplied its own markup looked like a different
// program sitting inside this one.
package settingsgeneral

import (
	"github.com/usually-broken/lola/core"
	"github.com/usually-broken/lola/core/plugin"
)

func init() {
	plugin.Register("settingsgeneral", func(d plugin.Deps) (core.Plugin, error) {
		return &Plugin{panes: d.Panes}, nil
	})
}

const (
	// Slot is where this section is drawn.
	Slot = "settings"

	// Title is what the panel labels the tab.
	Title = "General"
)

// Plugin contributes the section. It holds nothing: the values belong to the
// settings seam, and the panel already reads them.
type Plugin struct {
	panes plugin.Panes
}

// Name identifies this plugin.
func (p *Plugin) Name() string { return "settingsgeneral" }

// About says what this is, so the plugins screen can group it and say what it
// is for rather than only what it is called.
func (p *Plugin) About() plugin.About {
	return plugin.About{
		Kind: plugin.KindUI,
		What: "The General section of the settings panel: the model, the folders it may touch, and where code lives.",
	}
}

// Setup offers the section, and takes it back when unmounted.
func (p *Plugin) Setup() (func() error, error) {
	if p.panes != nil {
		p.panes.Add(plugin.Pane{
			Slot:  Slot,
			Title: Title,
			Fields: []plugin.Field{
				{
					Key:   "model",
					Label: "Model",
					Why:   "Which model tasks run against.",
					Kind:  "select",
				},
				{
					Key:         "workspace",
					Label:       "Workspace",
					Why:         "Directories the file tools may touch. Anything outside them is refused.",
					Kind:        "list",
					Placeholder: "~/somewhere",
				},
				{
					Key:         "source",
					Label:       "Source",
					Why:         "Where your own code lives, so editing it needs approval.",
					Placeholder: "not set",
				},
			},
		})
	}

	return func() error {
		if p.panes != nil {
			p.panes.Remove(Title)
		}
		return nil
	}, nil
}

// Assert at compile time that this plugin satisfies the seam every plugin does.
var _ core.Plugin = (*Plugin)(nil)
