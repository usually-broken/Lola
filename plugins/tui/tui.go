// Package tui is the terminal frontend, as a plugin.
//
// It renders a full-screen interface: a LOLA header, a status bar showing the
// mounted plugins and the model, a scrollable transcript of the session, and a
// live view of what the agent is doing while it works.
//
// Unlike a plain output stream, the transcript is a viewport you can scroll
// with the arrow keys, Page Up/Down, or the mouse wheel, so earlier turns stay
// reachable however long the conversation gets.
package tui

import (
	"context"
	"fmt"
	"strings"

	"github.com/charmbracelet/bubbles/spinner"
	"github.com/charmbracelet/bubbles/textarea"
	"github.com/charmbracelet/bubbles/viewport"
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
type stepWatcher interface {
	RunWatched(ctx context.Context, provider llm.Provider, model, task string, onStep func(llm.ToolCall)) (agent.Result, error)
}

// --- styles ---------------------------------------------------------------

var (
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

	program  *tea.Program
	viewport viewport.Model
	content  strings.Builder
	input    textarea.Model
	inputOK  bool
	spin     spinner.Model

	busy     bool
	activity string
}

func (u *ui) Run(_ context.Context, rt frontend.Runtime) error {
	u.rt = rt

	u.spin = spinner.New()
	u.spin.Spinner = spinner.Dot
	u.spin.Style = lipgloss.NewStyle().Foreground(colAccent)

	u.viewport = viewport.New(80, 20)

	u.input = textarea.New()
	u.input.Placeholder = "Ask Lola to do something…"
	u.input.Prompt = ""
	u.input.CharLimit = 0
	u.input.ShowLineNumbers = false
	u.input.Focus()
	u.inputOK = true

	u.append(styleHint.Render("Type a task and press Enter. The agent will use its tools and report back."))
	u.append(styleHint.Render("Scroll with ↑/↓, Page Up/Down, or the mouse wheel. Tab focuses the transcript. Ctrl+C quits."))
	u.append("")

	u.program = tea.NewProgram(u, tea.WithAltScreen(), tea.WithMouseCellMotion())
	_, err := u.program.Run()
	return err
}

// Init is required by tea.Model.
func (u *ui) Init() tea.Cmd { return textarea.Blink }

// append adds a line to the transcript and keeps the viewport at the bottom.
func (u *ui) append(line string) {
	if u.content.Len() > 0 {
		u.content.WriteString("\n")
	}
	u.content.WriteString(line)
	u.viewport.SetContent(u.content.String())
	u.viewport.GotoBottom()
}

// Update handles input and messages.
func (u *ui) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmds []tea.Cmd

	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		u.width, u.height = msg.Width, msg.Height
		u.ready = true
		u.layout()
		return u, nil

	case tea.KeyMsg:
		switch msg.Type {
		case tea.KeyCtrlC:
			return u, tea.Quit
		case tea.KeyEsc:
			return u, tea.Quit
		case tea.KeyTab:
			// Hand focus between the input and the transcript, so the same
			// arrow keys can either move the caret or scroll.
			if u.input.Focused() {
				u.input.Blur()
			} else {
				u.input.Focus()
			}
			return u, nil
		case tea.KeyEnter:
			if u.busy || !u.input.Focused() {
				break
			}
			task := strings.TrimSpace(u.input.Value())
			if task == "" {
				break
			}
			u.input.Reset()
			u.append(styleUser.Render("› " + task))
			u.busy = true
			u.activity = "thinking…"
			return u, tea.Batch(u.spin.Tick, u.runAgent(task))
		}

	case spinner.TickMsg:
		var cmd tea.Cmd
		u.spin, cmd = u.spin.Update(msg)
		cmds = append(cmds, cmd)

	case stepMsg:
		u.activity = msg.text
		// Also write the tool call to the transcript, so the session keeps a
		// record of what the agent actually did, not just how many steps.
		u.append(styleTool.Render("  ↳ " + msg.text))

	case agentDoneMsg:
		u.busy = false
		u.activity = ""
		if msg.err != nil {
			u.append(styleErr.Render("error: " + msg.err.Error()))
			u.append("")
			return u, nil
		}
		for _, line := range strings.Split(strings.TrimSpace(msg.res.Content), "\n") {
			u.append(styleAgent.Render(line))
		}
		u.append(styleTool.Render(fmt.Sprintf("   (%d step%s)", msg.res.Steps, plural(msg.res.Steps))))
		u.append("")
	}

	// The input handles its own keys when focused; the viewport handles
	// scrolling. Both always get a look, so the mouse wheel works regardless.
	var cmd tea.Cmd
	u.input, cmd = u.input.Update(msg)
	cmds = append(cmds, cmd)

	u.viewport, cmd = u.viewport.Update(msg)
	cmds = append(cmds, cmd)

	return u, tea.Batch(cmds...)
}

// layout recomputes the pane sizes for the terminal.
func (u *ui) layout() {
	headerH := lipgloss.Height(u.header())
	statusH := lipgloss.Height(u.status())
	footerH := lipgloss.Height(u.footer())
	bodyH := u.height - headerH - statusH - footerH - 1
	if bodyH < 3 {
		bodyH = 3
	}
	u.viewport.Width = maxInt(20, u.width-4)
	u.viewport.Height = bodyH
	if u.inputOK {
		u.input.SetWidth(maxInt(20, u.width-6))
	}
	u.viewport.SetContent(u.content.String())
}

// runAgent runs one task off the UI goroutine. Each tool call is streamed back
// so the footer shows live activity.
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
	return lipgloss.JoinVertical(lipgloss.Left, u.header(), u.viewport.View(), u.status(), u.footer())
}

// header is the big LOLA banner plus the model line.
func (u *ui) header() string {
	logo := styleLogo.Render("L O L A")
	sub := lipgloss.NewStyle().Foreground(colPale).Render("  an agent harness — everything is a plugin")
	model := lipgloss.NewStyle().Foreground(colLight).Render("  model: " + u.rt.Model)
	return lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(colAccent).
		Padding(0, 1).
		Width(u.width - 4).
		Render(logo + "\n" + sub + "\n" + model)
}

// status shows the mounted plugins, the config, and how far down the transcript
// we are.
func (u *ui) status() string {
	plugins := styleBarHi.Render(strings.Join(u.rt.Plugins, " · "))
	line1 := styleBar.Render("plugins: ") + plugins
	line2 := styleBar.Render("config:  ") + styleBarHi.Render(u.rt.ConfigPath)
	line3 := styleBar.Render("sessions: ") + styleBarHi.Render(u.rt.SessionsDir) +
		styleBar.Render(fmt.Sprintf("   (%d%%)", int(u.viewport.ScrollPercent()*100)))
	return lipgloss.NewStyle().Padding(0, 1).Width(u.width - 2).Render(line1 + "\n" + line2 + "\n" + line3)
}

// footer shows the live activity or the input box.
func (u *ui) footer() string {
	if u.busy {
		line := u.spin.View() + " " + lipgloss.NewStyle().Foreground(colLight).Render(u.activity)
		return lipgloss.NewStyle().Padding(0, 2).Width(u.width - 2).Render(line)
	}
	border := colDim
	if !u.input.Focused() {
		border = colAccent // focused transcript
	}
	return lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(border).
		Padding(0, 1).
		Width(u.width - 4).
		Render(u.input.View())
}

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

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
