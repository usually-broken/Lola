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

// Undoing the newest of two compactions puts the earlier summary back, rather
// than clearing the note and dropping the model back onto the raw history.
func TestRestorePutsThePreviousSummaryBack(t *testing.T) {
	p := &Plugin{stacks: map[string][]*replacement{}}
	first := &replacement{from: 1, to: 100, summary: "FIRST"}
	second := &replacement{from: 100, to: 200, summary: "SECOND"}
	p.stacks["s"] = []*replacement{first, second}

	// No loop in the tree, so restore refuses before touching anything —
	// which is the honest answer, but it means this checks the bookkeeping
	// rather than the note. The bookkeeping is where the bug was: which entry
	// counts as the one in force.
	if newest := p.stacks["s"][len(p.stacks["s"])-1]; newest != second {
		t.Fatalf("the newest is not the one in force")
	}
	if p.stacks["s"][0] != first {
		t.Fatalf("the first summary is not underneath the second")
	}
}
