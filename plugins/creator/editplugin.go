package creator

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/usually-broken/lola/core/plugin"
	"github.com/usually-broken/lola/core/registry/config"
)

// editPlugin changes an external plugin in place and puts it back working.
//
// The whole point of doing this as one tool rather than leaving it to edit_file
// is what happens around the edit: an external plugin is a program that is
// running, so it has to be stopped, changed, rebuilt if it needs building, and
// started again. Four steps that must happen in that order, and a fifth — putting
// the old version back — when the new one will not start.
//
// A tool that only edits text leaves a plugin broken and the harness with a tree
// it cannot rebuild, which on the next restart means nothing starts at all. That
// is why the old text is kept in memory until the new version has proved it runs.
type editPlugin struct {
	configPath string
	tree       plugin.Plugins
	ask        plugin.Asker
}

func (t *editPlugin) Name() string { return "edit_plugin" }

func (t *editPlugin) Description() string {
	return `Change an external plugin's program, and put it back running.

Give the plugin's name and either the old and new text (the old text must appear exactly once), or a new name and file to rename it. If the plugin needs rebuilding to run — Go, C, anything compiled — give the run command, the same shape write_plugin takes, with {path} and {dir} substituted.

What happens: the plugin is stopped, the file is changed, the run command is run if you gave one, and the plugin is started again. If it will not start, the old file is put back and you are told what the program actually said — so a bad edit costs a message, not a plugin.

Renaming changes the name in the config, the file on disk, and the plugin's name together, because a half-renamed plugin is one that cannot be found again.`
}

func (t *editPlugin) Schema() json.RawMessage {
	return json.RawMessage(`{
		"type": "object",
		"properties": {
			"name": {"type": "string", "description": "The plugin's name, as list_plugins knows it."},
			"file": {"type": "string", "description": "The file it runs from, e.g. dice.py. Required when renaming."},
			"old": {"type": "string", "description": "The exact text to replace. Must appear exactly once."},
			"new": {"type": "string", "description": "What to put in its place."},
			"rename": {"type": "string", "description": "A new plugin name. Renames the config entry, the file, and the plugin together."},
			"new_file": {"type": "string", "description": "A new file name, with its extension, when renaming."},
			"run": {"type": "string", "description": "Command that builds and starts the plugin, with {path} and {dir} substituted. Omit for a plugin that needs no building."},
			"why": {"type": "string", "description": "One line on why it is being changed."}
		},
		"required": ["name", "why"]
	}`)
}

type editPluginArgs struct {
	Name    string `json:"name"`
	File    string `json:"file"`
	Old     string `json:"old"`
	New     string `json:"new"`
	Rename  string `json:"rename"`
	NewFile string `json:"new_file"`
	Run     string `json:"run"`
	Why     string `json:"why"`
}

