package config

import (
	"reflect"
	"strings"
	"testing"

	"github.com/usually-broken/lola/core"
	"github.com/usually-broken/lola/core/plugin"
	"github.com/usually-broken/lola/core/tools"
)

func TestParseReadsPluginList(t *testing.T) {
	cfg, err := Parse([]byte(`
# the tree
plugins:
  - greet
  - read_file
  - write_file
`))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if want := []string{"greet", "read_file", "write_file"}; !reflect.DeepEqual(cfg.Plugins, want) {
		t.Fatalf("plugins = %v, want %v", cfg.Plugins, want)
	}
}

func TestParseHandlesQuotesAndComments(t *testing.T) {
	cfg, err := Parse([]byte("plugins:\n  - \"greet\"  # the example\n  - 'read_file'\n"))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if want := []string{"greet", "read_file"}; !reflect.DeepEqual(cfg.Plugins, want) {
		t.Fatalf("plugins = %v, want %v", cfg.Plugins, want)
	}
}

func TestParseRejectsListItemOutsidePlugins(t *testing.T) {
	_, err := Parse([]byte("  - greet\n"))
	if err == nil {
		t.Fatal("expected an error for a list item outside plugins:")
	}
}

func TestParseRejectsUnknownDirective(t *testing.T) {
	_, err := Parse([]byte("nonsense: true\n"))
	if err == nil {
		t.Fatal("expected an error for an unknown directive")
	}
}

func TestParseEmptyConfig(t *testing.T) {
	cfg, err := Parse([]byte("# nothing here\n"))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if len(cfg.Plugins) != 0 {
		t.Fatalf("plugins = %v, want empty", cfg.Plugins)
	}
}

type fakePlugin struct{ n string }

func (f *fakePlugin) Name() string                 { return f.n }
func (f *fakePlugin) Setup() (func() error, error) { return func() error { return nil }, nil }

func TestBuildMountsInConfigOrder(t *testing.T) {
	plugin.Register("cfg-a", func(plugin.Deps) (core.Plugin, error) { return &fakePlugin{n: "cfg-a"}, nil })
	plugin.Register("cfg-b", func(plugin.Deps) (core.Plugin, error) { return &fakePlugin{n: "cfg-b"}, nil })

	cfg := &Config{Plugins: []string{"cfg-b", "cfg-a"}}
	tree, err := cfg.Build(plugin.Deps{Tools: tools.New()})
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	defer tree.Unmount()

	if want := []string{"cfg-b", "cfg-a"}; !reflect.DeepEqual(tree.Names(), want) {
		t.Fatalf("names = %v, want %v", tree.Names(), want)
	}
}

func TestBuildUnknownPluginLeavesNothingMounted(t *testing.T) {
	plugin.Register("cfg-good", func(plugin.Deps) (core.Plugin, error) { return &fakePlugin{n: "cfg-good"}, nil })

	cfg := &Config{Plugins: []string{"cfg-good", "cfg-missing"}}
	_, err := cfg.Build(plugin.Deps{Tools: tools.New()})
	if err == nil {
		t.Fatal("expected an error for an unknown plugin")
	}
	if !strings.Contains(err.Error(), "cfg-missing") {
		t.Fatalf("error should name the missing plugin, got: %v", err)
	}
}

func TestBuildEmptyConfigMountsNothing(t *testing.T) {
	cfg := &Config{}
	tree, err := cfg.Build(plugin.Deps{})
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	if len(tree.Names()) != 0 {
		t.Fatalf("names = %v, want empty", tree.Names())
	}
}

// TestParseExternalPlugin: an external plugin is a name and a program, read
// from the same tiny format as everything else.
func TestParseExternalPlugin(t *testing.T) {
	cfg, err := Parse([]byte(`
plugins:
  - greet

external:
  - name: echoer
    command: /Users/me/plugins/echoer
    args: --config thing.json
  - name: lister
    command: python3
`))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if len(cfg.External) != 2 {
		t.Fatalf("got %d external plugins, want 2", len(cfg.External))
	}
	first := cfg.External[0]
	if first.Name != "echoer" || first.Command != "/Users/me/plugins/echoer" {
		t.Fatalf("first = %+v", first)
	}
	if len(first.Args) != 2 || first.Args[0] != "--config" || first.Args[1] != "thing.json" {
		t.Fatalf("args = %v", first.Args)
	}
	if cfg.External[1].Command != "python3" || len(cfg.External[1].Args) != 0 {
		t.Fatalf("second = %+v", cfg.External[1])
	}
	// The plugins list must be untouched by any of this.
	if len(cfg.Plugins) != 1 || cfg.Plugins[0] != "greet" {
		t.Fatalf("plugins = %v", cfg.Plugins)
	}
}

// TestExternalNeedsCommand: a name with nothing to run is refused, and the
// error says which one.
func TestExternalNeedsCommand(t *testing.T) {
	_, err := Parse([]byte("external:\n  - name: nothing\n"))
	if err == nil {
		t.Fatal("accepted an external plugin with no command")
	}
	if !strings.Contains(err.Error(), "nothing") {
		t.Fatalf("error does not name it: %v", err)
	}
}

// TestExternalNamesAreUnique: two plugins with one name would be one plugin in
// the tree and a mystery at the other end of a pipe.
func TestExternalNamesAreUnique(t *testing.T) {
	_, err := Parse([]byte(`
external:
  - name: twice
    command: /a
  - name: twice
    command: /b
`))
	if err == nil {
		t.Fatal("accepted two external plugins with the same name")
	}
}
