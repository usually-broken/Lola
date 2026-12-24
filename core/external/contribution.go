package external

import (
	"context"

	"github.com/usually-broken/lola/core/plugin"
)

// Contributions returns the chips, fragments and selectors this plugin offered.
//
// A chip or a selector travels as it was declared — the frontend draws it, and
// nobody needs to ask the program anything more. A fragment is markup, which is
// the one thing a plugin knows how to write and the harness does not, so a
// fragment's Draw is wired to ask the program for it whenever the page is drawn.
//
// Asking lazily rather than at mount is the point: a fragment describing what is
// happening now should say what is happening now, not what was happening when
// the plugin started.
func (p *Process) Contributions() []plugin.Contribution {
	out := make([]plugin.Contribution, 0, len(p.hand.Contributions))

	for _, c := range p.hand.Contributions {
		c := c
		// Stamped here rather than by the seam, because an external plugin does
		// not go through plugin.Build and so never gets the wrapper that does
		// it for compiled ones. Without this the contribution is offered with no
		// owner, cannot be removed again, and does not say where it came from.
		if c.Owner == "" {
			c.Owner = p.hand.Name
		}
		if c.Kind == plugin.KindFragment {
			name := c.Name
			// Asked for its markup each time the list is read. A plugin that is
			// gone returns nothing rather than hanging the page: the call has
			// the same deadline as every other request to it.
			c.Draw = func() string {
				body, err := p.Part(context.Background(), name)
				if err != nil {
					return ""
				}
				return body
			}
		}
		out = append(out, c)
	}
	return out
}