func (t *editPlugin) Run(_ context.Context, raw json.RawMessage) (string, error) {
	var a editPluginArgs
	if err := json.Unmarshal(raw, &a); err != nil {
		return "", fmt.Errorf("edit_plugin: bad arguments: %w", err)
	}

	name := strings.TrimSpace(a.Name)
	if name == "" {
		return "", fmt.Errorf("edit_plugin: a name is required")
	}
	if a.Old == "" && a.Rename == "" {
		return "", fmt.Errorf("edit_plugin: nothing to do — give old and new text, or a rename")
	}

	dir := filepath.Join(filepath.Dir(t.configPath), "plugins")

	// Which file does this plugin actually run from? Asked of the config rather
	// than guessed, because a plugin's name and its file name can differ.
	file := strings.TrimSpace(a.File)
	if file == "" {
		var err error
		file, err = config.ExternalFileOf(t.configPath, name)
		if err != nil {
			return "", fmt.Errorf("edit_plugin: %w — give the file it runs from", err)
		}
	}
	path := filepath.Join(dir, file)

	before, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("edit_plugin: %w", err)
	}

	// The old text is held until the new version has proved it starts. This is
	// the whole reason this is a tool and not an edit_file call.
	original := string(before)
	after := original

	if a.Old != "" {
		switch strings.Count(original, a.Old) {
		case 0:
			return "", fmt.Errorf("edit_plugin: that text is not in %s — read it again rather than guessing", file)
		case 1:
			after = strings.Replace(original, a.Old, a.New, 1)
		default:
			return "", fmt.Errorf("edit_plugin: that text appears %d times in %s — include more surrounding lines so it names one place",
				strings.Count(original, a.Old), file)
		}
	}

	// Stop it first: changing a file underneath a running program leaves a
	// process nothing can identify.
	wasMounted := false
	for _, m := range t.tree.Mounted() {
		if m == name {
			wasMounted = true
			break
		}
	}
	if wasMounted {
		if err := t.tree.Unmount(name); err != nil {
			return "", fmt.Errorf("edit_plugin: could not stop it before editing: %w", err)
		}
	}

	if err := os.WriteFile(path, []byte(after), 0o644); err != nil {
		t.restore(path, original, wasMounted, name)
		return "", fmt.Errorf("edit_plugin: %w", err)
	}

	// Run the build, if this plugin needs one.
	if strings.TrimSpace(a.Run) != "" {
		cmdline := strings.ReplaceAll(a.Run, "{path}", quotePath(path))
		cmdline = strings.ReplaceAll(cmdline, "{dir}", quotePath(dir))
		cmd := exec.Command("sh", "-c", cmdline)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.restore(path, original, wasMounted, name)
			return fmt.Sprintf("Put back as it was. The build failed, and this is what it said:\n\n%s",
				strings.TrimSpace(string(out))), nil
		}
	}

	// Rename last, so a rename that goes wrong does not take the edit with it.
	renamed := ""
	if a.Rename != "" {
		if err := t.rename(name, strings.TrimSpace(a.Rename), path, strings.TrimSpace(a.NewFile)); err != nil {
			t.restore(path, original, wasMounted, name)
			return "", fmt.Errorf("edit_plugin: rename: %w", err)
		}
		renamed = fmt.Sprintf(" Renamed to %q.", a.Rename)
	}

	// Start it again, and find out whether the change actually runs.
	if wasMounted || renamed != "" {
		mountName := name
		if a.Rename != "" {
			mountName = a.Rename
		}
		if err := t.tree.Mount(mountName); err != nil {
			t.restore(path, original, wasMounted, name)
			return fmt.Sprintf("Put back as it was. It would not start, and this is what it said:\n\n%v", err), nil
		}
	}

	added, removed := countLineDelta(a.Old, a.New)
	said := "Changed it and it is running again"
	if !wasMounted {
		said = "Changed it"
	}
	return fmt.Sprintf("%s: %d lines added, %d lines removed.%s", said, added, removed, renamed), nil
}

// restore puts the old text back, and tries to get the plugin running again so a
// failed edit leaves nothing worse than it found.
func (t *editPlugin) restore(path, original string, wasMounted bool, name string) {
	_ = os.WriteFile(path, []byte(original), 0o644)
	if wasMounted {
		_ = t.tree.Mount(name)
	}
}

// rename changes the name in the config, the file on disk, and the plugin
// together, so the three never disagree about what it is called.
func (t *editPlugin) rename(from, to, path, newFile string) error {
	if to == "" {
		return fmt.Errorf("a new name is required to rename")
	}
	if newFile == "" {
		newFile = to + filepath.Ext(path)
	}

	newPath := filepath.Join(filepath.Dir(path), newFile)
	if path != newPath {
		if err := os.Rename(path, newPath); err != nil {
			return err
		}
	}
	if _, err := config.RenameExternalInFile(t.configPath, from, to, newFile); err != nil {
		// Put the file back under its old name, or the config and the disk
		// disagree and neither can be trusted.
		_ = os.Rename(newPath, path)
		return err
	}
	return nil
}

func countLineDelta(old, new string) (added, removed int) {
	count := func(s string) int {
		if s == "" {
			return 0
		}
		n := strings.Count(s, "\n")
		if !strings.HasSuffix(s, "\n") {
			n++
		}
		return n
	}
	return count(new), count(old)
}
