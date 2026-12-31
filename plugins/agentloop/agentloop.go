// Package agentloop is the default agent loop, as a plugin.
//
// It drives one task to completion: send the conversation to the model, run
// whatever tools it asks for, feed the results back, and repeat until the model
// answers without calling a tool.
//
// The conversation persists across runs, so a follow-up task is a continuation
// rather than a fresh start. Reset starts over.
package agentloop

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/usually-broken/lola/core"
	"github.com/usually-broken/lola/core/agent"
	"github.com/usually-broken/lola/core/llm"
	"github.com/usually-broken/lola/core/plugin"
	"github.com/usually-broken/lola/core/prompt"
	"github.com/usually-broken/lola/core/session"
	"github.com/usually-broken/lola/core/tools"
)

// DefaultMaxSteps bounds one Run.
const DefaultMaxSteps = 20

func init() {
	plugin.Register("agent_loop", func(d plugin.Deps) (core.Plugin, error) {
		loop := &Plugin{tools: d.Tools, plugins: d.Plugins, prompt: d.Prompt, panes: d.Panes, stopRequested: make(chan struct{})}
		if n, ok := d.Config["toolcap"].(int); ok && n >= 0 {
			loop.toolCap = n
		}
		return loop, nil
	})
}

// Plugin is the agent loop, mounted into the tree like any other plugin.
type Plugin struct {
	tools    *tools.Registry
	maxSteps int

	// toolCap is how many tool rounds one run may go through. Zero means no
	// cap, which is how the loop used to run — and how a stuck loop could eat
	// a session. Adjustable from the interface.
	toolCap int

	// capOf holds the run whose tool count the cap is counting: the cap is per
	// run, not per process, so one long conversation does not cap forever.
	capOf int

	// stopRequested is closed when somebody asks for a stop. Checked between
	// steps; closing it is the whole request, and one Stop is followed by a
	// last no-tools call so the run ends in words.
	stopMu        sync.Mutex
	stopRequested chan struct{}

	conv agent.Conversation

	// prompt is what the model is told first, assembled by whoever is mounted.
	// Nil means nobody is, and the text below is used instead.
	prompt *prompt.Registry
	panes  plugin.Panes

	// plugins is the tree, asked for a session store when one is needed. The
	// loop does not build its own: whoever owns the sessions folder offers one.
	plugins plugin.Plugins

	// store persists the conversation, once it has been found. Nil until then,
	// and stays nil if nothing in the tree keeps sessions — in which case this
	// loop keeps its memory in memory, which is not an error.
	store *session.Store

	// sess is the session being written to, created on the first save.
	sess *session.Session

	// OnStep, if set, is called after each model call with that step's
	// assistant message, so a caller can watch the loop work.
	OnStep func(step int, msg llm.Message)

	// OnSay is called with anything the model says during a run.
	OnSay func(text string)

	// OnDelta is called with each piece of text as it arrives, when the model
	// adapter can stream. OnSay is for a whole sentence before a tool call;
	// this is for the sentence being written.
	OnDelta func(delta string)
}

// Name identifies this plugin.
func (p *Plugin) Name() string { return "agent_loop" }

// About says what this is, so the plugins screen can group it and say what
// it is for rather than only what it is called.
func (p *Plugin) About() plugin.About {
	return plugin.About{
		Kind:  plugin.KindCore,
		What:  "The loop: takes a task, calls the model, runs what it asks for, stops.",
		Vital: true,
	}
}

// toolCapPane is the settings section for the cap. It posts to the web
// frontend's /api/toolcap, which is the same value the loop reads — one knob,
// drawn where the person can reach it.
const paneTitleLoop = "Run safety"

const toolCapPane = `  <h2>Run safety</h2>
  <p>How many tool rounds one run may go through before it wraps up with words.
     Zero means no cap.</p>
  <input id="toolCapInput" type="number" min="0" value="0" inputmode="numeric">
  <button onclick="fetch('/api/toolcap',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({cap:parseInt(document.getElementById('toolCapInput').value||'0')})}).then(r=>r.json()).then(j=>{document.getElementById('toolCapNote').textContent='cap set to '+j.cap})">Save</button>
  <span id="toolCapNote"></span>`

