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

	"github.com/usually-broken/lola/core"
	"github.com/usually-broken/lola/core/agent"
	"github.com/usually-broken/lola/core/llm"
	"github.com/usually-broken/lola/core/plugin"
	"github.com/usually-broken/lola/core/tools"
)

// DefaultMaxSteps bounds one Run.
const DefaultMaxSteps = 20

func init() {
	plugin.Register("agent_loop", func(d plugin.Deps) (core.Plugin, error) {
		return &Plugin{tools: d.Tools}, nil
	})
}

// Plugin is the agent loop, mounted into the tree like any other plugin.
type Plugin struct {
	tools    *tools.Registry
	maxSteps int
	conv     agent.Conversation

	// OnStep, if set, is called after each model call with that step's
	// assistant message, so a caller can watch the loop work.
	OnStep func(step int, msg llm.Message)
}

// Name identifies this plugin.
func (p *Plugin) Name() string { return "agent_loop" }

// Setup mounts the plugin. The loop needs nothing set up.
func (p *Plugin) Setup() (func() error, error) { return func() error { return nil }, nil }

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
			Schema:      t.Schema(),
		})
	}
	return defs
}

// History returns the conversation so far.
func (p *Plugin) History() []llm.Message { return p.conv.Messages() }

// Reset starts a new conversation.
func (p *Plugin) Reset() { p.conv.Reset() }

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
	maxSteps := p.maxSteps
	if maxSteps <= 0 {
		maxSteps = DefaultMaxSteps
	}

	// Append the new task to the conversation rather than starting fresh.
	p.conv.Append(llm.Message{Role: llm.RoleUser, Content: task})
	defs := p.toolDefs()

	for step := 1; step <= maxSteps; step++ {
		resp, err := provider.Complete(ctx, llm.Request{
			Model:    model,
			Messages: p.conv.Messages(),
			Tools:    defs,
		})
		if err != nil {
			return agent.Result{}, fmt.Errorf("agent: step %d: %w", step, err)
		}

		assistant := llm.Message{
			Role:      llm.RoleAssistant,
			Content:   resp.Content,
			ToolCalls: resp.ToolCalls,
		}
		p.conv.Append(assistant)

		if p.OnStep != nil {
			p.OnStep(step, assistant)
		}

		// No tool calls means the model is done.
		if len(resp.ToolCalls) == 0 {
			return agent.Result{Content: resp.Content, Messages: p.conv.Messages(), Steps: step}, nil
		}

		// Run each requested tool and feed the results back.
		for _, call := range resp.ToolCalls {
			if onStep != nil {
				onStep(call)
			}
			p.conv.Append(p.runTool(ctx, call))
		}
	}

	return agent.Result{Messages: p.conv.Messages(), Steps: maxSteps}, agent.ErrMaxSteps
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

// Assert at compile time that the loop satisfies the seam.
var _ agent.Agent = (*Plugin)(nil)
