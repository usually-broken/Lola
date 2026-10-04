// Package agent is the agent loop seam. A loop drives one task to completion:
// send the conversation to the model, run whatever tools it asks for, feed the
// results back, and repeat until the model answers without calling a tool.
//
// The loop is a plugin like everything else. It holds only the llm.Provider
// and tools.Registry seams, so either can be swapped underneath it without the
// loop changing.
package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/usually-broken/lola/core/llm"
	"github.com/usually-broken/lola/core/tools"
)

// ErrMaxSteps is returned when a task runs longer than the step budget without
// the model finishing. It stops a looping model from running forever.
var ErrMaxSteps = errors.New("agent: reached the maximum number of steps")

// DefaultMaxSteps bounds one Run.
const DefaultMaxSteps = 20

// Loop drives a task against a model and a tool registry.
type Loop struct {
	provider llm.Provider
	tools    *tools.Registry
	maxSteps int

	// OnStep, if set, is called after each model call with that step's
	// assistant message, so a caller can watch the loop work.
	OnStep func(step int, msg llm.Message)
}

// Options configures a Loop.
type Options struct {
	Provider llm.Provider
	Tools    *tools.Registry

	// MaxSteps overrides DefaultMaxSteps when greater than zero.
	MaxSteps int
}

// New returns a Loop wired to a provider and a tool registry.
func New(opts Options) *Loop {
	maxSteps := opts.MaxSteps
	if maxSteps <= 0 {
		maxSteps = DefaultMaxSteps
	}
	return &Loop{
		provider: opts.Provider,
		tools:    opts.Tools,
		maxSteps: maxSteps,
	}
}

// Result is what a Run produced.
type Result struct {
	// Content is the model's final answer, with no tool call attached.
	Content string

	// Messages is the entire conversation, including every tool call and
	// result, in order.
	Messages []llm.Message

	// Steps is how many model calls the run took.
	Steps int
}

// toolDefs builds the tool list the model is shown from the registry.
func (l *Loop) toolDefs() []llm.ToolDef {
	names := l.tools.Names()
	defs := make([]llm.ToolDef, 0, len(names))
	for _, name := range names {
		t, ok := l.tools.Get(name)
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

// Run drives one task to completion.
//
// It sends the conversation to the model. If the model answers with text and
// no tool call, that is the result. If it asks for tools, each is run and its
// output appended as a tool message, and the loop goes round again — up to
// maxSteps times, after which ErrMaxSteps is returned.
func (l *Loop) Run(ctx context.Context, model string, task string) (Result, error) {
	msgs := []llm.Message{{Role: llm.RoleUser, Content: task}}
	defs := l.toolDefs()

	for step := 1; step <= l.maxSteps; step++ {
		resp, err := l.provider.Complete(ctx, llm.Request{
			Model:    model,
			Messages: msgs,
			Tools:    defs,
		})
		if err != nil {
			return Result{}, fmt.Errorf("agent: step %d: %w", step, err)
		}

		assistant := llm.Message{
			Role:      llm.RoleAssistant,
			Content:   resp.Content,
			ToolCalls: resp.ToolCalls,
		}
		msgs = append(msgs, assistant)

		if l.OnStep != nil {
			l.OnStep(step, assistant)
		}

		// No tool calls means the model is done.
		if len(resp.ToolCalls) == 0 {
			return Result{Content: resp.Content, Messages: msgs, Steps: step}, nil
		}

		// Run each requested tool and feed the results back.
		for _, call := range resp.ToolCalls {
			msgs = append(msgs, l.runTool(ctx, call))
		}
	}

	return Result{Messages: msgs, Steps: l.maxSteps}, ErrMaxSteps
}

// runTool runs one tool call and wraps its result as a tool message. A tool
// error is reported to the model as text rather than aborting the run, so the
// model can see what went wrong and try something else.
func (l *Loop) runTool(ctx context.Context, call llm.ToolCall) llm.Message {
	args := call.Arguments
	if len(args) == 0 {
		args = json.RawMessage("{}")
	}

	out, err := l.tools.Run(ctx, call.Name, args)
	if err != nil {
		out = "error: " + err.Error()
	}
	return llm.Message{
		Role:       llm.RoleTool,
		Content:    out,
		ToolCallID: call.ID,
	}
}
