package compact

import (
	"strings"
	"testing"

	"github.com/usually-broken/lola/core/llm"
)

// render labels each turn with who said it. Without the label the transcript is
// one undifferentiated block, and "keep who said what" asks the model for
// something it cannot see.
func TestRenderLabelsWhoSpoke(t *testing.T) {
	out := render([]llm.Message{
		{Role: llm.RoleUser, Content: "hello"},
		{Role: llm.RoleAssistant, Content: "hi"},
		{Role: llm.RoleTool, Content: "output"},
	})

	for _, want := range []string{"THEM: hello", "THE AGENT: hi", "TOOL OUTPUT: output"} {
		if !strings.Contains(out, want) {
			t.Errorf("render output does not contain %q:\n%s", want, out)
		}
	}
}

// The instruction keeps every heading, so the model cannot drop a section and
// lose everything it would have held.
func TestSummaryInstructionKeepsItsSections(t *testing.T) {
	for _, heading := range []string{
		"## What is open",
		"## What we are doing",
		"## Rules and constraints",
		"## Done",
		"## Answered",
		"## Where things stand",
		"## Not certain",
		"## How it read",
	} {
		if !strings.Contains(summaryInstruction, heading) {
			t.Errorf("the compaction instruction has lost %q", heading)
		}
	}
}
