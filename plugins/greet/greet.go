// Package greet is the example plugin. It does nothing useful: it exists so a
// reader can open one small, complete plugin and see the entire contract.
//
// To make your own plugin, copy this folder, rename it, and fill in the two
// methods on the Plugin type below.
package greet

import (
	"fmt"

	"github.com/usually-broken/lola/core"
	"github.com/usually-broken/lola/core/plugin"
)

func init() {
	plugin.Register("greet", func(d plugin.Deps) (core.Plugin, error) {
		return &Plugin{panes: d.Panes}, nil
	})
}

// Plugin prints a line when it joins the tree and another when it leaves. It
// also offers a panel, so there is one complete example of a plugin that puts
// something in the interface rather than only in the log.
type Plugin struct {
	panes plugin.Panes
}

// Name identifies this plugin in the registry.
func (p *Plugin) Name() string { return "greet" }

// Setup mounts the plugin and returns its teardown.
func (p *Plugin) Setup() (func() error, error) {
	fmt.Println("greet: hello from the tree")

	if p.panes != nil {
		p.panes.Add(plugin.Pane{
			Slot:  "details",
			Title: "Greet",
			Rows: []plugin.Row{
				{Label: "plugin", Value: "greet"},
				{Label: "what it does", Value: "nothing useful"},
			},
		})
	}

	return func() error {
		fmt.Println("greet: goodbye from the tree")
		return nil
	}, nil
}

// Assert at compile time that Plugin satisfies the contract.
var _ core.Plugin = (*Plugin)(nil)
