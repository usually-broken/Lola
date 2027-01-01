package runsafety

import (
	"encoding/json"
	"net/http"
)

// Routes offers the cap's path and the stop's. Called from main, which has the
// route registry; the plugin keeps the meaning and the frontend keeps the socket.
func (p *Plugin) Handle(mux *http.ServeMux) {
	mux.HandleFunc(CapPath, p.capRoute)
	mux.HandleFunc(StopPath, p.stopRoute)
}

// capRoute reads the cap, and sets it when a new one arrives.
func (p *Plugin) capRoute(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		writeJSON(w, http.StatusOK, map[string]any{"cap": p.cap()})
	case http.MethodPost:
		var in struct {
			Cap int `json:"cap"`
		}
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			http.Error(w, "run_safety: "+err.Error(), http.StatusBadRequest)
			return
		}
		if in.Cap < 0 {
			in.Cap = 0
		}
		if err := p.setCap(in.Cap); err != nil {
			http.Error(w, "run_safety: "+err.Error(), http.StatusNotImplemented)
			return
		}
		if err := p.remember(in.Cap); err != nil {
			http.Error(w, "run_safety: the cap is in force but could not be kept: "+err.Error(), http.StatusInternalServerError)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"cap": in.Cap})
	default:
		http.Error(w, "run_safety: GET or POST", http.StatusMethodNotAllowed)
	}
}

// stopRoute stops the running task.
func (p *Plugin) stopRoute(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "run_safety: POST only", http.StatusMethodNotAllowed)
		return
	}
	if err := p.stop(); err != nil {
		http.Error(w, "run_safety: "+err.Error(), http.StatusNotImplemented)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func writeJSON(w http.ResponseWriter, status int, body map[string]any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}