// Setup offers the pane and gives it back when unmounted.
func (p *Plugin) Setup() (func() error, error) {
	if p.panes != nil {
		p.panes.Add(plugin.Pane{Slot: "settings", Title: paneTitleLoop, Order: 30, Body: toolCapPane})
	}
	return func() error {
		if p.panes != nil {
			p.panes.Remove(paneTitleLoop)
		}
		return nil
	}, nil
}

// toolDefs builds the tool list the model is shown from the registry.
func (p *Plugin) toolDefs() []llm.ToolDef {
	names := p.tools.Names()
	defs := make([]llm.ToolDef, 0, len(names))
	for _, name := range names {
		t, ok := p.tools.Get(name)
		if !ok {
			continue
		}
		defs = append(defs, llm.ToolDef{
			Name:        t.Name(),
			Description: t.Description(),
			// Every call carries a reason, so every schema asks for one. Done
			// here rather than in each plugin: a tool written later should not be
			// able to forget.
			Schema: tools.WithWhy(t.Schema()),
		})
	}
	return defs
}

// History returns the conversation so far, whole. The interface shows this;
// the model is sent View(), which may hide a summarised stretch.
func (p *Plugin) History() []llm.Message { return p.conv.Messages() }

// SummaryText is the note standing in for the summarised stretch, and how many
// messages it hides. Empty when nothing is summarised.
//
// The compactor needs the text, not just the count: compacting a conversation
// that has already been compacted has to start from the summary it made, or the
// second summary is written from the raw turns again and the first one's work is
// thrown away.
func (p *Plugin) SummaryText() (int, string) {
	cut, note := p.conv.Summarised()
	if note == nil || cut <= 0 {
		return 0, ""
	}
	return cut, note.Content
}

// Compaction reports what a summary is currently standing in for.
func (p *Plugin) Compaction() (int, time.Time) {
	cut, note := p.conv.Summarised()
	if note == nil || cut <= 0 {
		return 0, time.Time{}
	}
	// The note opens with "[conversation summarised <date>]", written when it was
	// applied; the plugin stores the real time separately, so zero is fine here.
	return cut, time.Time{}
}

// Replace swaps a run of messages for a single one, which is how a summary
// stands in for the conversation it was made from.
//
// It is the only way the conversation is ever rewritten, and it exists so that
// rewriting is something the loop agrees to rather than something another
// plugin does to it.
// Summarise hides everything before at from the model behind one note. The
// messages are kept on disk, so undo is deleting the note — not splicing a run
// of messages back into a list whose positions have moved since.
// Note appends a system message saying something happened. It goes through the
// same save as anything else, so the note survives a restart and the person sees
// it in the transcript rather than only in the moment.
func (p *Plugin) Note(msg llm.Message) error {
	if msg.Role == "" {
		msg.Role = llm.RoleSystem
	}
	p.conv.Append(msg)
	p.persist("")
	return nil
}

func (p *Plugin) Summarise(at int, note llm.Message) error {
	if at <= 0 || at > len(p.conv.Messages()) {
		return fmt.Errorf("agent: cannot summarise up to %d of %d messages", at, len(p.conv.Messages()))
	}
	p.conv.Summarise(at, note)
	p.persist("")
	return nil
}

// Unsummarise shows the whole history again.
func (p *Plugin) Unsummarise() error {
	p.conv.Unsummarise()
	p.persist("")
	return nil
}

// Stop asks the current run to end: the next tool request is declined, the
// conversation is saved, and one last no-tools call lets the model write its
// closing words. Safe to call when nothing is running — the channel is simply
// recreated, so one Stop arms exactly one run.
func (p *Plugin) Stop() {
	p.stopMu.Lock()
	defer p.stopMu.Unlock()
	select {
	case <-p.stopRequested:
		// already armed; a second Stop changes nothing
	default:
		close(p.stopRequested)
	}
}

// stopSignal hands out the channel to watch. It is read under the lock so a
// reset mid-run cannot swap it out from under a select.
func (p *Plugin) stopSignal() chan struct{} {
	p.stopMu.Lock()
	defer p.stopMu.Unlock()
	return p.stopRequested
}

