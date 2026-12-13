package voice

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/usually-broken/lola/core/registry/config"
)

const baseConfig = `plugins:
  - voice
`

// A change made in the interface has to end up in the file, not only in memory,
// and it has to read back the way it was written.
func TestSaveWritesThroughToConfig(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "lola.yaml")
	if err := os.WriteFile(path, []byte(baseConfig), 0o644); err != nil {
		t.Fatal(err)
	}

	p := &Plugin{configPath: path}
	want := DefaultSettings()
	want.Voice = "Everly"
	want.Model = "phonon"

	if err := p.save(want); err != nil {
		t.Fatal(err)
	}

	// The file now says what was chosen.
	cfg, err := config.Load(path)
	if err != nil {
		t.Fatalf("the saved file does not parse: %v", err)
	}
	section := cfg.SettingsFor("voice")
	if section["voice"] != "Everly" {
		t.Fatalf("voice = %#v, want Everly", section["voice"])
	}
	if section["model"] != "phonon" {
		t.Fatalf("model = %#v, want phonon", section["model"])
	}

	// And a fresh read agrees, which is what a restart would get.
	got := fromConfig(section)
	if got.Voice != want.Voice || got.Model != want.Model {
		t.Fatalf("read back %#v, want %#v", got, want)
	}

	// The section that was already there is intact.
	if len(cfg.Plugins) != 1 || cfg.Plugins[0] != "voice" {
		t.Fatalf("the plugins list was damaged: %#v", cfg.Plugins)
	}
}

// The change also has to take effect in the running harness, without a restart.
func TestSaveTakesEffectImmediately(t *testing.T) {
	p := &Plugin{}
	want := DefaultSettings()
	want.Voice = "Changed"
	if err := p.save(want); err != nil {
		t.Fatal(err)
	}
	if got := p.current(); got.Voice != "Changed" {
		t.Fatalf("current().Voice = %q, want Changed", got.Voice)
	}
}

// With no config file there is nowhere to write, and that must not be an error:
// the change still takes effect for this run.
func TestSaveWithoutAConfigFileStillWorks(t *testing.T) {
	p := &Plugin{}
	want := DefaultSettings()
	want.OrbCore = "#123456"
	if err := p.save(want); err != nil {
		t.Fatalf("saving without a config file failed: %v", err)
	}
	if got := p.current().OrbCore; got != "#123456" {
		t.Fatalf("OrbCore = %q, want #123456", got)
	}
}
