// Package runsafety owns stopping a run and capping how long one may go on.
//
// Both used to live in the page and in the loop: a button drawn in the web
// frontend's markup, a number kept only in memory on the agent, so a cap set in
// the panel was gone by the next start. What belongs to a plugin is "stop" and
// "how many rounds" — the loop carries them out, but the setting and the control
// are theirs.
package runsafety

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/usually-broken/lola/core"
	"github.com/usually-broken/lola/core/plugin"
	"github.com/usually-broken/lola/core/routes"
)

// PlaceAboveComposer is the row of chips above the message box.
const PlaceAboveComposer = "above-composer"

// paneTitle is the settings section, as a person sees it.
const paneTitle = "Run safety"

// capKey is the name the cap is kept under.
const capKey = "toolcap"

// capScope is where it is kept: a choice for this machine, not one session.
const capScope = "global"

func init() {
	plugin.Register("run_safety", func(d plugin.Deps) (core.Plugin, error) {
		return &Plugin{tree: d.Plugins, panes: d.Panes, out: d.Contributions, routes: d.Routes}, nil
	})
}

// Plugin offers the stop control and the cap.
type Plugin struct {
	tree   plugin.Plugins
	panes  plugin.Panes
	out    plugin.Contributions
	routes *routes.Registry
}

// Name identifies this plugin.
func (p *Plugin) Name() string { return "run_safety" }

// About says what this is.
func (p *Plugin) About() plugin.About {
	return plugin.About{
		Kind: plugin.KindChip,
		What: "Stop a run politely, and cap how many tool rounds one may take.",
	}
}

// Restore puts the kept cap back into force.
//
// Called after the tree is built, not during Setup: while the tree is being
// built its own registry is not reachable yet, so a plugin asking it for the
// keeper during Setup finds nothing and the read silently does nothing. The
// settings seam is handed its keeper after the build for exactly this reason.
func (p *Plugin) Restore() {
	if p.tree == nil {
		return
	}
	keeper, ok := plugin.Find[plugin.Keeper](p.tree)
	if !ok {
		return
	}
	kept, found := keeper.Get(capScope, capKey)
	if !found {
		return
	}
	n, err := strconv.Atoi(strings.TrimSpace(kept))
	if err != nil || n < 0 {
		return
	}
	_ = p.setCap(n)
}

// Setup offers the pane and the chip.
func (p *Plugin) Setup() (func() error, error) {
	if p.panes != nil {
		p.panes.Add(plugin.Pane{Slot: "settings", Title: paneTitle, Order: 30, Body: paneBody(p.cap())})
	}

	if p.routes != nil {
		if err := p.routes.Handle(CapPath, func(w http.ResponseWriter, r *http.Request) { p.capRoute(w, r) }); err != nil {
			return nil, err
		}
		if err := p.routes.Handle(StopPath, func(w http.ResponseWriter, r *http.Request) { p.stopRoute(w, r) }); err != nil {
			return nil, err
		}
		if err := p.routes.Handle(ScriptPath, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/javascript")
			_, _ = w.Write([]byte(paneScript))
		}); err != nil {
			return nil, err
		}
	}

	if p.out != nil {
		p.out.Add(plugin.Contribution{
			Place: PlaceAboveComposer,
			Kind:  plugin.KindChip,
			Name:  "stop",
			Label: "Stop",
			Note:  "Stop politely — the current tool call is declined and the model wraps up.",
			// No value, but it still has to be pressable: a chip's Set is what
			// the frontend calls when it is clicked.
			Set: func(string) error { return p.stop() },
		})
	}

	return func() error {
		if p.panes != nil {
			p.panes.Remove(paneTitle)
		}
		if p.out != nil {
			p.out.Remove("run_safety")
		}
		if p.routes != nil {
			p.routes.Remove(CapPath)
			p.routes.Remove(StopPath)
		}
		return nil
	}, nil
}

// paneBody is the section: the number, a note, and something that saves it.
func paneBody(cap int) string {
	return `  <h2>` + paneTitle + `</h2>
  <p class="intro">How many tool rounds one run may go through before it wraps up with words. Zero means no cap.</p>
  <input id="toolCapInput" type="number" min="0" value="` + strconv.Itoa(cap) + `" inputmode="numeric">
  <button onclick="fetch('` + CapPath + `',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({cap:parseInt(document.getElementById('toolCapInput').value||'0')})}).then(r=>r.json()).then(j=>{document.getElementById('toolCapNote').textContent='cap set to '+j.cap})">Save</button>
  <span id="toolCapNote"></span>
  <script src="` + ScriptPath + `"></script>`
}

// CapPath is where the cap is read and set.
const CapPath = "/api/toolcap"

// StopPath stops the running task.
const StopPath = "/api/stop"

// ScriptPath is the pane's script. The page loads it from src, because markup it
// inserts is inert and would never run an inline script.
const ScriptPath = "/api/run-safety.js"

// agent is the part of the loop this plugin needs.
type agent interface {
	Stop()
	SetToolCap(int)
	ToolCap() int
}

func (p *Plugin) agent() (agent, error) {
	if a, ok := plugin.Find[agent](p.tree); ok {
		return a, nil
	}
	return nil, fmt.Errorf("run_safety: nothing in the tree can be stopped")
}

func (p *Plugin) setCap(n int) error {
	a, err := p.agent()
	if err != nil {
		return err
	}
	a.SetToolCap(n)
	return nil
}

func (p *Plugin) cap() int {
	a, err := p.agent()
	if err != nil {
		return 0
	}
	return a.ToolCap()
}

func (p *Plugin) stop() error {
	a, err := p.agent()
	if err != nil {
		return err
	}
	a.Stop()
	return nil
}

// remember keeps the cap, so the next start comes up with it rather than zero.
func (p *Plugin) remember(n int) error {
	if keeper, ok := plugin.Find[plugin.Keeper](p.tree); ok {
		return keeper.Set(capScope, capKey, strconv.Itoa(n))
	}
	return nil
}

var _ core.Plugin = (*Plugin)(nil)

// paneScript fills the box with the cap in force when the pane opens. The number
// was written into the markup at setup, which is before the kept cap is read
// back — so the box said 0 while the loop was on 3.
const paneScript = `(async function () {
  const box = document.getElementById('toolCapInput');
  if (!box) return;
  try {
    const cap = await (await fetch('` + CapPath + `')).json();
    box.value = cap.cap;
  } catch {}
})();`