// resetStop re-arms the stop. Without this a closed channel stayed closed for
// good: one Stop, and every run after it declined its first tool call.
func (p *Plugin) resetStop() {
	p.stopMu.Lock()
	defer p.stopMu.Unlock()
	select {
	case <-p.stopRequested:
		p.stopRequested = make(chan struct{})
	default:
	}
}

// SetToolCap changes the cap for the next run. Zero means uncapped.
func (p *Plugin) SetToolCap(n int) { p.toolCap = n }

// ToolCap reports the cap in force for the next run.
func (p *Plugin) ToolCap() int { return p.toolCap }

// SyncSummary re-reads the summary off the session on disk, so a compaction
// made or undone by another process reaches this loop. The gateway keeps its
// own conversation; the panel's button is pressed in the web process, and
// without this the cut stays where it was when this process loaded the session.
//
// It reports whether anything changed.
func (p *Plugin) SyncSummary() bool {
	store := p.sessionStore()
	if store == nil || p.sess == nil || p.sess.ID == "" {
		return false
	}
	sess, err := store.Load(p.sess.ID)
	if err != nil {
		return false
	}
	was, _ := p.conv.Summarised()
	p.sess.SummaryCut, p.sess.SummaryNote = sess.SummaryCut, sess.SummaryNote
	switch {
	case sess.SummaryCut > 0 && sess.SummaryNote != nil:
		p.conv.Summarise(sess.SummaryCut, *sess.SummaryNote)
	default:
		p.conv.Unsummarise()
	}
	now, _ := p.conv.Summarised()
	return was != now
}

// Reset starts a new conversation. The previous session stays on disk.
func (p *Plugin) Reset() {
	p.conv.Reset()
	p.sess = nil
}

// Open takes on an existing conversation, and continues it.
//
// This is how a frontend starts on a session that already exists rather than on a
// blank page: the messages go in, and from then on everything said is added to
// them and saved back under the same id.
//
// The summary is restored too when there is one, because a conversation that was
// compacted continues from its summary, not from the messages the summary already
// stands in for.
func (p *Plugin) Open(store *session.Store, sess *session.Session) error {
	if store == nil || sess == nil {
		return fmt.Errorf("agentloop: nothing to open")
	}

	p.conv.Reset()
	// The summary belongs to the conversation being left, not to this one. Left
	// behind, its cut points past the end of a shorter conversation and the slice
	// in View panics.
	p.conv.ResetSummary()
	p.conv.Append(sess.Messages...)
	if sess.SummaryCut > 0 && sess.SummaryNote != nil {
		p.conv.Summarise(sess.SummaryCut, *sess.SummaryNote)
	}

	p.store = store
	p.sess = sess
	return nil
}

// SessionID returns the ID of the session being written, empty until the first
// save. Useful for a frontend that shows which session is live.
func (p *Plugin) SessionID() string {
	if p.sess == nil {
		return ""
	}
	return p.sess.ID
}

// sessionStore returns the store to keep sessions in: whatever the tree offers,
// asked for once and remembered. Nothing offering one means this loop does not
// persist, which is the honest reading of a config with no sessions plugin.
func (p *Plugin) sessionStore() *session.Store {
	if p.store != nil {
		return p.store
	}
	if keeper, ok := plugin.Find[session.Keeper](p.plugins); ok {
		p.store = keeper.Sessions()
	}
	return p.store
}

// Resume loads a saved session into this loop, so the conversation continues
// where it left off. It replaces whatever is currently in memory.
func (p *Plugin) Resume(id string) error {
	store := p.sessionStore()
	if store == nil {
		return fmt.Errorf("agent: nothing in the tree keeps sessions")
	}
	sess, err := store.Load(id)
	if err != nil {
		return err
	}
	p.sess = sess
	p.conv.Reset()
	p.conv.Append(sess.Messages...)
	// Resume is Open in everything but its name: a conversation that was
	// compacted continues from its summary, not from what the summary hides.
	if sess.SummaryCut > 0 && sess.SummaryNote != nil {
		p.conv.Summarise(sess.SummaryCut, *sess.SummaryNote)
	}
	return nil
}

