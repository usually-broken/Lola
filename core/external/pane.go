package external

import "github.com/usually-broken/lola/core/plugin"

// Panes returns the sections this plugin asked to be drawn in the interface.
//
// Plain data, already the shape the pane seam takes — there is nothing to
// translate, because the handshake carried plugin.Pane directly. A plugin
// speaking this protocol over a pipe describes a panel the same way a compiled
// one does, and nothing downstream can tell the difference.
func (p *Process) Panes() []plugin.Pane {
	return p.hand.Panes
}
