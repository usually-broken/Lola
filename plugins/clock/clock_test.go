package clock

import (
	"strings"
	"testing"
	"time"

	"github.com/usually-broken/lola/core/plugin"
	"github.com/usually-broken/lola/core/prompt"
)

// The line has to contain a real time, not a placeholder: a plugin that mounts
// and says "00:00" is worse than one that does not mount at all, because it looks
// like it is working.
func TestNowReadsLikeATime(t *testing.T) {
	got := now()

	if !strings.HasPrefix(got, "The time is ") {
		t.Fatalf("the line does not start with the time: %q", got)
	}

	// A real clock reading, in the words a person would use.
	today := time.Now()
	for _, want := range []string{
		today.Format("15:04"),
		today.Format("Monday"),
		today.Format("2 January 2006"),
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("the line is missing %q: %q", want, got)
		}
	}
}

// It has to change as time passes, or it is a fixed string wearing a function's
// clothes.
func TestNowIsLive(t *testing.T) {
	first := now()
	time.Sleep(1100 * time.Millisecond)
	if now() == first {
		// Only meaningful if a minute has not actually ticked over, so check that
		// before failing: sleeping across a minute boundary is a pass, not a bug.
		if time.Now().Format("15:04") == firstTimeMinute(first) {
			t.Fatal("the line did not change after a second, so it is not live")
		}
	}
}

// firstTimeMinute pulls "15:04" back out of a line built by now.
func firstTimeMinute(line string) string {
	fields := strings.Fields(line)
	if len(fields) < 4 {
		return ""
	}
	return fields[3]
}

// TestUnmountingTakesTheTimeOutOfThePrompt: a part left behind after unmount
// keeps telling the model the time when the plugin that said it is gone, and
// makes mounting it again fail as a duplicate. Both were real, and both came
// from a teardown that did nothing.
func TestUnmountingTakesTheTimeOutOfThePrompt(t *testing.T) {
	prompts := prompt.New()

	p, err := plugin.Build("clock", plugin.Deps{Prompt: prompts})
	if err != nil {
		t.Fatalf("build: %v", err)
	}

	setup, err := p.Setup()
	if err != nil {
		t.Fatalf("setup: %v", err)
	}

	// The clock lives at the tail now, beside the task, so that a changing time
	// does not break the provider's cache at the front of the prompt.
	if !strings.Contains(prompts.Tail(), "The time is") {
		t.Fatalf("the clock contributed nothing, so this test proves nothing:\n%s", prompts.Tail())
	}
	if strings.Contains(prompts.Text(), "The time is") {
		t.Fatalf("the clock is back in the system prompt — it breaks the cache there:\n%s", prompts.Text())
	}

	if err := setup(); err != nil {
		t.Fatalf("teardown: %v", err)
	}

	if got := prompts.Tail(); got != "" {
		t.Fatalf("the clock survived its own unmount, tail is now:\n%s", got)
	}

	// And it can be mounted again, which is the thing that was broken.
	again, err := plugin.Build("clock", plugin.Deps{Prompt: prompts})
	if err != nil {
		t.Fatalf("rebuild: %v", err)
	}
	if _, err := again.Setup(); err != nil {
		t.Fatalf("mounting it again failed: %v", err)
	}
}