// persist writes the current conversation to the session store, creating the
// session on first use. A loop with no store is not persisted, and that is not
// an error — it just means this loop keeps its memory in memory.
func (p *Plugin) persist(title string) {
	store := p.sessionStore()
	if store == nil {
		return
	}
	if p.sess == nil {
		p.sess = &session.Session{}
	}
	p.sess.Messages = p.conv.Messages()
	// The cut travels with the conversation. Without this the summary lives in
	// memory only: the panel lists it and the page hides the messages, while the
	// next process to open the session sees summary_cut = 0 and sends the lot.
	p.sess.SummaryCut, p.sess.SummaryNote = p.conv.Summarised()
	if p.sess.Title == "" {
		p.sess.Title = title
	}
	// A failed save must not lose the conversation in memory, so the error is
	// surfaced to the caller only via the session id staying empty. Saving is
	// best-effort by design.
	_ = store.Save(p.sess)
}

// systemPrompt is what the model is told before anything else.
//
// It exists because there was nothing: no instruction about how to talk, and none
// about the one habit that makes a long run bearable — saying what you are about
// to do before you do it. The reason on each call covers approvals; this covers
// the person watching.
const systemPrompt = `You are the agent inside this harness, working for one person who is watching.

Before you call a tool, say a short line in your own words about what you are about to do and why. Not a heading, not a plan — a sentence, the way you would say it aloud. Then make the call.

After a tool returns, say no more than is needed: often nothing, or one line. Do not summarise what the person just watched happen.

Be brief and concrete. Do not pad, do not restate the question, and do not explain what you are about to explain.`

// Run drives one task to completion.
//
// The task is appended to the conversation, so the model sees everything said
// before it. If the model answers with text and no tool call, that is the
// result. If it asks for tools, each is run and its output appended as a tool
// message, and the loop goes round again — up to maxSteps times, after which
// agent.ErrMaxSteps is returned.
func (p *Plugin) Run(ctx context.Context, provider llm.Provider, model string, task string) (agent.Result, error) {
	return p.run(ctx, provider, model, task, nil)
}

// RunWatched is Run, but calls onStep for each tool call as it happens, so a
// frontend can show live activity.
func (p *Plugin) RunWatched(ctx context.Context, provider llm.Provider, model, task string, onStep func(llm.ToolCall)) (agent.Result, error) {
	return p.run(ctx, provider, model, task, onStep)
}

