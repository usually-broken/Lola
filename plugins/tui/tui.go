// Package tui is the terminal frontend, as a plugin.
//
// It renders a full-screen interface: a LOLA header, a status bar showing the
// mounted plugins and the model, a scrolling transcript of the session, and a
// live view of what the agent is doing while it works.
package tui

import (
	"context"
	"fmt"
	"strings"

	"github.com/charmbracelet/bubbles/spinner"
	"github.com/charmbracelet/bubbles/textarea"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/usually-broken/lola/core"
	"github.com/usually-broken/lola/core/agent"
	"github.com/usually-broken/lola/core/frontend"
	"github.com/usually-broken/lola/core/llm"
	"github.com/usually-broken/lola/core/plugin"
)

func init() {
	plugin.Register("tui", func(plugin.Deps) (core.Plugin, error) {
		return &Plugin{}, nil
	})
}

// Plugin is the TUI frontend, mounted into the tree like any other plugin.
type Plugin struct{}

// Name identifies this plugin.
func (p *Plugin) Name() string { return "tui" }

// Setup mounts the plugin.
func (p *Plugin) Setup() (func() error, error) { return func() error { return nil }, nil }

// Frontend returns the seam this plugin contributes: a terminal frontend.
func (p *Plugin) Frontend() frontend.Frontend { return &ui{} }

// stepWatcher is implemented by agent loops that can report their steps live.
// The default loop (plugins/agentloop) implements it.
type stepWatcher interface {
	RunWatched(ctx context.Context, provider llm.Provider, model, task string, onStep func(llm.ToolCall)) (agent.Result, error)
}

// --- styles ---------------------------------------------------------------

var (
	colPanel  = lipgloss.Color("#111a2e")
	colAccent = lipgloss.Color("#2563eb")
	colLight  = lipgloss.Color("#93c5fd")
	colPale   = lipgloss.Color("#dbeafe")
	colDim    = lipgloss.Color("#64748b")
	colText   = lipgloss.Color("#e2e8f0")

	styleLogo = lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color("#ffffff")).
			Background(colAccent).
			Padding(0, 2)

	styleBar   = lipgloss.NewStyle().Foreground(colDim)
	styleBarHi = lipgloss.NewStyle().Foreground(colLight)
	styleUser  = lipgloss.NewStyle().Foreground(colAccent).Bold(true)
	styleAgent = lipgloss.NewStyle().Foreground(colText)
	styleTool  = lipgloss.NewStyle().Foreground(colDim).Italic(true)
	styleErr   = lipgloss.NewStyle().Foreground(lipgloss.Color("#ef4444"))
	styleHint  = lipgloss.NewStyle().Foreground(colDim).Italic(true)
)

// --- messages -------------------------------------------------------------

type agentDoneMsg struct {
	res agent.Result
	err error
}

type stepMsg struct{ text string }

// --- the model ------------------------------------------------------------

type ui struct {
	rt frontend.Runtime

	width, height int
	ready         bool

	program *tea.Program

	input      textarea.Model
	inputReady bool
	spin       spinner.Model
	busy       bool
	scroll     []string
	activity   string
}

func (u *ui) Run(_ context.Context, rt frontend.Runtime) error {
	u.rt = rt
	u.spin = spinner.New()
	u.spin.Spinner = spinner.Dot
	u.spin.Style = lipgloss.NewStyle().Foreground(colAccent)

	u.input = textarea.New()
	u.input.Placeholder = "Ask Lola to do something…"
	u.input.Prompt = ""
	u.input.CharLimit = 0
	u.input.ShowLineNumbers = false
	u.input.Focus()
	u.inputReady = true

	u.scroll = append(u.scroll,
		styleHint.Render("Type a task and press Enter. The agent will use its tools and report back."),
		styleHint.Render("Ctrl+C to quit."),
		"",
	)

	u.program = tea.NewProgram(u, tea.WithAltScreen())
	_, err := u.program.Run()
	return err
}

// Init is required by tea.Model.
func (u *ui) Init() tea.Cmd { return textarea.Blink }

