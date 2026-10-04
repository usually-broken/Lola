package agent

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/usually-broken/lola/core/llm"
	"github.com/usually-broken/lola/core/tools"
)

// scriptedProvider replays a fixed list of responses, one per Complete call,
// so the loop can be driven through a whole task without a model.
type scriptedProvider struct {
	name      string
	responses []llm.Response
	calls     int
	lastReq   llm.Request

	// repeat makes the final response repeat forever, for tests that need a
	// model which never finishes.
	repeat bool
}

func (s *scriptedProvider) Name() string { return s.name }

func (s *scriptedProvider) Complete(_ context.Context, req llm.Request) (llm.Response, error) {
	s.lastReq = req
	if s.calls >= len(s.responses) {
		if s.repeat && len(s.responses) > 0 {
			return s.responses[len(s.responses)-1], nil
		}
		return llm.Response{Content: "done"}, nil
	}
	resp := s.responses[s.calls]
	s.calls++
	return resp, nil
}

// echoTool is a tool that returns a fixed string, to prove the loop runs what
// the model asks for.
type echoTool struct{ out string }

func (e *echoTool) Name() string            { return "echo" }
func (e *echoTool) Description() string     { return "echoes" }
func (e *echoTool) Schema() json.RawMessage { return json.RawMessage(`{"type":"object"}`) }
func (e *echoTool) Run(context.Context, json.RawMessage) (string, error) {
	return e.out, nil
}

func newRegistry(t *testing.T, ts ...tools.Tool) *tools.Registry {
	t.Helper()
	r := tools.New()
	for _, tool := range ts {
		if _, err := r.Register(tool); err != nil {
			t.Fatalf("Register %s: %v", tool.Name(), err)
		}
	}
	return r
}

func TestRunFinishesWhenModelAnswersWithoutTool(t *testing.T) {
	p := &scriptedProvider{responses: []llm.Response{{Content: "all done"}}}
	loop := New(Options{Provider: p, Tools: tools.New()})

	res, err := loop.Run(context.Background(), "m", "do nothing")
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if res.Content != "all done" {
		t.Fatalf("content = %q, want %q", res.Content, "all done")
	}
	if res.Steps != 1 {
		t.Fatalf("steps = %d, want 1", res.Steps)
	}
}

func TestRunExecutesToolThenFinishes(t *testing.T) {
	p := &scriptedProvider{responses: []llm.Response{
		{
			ToolCalls: []llm.ToolCall{{ID: "call-1", Name: "echo", Arguments: json.RawMessage(`{}`)}},
		},
		{Content: "finished"},
	}}
	loop := New(Options{Provider: p, Tools: newRegistry(t, &echoTool{out: "tool ran"})})

	res, err := loop.Run(context.Background(), "m", "use the tool")
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if res.Content != "finished" {
		t.Fatalf("content = %q, want %q", res.Content, "finished")
	}
	if res.Steps != 2 {
		t.Fatalf("steps = %d, want 2", res.Steps)
	}

	// The tool result must be in the conversation, as a tool message tied to
	// the call id.
	var found bool
	for _, m := range res.Messages {
		if m.Role == llm.RoleTool && m.ToolCallID == "call-1" && m.Content == "tool ran" {
			found = true
		}
	}
	if !found {
		t.Fatalf("tool result not found in conversation: %+v", res.Messages)
	}
}

func TestRunAdvertisesRegisteredTools(t *testing.T) {
	p := &scriptedProvider{responses: []llm.Response{{Content: "ok"}}}
	loop := New(Options{Provider: p, Tools: newRegistry(t, &echoTool{})})

	if _, err := loop.Run(context.Background(), "m", "hi"); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if len(p.lastReq.Tools) != 1 || p.lastReq.Tools[0].Name != "echo" {
		t.Fatalf("tools advertised = %+v, want [echo]", p.lastReq.Tools)
	}
}

func TestRunReportsToolErrorsToTheModel(t *testing.T) {
	p := &scriptedProvider{responses: []llm.Response{
		{ToolCalls: []llm.ToolCall{{ID: "c", Name: "missing", Arguments: json.RawMessage(`{}`)}}},
		{Content: "recovered"},
	}}
	loop := New(Options{Provider: p, Tools: tools.New()})

	res, err := loop.Run(context.Background(), "m", "call a tool that does not exist")
	if err != nil {
		t.Fatalf("Run: %v", err)
	}

	var reported bool
	for _, m := range res.Messages {
		if m.Role == llm.RoleTool && strings.HasPrefix(m.Content, "error:") {
			reported = true
		}
	}
	if !reported {
		t.Fatalf("tool error was not reported to the model: %+v", res.Messages)
	}
}

func TestRunStopsAtMaxSteps(t *testing.T) {
	// A model that always asks for a tool and never finishes.
	p := &scriptedProvider{
		responses: []llm.Response{
			{ToolCalls: []llm.ToolCall{{ID: "c", Name: "echo", Arguments: json.RawMessage(`{}`)}}},
		},
		repeat: true,
	}
	loop := New(Options{
		Provider: p,
		Tools:    newRegistry(t, &echoTool{}),
		MaxSteps: 3,
	})

	_, err := loop.Run(context.Background(), "m", "loop forever")
	if !errors.Is(err, ErrMaxSteps) {
		t.Fatalf("err = %v, want ErrMaxSteps", err)
	}
}

func TestOnStepReportsProgress(t *testing.T) {
	p := &scriptedProvider{responses: []llm.Response{
		{ToolCalls: []llm.ToolCall{{ID: "c", Name: "echo", Arguments: json.RawMessage(`{}`)}}},
		{Content: "done"},
	}}
	loop := New(Options{Provider: p, Tools: newRegistry(t, &echoTool{})})

	var steps []int
	loop.OnStep = func(n int, _ llm.Message) { steps = append(steps, n) }

	if _, err := loop.Run(context.Background(), "m", "go"); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if len(steps) != 2 || steps[0] != 1 || steps[1] != 2 {
		t.Fatalf("steps reported = %v, want [1 2]", steps)
	}
}
