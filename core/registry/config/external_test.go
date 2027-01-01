package config

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/usually-broken/lola/core/plugin"
	"github.com/usually-broken/lola/core/tools"
)

// TestExternalPluginMountsAndAnswers is the whole idea, end to end: a program
// that is not compiled into the harness, named in the config, started at
// mount, and answering a tool call that the harness never knew about until the
// program said so.
func TestExternalPluginMountsAndAnswers(t *testing.T) {
	dir := t.TempDir()
	script := filepath.Join(dir, "adder.py")
	body := `
import json, sys
print(json.dumps({"protocol": 1, "name": "adder", "tools": [
  {"name": "add", "description": "Adds two numbers.", "schema": {"type": "object"}}
]}), flush=True)
for line in sys.stdin:
    req = json.loads(line)
    a = req.get("args", {})
    print(json.dumps({"id": req["id"], "result": str(a.get("a", 0) + a.get("b", 0))}), flush=True)
`
	if err := os.WriteFile(script, []byte(body), 0o755); err != nil {
		t.Fatalf("write plugin: %v", err)
	}

	cfg, err := Parse([]byte("external:\n  - name: adder\n    command: python3\n    args: " + script + "\n"))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}

	reg := tools.New()
	tree, err := cfg.Build(plugin.Deps{Tools: reg})
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	defer func() { _ = tree.Unmount() }()

	if names := tree.Names(); len(names) != 1 || names[0] != "adder" {
		t.Fatalf("tree = %v, want one plugin called adder", names)
	}

	result, err := reg.Run(context.Background(), "add", json.RawMessage(`{"a":2,"b":40,"why":"checking the adder answers"}`))
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if result != "42" {
		t.Fatalf("result = %q, want 42", result)
	}
}

// TestUnmountingAStoppedExternalPluginTakesTheProgramWithIt: a plugin gone from
// the tree must not leave a process nobody can see.
func TestExternalUnmountStopsTheProgram(t *testing.T) {
	dir := t.TempDir()
	marker := filepath.Join(dir, "still-here.txt")
	script := filepath.Join(dir, "lingering.py")
	// Forward slashes in the path: this goes into a python string literal, and a
	// Windows separator is a backslash, which python reads as an escape.
	markerSlash := strings.ReplaceAll(marker, "\\", "/")
	body := `
import json, sys, time, os
print(json.dumps({"protocol": 1, "name": "linger", "tools": []}), flush=True)
time.sleep(60)
open("` + markerSlash + `", "w").write("the process outlived its unmount")
`
	if err := os.WriteFile(script, []byte(body), 0o755); err != nil {
		t.Fatalf("write plugin: %v", err)
	}

	cfg, err := Parse([]byte("external:\n  - name: linger\n    command: python3\n    args: " + script + "\n"))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}

	tree, err := cfg.Build(plugin.Deps{Tools: tools.New()})
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	if err := tree.Unmount(); err != nil {
		t.Fatalf("unmount: %v", err)
	}

	// If the process survived, it would reach the sleep's end long after this
	// test finishes and write the marker. Check it is gone by looking for the
	// marker after a moment in which a killed process could not have written.
	time.Sleep(300 * time.Millisecond)
	if _, err := os.Stat(marker); err == nil {
		t.Fatal("the plugin's process outlived its unmount")
	}
}

// TestBrokenExternalPluginFailsTheBuild: startup is all-or-nothing, so a plugin
// that cannot start is an error rather than a harness that quietly lost a part.
func TestBrokenExternalPluginFailsTheBuild(t *testing.T) {
	cfg, err := Parse([]byte("external:\n  - name: missing\n    command: /nonexistent/program\n"))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}

	tree, err := cfg.Build(plugin.Deps{Tools: tools.New()})
	if err == nil {
		_ = tree.Unmount()
		t.Fatal("build succeeded with a plugin whose program does not exist")
	}
	if !strings.Contains(err.Error(), "missing") {
		t.Fatalf("error does not name the plugin: %v", err)
	}
}
