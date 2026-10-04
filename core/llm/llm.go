// Package llm is the model adapter seam. Everything that talks to a model
// talks to the Provider interface below instead, so switching providers is a
// configuration change rather than a code change.
package llm

import (
	"context"
	"encoding/json"
)

// Role identifies who produced a message.
type Role string

const (
	RoleSystem    Role = "system"
	RoleUser      Role = "user"
	RoleAssistant Role = "assistant"
	RoleTool      Role = "tool"
)

// Message is one entry in the conversation sent to a model.
type Message struct {
	Role    Role   `json:"role"`
	Content string `json:"content"`

	// ToolCalls is set on an assistant message when the model asked for one
	// or more tools to run.
	ToolCalls []ToolCall `json:"tool_calls,omitempty"`

	// ToolCallID is set on a tool message to say which call it answers.
	ToolCallID string `json:"tool_call_id,omitempty"`
}

// ToolCall is a model's request to run one tool.
type ToolCall struct {
	// ID identifies the call so its result can be matched back to it.
	ID string `json:"id"`

	// Name is the tool the model wants to run.
	Name string `json:"name"`

	// Arguments is the raw JSON the model supplied for the tool.
	Arguments json.RawMessage `json:"arguments"`
}

// ToolDef describes one tool to the model so it knows the tool exists and how
// to call it.
type ToolDef struct {
	Name        string          `json:"name"`
	Description string          `json:"description"`
	Schema      json.RawMessage `json:"schema"`
}

// Request is one call to a model.
type Request struct {
	Model       string
	Messages    []Message
	Tools       []ToolDef
	Temperature *float64
}

// Response is what a model returned.
type Response struct {
	// Content is the model's text, which may be empty when it called tools.
	Content string

	// ToolCalls is what the model wants run, if anything.
	ToolCalls []ToolCall
}

// Provider is the seam. A provider answers a Request with a Response. Every
// concrete model adapter — Ollama today, a hosted API tomorrow — implements
// exactly this, and consumers never know which one they got.
type Provider interface {
	// Complete sends the conversation to the model and returns its reply.
	Complete(ctx context.Context, req Request) (Response, error)

	// Name identifies the provider in logs and configuration.
	Name() string
}
