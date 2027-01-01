// Package external: the proxy tool.
//
// A tool from a plugin process has to look to the harness exactly like one
// written in Go, because nothing downstream — the agent loop, the gate, the
// interface — should have to know the difference. This file is that lie, told
// cleanly: a Tool whose Run is a question asked down a pipe.
package external

import (
	"context"
	"encoding/json"
	"fmt"
)

// Tool is one tool offered by an external plugin, as the harness sees it.
type Tool struct {
	proc *Process
	spec ToolSpec
}

// Tools wraps every tool a started plugin offers.
func (p *Process) Tools() []*Tool {
	out := make([]*Tool, 0, len(p.hand.Tools))
	for _, spec := range p.hand.Tools {
		out = append(out, &Tool{proc: p, spec: spec})
	}
	return out
}

// Name is the identifier the model calls.
func (t *Tool) Name() string { return t.spec.Name }

// Description tells the model what the tool does.
func (t *Tool) Description() string { return t.spec.Description }

// Schema is the tool's arguments, exactly as the plugin gave them.
func (t *Tool) Schema() json.RawMessage { return t.spec.Schema }

// Run asks the plugin to run the tool and returns what it answers.
//
// A plugin that fails returns an error, which the agent loop feeds back to the
// model rather than treating as fatal: a tool that cannot do a thing is a fact
// about the call, not about the harness.
func (t *Tool) Run(ctx context.Context, args json.RawMessage) (string, error) {
	result, err := t.proc.Call(ctx, t.spec.Name, args)
	if err != nil {
		return "", fmt.Errorf("%s: %w", t.spec.Name, err)
	}
	return result, nil
}
