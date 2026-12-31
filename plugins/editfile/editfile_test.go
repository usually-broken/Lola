package editfile

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// call runs the tool with the given arguments, as the model would.
func call(t *testing.T, p *Plugin, path, old, new string) (string, error) {
	t.Helper()
	args, _ := json.Marshal(map[string]string{"path": path, "old": old, "new": new})
	return p.Run(context.Background(), args)
}

func write(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "file.txt")
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestEditChangesTheOnePlaceItNames(t *testing.T) {
	path := write(t, "alpha\nbeta\ngamma\n")

	out, err := call(t, &Plugin{}, path, "beta", "BETA")
	if err != nil {
		t.Fatalf("edit: %v", err)
	}

	body, _ := os.ReadFile(path)
	if string(body) != "alpha\nBETA\ngamma\n" {
		t.Fatalf("the file is not what the edit described:\n%s", body)
	}
	if !strings.Contains(out, "1 line added") || !strings.Contains(out, "1 line removed") {
		t.Fatalf("the reply does not report the change: %q", out)
	}
}

// TestEditRefusesStaleText is the important one. A model working from a file it
// read five turns ago will ask to replace text that is no longer there, and
// guessing at what it meant is how a good change lands in the wrong place.
func TestEditRefusesStaleText(t *testing.T) {
	path := write(t, "alpha\nbeta\n")

	_, err := call(t, &Plugin{}, path, "delta", "DELTA")
	if err == nil {
		t.Fatal("an edit matching nothing should be refused")
	}
	if !strings.Contains(err.Error(), "not in") {
		t.Fatalf("the refusal does not say the text is missing: %v", err)
	}

	body, _ := os.ReadFile(path)
	if string(body) != "alpha\nbeta\n" {
		t.Fatalf("the file changed during a refused edit:\n%s", body)
	}
}

// TestEditRefusesAmbiguousText: two matches means the edit does not name a
// place, so it is refused rather than applied to the first one.
func TestEditRefusesAmbiguousText(t *testing.T) {
	path := write(t, "x\ngo\nx\ngo\n")

	_, err := call(t, &Plugin{}, path, "go", "STOP")
	if err == nil {
		t.Fatal("an edit matching twice should be refused")
	}
	if !strings.Contains(err.Error(), "2 times") {
		t.Fatalf("the refusal does not say how many matches there were: %v", err)
	}

	body, _ := os.ReadFile(path)
	if string(body) != "x\ngo\nx\ngo\n" {
		t.Fatalf("the file changed during a refused edit:\n%s", body)
	}
}

func TestEditReportsAddedAndRemovedLines(t *testing.T) {
	path := write(t, "one\ntwo\n")

	out, err := call(t, &Plugin{}, path, "two", "two\nthree\nfour")
	if err != nil {
		t.Fatalf("edit: %v", err)
	}
	if !strings.Contains(out, "3 lines added") {
		t.Fatalf("added lines are not reported correctly: %q", out)
	}
	if !strings.Contains(out, "1 line removed") {
		t.Fatalf("removed lines are not reported correctly: %q", out)
	}
}

func TestEditRefusesAnEmptyOldText(t *testing.T) {
	path := write(t, "anything\n")
	if _, err := call(t, &Plugin{}, path, "", "something"); err == nil {
		t.Fatal("an empty old text should be refused — that is replacing the file, not editing it")
	}
}
