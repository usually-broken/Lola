package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const sampleFile = `# The plugin tree.
plugins:
  - compact
  - web

# Where file tools may look.
workspace:
  - ~/.lola/workspace
`

func TestSetPluginSettingAddsSection(t *testing.T) {
	out, err := SetPluginSetting([]byte(sampleFile), "compact", "threshold", 24000)
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := Parse(out)
	if err != nil {
		t.Fatalf("result does not parse: %v\n%s", err, out)
	}
	if got := cfg.SettingsFor("compact")["threshold"]; got != 24000 {
		t.Fatalf("threshold = %#v, want 24000", got)
	}
	// The sections that were already there must still be there.
	if len(cfg.Plugins) != 2 || cfg.Plugins[0] != "compact" {
		t.Fatalf("plugins were damaged: %#v", cfg.Plugins)
	}
	if len(cfg.Workspace) != 1 {
		t.Fatalf("workspace was damaged: %#v", cfg.Workspace)
	}
	// And the comment above plugins: survives.
	if !strings.Contains(string(out), "# The plugin tree.") {
		t.Fatal("a comment was lost")
	}
}

func TestSetPluginSettingAddsPluginToExistingSection(t *testing.T) {
	start := sampleFile + "\nplugins-settings:\n  compact:\n    keep: 4\n"
	out, err := SetPluginSetting([]byte(start), "voice", "voice", "Everly")
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := Parse(out)
	if err != nil {
		t.Fatalf("result does not parse: %v\n%s", err, out)
	}
	if got := cfg.SettingsFor("compact")["keep"]; got != 4 {
		t.Fatalf("compact.keep = %#v, want 4", got)
	}
	if got := cfg.SettingsFor("voice")["voice"]; got != "Everly" {
		t.Fatalf("voice.voice = %#v, want Everly", got)
	}
}

func TestSetPluginSettingReplacesExistingKey(t *testing.T) {
	start := sampleFile + "\nplugins-settings:\n  compact:\n    keep: 4\n    threshold: 1000\n"
	out, err := SetPluginSetting([]byte(start), "compact", "threshold", 5000)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(string(out), "threshold:") != 1 {
		t.Fatalf("threshold was written twice:\n%s", out)
	}
	cfg, err := Parse(out)
	if err != nil {
		t.Fatalf("result does not parse: %v\n%s", err, out)
	}
	if got := cfg.SettingsFor("compact")["threshold"]; got != 5000 {
		t.Fatalf("threshold = %#v, want 5000", got)
	}
	if got := cfg.SettingsFor("compact")["keep"]; got != 4 {
		t.Fatalf("keep was lost: %#v", got)
	}
}

func TestSaveSettingsRefusesTextThatDoesNotParse(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "lola.yaml")
	if err := os.WriteFile(path, []byte(sampleFile), 0o644); err != nil {
		t.Fatal(err)
	}

	// A settings block with a line outside any plugin block cannot be read.
	broken := []byte("plugins:\n  - compact\nplugins-settings:\n  loose-value-here\n")
	if err := SaveSettings(path, broken); err == nil {
		t.Fatal("a file that does not parse was saved anyway")
	}

	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(after) != sampleFile {
		t.Fatalf("the original file was changed by a failed save:\n%s", after)
	}
}

func TestSaveSettingsWritesWhenItParses(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "lola.yaml")
	if err := os.WriteFile(path, []byte(sampleFile), 0o644); err != nil {
		t.Fatal(err)
	}

	out, err := SetPluginSetting([]byte(sampleFile), "compact", "keep", 3)
	if err != nil {
		t.Fatal(err)
	}
	if err := SaveSettings(path, out); err != nil {
		t.Fatal(err)
	}

	got, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if got.SettingsFor("compact")["keep"] != 3 {
		t.Fatalf("keep = %#v, want 3", got.SettingsFor("compact")["keep"])
	}

	// No temporary file is left behind.
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".lola-") {
			t.Fatalf("a temporary file was left behind: %s", e.Name())
		}
	}
}

// An empty quoted value used to look exactly like a plugin block opening, which
// silently ended the block and dropped every setting below it.
func TestEmptyValueDoesNotEndTheBlock(t *testing.T) {
	text := "plugins-settings:\n  voice:\n    model: phonon\n    listenKey: \"\"\n    orbCore: \"#6ba6e8\"\n"
	cfg, err := Parse([]byte(text))
	if err != nil {
		t.Fatalf("does not parse: %v", err)
	}
	section := cfg.SettingsFor("voice")
	if section["listenkey"] != "" {
		t.Fatalf("listenkey = %#v, want an empty string", section["listenkey"])
	}
	if section["orbcore"] != "#6ba6e8" {
		t.Fatalf("a setting below the empty one was lost: %#v", section)
	}
}

// A path that was read has to be remembered, or a plugin that saves writes
// nowhere and reports success. This is the bug that made the settings panel look
// like it worked while the file never changed.
func TestLoadResolvedRemembersWhereItRead(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "lola.yaml")
	if err := os.WriteFile(path, []byte(sampleFile), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg, err := LoadResolved(path)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.path != path {
		t.Fatalf("path = %q, want %q", cfg.path, path)
	}
}
