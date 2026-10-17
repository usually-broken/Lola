// Package health serves a path of its own.
//
// It exists for two reasons. The first is that something outside the harness —
// a script on another machine, a check over Tailscale, a person with curl —
// should be able to ask what is running without loading a page. The second is
// that it is the proof a plugin can own a path: the frontend answers HTTP, but
// this path belongs to this plugin, and the frontend hands the request over
// without knowing what the answer means.
package health

import (
	"encoding/json"
	"net/http"

	"github.com/usually-broken/lola/core"
	"github.com/usually-broken/lola/core/plugin"
	"github.com/usually-broken/lola/core/routes"
	"github.com/usually-broken/lola/core/workspace"
)

func init() {
	plugin.Register("health", func(d plugin.Deps) (core.Plugin, error) {
		return &Plugin{routes: d.Routes, tree: d.Plugins, workspace: d.Workspace}, nil
	})
}

// Path is where this plugin answers.
const Path = "/api/health"

// Plugin answers at Path. It holds the seams it needs and nothing else: no
// reference to a frontend, because the frontend is the thing that does not need
// to know this plugin exists.
type Plugin struct {
	routes    *routes.Registry
	tree      plugin.Plugins
	workspace *workspace.Roots
}

// Name identifies this plugin.
func (p *Plugin) Name() string { return "health" }

// Setup offers this plugin's path.
//
// Nothing able to answer HTTP means there is no path to offer, which is not an
// error: this plugin simply has nothing to do in this tree. A path that could
// never work is a different matter and is reported, because a missing path is
// the sort of thing nobody notices until it matters.
func (p *Plugin) Setup() (func() error, error) {
	if p.routes == nil {
		return func() error { return nil }, nil
	}
	if err := p.routes.Handle(Path, p.serve); err != nil {
		return nil, err
	}
	return func() error { return nil }, nil
}

// serve says what is running: the tree that is mounted, and the roots a file
// tool may touch.
//
// Deliberately no more than that. This is a health check, not a description of
// the machine, and it answers the same for anyone who can reach the port —
// which is why it names no files, no sessions and no configuration.
func (p *Plugin) serve(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "health: GET only", http.StatusMethodNotAllowed)
		return
	}

	body := struct {
		OK        bool     `json:"ok"`
		Mounted   []string `json:"mounted,omitempty"`
		Workspace []string `json:"workspace,omitempty"`
	}{OK: true}
	if p.tree != nil {
		body.Mounted = p.tree.Mounted()
	}
	if p.workspace != nil {
		body.Workspace = p.workspace.Dirs()
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(body)
}

// Assert at compile time that this plugin satisfies the seam every plugin does.
var _ core.Plugin = (*Plugin)(nil)
