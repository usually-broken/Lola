package creator

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/usually-broken/lola/core/registry/config"
)

// newConfig puts a config where the tool will write beside it.
func newConfig(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "lola.yaml")
	if err := os.WriteFile(path, []byte("plugins:\n  - standard\n"), 0o644); err != nil {
		t.Fatalf("write config: %v", err)
	}
	return path
}

const dicePython = `import json, sys, random
print(json.dumps({"protocol":1,"name":"dice","tools":[{"name":"roll","description":"Roll a die.","schema":{"type":"object","properties":{}}}]}), flush=True)
for line in sys.stdin:
    req = json.loads(line)
    print(json.dumps({"id":req["id"],"result":str(random.randint(1,10))}), flush=True)
`

// TestWritePluginWritesAndRecords is the whole tool: a program on disk, an
// entry in the config, and a plugin that actually started.
func TestWritePluginWritesAndRecords(t *testing.T) {
	configPath := newConfig(t)
	tool := &writePlugin{configPath: configPath}

	args, _ := json.Marshal(map[string]any{
		"name":     "dice",
		"file":     "dice.py",
		"run":      "python3 {path}",
		"contents": dicePython,
		"why":      "testing",
	})

	out, err := tool.Run(context.Background(), args)
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if !strings.Contains(out, "not mounted yet") {
		t.Fatalf("the reply does not say it needs mounting:\n%s", out)
	}

	source := filepath.Join(filepath.Dir(configPath), "plugins", "dice.py")
	if _, err := os.Stat(source); err != nil {
		t.Fatalf("the program was not written: %v", err)
	}

	cfg, err := config.Load(configPath)
	if err != nil {
		t.Fatalf("the config does not load: %v", err)
	}
	if len(cfg.External) != 1 {
		t.Fatalf("external = %+v", cfg.External)
	}
	entry := cfg.External[0]
	if entry.Name != "dice" {
		t.Fatalf("name = %q", entry.Name)
	}
	joined := entry.Command + " " + strings.Join(entry.Args, " ")
	// The path is quoted and, on Windows, uses forward slashes — so compare
	// against the file's name, and make sure the placeholder itself is gone.
	if strings.Contains(joined, "{path}") || !strings.Contains(joined, filepath.Base(source)) {
		t.Fatalf("the recorded command does not mention the file: %s", joined)
	}
}

// TestWritePluginRefusesAPluginThatWillNotStart is the point of the probe: a
// program that cannot say hello is not recorded, and the error is what the
// program actually said rather than a parse error dressed up as one.
func TestWritePluginRefusesAPluginThatWillNotStart(t *testing.T) {
	if _, err := exec.LookPath("cc"); err != nil {
		t.Skip("no C compiler")
	}

	configPath := newConfig(t)
	tool := &writePlugin{configPath: configPath}

	args, _ := json.Marshal(map[string]any{
		"name":     "broken",
		"file":     "broken.c",
		"run":      "cc -o {dir}/broken.bin {path} && {dir}/broken.bin",
		"contents": "this is not C at all",
		"why":      "testing",
	})

	_, err := tool.Run(context.Background(), args)
	if err == nil {
		t.Fatal("recorded a plugin that cannot start")
	}
	// Whatever it says, it must not be "not JSON": that was the old lie.
	if strings.Contains(err.Error(), "not JSON") {
		t.Fatalf("the error is a parse failure rather than what the compiler said:\n%v", err)
	}

	cfg, loadErr := config.Load(configPath)
	if loadErr != nil {
		t.Fatalf("config: %v", loadErr)
	}
	if len(cfg.External) != 0 {
		t.Fatalf("a broken plugin was recorded: %+v", cfg.External)
	}
	if _, statErr := os.Stat(filepath.Join(filepath.Dir(configPath), "plugins", "broken.c")); statErr == nil {
		t.Fatal("the source of a plugin that would not start was left behind")
	}
}

