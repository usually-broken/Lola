package settings

import (
	"encoding/json"
	"os"
	"path/filepath"

	"github.com/usually-broken/lola/core/guard"
)

// State is what survives a restart: the parts of the settings that are choices a
// person made, rather than configuration a file supplied.
type State struct {
	Model string `json:"model,omitempty"`
	Mode  string `json:"mode,omitempty"`
}

// PersistTo keeps this view's choices in a file, and applies what is already
// there.
//
// It exists because the screen was lying. Everything it changed lived in memory
// and died with the process, so a mode switched to ask came back as workspace
// the next morning, and a model chosen by hand had to be chosen again. A
// setting that does not survive a restart is not a setting.
//
// A file that cannot be read is not fatal: a corrupt or hand-edited settings
// file must never stop the harness from starting. The defaults apply, and the
// next change overwrites it.
func (s *Settings) PersistTo(path string) error {
	s.mu.Lock()
	s.path = path
	s.mu.Unlock()

	state, err := readState(path)
	if err != nil {
		return err
	}

	if state.Model != "" {
		s.mu.Lock()
		s.model = state.Model
		s.mu.Unlock()
	}

	// A mode in the file is parsed rather than trusted: an unknown one is a
	// typo, and silently loosening the guard is the worst way to handle a typo.
	if state.Mode != "" && s.rules != nil {
		if m, err := guard.ParseMode(state.Mode); err == nil {
			_ = s.rules.SetMode(m)
		}
	}
	return nil
}

// save writes the choices down.
//
// Best effort by design: failing to save is not a reason to fail the change
// somebody just made, and the change is already in force in memory.
func (s *Settings) save() {
	s.mu.RLock()
	path := s.path
	state := State{Model: s.model}
	s.mu.RUnlock()

	if path == "" {
		return
	}
	if s.rules != nil {
		state.Mode = string(s.rules.ModeOf())
	}

	data, err := json.MarshalIndent(state, "", "  ")
	if err != nil {
		return
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return
	}
	_ = os.WriteFile(path, append(data, '\n'), 0o644)
}

// readState reads the file. A missing file is an empty state, not an error.
func readState(path string) (State, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return State{}, nil
		}
		return State{}, err
	}

	var state State
	if err := json.Unmarshal(data, &state); err != nil {
		// Corrupt means ignored, not fatal: the guard's own defaults are already
		// in force and are the safe ones to keep.
		return State{}, nil
	}
	return state, nil
}
