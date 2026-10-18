package settings

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/usually-broken/lola/core/guard"
)

// view builds a settings view the way main does, over a fresh guard, pointed at
// a file. Calling it twice is the same as restarting the harness.
func view(t *testing.T, path string) *Settings {
	t.Helper()

	rules := guard.Default(t.TempDir(), "")
	s := New("default-model", nil, rules, nil, nil, "", "")
	if err := s.PersistTo(path); err != nil {
		t.Fatalf("could not load the settings file: %v", err)
	}
	return s
}

// The whole point: a choice made in one run is still there in the next one.
// The mode came back as workspace after a restart, which is what found this.
func TestChoicesSurviveARestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")

	first := view(t, path)
	first.SetModel("gemma4:cloud")
	if err := first.SetMode("ask"); err != nil {
		t.Fatalf("setting the mode: %v", err)
	}

	second := view(t, path)
	if got := second.Model(); got != "gemma4:cloud" {
		t.Errorf("model after a restart = %q, want gemma4:cloud", got)
	}
	if got := second.Snapshot().Mode; got != "ask" {
		t.Errorf("mode after a restart = %q, want ask", got)
	}
}

// Nothing written yet is not a failure: the defaults are what a fresh install
// runs on.
func TestNoFileMeansTheDefaults(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")

	s := view(t, path)
	if got := s.Model(); got != "default-model" {
		t.Errorf("model with no file = %q, want the default", got)
	}
	if got := s.Snapshot().Mode; got != string(guard.ModeWorkspace) {
		t.Errorf("mode with no file = %q, want the default", got)
	}
}

// A corrupt file must not stop the harness starting. It is ignored, and the
// next change overwrites it.
func TestACorruptFileIsIgnored(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	if err := os.WriteFile(path, []byte("{not json at all"), 0o644); err != nil {
		t.Fatal(err)
	}

	s := view(t, path)
	if got := s.Model(); got != "default-model" {
		t.Errorf("model with a corrupt file = %q, want the default", got)
	}
	if got := s.Snapshot().Mode; got != string(guard.ModeWorkspace) {
		t.Errorf("mode with a corrupt file = %q, want the default", got)
	}

	// And a change still lands on disk afterwards.
	s.SetModel("something-else")
	again := view(t, path)
	if got := again.Model(); got != "something-else" {
		t.Errorf("model after rewriting a corrupt file = %q, want something-else", got)
	}
}

// A mode the guard does not know is a typo, and a typo must never loosen the
// guard: the file is read, the unknown mode is dropped, and the default stands.
func TestAnUnknownModeInTheFileIsDropped(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	if err := os.WriteFile(path, []byte(`{"mode":"yolo","model":"x"}`), 0o644); err != nil {
		t.Fatal(err)
	}

	s := view(t, path)
	if got := s.Snapshot().Mode; got != string(guard.ModeWorkspace) {
		t.Errorf("mode from an unknown name = %q, want the default", got)
	}
	// The rest of the file is still honoured: one bad field does not throw away
	// the others.
	if got := s.Model(); got != "x" {
		t.Errorf("model = %q, want x", got)
	}
}