// TestWritePluginRefusesToOverwriteUnlessAsked: a tool that quietly replaces a
// plugin somebody wrote by hand destroys work.
func TestWritePluginRefusesToOverwriteUnlessAsked(t *testing.T) {
	configPath := newConfig(t)
	tool := &writePlugin{configPath: configPath}

	first, _ := json.Marshal(map[string]any{
		"name": "dice", "file": "dice.py", "run": "python3 {path}",
		"contents": dicePython, "why": "testing",
	})
	if _, err := tool.Run(context.Background(), first); err != nil {
		t.Fatalf("first write: %v", err)
	}

	second, _ := json.Marshal(map[string]any{
		"name": "dice", "file": "dice.py", "run": "python3 {path}",
		"contents": "print('different')", "why": "testing",
	})
	if _, err := tool.Run(context.Background(), second); err == nil {
		t.Fatal("overwrote a plugin without being asked to")
	}

	secondOverwrite, _ := json.Marshal(map[string]any{
		"name": "dice", "file": "dice.py", "run": "python3 {path}",
		"contents": dicePython, "why": "testing", "overwrite": true,
	})
	if _, err := tool.Run(context.Background(), secondOverwrite); err != nil {
		t.Fatalf("overwrite was refused: %v", err)
	}
}

// TestWritePluginBuildsGo: a compiled language works through the same path,
// because the run command does the building. Nothing in this package knows what
// Go is.
func TestWritePluginBuildsGo(t *testing.T) {
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("no go toolchain")
	}

	configPath := newConfig(t)
	tool := &writePlugin{configPath: configPath}

	source := `package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
)

func main() {
	fmt.Println(` + "`" + `{"protocol":1,"name":"goadder","tools":[{"name":"add","description":"Adds.","schema":{"type":"object"}}]}` + "`" + `)
	scanner := bufio.NewScanner(os.Stdin)
	for scanner.Scan() {
		var req map[string]any
		_ = json.Unmarshal(scanner.Bytes(), &req)
		out, _ := json.Marshal(map[string]any{"id": req["id"], "result": "ok"})
		fmt.Println(string(out))
	}
}
`
	args, _ := json.Marshal(map[string]any{
		"name": "goadder", "file": "goadder.go",
		"run":      "go build -o {dir}/goadder.bin {path} && {dir}/goadder.bin",
		"contents": source, "why": "testing a compiled plugin",
	})

	if _, err := tool.Run(context.Background(), args); err != nil {
		t.Fatalf("go plugin: %v", err)
	}

	cfg, err := config.Load(configPath)
	if err != nil {
		t.Fatalf("config: %v", err)
	}
	if len(cfg.External) != 1 {
		t.Fatalf("external = %+v", cfg.External)
	}
	joined := cfg.External[0].Command + " " + strings.Join(cfg.External[0].Args, " ")
	if !strings.Contains(joined, "goadder.bin") {
		t.Fatalf("the run command was not recorded: %s", joined)
	}
}

// TestRemovePluginTakesItOutForGood: unmounted, gone from the config, and the
// program deleted — the three things that were impossible before.
func TestRemovePluginTakesItOutForGood(t *testing.T) {
	configPath := newConfig(t)
	write := &writePlugin{configPath: configPath}

	args, _ := json.Marshal(map[string]any{
		"name": "dice", "file": "dice.py", "run": "python3 {path}",
		"contents": dicePython, "why": "testing",
	})
	if _, err := write.Run(context.Background(), args); err != nil {
		t.Fatalf("write: %v", err)
	}

	source := filepath.Join(filepath.Dir(configPath), "plugins", "dice.py")
	if _, err := os.Stat(source); err != nil {
		t.Fatalf("the program is not there to remove: %v", err)
	}

	remove := &removePlugin{configPath: configPath}
	removeArgs, _ := json.Marshal(map[string]any{
		"name": "dice", "file": "dice.py", "why": "cleaning up",
	})

	out, err := remove.Run(context.Background(), removeArgs)
	if err != nil {
		t.Fatalf("remove: %v", err)
	}
	if !strings.Contains(out, "deleted") {
		t.Fatalf("the reply does not say the program was deleted:\n%s", out)
	}

	if _, err := os.Stat(source); err == nil {
		t.Fatal("the program is still on disk")
	}

	cfg, err := config.Load(configPath)
	if err != nil {
		t.Fatalf("config: %v", err)
	}
	if len(cfg.External) != 0 {
		t.Fatalf("the entry is still in the config: %+v", cfg.External)
	}
}

