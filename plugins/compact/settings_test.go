package compact

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/usually-broken/lola/core/registry/config"
)

// The panel's changes have to reach lola.yaml, or every click is a lie: it looks
// saved, behaves as though it is, and is gone at the next restart.
func TestSettersWriteThroughToConfig(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "lola.yaml")
	if err := os.WriteFile(path, []byte("plugins:\n  - compact\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	p := &Plugin{configPath: path}
	if err := p.setThreshold("12000"); err != nil {
		t.Fatal(err)
	}
	if err := p.setKeep("5"); err != nil {
		t.Fatal(err)
	}
	if err := p.setModel("gemma4:31b-cloud"); err != nil {
		t.Fatal(err)
	}

	cfg, err := config.Load(path)
	if err != nil {
		t.Fatalf("the saved file does not parse: %v", err)
	}
	section := cfg.SettingsFor("compact")
	if section["threshold"] != 12000 {
		t.Fatalf("threshold = %#v, want 12000", section["threshold"])
	}
	if section["keep"] != 5 {
		t.Fatalf("keep = %#v, want 5", section["keep"])
	}
	if section["model"] != "gemma4:31b-cloud" {
		t.Fatalf("model = %#v", section["model"])
	}
}

// A change that cannot be written must not be kept either, or the running harness
// and the file disagree and nobody finds out until a restart.
func TestAFailedSaveLeavesTheSettingAlone(t *testing.T) {
	p := &Plugin{configPath: "/nonexistent/folder/lola.yaml", threshold: 24000}
	if err := p.setThreshold("12000"); err == nil {
		t.Fatal("saving into a folder that does not exist should fail")
	}
	if p.threshold != 24000 {
		t.Fatalf("threshold = %d after a failed save, want it left at 24000", p.threshold)
	}
}

// Changing one setting must not quietly reset the others. It did: saving the
// threshold wrote the keep and the model as well, so a person's choices were
// replaced by whatever happened to be in memory.
func TestSavingOneSettingLeavesTheOthers(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "lola.yaml")
	start := "plugins:\n  - compact\nplugins-settings:\n  compact:\n    model: a-real-model\n    threshold: 24000\n    keep: 2\n"
	if err := os.WriteFile(path, []byte(start), 0o644); err != nil {
		t.Fatal(err)
	}

	p := &Plugin{configPath: path, model: "", threshold: 24000, keep: 4}
	if err := p.setThreshold("18000"); err != nil {
		t.Fatal(err)
	}

	cfg, err := config.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	section := cfg.SettingsFor("compact")
	if section["threshold"] != 18000 {
		t.Fatalf("threshold = %#v, want 18000", section["threshold"])
	}
	if section["model"] != "a-real-model" {
		t.Fatalf("model was overwritten: %#v", section["model"])
	}
	if section["keep"] != 2 {
		t.Fatalf("keep was overwritten: %#v", section["keep"])
	}
}
