package mcp

import (
	"context"
	"encoding/json"
	"os/exec"
	"path/filepath"
	"testing"
)

// python is where the fake server is run from; if there is none, the test says
// so rather than silently passing.
func TestServerSpeaksMCP(t *testing.T) {
	script, err := filepath.Abs("testdata/fake_mcp.py")
	if err != nil {
		t.Fatalf("path: %v", err)
	}
	if _, err := exec.LookPath("python3"); err != nil {
		t.Skip("no python3 to run the fake server")
	}

	srv, err := Start(context.Background(), "fake", "python3", []string{script}, nil)
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	defer srv.Close()

	tools := srv.Tools()
	if len(tools) != 1 || tools[0].Name != "shout" {
		t.Fatalf("tools = %+v, want one called shout", tools)
	}

	tool := &Tool{server: srv, spec: tools[0], name: "fake_shout"}
	out, err := tool.Run(context.Background(), json.RawMessage(`{"text":"hello"}`))
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if out != "HELLO" {
		t.Fatalf("out = %q, want HELLO", out)
	}
}
