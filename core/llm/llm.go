// Package llm is the model adapter seam. Everything that talks to a model
// talks to the Provider interface below instead, so switching providers is a
// configuration change rather than a code change.
package llm

import "context"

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
}

// Request is one call to a model.
type Request struct {
	Model       string
	Messages    []Message
	Temperature *float64
}

// Response is what a model returned.
type Response struct {
	Content string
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
