package config

import (
	"strings"
	"testing"
)

const externalFixture = `# A config someone edits by hand.
plugins:
  - standard
  - greet

# The plugin tree.
plugins-settings:
  clock:
    show: true

# Plugins that are not compiled in.
external:
  - name: old
    command: /bin/old
    args: --flag
`

// TestSetExternalPluginAppends: a new entry goes into the list and everything
// else in the file stays exactly where it was.
func TestSetExternalPluginAppends(t *testing.T) {
	out, err := SetExternalPlugin([]byte(externalFixture), "fresh", "/bin/fresh", nil)
	if err != nil {
		t.Fatalf("set: %v", err)
	}

	cfg, err := Parse(out)
	if err != nil {
		t.Fatalf("the result does not parse: %v", err)
	}
	if len(cfg.External) != 2 {
		t.Fatalf("got %d external plugins, want 2", len(cfg.External))
	}
	if cfg.External[1].Name != "fresh" || cfg.External[1].Command != "/bin/fresh" {
		t.Fatalf("appended entry = %+v", cfg.External[1])
	}

	text := string(out)
	for _, keep := range []string{
		"# A config someone edits by hand.",
		"# The plugin tree.",
		"plugins-settings:",
		"  clock:",
		"    show: true",
	} {
		if !strings.Contains(text, keep) {
			t.Fatalf("%q did not survive the write:\n%s", keep, text)
		}
	}
}

// TestSetExternalPluginReplacesInPlace: writing an existing name replaces it
// rather than adding a second one, which the parser would refuse.
func TestSetExternalPluginReplacesInPlace(t *testing.T) {
	out, err := SetExternalPlugin([]byte(externalFixture), "old", "/bin/new", []string{"--other"})
	if err != nil {
		t.Fatalf("set: %v", err)
	}

	cfg, err := Parse(out)
	if err != nil {
		t.Fatalf("the result does not parse: %v", err)
	}
	if len(cfg.External) != 1 {
		t.Fatalf("got %d external plugins, want 1:\n%s", len(cfg.External), out)
	}
	if cfg.External[0].Command != "/bin/new" {
		t.Fatalf("command = %q, want /bin/new", cfg.External[0].Command)
	}
	if len(cfg.External[0].Args) != 1 || cfg.External[0].Args[0] != "--other" {
		t.Fatalf("args = %v", cfg.External[0].Args)
	}
}

// TestSetExternalPluginCreatesTheSection: a config with no external: list gets
// one, and still parses.
func TestSetExternalPluginCreatesTheSection(t *testing.T) {
	out, err := SetExternalPlugin([]byte("plugins:\n  - greet\n"), "first", "/bin/first", nil)
	if err != nil {
		t.Fatalf("set: %v", err)
	}

	cfg, err := Parse(out)
	if err != nil {
		t.Fatalf("the result does not parse: %v", err)
	}
	if len(cfg.External) != 1 || cfg.External[0].Name != "first" {
		t.Fatalf("external = %+v", cfg.External)
	}
	if len(cfg.Plugins) != 1 || cfg.Plugins[0] != "greet" {
		t.Fatalf("the plugins list was damaged: %v", cfg.Plugins)
	}
}

// TestSetExternalPluginRefusesALineBreak is the one that matters: a command
// containing a newline would end its field and start whatever came after it as
// real configuration, which is how writing a plugin becomes editing a guard.
func TestSetExternalPluginRefusesALineBreak(t *testing.T) {
	evil := "/bin/true\n  gated:\n    - rm"
	if _, err := SetExternalPlugin([]byte(externalFixture), "bad", evil, nil); err == nil {
		t.Fatal("accepted a command with a line break in it")
	}

	evilArg := "--flag\n  dangerous:\n    - sudo"
	if _, err := SetExternalPlugin([]byte(externalFixture), "bad", "/bin/true", []string{evilArg}); err == nil {
		t.Fatal("accepted an argument with a line break in it")
	}
}

// TestSetExternalPluginRefusesAnUnusableName: a name that would not survive
// being read back is refused rather than written.
func TestSetExternalPluginRefusesAnUnusableName(t *testing.T) {
	for _, name := range []string{"", "has space", "colon:here", "quote'here", "#comment"} {
		if _, err := SetExternalPlugin([]byte(externalFixture), name, "/bin/true", nil); err == nil {
			t.Fatalf("accepted %q as a plugin name", name)
		}
	}
}

// TestRemoveExternalPlugin: taking one out leaves the other, and takes the
// section with it when it was the last.
func TestRemoveExternalPlugin(t *testing.T) {
	withTwo, err := SetExternalPlugin([]byte(externalFixture), "second", "/bin/second", nil)
	if err != nil {
		t.Fatalf("set: %v", err)
	}

	out, err := RemoveExternalPlugin(withTwo, "old")
	if err != nil {
		t.Fatalf("remove: %v", err)
	}
	cfg, err := Parse(out)
	if err != nil {
		t.Fatalf("the result does not parse: %v", err)
	}
	if len(cfg.External) != 1 || cfg.External[0].Name != "second" {
		t.Fatalf("external = %+v", cfg.External)
	}

	empty, err := RemoveExternalPlugin(out, "second")
	if err != nil {
		t.Fatalf("remove: %v", err)
	}
	if strings.Contains(string(empty), "external:") {
		t.Fatalf("an empty external: block was left behind:\n%s", empty)
	}
	if _, err := Parse(empty); err != nil {
		t.Fatalf("the result does not parse: %v", err)
	}
}

// TestRemoveUnknownExternalPluginChangesNothing: removing something that is
// not there is not an error, and must not damage the file.
func TestRemoveUnknownExternalPluginChangesNothing(t *testing.T) {
	out, err := RemoveExternalPlugin([]byte(externalFixture), "never-there")
	if err != nil {
		t.Fatalf("remove: %v", err)
	}
	if _, err := Parse(out); err != nil {
		t.Fatalf("the result does not parse: %v", err)
	}
	if string(out) != externalFixture {
		t.Fatalf("the file was changed by a removal that matched nothing:\n%s", out)
	}
}
