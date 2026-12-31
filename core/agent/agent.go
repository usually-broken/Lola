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
	"time"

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
	// result, in order. In a continuing conversation this is the whole
	// history, not just this run's exchanges.
	Messages []llm.Message

	// Steps is how many model calls this run took.
	Steps int
}

// Agent drives a task to completion. It is given the model adapter for the run,
// because the adapter is itself a plugin mounted elsewhere in the tree.
type Agent interface {
	// Run drives one task to completion against the given model adapter.
	//
	// On a conversation-carrying agent, the task is appended to the existing
	// history, so a follow-up sees what came before.
	Run(ctx context.Context, provider llm.Provider, model string, task string) (Result, error)

	// History returns the conversation so far, so a frontend can render it.
	History() []llm.Message

	// Reset starts a new conversation, discarding the history.
	Reset()

	// SessionID is which conversation is open, or empty for one that is not
	// being kept. Plugins that remember something about a conversation use it
	// as the key, so switching sessions does not show them someone else's.
	SessionID() string

	// Compaction reports how many messages a summary is hiding and when it was
	// made, or 0 and zero time when nothing is summarised. History stays whole
	// for the interface; this is how a plugin asks whether the model is seeing
	// a shortened conversation.
	Compaction() (hidden int, made time.Time)

	// Resume loads a saved session by id, replacing the current conversation.
	// A loop with no session store returns an error.
	Resume(id string) error
}

// StepFunc is told about one step of a run: the model's reply, which either
// calls tools or ends the run.
type StepFunc func(step int, msg llm.Message)

// Watcher is an agent that can report its steps as it works, so a caller can
// show the loop running rather than only its answer.
//
// Deliberately optional. Watching is not part of driving a task, so an agent
// that cannot report its steps is still a perfectly good agent — a caller that
// wants to watch says so by asking for this interface, and takes no for an
// answer.
type Watcher interface {
	// Watch registers a function to be called with each step's assistant
	// message, including the steps that call no tools.
	Watch(onStep StepFunc)
}

// Conversation carries the messages of a session across runs, so a follow-up
// task is a continuation rather than a fresh start.
//
// It is a plain value, not a plugin: an agent owns one, and other agents with
// the same need use the same type. Keeping it here means "what a conversation
// is" has one definition rather than one per loop.
type Conversation struct {
	messages []llm.Message

	// cut is where the summarised stretch ends. Everything before it is kept on
	// disk and off the wire: the model sees one summary note instead, and undo
	// is deleting the note rather than splicing messages back into a list whose
	// indices have moved. Nothing is ever lost, so undoing twice cannot scramble
	// the order.
	cut int
	// note is the summary message standing in for everything before cut.
	note *llm.Message
}

// Summarised reports how many messages the summary is standing in for, and the
// note itself.
func (c *Conversation) Summarised() (int, *llm.Message) { return c.cut, c.note }

// View is what the model is sent: the summary note, then everything after the
// summarised stretch. The full history stays in Messages, for the interface and
// for the record.
func (c *Conversation) View() []llm.Message {
	// A cut past the end of the conversation is a leftover from a longer one —
	// switching sessions leaves it behind if the new one has no summary of its
	// own. Slicing to there panics, so an out-of-range cut is treated as no cut.
	if c.note == nil || c.cut <= 0 || c.cut >= len(c.messages) {
		return c.messages
	}
	out := make([]llm.Message, 0, len(c.messages)-c.cut+2)
	// The instruction goes first, always. It sits at position 0, which is before
	// any cut — so dropping everything above the cut dropped the whole prompt
	// with it, clock and memory and all, and the model ran with nothing but the
	// summary note. A summarised session is the one place this mattered and the
	// one place it was happening.
	if len(c.messages) > 0 && c.messages[0].Role == llm.RoleSystem && c.cut > 0 {
		out = append(out, c.messages[0])
	}
	out = append(out, *c.note)
	out = append(out, c.messages[c.cut:]...)
	return out
}

// ResetSummary clears any summary standing in front of the conversation.
func (c *Conversation) ResetSummary() {
	c.cut = 0
	c.note = nil
}

// Summarise hides everything before at behind a single note. The messages
// themselves are untouched, which is what makes undo safe.
func (c *Conversation) Summarise(at int, note llm.Message) {
	if at <= 0 || at > len(c.messages) {
		return
	}
	c.cut = at
	c.note = &note
}

// Unsummarise removes the note, showing the whole history again.
func (c *Conversation) Unsummarise() {
	c.cut = 0
	c.note = nil
}

// Messages returns the conversation's messages in order.
func (c *Conversation) Messages() []llm.Message { return c.messages }

// Append adds messages to the conversation.
func (c *Conversation) Append(msgs ...llm.Message) { c.messages = append(c.messages, msgs...) }

// Reset clears the conversation.
func (c *Conversation) Reset() { c.messages = nil }

// Replace puts one message where a run of them used to be, which is how a
// summary stands in for the conversation it was made from. Kept separate from
// Reset because the point is that everything outside the run survives.
func (c *Conversation) Replace(from, to int, msgs ...llm.Message) {
	if from < 0 || to > len(c.messages) || from >= to {
		return
	}
	out := make([]llm.Message, 0, len(c.messages)-(to-from)+len(msgs))
	out = append(out, c.messages[:from]...)
	out = append(out, msgs...)
	out = append(out, c.messages[to:]...)
	c.messages = out
}

// Len returns how many messages the conversation holds.
func (c *Conversation) Len() int { return len(c.messages) }

// Replacer is an agent whose conversation can be rewritten in place, which is
// what a summary needs in order to stand in for the messages it was made from.
// An agent that keeps no history has nothing to offer here, and says so by not
// implementing this.
type Replacer interface {
	// Summarise hides everything before at from the model behind one note. The
	// messages are kept, not replaced: nothing is lost, so undo cannot put them
	// back in the wrong order.
	Summarise(at int, note llm.Message) error

	// Unsummarise shows the whole history again, which is what undo now is.
	Unsummarise() error
}

// Noter is a conversation that can be told something happened.
//
// A note is history, not a task: it is appended as a system message so both the
// person and the model can see that something changed at that point, and neither
// mistakes it for something the other said.
type Noter interface {
	Note(msg llm.Message) error
}
