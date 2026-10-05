package tui

import (
	"strings"
	"testing"

	"github.com/charmbracelet/bubbles/spinner"
	"github.com/charmbracelet/bubbles/textarea"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/usually-broken/lola/core/agent"
	"github.com/usually-broken/lola/core/frontend"
)

// newTestUI builds a UI sized like a real terminal, so View can be rendered.
func newTestUI() *ui {
	u := &ui{}
	u.rt = frontend.Runtime{
		Plugins:     []string{"greet", "openai", "agent_loop", "read_file", "write_file", "run_shell", "tui"},
		Model:       "gpt-oss:20b-cloud",
		ConfigPath:  "lola.yaml",
		SessionsDir: "/home/me/.lola/sessions",
	}
	u.spin = spinner.New()
	u.spin.Spinner = spinner.Dot

	u.viewport = viewport.New(80, 20)
	u.input = textarea.New()
	u.input.Placeholder = "Ask Lola to do something…"
	u.input.ShowLineNumbers = false
	u.input.Focus()
	u.inputOK = true

	u.append("welcome")

	m, _ := u.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	return m.(*ui)
}

func TestViewShowsHeaderStatusAndInput(t *testing.T) {
	u := newTestUI()
	view := u.View()

	for _, want := range []string{"L O L A", "agent harness", "model:", "gpt-oss:20b-cloud", "plugins:", "config:", "sessions:", "Ask Lola"} {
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

func TestTranscriptIsScrollable(t *testing.T) {
	u := newTestUI()

	// Fill the transcript well past the viewport height.
	for i := 0; i < 200; i++ {
		u.append("line content here")
	}
	if !strings.Contains(u.viewport.View(), "line content here") {
		t.Fatal("viewport should show transcript content")
	}
	if u.viewport.AtTop() && u.viewport.ScrollPercent() == 0 {
		t.Fatal("after appending past the height, the viewport should not be stuck at the top")
	}

	// Scrolling up must reveal earlier content: the whole point of the fix.
	u.viewport.GotoTop()
	if got := u.viewport.YOffset; got != 0 {
		t.Fatalf("after GotoTop, offset = %d, want 0", got)
	}
	u.viewport.GotoBottom()
	if !u.viewport.AtBottom() {
		t.Fatal("GotoBottom should reach the bottom")
	}
}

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
	if !strings.Contains(u.content.String(), "do a thing") {
		t.Errorf("the task should appear in the transcript:\n%s", u.content.String())
	}
	if u.input.Value() != "" {
		t.Errorf("input should be cleared after submit, got %q", u.input.Value())
	}
}

func TestEnterWhileBusyIsIgnored(t *testing.T) {
	u := newTestUI()
	u.busy = true
	u.input.SetValue("second task")

	m, _ := u.Update(tea.KeyMsg{Type: tea.KeyEnter})
	u = m.(*ui)

	if strings.Contains(u.content.String(), "second task") {
		t.Error("a second task should not be accepted while busy")
	}
}

func TestTabMovesFocusOffTheInput(t *testing.T) {
	u := newTestUI()
	if !u.input.Focused() {
		t.Fatal("input should start focused")
	}
	m, _ := u.Update(tea.KeyMsg{Type: tea.KeyTab})
	u = m.(*ui)
	if u.input.Focused() {
		t.Fatal("Tab should move focus off the input so the transcript can scroll")
	}
}

func TestAgentDoneAppendsAnswer(t *testing.T) {
	u := newTestUI()
	u.busy = true

	u.Update(agentDoneMsg{res: agent.Result{Content: "the answer", Steps: 2}})

	if u.busy {
		t.Fatal("busy should be false after completion")
	}
	got := u.content.String()
	if !strings.Contains(got, "the answer") {
		t.Errorf("answer not in transcript:\n%s", got)
	}
	if !strings.Contains(got, "2 steps") {
		t.Errorf("step count not in transcript:\n%s", got)
	}
}

func TestAgentDoneShowsError(t *testing.T) {
	u := newTestUI()
	u.busy = true

	u.Update(agentDoneMsg{err: errBoom})

	if !strings.Contains(u.content.String(), "boom") {
		t.Errorf("error not shown:\n%s", u.content.String())
	}
}

func TestBusyStateShowsActivity(t *testing.T) {
	u := newTestUI()
	u.busy = true
	u.activity = "calling run_shell"

	if !strings.Contains(u.View(), "calling run_shell") {
		t.Error("busy view should show activity")
	}
}

func TestToolCallsAppearInTranscript(t *testing.T) {
	u := newTestUI()
	u.busy = true

	// The loop reports each tool call as it happens.
	u.Update(stepMsg{text: "calling run_shell {\"command\":\"date\"}"})

	got := u.content.String()
	if !strings.Contains(got, "run_shell") {
		t.Errorf("transcript should record the tool the agent used:\n%s", got)
	}
	if !strings.Contains(got, "date") {
		t.Errorf("transcript should record the tool arguments:\n%s", got)
	}
}

var errBoom = &simpleErr{"boom"}

type simpleErr struct{ s string }

func (e *simpleErr) Error() string { return e.s }
