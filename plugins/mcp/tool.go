package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
)

// Tool is one tool offered by an MCP server, seen by the harness as an ordinary
// tool. Nothing downstream — the loop, the gate, the page — needs to know it
// came from somewhere else.
type Tool struct {
	server *Server
	spec   ToolSpec
	name   string
}

// Name is what the model calls: the server's name in front of the tool's, so
// two servers offering the same tool name cannot collide.
func (t *Tool) Name() string { return t.name }

// Description tells the model what the tool does, as the server wrote it.
func (t *Tool) Description() string { return t.spec.Description }

// Schema is the tool's arguments, exactly as the server gave them.
func (t *Tool) Schema() json.RawMessage { return t.spec.InputSchema }

// Run asks the server to run the tool and returns what it answers.
//
// A tool that fails is a fact about the call, not about the harness: the text
// comes back to the model so it can read it and try something else. A protocol
// error — an unknown method, a dead server — is a real error.
func (t *Tool) Run(ctx context.Context, args json.RawMessage) (string, error) {
	if len(args) == 0 {
		args = json.RawMessage("{}")
	}

	var parsed map[string]any
	if err := json.Unmarshal(args, &parsed); err != nil {
		return "", fmt.Errorf("%s: bad arguments: %w", t.name, err)
	}

	// The harness requires a "why" on every tool call, and an MCP server never
	// asked for one. It validates its arguments strictly and rejects the extra
	// field, so it comes off here: the reason is for the person, not for the
	// server.
	delete(parsed, "why")

	result, err := t.server.call(ctx, "tools/call", map[string]any{
		"name":      t.spec.Name,
		"arguments": parsed,
	})
	if err != nil {
		return "", err
	}

	// The content is a list of blocks. Text is the only kind a model can read
	// as words, and it is what nearly every tool returns.
	var body struct {
		Content []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"content"`
		IsError bool `json:"isError"`
	}
	if err := json.Unmarshal(result, &body); err != nil {
		// Not the shape expected: hand the model what came back rather than
		// failing, because something readable is better than nothing.
		return string(result), nil
	}

	parts := make([]string, 0, len(body.Content))
	for _, c := range body.Content {
		if c.Text != "" {
			parts = append(parts, c.Text)
		}
	}
	out := strings.Join(parts, "\n")
	if body.IsError && out == "" {
		out = "the tool reported an error"
	}
	return out, nil
}
