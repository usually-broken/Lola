package external

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// TestProcessStartsAndAnswers is the whole idea in one test: a real separate
// process, which the harness knows nothing about until it says what it offers,
// answering a question down a pipe.
func TestProcessStartsAndAnswers(t *testing.T) {
	script := writePlugin(t, `
import json, sys
print(json.dumps({"protocol": 1, "name": "echoer", "tools": [
  {"name": "echo", "description": "Says it back.", "schema": {"type": "object"}}
]}), flush=True)
for line in sys.stdin:
    req = json.loads(line)
    print(json.dumps({"id": req["id"], "result": "you said: " + req.get("args", {}).get("text", "")}), flush=True)
`)

	p, err := Start("echoer", "python3", script)
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	defer func() { _ = p.Stop() }()

	if got := p.Name(); got != "echoer" {
		t.Fatalf("name = %q, want echoer", got)
	}

	tools := p.Tools()
	if len(tools) != 1 {
		t.Fatalf("got %d tools, want 1", len(tools))
	}
	if got := tools[0].Name(); got != "echo" {
		t.Fatalf("tool name = %q", got)
	}

	result, err := tools[0].Run(context.Background(), json.RawMessage(`{"text":"hello"}`))
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if result != "you said: hello" {
		t.Fatalf("result = %q", result)
	}
}

// TestRefusesWrongProtocol: a plugin speaking a version the harness does not
// know is refused when it connects, not halfway through a turn.
func TestRefusesWrongProtocol(t *testing.T) {
	script := writePlugin(t, `
import json
print(json.dumps({"protocol": 99, "name": "future"}), flush=True)
import time; time.sleep(30)
`)

	if _, err := Start("future", "python3", script); err == nil {
		t.Fatal("started a plugin speaking protocol 99, want refusal")
	}
}

// TestPluginThatDiesIsReported: when the process goes, the call waiting on it
// gets an answer rather than waiting forever.
func TestPluginThatDiesIsReported(t *testing.T) {
	script := writePlugin(t, `
import json, sys
print(json.dumps({"protocol": 1, "name": "dying", "tools": [
  {"name": "boom", "description": "Never answers.", "schema": {"type": "object"}}
]}), flush=True)
sys.stdin.readline()
sys.exit(1)
`)

	p, err := Start("dying", "python3", script)
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	defer func() { _ = p.Stop() }()

	done := make(chan error, 1)
	go func() {
		_, err := p.Tools()[0].Run(context.Background(), json.RawMessage(`{}`))
		done <- err
	}()

	select {
	case err := <-done:
		if err == nil {
			t.Fatal("tool that never answered returned no error")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("call hung after the plugin died")
	}
}

// TestNoHandshakeIsRefused: a program that starts but never says what it
// offers would hang the first turn that used it, so it is refused at start.
func TestNoHandshakeIsRefused(t *testing.T) {
	script := writePlugin(t, `
import time
time.sleep(30)
`)

	done := make(chan error, 1)
	go func() {
		_, err := Start("mute", "python3", script)
		done <- err
	}()

	select {
	case err := <-done:
		if err == nil {
			t.Fatal("started a plugin that never spoke, want refusal")
		}
	case <-time.After(HandshakeTimeout + 5*time.Second):
		t.Fatal("Start waited forever for a handshake that never came")
	}
}

// writePlugin puts a plugin program in a temp file and returns its path.
func writePlugin(t *testing.T, body string) string {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "plugin.py")
	if err := os.WriteFile(path, []byte(body), 0o755); err != nil {
		t.Fatalf("write plugin: %v", err)
	}
	return path
}
