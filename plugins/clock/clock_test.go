package clock

import (
	"strings"
	"testing"
	"time"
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
