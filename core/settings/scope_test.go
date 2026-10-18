package settings

import (
	"testing"

	"github.com/usually-broken/lola/core/guard"
)

// memory is a keeper that never touches a disk: the whole point of the seam is
// that this is all a settings view needs.
type memory map[string]map[string]string

func (m memory) Get(scope, key string) (string, bool) {
	values, ok := m[scope]
	if !ok {
		return "", false
	}
	value, ok := values[key]
	return value, ok
}

func (m memory) Set(scope, key, value string) error {
	if m[scope] == nil {
		m[scope] = map[string]string{}
	}
	m[scope][key] = value
	return nil
}

// build is a settings view over a fresh guard, with somewhere to keep things.
func build(t *testing.T, keeper Keeper) *Settings {
	t.Helper()

	rules := guard.Default(t.TempDir(), "")
	s := New("default-model", nil, rules, nil, nil, "", "")
	s.Use(keeper)
	return s
}

// A session inherits the global default for anything it has not changed.
func TestASessionInheritsTheDefault(t *testing.T) {
	keeper := memory{}
	s := build(t, keeper)

	if err := s.SetModeDefault("ask"); err != nil {
		t.Fatalf("setting the default mode: %v", err)
	}

	s.SetScope("abc")
	if got := s.Snapshot().Mode; got != "ask" {
		t.Errorf("a new session's mode = %q, want the global ask", got)
	}
}

// A session that changes something keeps it for itself, and the default is not
// touched: what happens in one conversation stays in it.
func TestASessionCanDifferFromTheDefault(t *testing.T) {
	keeper := memory{}
	s := build(t, keeper)

	if err := s.SetModeDefault("ask"); err != nil {
		t.Fatal(err)
	}

	// Changed from inside the conversation, which writes the session scope.
	s.SetScope("abc")
	if err := s.SetMode("open"); err != nil {
		t.Fatalf("changing the mode in a session: %v", err)
	}
	if got := s.Snapshot().Mode; got != "open" {
		t.Errorf("the session's mode = %q, want open", got)
	}

	// The default is still ask for the next new chat.
	s.SetScope("")
	if got := s.Snapshot().Mode; got != "ask" {
		t.Errorf("the default after a session changed its own = %q, want ask", got)
	}

	// And coming back to that conversation brings its own value with it.
	s.SetScope("abc")
	if got := s.Snapshot().Mode; got != "open" {
		t.Errorf("resuming the session gave mode %q, want open", got)
	}
}

// The settings screen sets the default, and the conversation in front of you is
// brought into line too — otherwise a default appears to do nothing when it is
// set.
func TestTheSettingsScreenSetsTheDefaultAndThisChat(t *testing.T) {
	keeper := memory{}
	s := build(t, keeper)

	s.SetScope("abc")
	s.SetModelDefault("gemma4:cloud")

	if got := s.Model(); got != "gemma4:cloud" {
		t.Errorf("the chat in front of us = %q, want gemma4:cloud", got)
	}

	// Written to the global scope, and to this session's, so resuming it later
	// does not bring back the old value.
	s.SetScope("abc")
	if got := s.Model(); got != "gemma4:cloud" {
		t.Errorf("resuming after a default change = %q, want gemma4:cloud", got)
	}
	s.SetScope("")
	if got := s.Model(); got != "gemma4:cloud" {
		t.Errorf("a new chat after a default change = %q, want gemma4:cloud", got)
	}
}

// A keeper that has nothing kept for a scope leaves the view's own defaults in
// place rather than blanking it.
func TestNothingKeptLeavesTheDefaults(t *testing.T) {
	s := build(t, memory{})

	s.SetScope("abc")
	if got := s.Model(); got != "default-model" {
		t.Errorf("model = %q, want the one it was built with", got)
	}
	if got := s.Snapshot().Mode; got != string(guard.ModeWorkspace) {
		t.Errorf("mode = %q, want the built-in default", got)
	}
}