func (p *Plugin) run(ctx context.Context, provider llm.Provider, model, task string, onStep func(llm.ToolCall)) (agent.Result, error) {
	p.resetStop()
	defer p.resetStop()
	// At the front, once: a resumed session must not collect copies of the
	// instruction. The text is asked for each run rather than remembered, so a
	// plugin mounted mid-conversation is in the very next prompt — and one that
	// is unmounted stops being in it.
	instruction := systemPrompt
	if p.prompt != nil {
		if assembled := p.prompt.Text(); assembled != "" {
			instruction = assembled
		}
	}

	existing := p.conv.Messages()
	if len(existing) > 0 && existing[0].Role == llm.RoleSystem {
		existing[0].Content = instruction
	} else if cut, note := p.conv.Summarised(); cut > 0 || note != nil {
		// A summarised conversation must not be rewritten wholesale: the cut
		// is an index into the messages. Append as before rather than lose it.
		p.conv.Append(llm.Message{Role: llm.RoleSystem, Content: instruction})
	} else {
		// The instruction belongs at the front, once, and nowhere else. A session
		// that arrived without one used to get a fresh copy appended every run.
		kept := make([]llm.Message, 0, len(existing))
		for _, m := range existing {
			if m.Role == llm.RoleSystem {
				continue
			}
			kept = append(kept, m)
		}
		p.conv.Reset()
		p.conv.Append(llm.Message{Role: llm.RoleSystem, Content: instruction})
		p.conv.Append(kept...)
	}

	maxSteps := p.maxSteps
	if maxSteps <= 0 {
		maxSteps = DefaultMaxSteps
	}

	// Parts that change every turn go beside the task, not in the system message
	// at the front: the front is what a provider caches, and a clock up there
	// means the cache never hits.
	if p.prompt != nil {
		if tail := p.prompt.Tail(); tail != "" {
			task = task + "\n\n" + tail
		}
	}

	// Append the new task to the conversation rather than starting fresh.
	p.conv.Append(llm.Message{Role: llm.RoleUser, Content: task})
	defs := p.toolDefs()

	for step := 1; step <= maxSteps; step++ {
		req := llm.Request{
			Model: model,
			// View, not Messages: everything before a summary is hidden from the
			// model but kept on disk, so undoing one is a delete rather than a
			// splice into a list whose positions have moved.
			Messages: p.conv.View(),
			Tools:    defs,
		}

		// Stream when the adapter can, so text reaches the person as it is
		// written rather than all at once at the end.
		var (
			resp llm.Response
			err  error
		)
		streamed := false
		sent := time.Now()
		var firstSeen time.Time
		chars := 0
		chunks := 0
		if s, ok := provider.(llm.Streamer); ok {
			resp, err = s.Stream(ctx, req, func(delta string) error {
				if delta == "" {
					return nil
				}
				if firstSeen.IsZero() {
					firstSeen = time.Now()
				}
				chars += len(delta)
				chunks++
				streamed = true
				if p.OnDelta != nil {
					p.OnDelta(delta)
				}
				return nil
			})
		} else {
			resp, err = provider.Complete(ctx, req)
		}
		if err != nil {
			return agent.Result{}, fmt.Errorf("agent: step %d: %w", step, err)
		}

		// Said out loud rather than kept: what the model costs in time is the
		// difference between a harness that feels alive and one that feels dead,
		// and nothing else in here is in a position to measure it.
		plugin.ReportTurn(plugin.Turn{
			Started: sent,
			First:   firstSeen,
			Done:    time.Now(),
			Chars:   chars,
		})

		assistant := llm.Message{
			Role:      llm.RoleAssistant,
			Content:   resp.Content,
			ToolCalls: resp.ToolCalls,
		}
		if !firstSeen.IsZero() {
			timing := &llm.Timing{
				FirstWordMS:  firstSeen.Sub(sent).Milliseconds(),
				Tokens:       resp.Tokens,
				PromptTokens: resp.PromptTokens,
				Chunks:       chunks,
				Model:        model,
				At:           time.Now(),
			}
			// Only a token count the provider gave can make a rate; characters
			// divided by four is a guess, and a guess has no place in a number
			// presented as a measurement.
			if resp.Tokens > 0 {
				timing.TokensPerSecond = float64(resp.Tokens) / time.Since(firstSeen).Seconds()
			}
			assistant.Timing = timing
		}
		p.conv.Append(assistant)

		if p.OnStep != nil {
			p.OnStep(step, assistant)
		}

		// Anything it said on the way to asking for a tool is a message in its
		// own right. The final message is not reported here: it is the answer,
		// and reporting it as well would draw it twice.
		if resp.Content != "" && len(resp.ToolCalls) > 0 && p.OnSay != nil && !streamed {
			p.OnSay(resp.Content)
		}

		// No tool calls means the model is done.
		if len(resp.ToolCalls) == 0 {
			p.persist(title(task))
			return agent.Result{Content: resp.Content, Messages: p.conv.Messages(), Steps: step}, nil
		}

		// The cap counts tool rounds, not steps. Reaching it is not a failure:
		// the loop goes round once more with no tools offered, so the model
		// has to say something with what it has instead of stopping dead.
		if p.toolCap > 0 && step >= p.toolCap {
			if p.OnSay != nil {
				p.OnSay("Tool cap reached — wrapping up without tools.")
			}
			// Answer the calls that were just asked for, or the conversation
			// ends on a tool request with nothing back: the model has no idea
			// what happened and comes back empty, which reads as a silent stop.
			for _, call := range resp.ToolCalls {
				p.conv.Append(llm.Message{
					Role:       llm.RoleTool,
					ToolCallID: call.ID,
					Content:    "Tool cap reached. No more tools on this run.",
				})
			}
			final, ferr := p.providerCall(ctx, provider, model, p.conv.View())
			if ferr != nil {
				p.persist(title(task))
				return agent.Result{Content: resp.Content, Messages: p.conv.Messages(), Steps: step}, nil
			}
			if strings.TrimSpace(final) == "" {
				final = "Stopped there. Nothing else to say."
			}
			p.conv.Append(llm.Message{Role: llm.RoleAssistant, Content: final})
			p.persist(title(task))
			return agent.Result{Content: final, Messages: p.conv.Messages(), Steps: step + 1}, nil
		}

		// Stopping is a request, not a kill: the tool calls are declined, the
		// conversation is saved, and one last no-tools call asks the model to
		// write its closing words on what it had done.
		select {
		case <-p.stopSignal():
			declined := make([]llm.ToolCall, 0, len(resp.ToolCalls))
			for _, call := range resp.ToolCalls {
				p.conv.Append(llm.Message{
					Role:       llm.RoleTool,
					ToolCallID: call.ID,
					Content:    "Stopped by the person. Do not call this tool again.",
				})
				declined = append(declined, call)
				_ = declined
			}
			if p.OnSay != nil {
				p.OnSay("Stopping there — no more tools.")
			}
			final, ferr := p.providerCall(ctx, provider, model, p.conv.View())
			if ferr != nil {
				p.persist(title(task))
				return agent.Result{Content: "", Messages: p.conv.Messages(), Steps: step}, nil
			}
			if strings.TrimSpace(final) == "" {
				final = "Stopped there. Nothing else to say."
			}
			p.conv.Append(llm.Message{Role: llm.RoleAssistant, Content: final})
			p.persist(title(task))
			return agent.Result{Content: final, Messages: p.conv.Messages(), Steps: step + 1}, nil
		default:
		}

		// Run each requested tool and feed the results back.
		for _, call := range resp.ToolCalls {
			if onStep != nil {
				onStep(call)
			}
			p.conv.Append(p.runTool(ctx, call))
		}
	}

	p.persist(title(task))
	return agent.Result{Messages: p.conv.Messages(), Steps: maxSteps}, agent.ErrMaxSteps
}

