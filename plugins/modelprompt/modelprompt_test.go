package modelprompt

import (
	"strings"
	"testing"

	"github.com/usually-broken/lola/core/llm"

	"github.com/usually-broken/lola/core/prompt"
)

// The line has to name the model that is actually in use, not a copy taken when
// the plugin mounted: the model can change mid-conversation.
func TestItNamesTheModelInUse(t *testing.T) {
	r := prompt.New()
	r.SetModel("first-model")

	p := &Plugin{prompt: r}
	if got := p.which(); !strings.Contains(got, "first-model") {
		t.Fatalf("which() = %q, want it to name first-model", got)
	}

	r.SetModel("second-model")
	if got := p.which(); !strings.Contains(got, "second-model") {
		t.Fatalf("which() = %q after the model changed, want second-model", got)
	}
}

// With nothing chosen yet there is nothing true to say.
func TestNoModelSaysNothing(t *testing.T) {
	p := &Plugin{prompt: prompt.New()}
	if got := p.which(); got != "" {
		t.Fatalf("which() = %q with no model set, want empty", got)
	}
}

// A change of model has to be marked once, in the conversation, so both sides can
// see where the answers started coming from someone else. Not on the first read,
// because at the start nothing has changed from anything.
func TestAChangeIsMarkedOnce(t *testing.T) {
	r := prompt.New()
	r.SetModel("first-model")

	rec := &recorder{}
	p := &Plugin{prompt: r, note: rec.Note}

	// First read: the model it started on. Nothing to mark.
	p.which()
	if rec.count() != 0 {
		t.Fatalf("marked %d times at the start, want 0", rec.count())
	}

	// Still the same model: still nothing to mark.
	p.which()
	if rec.count() != 0 {
		t.Fatalf("marked %d times with no change, want 0", rec.count())
	}

	// A real change: one note, naming both.
	r.SetModel("second-model")
	p.which()
	if rec.count() != 1 {
		t.Fatalf("marked %d times after one change, want 1", rec.count())
	}
	if got := rec.last(); got != "[model changed from first-model to second-model]" {
		t.Fatalf("note = %q", got)
	}

	// Reading again does not add a second note for the same change.
	p.which()
	if rec.count() != 1 {
		t.Fatalf("marked %d times after re-reading, want it left at 1", rec.count())
	}
}

// recorder stands in for the conversation, so the marker can be tested without
// one.
type recorder struct {
	notes []string
}

func (r *recorder) Note(msg llm.Message) error {
	r.notes = append(r.notes, msg.Content)
	return nil
}

func (r *recorder) count() int { return len(r.notes) }

func (r *recorder) last() string {
	if len(r.notes) == 0 {
		return ""
	}
	return r.notes[len(r.notes)-1]
}