// TestRemovePluginLeavesTheFileWhenNotNamed: guessing at files to delete is how
// a tidy-up deletes something it should not.
func TestRemovePluginLeavesTheFileWhenNotNamed(t *testing.T) {
	configPath := newConfig(t)
	write := &writePlugin{configPath: configPath}

	args, _ := json.Marshal(map[string]any{
		"name": "dice", "file": "dice.py", "run": "python3 {path}",
		"contents": dicePython, "why": "testing",
	})
	if _, err := write.Run(context.Background(), args); err != nil {
		t.Fatalf("write: %v", err)
	}

	remove := &removePlugin{configPath: configPath}
	removeArgs, _ := json.Marshal(map[string]any{"name": "dice", "why": "testing"})
	out, err := remove.Run(context.Background(), removeArgs)
	if err != nil {
		t.Fatalf("remove: %v", err)
	}
	if !strings.Contains(out, "left its program on disk") {
		t.Fatalf("the reply does not say the file was kept:\n%s", out)
	}

	source := filepath.Join(filepath.Dir(configPath), "plugins", "dice.py")
	if _, err := os.Stat(source); err != nil {
		t.Fatal("the program was deleted even though no file name was given")
	}
}

// TestWritePluginLeavesTheConfigLoadable: whatever the writer does, the config
// must still start the harness afterwards.
func TestWritePluginLeavesTheConfigLoadable(t *testing.T) {
	dir := t.TempDir()
	configPath := filepath.Join(dir, "lola.yaml")
	original := "# A comment someone cares about.\nplugins:\n  - standard\n  - greet\n"
	if err := os.WriteFile(configPath, []byte(original), 0o644); err != nil {
		t.Fatalf("write config: %v", err)
	}

	tool := &writePlugin{configPath: configPath}
	for _, name := range []string{"one", "two", "three"} {
		args, _ := json.Marshal(map[string]any{
			"name": name, "file": name + ".py", "run": "python3 {path}",
			"contents": strings.Replace(dicePython, `"name":"dice"`, `"name":"`+name+`"`, 1),
			"why":      "testing",
		})
		if _, err := tool.Run(context.Background(), args); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
	}

	cfg, err := config.Load(configPath)
	if err != nil {
		t.Fatalf("the config stopped loading after writes: %v", err)
	}
	if len(cfg.External) != 3 {
		t.Fatalf("external = %d, want 3", len(cfg.External))
	}
	if len(cfg.Plugins) != 2 {
		t.Fatalf("the plugins list was damaged: %v", cfg.Plugins)
	}

	after, err := os.ReadFile(configPath)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if !strings.Contains(string(after), "# A comment someone cares about.") {
		t.Fatalf("a comment did not survive:\n%s", after)
	}
}

// TestWritePluginNeedsNoConfig: no config means nowhere to record it, which is
// refused rather than guessed at.
func TestWritePluginNeedsNoConfig(t *testing.T) {
	tool := &writePlugin{}
	args, _ := json.Marshal(map[string]any{
		"name": "x", "file": "x.py", "run": "python3 {path}",
		"contents": dicePython, "why": "testing",
	})
	if _, err := tool.Run(context.Background(), args); err == nil {
		t.Fatal("wrote a plugin with nowhere to record it")
	}
}