// Update handles input and messages.
func (u *ui) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		u.width, u.height = msg.Width, msg.Height
		u.ready = true
		if u.inputReady {
			u.input.SetWidth(msg.Width - 6)
		}
		return u, nil

	case tea.KeyMsg:
		switch msg.Type {
		case tea.KeyCtrlC, tea.KeyEsc:
			return u, tea.Quit
		case tea.KeyEnter:
			if u.busy {
				return u, nil
			}
			task := strings.TrimSpace(u.input.Value())
			if task == "" {
				return u, nil
			}
			u.input.Reset()
			u.scroll = append(u.scroll, styleUser.Render("› "+task))
			u.busy = true
			u.activity = "thinking…"
			return u, tea.Batch(u.spin.Tick, u.runAgent(task))
		}

	case spinner.TickMsg:
		var cmd tea.Cmd
		u.spin, cmd = u.spin.Update(msg)
		return u, cmd

	case stepMsg:
		u.activity = msg.text
		return u, nil

	case agentDoneMsg:
		u.busy = false
		u.activity = ""
		if msg.err != nil {
			u.scroll = append(u.scroll, styleErr.Render("error: "+msg.err.Error()), "")
			return u, nil
		}
		for _, line := range strings.Split(strings.TrimSpace(msg.res.Content), "\n") {
			u.scroll = append(u.scroll, styleAgent.Render(line))
		}
		u.scroll = append(u.scroll, styleTool.Render(fmt.Sprintf(
			"   (%d step%s)", msg.res.Steps, plural(msg.res.Steps))), "")
		return u, nil
	}

	var cmd tea.Cmd
	u.input, cmd = u.input.Update(msg)
	return u, cmd
}

// runAgent runs one task off the UI goroutine. When the mounted loop supports
// it, each tool call is streamed back so the footer shows live activity.
func (u *ui) runAgent(task string) tea.Cmd {
	return func() tea.Msg {
		ctx := context.Background()
		report := func(call llm.ToolCall) {
			u.program.Send(stepMsg{text: fmt.Sprintf("calling %s %s", call.Name, compact(string(call.Arguments)))})
		}

		if watcher, ok := u.rt.Agent.(stepWatcher); ok {
			res, err := watcher.RunWatched(ctx, u.rt.Provider, u.rt.Model, task, report)
			return agentDoneMsg{res: res, err: err}
		}

		res, err := u.rt.Agent.Run(ctx, u.rt.Provider, u.rt.Model, task)
		return agentDoneMsg{res: res, err: err}
	}
}

// View renders the whole screen.
func (u *ui) View() string {
	if !u.ready {
		return "loading…"
	}

	header := u.header()
	status := u.status()
	footer := u.footer()

	bodyHeight := u.height - lipgloss.Height(header) - lipgloss.Height(status) - lipgloss.Height(footer) - 1
	if bodyHeight < 3 {
		bodyHeight = 3
	}
	body := u.body(bodyHeight)

	return lipgloss.JoinVertical(lipgloss.Left, header, body, status, footer)
}

// header is the big LOLA banner plus the model line.
func (u *ui) header() string {
	logo := styleLogo.Render("L O L A")
	sub := lipgloss.NewStyle().Foreground(colPale).Render("  an agent harness — everything is a plugin")
	model := lipgloss.NewStyle().Foreground(colLight).Render("  model: " + u.rt.Model)

	left := logo + "\n" + sub + "\n" + model
	return lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(colAccent).
		Padding(0, 1).
		Width(u.width - 4).
		Render(left)
}

// status shows the mounted plugins and where the tree came from.
func (u *ui) status() string {
	plugins := styleBarHi.Render(strings.Join(u.rt.Plugins, " · "))
	line := styleBar.Render("plugins: ") + plugins
	cfg := styleBar.Render("config:  ") + styleBarHi.Render(u.rt.ConfigPath)
	return lipgloss.NewStyle().Padding(0, 1).Width(u.width - 2).Render(line + "\n" + cfg)
}

// footer shows the live activity or the input box.
func (u *ui) footer() string {
	if u.busy {
		line := u.spin.View() + " " + lipgloss.NewStyle().Foreground(colLight).Render(u.activity)
		return lipgloss.NewStyle().Padding(0, 2).Width(u.width - 2).Render(line)
	}
	return lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(colDim).
		Padding(0, 1).
		Width(u.width - 4).
		Render(u.input.View())
}

// body is the scrolling transcript, clipped to the available height.
func (u *ui) body(height int) string {
	lines := u.scroll
	if len(lines) > height {
		lines = lines[len(lines)-height:]
	}
	return lipgloss.NewStyle().
		Padding(0, 2).
		Width(u.width - 2).
		Height(height).
		Render(strings.Join(lines, "\n"))
}

// compact shortens an argument blob for the activity line.
func compact(s string) string {
	s = strings.ReplaceAll(s, "\n", " ")
	if len(s) > 60 {
		return s[:57] + "…"
	}
	return s
}

func plural(n int) string {
	if n == 1 {
		return ""
	}
	return "s"
}
