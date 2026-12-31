package external

import (
	"strings"
	"testing"

	"github.com/usually-broken/lola/core/prompt"
)

// TestStaticPartIsAddedOnce: a part with fixed text needs no conversation, and
// must appear in the assembled prompt.
func TestStaticPartIsAddedOnce(t *testing.T) {
	script := writePlugin(t, `
import json, sys
print(json.dumps({"protocol": 1, "name": "hinter", "parts": [
  {"name": "hint", "order": 10, "text": "Be brief.", "about": "Keeps replies short."}
]}), flush=True)
for line in sys.stdin:
    pass
`)

	p, err := Start("hinter", "python3", script)
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	defer func() { _ = p.Stop() }()

	prompts := prompt.New()
	plugin := New(p, nil, prompts, nil, nil)
	setup, err := plugin.Setup()
	if err != nil {
		t.Fatalf("setup: %v", err)
	}
	defer func() { _ = setup() }()

	assembled := prompts.Text()
	if !strings.Contains(assembled, "Be brief.") {
		t.Fatalf("prompt does not contain the static part:\n%s", assembled)
	}
}

// TestLivePartIsAskedEachTime: a part describing something that changes has to
// answer when asked, not once at mount. This is the whole reason for the
// second method on the pipe.
func TestLivePartIsAskedEachTime(t *testing.T) {
	script := writePlugin(t, `
import json, sys
print(json.dumps({"protocol": 1, "name": "counter", "parts": [
  {"name": "count", "live": True}
]}), flush=True)
n = 0
for line in sys.stdin:
    req = json.loads(line)
    n += 1
    print(json.dumps({"id": req["id"], "result": "count is " + str(n)}), flush=True)
`)

	p, err := Start("counter", "python3", script)
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	defer func() { _ = p.Stop() }()

	prompts := prompt.New()
	setup, err := New(p, nil, prompts, nil, nil).Setup()
	if err != nil {
		t.Fatalf("setup: %v", err)
	}
	defer func() { _ = setup() }()

	first := prompts.Text()
	if !strings.Contains(first, "count is 1") {
		t.Fatalf("first assembly does not contain the live text:\n%s", first)
	}
	second := prompts.Text()
	if !strings.Contains(second, "count is 2") {
		t.Fatalf("second assembly did not ask again:\n%s", second)
	}
}

// TestNamelessPartIsRefused: a part the prompt registry would silently drop is
// refused at mount, naming the plugin, rather than disappearing.
func TestNamelessPartIsRefused(t *testing.T) {
	script := writePlugin(t, `
import json, sys
print(json.dumps({"protocol": 1, "name": "nameless", "parts": [{"text": "hello"}]}), flush=True)
for line in sys.stdin:
    pass
`)

	p, err := Start("nameless", "python3", script)
	if err != nil {
		t.Fatalf("start: %v", err)
	}

	if _, err := New(p, nil, prompt.New(), nil, nil).Setup(); err == nil {
		t.Fatal("accepted a prompt part with no name")
	}
}

// TestStoppedPluginContributesNothingToThePrompt: a live part whose plugin has
// gone gives an empty line rather than an error message to a model that cannot
// do anything about it.
func TestStoppedPluginContributesNothingToThePrompt(t *testing.T) {
	script := writePlugin(t, `
import json, sys
print(json.dumps({"protocol": 1, "name": "goner", "parts": [{"name": "gone", "live": True}]}), flush=True)
sys.stdin.readline()
sys.exit(1)
`)

	p, err := Start("goner", "python3", script)
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	defer func() { _ = p.Stop() }()

	prompts := prompt.New()
	setup, err := New(p, nil, prompts, nil, nil).Setup()
	if err != nil {
		t.Fatalf("setup: %v", err)
	}
	defer func() { _ = setup() }()

	// Stopping the process means the live part can no longer answer.
	_ = p.Stop()

	assembled := prompts.Text()
	if strings.Contains(assembled, "gone") && strings.Contains(assembled, "error") {
		t.Fatalf("prompt contains an error instead of nothing:\n%s", assembled)
	}
}

// TestUnmountingTakesThePartOutOfThePrompt: a part left behind after unmount
// keeps contributing to a prompt nobody can see or remove, and makes the mount
// that follows fail as a duplicate.
func TestUnmountingTakesThePartOutOfThePrompt(t *testing.T) {
	script := writePlugin(t, `
import json, sys
print(json.dumps({"protocol": 1, "name": "removable", "parts": [
  {"name": "removable_part", "text": "This line should not survive unmounting."}
]}), flush=True)
for line in sys.stdin:
    pass
`)

	p, err := Start("removable", "python3", script)
	if err != nil {
		t.Fatalf("start: %v", err)
	}

	prompts := prompt.New()
	setup, err := New(p, nil, prompts, nil, nil).Setup()
	if err != nil {
		t.Fatalf("setup: %v", err)
	}
	if !strings.Contains(prompts.Text(), "should not survive") {
		t.Fatal("the part was never added, so this test proves nothing")
	}

	if err := setup(); err != nil {
		t.Fatalf("teardown: %v", err)
	}
	if strings.Contains(prompts.Text(), "should not survive") {
		t.Fatal("the part survived its plugin being unmounted")
	}
}
