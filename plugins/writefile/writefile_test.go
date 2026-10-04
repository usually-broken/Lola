package writefile

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/usually-broken/lola/core/tools"
)

func TestRunWritesFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "out.txt")
	p := New(tools.New())

	if _, err := p.Run(context.Background(), json.RawMessage(`{"path":"`+path+`","content":"written"}`)); err != nil {
		t.Fatalf("Run: %v", err)
	}

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("file not written: %v", err)
	}
	if string(data) != "written" {
		t.Fatalf("content = %q, want %q", string(data), "written")
	}
}

func TestRunMissingPathIsAnError(t *testing.T) {
	p := New(tools.New())
	if _, err := p.Run(context.Background(), json.RawMessage(`{"content":"x"}`)); err == nil {
		t.Fatal("expected an error when path is missing")
	}
}