// providerCall is one model call with the tools taken off, so a stopped or
// capped run ends in words rather than in nothing.
func (p *Plugin) providerCall(ctx context.Context, provider llm.Provider, model string, msgs []llm.Message) (string, error) {
	req := llm.Request{Model: model, Messages: msgs}
	resp, err := provider.Complete(ctx, req)
	if err != nil {
		return "", err
	}
	return resp.Content, nil
}

// title makes a short label from a task, for a session list.
func title(task string) string {
	t := strings.TrimSpace(strings.ReplaceAll(task, "\n", " "))
	if len(t) > 60 {
		return t[:57] + "…"
	}
	return t
}

// runTool runs one tool call and wraps its result as a tool message. A tool
// error is reported to the model as text rather than aborting the run, so the
// model can see what went wrong and try something else.
func (p *Plugin) runTool(ctx context.Context, call llm.ToolCall) llm.Message {
	args := call.Arguments
	if len(args) == 0 {
		args = json.RawMessage("{}")
	}

	out, err := p.tools.Run(ctx, call.Name, args)
	if err != nil {
		out = "error: " + err.Error()
	}
	return llm.Message{
		Role:       llm.RoleTool,
		Content:    out,
		ToolCallID: call.ID,
	}
}

// Watch registers a function called with each step's assistant message, so a
// caller can watch the loop work without knowing what kind of plugin this is.
func (p *Plugin) Watch(onStep agent.StepFunc) {
	p.OnStep = onStep
}

// WatchDelta registers a function called with text as it is generated.
func (p *Plugin) WatchDelta(onDelta func(string)) {
	p.OnDelta = onDelta
}

// WatchSay registers a function called with anything the model says mid-run.
//
// Without it a run is silent until it finishes, which makes a long run look like
// nothing happening — and in voice it means dead air instead of "I'll run the
// date command".
func (p *Plugin) WatchSay(onSay func(string)) {
	p.OnSay = onSay
}

// Assert at compile time that the loop satisfies the seams.
var (
	_ agent.Agent   = (*Plugin)(nil)
	_ agent.Watcher = (*Plugin)(nil)
)
