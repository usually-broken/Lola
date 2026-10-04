package readfile

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/usually-broken/lola/core/tools"
)

func TestRunReadsFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "note.txt")
	if err := os.WriteFile(path, []byte("hello file"), 0o644); err != nil {
		t.Fatal(err)
	}

	p := New(tools.New())
	got, err := p.Run(context.Background(), json.RawMessage(`{"path":"`+path+`"}`))
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if got != "hello file" {
		t.Fatalf("out = %q, want %q", got, "hello file")
	}
}

func TestSetupRegistersAndTeardownRemoves(t *testing.T) {
	reg := tools.New()
	p := New(reg)

	teardown, err := p.Setup()
	if err != nil {
		t.Fatalf("Setup: %v", err)
	}
	if _, ok := reg.Get("read_file"); !ok {
		t.Fatal("tool not registered after Setup")
	}
	if err := teardown(); err != nil {
		t.Fatalf("teardown: %v", err)
	}
	if _, ok := reg.Get("read_file"); ok {
		t.Fatal("tool still registered after teardown")
	}
}

func TestRunMissingPathIsAnError(t *testing.T) {
	p := New(tools.New())
	if _, err := p.Run(context.Background(), json.RawMessage(`{}`)); err == nil {
		t.Fatal("expected an error when path is missing")
	}
}

func TestRunTruncatesLargeFiles(t *testing.T) {
	path := filepath.Join(t.TempDir(), "big.txt")
	if err := os.WriteFile(path, []byte(strings.Repeat("x", defaultMaxBytes+500)), 0o644); err != nil {
		t.Fatal(err)
	}

	p := New(tools.New())
	got, err := p.Run(context.Background(), json.RawMessage(`{"path":"`+path+`"}`))
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if !strings.HasSuffix(got, "…(truncated)") {
		t.Fatal("expected large output to be truncated")
	}
}
