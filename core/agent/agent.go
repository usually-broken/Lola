// Package agent is the agent seam. An agent takes a task and drives it to
// completion against a model and a set of tools.
//
// The seam is deliberately thin: the default loop lives in a plugin
// (plugins/agentloop), so a different loop can replace it. A root has to exist
// for the tree to plug into; this interface is that root, not the loop itself.
package agent

import (
	"context"
	"errors"

	"github.com/usually-broken/lola/core/llm"
)

// ErrMaxSteps is returned when a task runs longer than the step budget without
// the model finishing. It stops a looping model from running forever.
var ErrMaxSteps = errors.New("agent: reached the maximum number of steps")

// Result is what a run produced.
type Result struct {
	// Content is the model's final answer, with no tool call attached.
	Content string

	// Messages is the entire conversation, including every tool call and
	// result, in order.
	Messages []llm.Message

	// Steps is how many model calls the run took.
	Steps int
}

// Agent drives a task to completion. It is given the model adapter for the run,
// because the adapter is itself a plugin mounted elsewhere in the tree.
type Agent interface {
	// Run drives one task to completion against the given model adapter.
	Run(ctx context.Context, provider llm.Provider, model string, task string) (Result, error)
}
