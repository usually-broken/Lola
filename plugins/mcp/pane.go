package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
)

// The settings pane: which configured servers are on, what each one carries,
// and how many tools it brought in.
//
// The switches here take a server out of this run only. Nothing is written to
// the config — the same as the Plugins screen, which also switches things off
// for the session and lets them come back on the next start.
const (
	paneSlot  = "settings"
	paneTitle = "MCP"
	paneOrder = 50

	panePath   = "/api/mcp"
	scriptPath = "/api/mcp/section.js"
)

// paneBody is the section's markup: a heading, a line explaining it, and the
// place the script fills in.
func paneBody() string {
	return `<h2>MCP</h2>
  <p class="intro">Model Context Protocol servers. Each one is a program that offers tools — a browser, a screen driver — and everything it offers comes in as an ordinary tool.</p>
  <div class="rows" id="mcpRows"></div>
  <script src="` + scriptPath + `"></script>`
}

// paneScript draws the rows and posts a switch.
func paneScript() string {
	return `(async function () {
  const rows = document.getElementById('mcpRows');
  if (!rows) return;

  async function draw() {
    let data;
    try { data = await (await fetch('` + panePath + `')).json(); }
    catch { rows.textContent = 'could not read the MCP servers'; return; }

    rows.textContent = '';
    if (!data.servers || !data.servers.length) {
      rows.textContent = 'No servers configured. Add them under plugins-settings: mcp: servers in lola.yaml.';
      return;
    }

    for (const s of data.servers) {
      const row = document.createElement('div');
      row.className = 'switchrow';

      const sw = document.createElement('button');
      sw.type = 'button';
      sw.className = 'switch' + (s.running ? ' on' : '');
      sw.title = s.running ? 'running — click to stop it' : 'stopped — click to start it';
      sw.addEventListener('click', async () => {
        sw.disabled = true;
        try {
          await fetch('` + panePath + `', {
            method: 'POST',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify({ name: s.name, on: !s.running }),
          });
        } catch { /* leave it */ }
        await draw();
      });

      const label = document.createElement('span');
      label.className = 'switchname';
      label.textContent = s.name;

      const meta = document.createElement('span');
      meta.className = 'meta';
      meta.style.display = 'block';
      meta.textContent = s.running
        ? (s.tools + ' tool' + (s.tools === 1 ? '' : 's')) + (s.description ? ' — ' + s.description : '')
        : (s.description ? s.description : 'stopped');

      label.append(meta);
      row.append(sw, label);
      rows.append(row);
    }
  }

  draw();
})();`
}

// serverRow is one server as the pane sees it.
type serverRow struct {
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	Running     bool   `json:"running"`
	Tools       int    `json:"tools"`
}

// servePane answers GET with the servers, and POST with a switch to flip.
func (p *Plugin) servePane(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		out := make([]serverRow, 0, len(p.running))
		for _, s := range p.running {
			out = append(out, serverRow{
				Name:        s.name,
				Description: s.description,
				Running:     s.IsRunning(),
				Tools:       len(s.Tools()),
			})
		}
		// Configured but never started — a bad command, or a stopped one.
		for name := range p.servers() {
			found := false
			for _, row := range out {
				if row.Name == name {
					found = true
					break
				}
			}
			if !found {
				out = append(out, serverRow{Name: name})
			}
		}
		sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })

		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"servers": out})

	case http.MethodPost:
		var body struct {
			Name string `json:"name"`
			On   bool   `json:"on"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			http.Error(w, "mcp: bad request", http.StatusBadRequest)
			return
		}
		if err := p.toggle(body.Name, body.On); err != nil {
			http.Error(w, "mcp: "+err.Error(), http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": true})

	default:
		http.Error(w, "mcp: GET or POST only", http.StatusMethodNotAllowed)
	}
}

// toggle takes one server out of the run, or brings it back.
func (p *Plugin) toggle(name string, on bool) error {
	p.mu.Lock()
	defer p.mu.Unlock()

	for i, s := range p.running {
		if s.name != name {
			continue
		}
		if on {
			return nil // already running
		}
		// Off: take its tools back out and stop it, but remember how to start it
		// again — the Register teardown is the thing that removes a tool.
		for _, undo := range p.removers[name] {
			_ = undo()
		}
		delete(p.removers, name)
		_ = s.Close()
		p.stopped[name] = true
		p.running = append(p.running[:i], p.running[i+1:]...)
		return nil
	}

	if !on {
		return nil // not running and not wanted running
	}

	raw, ok := p.servers()[name]
	if !ok {
		return fmt.Errorf("no server called %q in the config", name)
	}
	command, args, env := parse(raw)
	if command == "" {
		return fmt.Errorf("%s has no command", name)
	}

	server, err := Start(context.Background(), name, command, args, env)
	if err != nil {
		return err
	}
	delete(p.stopped, name)
	p.running = append(p.running, server)

	for _, spec := range server.Tools() {
		t := &Tool{server: server, spec: spec, name: name + "_" + spec.Name}
		if p.tools != nil {
			undo, err := p.tools.Register(t)
			if err != nil {
				fmt.Printf("mcp: %s_%s not registered — %v\n", name, spec.Name, err)
				continue
			}
			p.removers[name] = append(p.removers[name], undo)
		}
	}
	return nil
}
