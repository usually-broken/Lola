// Package tree lets the running harness be rearranged from the page.
//
// The tree exposed itself to the frontend through the web plugin, which meant
// the frontend needed code to know what a plugin is. This owns both halves
// instead: the list, and the switching. Mounting is a change to the running
// tree only — the config file is untouched, so a switch flipped here cannot
// quietly change what starts next time.
package tree

import (
	"encoding/json"
	"net/http"

	"github.com/usually-broken/lola/core"
	"github.com/usually-broken/lola/core/plugin"
	"github.com/usually-broken/lola/core/routes"
)

func init() {
	plugin.Register("tree", func(d plugin.Deps) (core.Plugin, error) {
		return &Plugin{routes: d.Routes, tree: d.Plugins}, nil
	})
}

const (
	// ListPath says what is mounted and what could be.
	ListPath = "/api/tree"

	// SetPath adds one, or takes one out, while the harness runs.
	SetPath = "/api/tree/set"
)

// Plugin owns the two paths and holds the tree it acts on.
type Plugin struct {
	routes *routes.Registry
	tree   plugin.Plugins
}

// Name identifies this plugin.
func (p *Plugin) Name() string { return "tree" }

// Setup offers both paths. Nothing able to answer HTTP means there is nothing
// to offer; a tree that is not exposed means the paths answer honestly that
// there is no tree to show, rather than pretending to be empty.
func (p *Plugin) Setup() (func() error, error) {
	if p.routes == nil {
		return func() error { return nil }, nil
	}
	if err := p.routes.Handle(ListPath, p.list); err != nil {
		return nil, err
	}
	if err := p.routes.Handle(SetPath, p.set); err != nil {
		return nil, err
	}
	return func() error { return nil }, nil
}

func (p *Plugin) list(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")

	if p.tree == nil {
		_, _ = w.Write([]byte(`{"mounted":[],"available":[]}`))
		return
	}

	_ = json.NewEncoder(w).Encode(struct {
		Mounted   []string `json:"mounted"`
		Available []string `json:"available"`
	}{
		Mounted:   p.tree.Mounted(),
		Available: p.tree.Available(),
	})
}

func (p *Plugin) set(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "tree: POST only", http.StatusMethodNotAllowed)
		return
	}
	if p.tree == nil {
		http.Error(w, "tree: the plugin tree is not available", http.StatusServiceUnavailable)
		return
	}

	var req struct {
		Name string `json:"name"`
		On   bool   `json:"on"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "tree: bad request", http.StatusBadRequest)
		return
	}
	if req.Name == "" {
		http.Error(w, "tree: no plugin named", http.StatusBadRequest)
		return
	}

	var err error
	if req.On {
		err = p.tree.Mount(req.Name)
	} else {
		err = p.tree.Unmount(req.Name)
	}
	if err != nil {
		http.Error(w, "tree: "+err.Error(), http.StatusBadRequest)
		return
	}

	w.WriteHeader(http.StatusAccepted)
}

// Assert at compile time that this plugin satisfies the seam every plugin does.
var _ core.Plugin = (*Plugin)(nil)
