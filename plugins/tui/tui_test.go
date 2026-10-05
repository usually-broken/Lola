package tui

import (
	"strings"
	"testing"

	"github.com/charmbracelet/bubbles/spinner"
	"github.com/charmbracelet/bubbles/textarea"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/usually-broken/lola/core/agent"
	"github.com/usually-broken/lola/core/frontend"
)

// newTestUI builds a UI sized like a real terminal, so View can be rendered.
func newTestUI() *ui {
	u := &ui{}
	u.rt = frontend.Runtime{
		Plugins:    []string{"greet", "openai", "agent_loop", "read_file", "write_file", "run_shell", "tui"},
		Model:      "gpt-oss:20b-cloud",
		ConfigPath: "lola.yaml",
	}
	u.input = textarea.New()
	u.input.Placeholder = "Ask Lola to do something…"
	u.input.ShowLineNumbers = false
	u.inputReady = true
	u.spin = spinner.New()
	u.spin.Spinner = spinner.Dot

	m, _ := u.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	return m.(*ui)
}

func TestViewShowsHeaderStatusAndInput(t *testing.T) {
	u := newTestUI()
	view := u.View()

	for _, want := range []string{"L O L A", "agent harness", "model:", "gpt-oss:20b-cloud", "plugins:", "config:", "Ask Lola"} {
		if !strings.Contains(view, want) {
			t.Errorf("View() missing %q\n---\n%s", want, view)
		}
	}
}

func TestViewShowsEveryMountedPlugin(t *testing.T) {
	u := newTestUI()
	view := u.View()
	for _, name := range u.rt.Plugins {
		if !strings.Contains(view, name) {
			t.Errorf("View() missing plugin %q", name)
		}
	}
}

func TestBusyStateShowsActivity(t *testing.T) {
	u := newTestUI()
	u.busy = true
	u.activity = "calling run_shell"

	if view := u.View(); !strings.Contains(view, "calling run_shell") {
		t.Errorf("busy view should show activity, got:\n%s", view)
	}
}

func TestAgentDoneClearsBusyAndAppendsAnswer(t *testing.T) {
	u := newTestUI()
	u.busy = true
	u.activity = "thinking"

	u.Update(agentDoneMsg{res: agent.Result{Content: "the answer", Steps: 2}})

	if u.busy {
		t.Fatal("busy should be false after completion")
	}
	view := u.View()
	if !strings.Contains(view, "the answer") {
		t.Errorf("answer not in view:\n%s", view)
	}
	if !strings.Contains(view, "2 steps") {
		t.Errorf("step count not in view:\n%s", view)
	}
}

func TestAgentDoneShowsError(t *testing.T) {
	u := newTestUI()
	u.busy = true

	u.Update(agentDoneMsg{err: errBoom})

	if view := u.View(); !strings.Contains(view, "boom") {
		t.Errorf("error not shown in view:\n%s", view)
	}
}

var errBoom = &simpleErr{"boom"}

type simpleErr struct{ s string }

func (e *simpleErr) Error() string { return e.s }

func TestEnterSubmitsTask(t *testing.T) {
	u := newTestUI()
	u.input.SetValue("do a thing")

	m, cmd := u.Update(tea.KeyMsg{Type: tea.KeyEnter})
	u = m.(*ui)

	if !u.busy {
		t.Fatal("submitting should make the UI busy")
	}
	if cmd == nil {
		t.Fatal("submitting should return a command to run the agent")
	}
	if view := u.View(); !strings.Contains(view, "do a thing") {
		t.Errorf("the task should appear in the transcript:\n%s", view)
	}
	if u.input.Value() != "" {
		t.Errorf("input should be cleared after submit, got %q", u.input.Value())
	}
}

func TestEnterOnEmptyInputDoesNothing(t *testing.T) {
	u := newTestUI()
	m, cmd := u.Update(tea.KeyMsg{Type: tea.KeyEnter})
	u = m.(*ui)

	if u.busy {
		t.Fatal("empty submit should not start a run")
	}
	if cmd != nil {
		t.Fatal("empty submit should not return a command")
	}
}

func TestEnterWhileBusyIsIgnored(t *testing.T) {
	u := newTestUI()
	u.busy = true
	u.input.SetValue("second task")

	m, _ := u.Update(tea.KeyMsg{Type: tea.KeyEnter})
	u = m.(*ui)

	if !u.busy {
		t.Fatal("should stay busy")
	}
	if view := u.View(); strings.Contains(view, "second task") {
		t.Error("a second task should not be accepted while busy")
	}
}
