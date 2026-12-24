package creator

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/usually-broken/lola/core/plugin"
	"github.com/usually-broken/lola/core/registry/config"
	"github.com/usually-broken/lola/core/tools"
)

// removePlugin takes a plugin out for good: unmounted if it is running, its
// entry gone from the config, and its program gone from disk.
//
// Without this a creator that can write cannot clean up, which is the worst
// shape for a tool that is meant to be iterated with: every mistake becomes
// permanent, and the folder fills with things nobody can remove.
//
// It unmounts first. Removing the file out from under a running plugin leaves a
// process the harness started and can no longer identify, which is exactly the
// kind of litter this is meant to prevent.
type removePlugin struct {
	configPath string
	tree       plugin.Plugins
	ask        plugin.Asker
}

func (t *removePlugin) Name() string { return "remove_plugin" }

func (t *removePlugin) Description() string {
	return `Remove a plugin for good: unmount it if it is running, take its entry out of the config, and delete its program from ~/.lola/plugins/.

Give the plugin's name and, when you know it, the file it was written as (dice.py, dice.c). Without the file name, only the config entry and the mount are removed — its program stays on disk, because guessing at files to delete is how a tidy-up deletes something it should not.

This is the way to undo a write_plugin. Nothing else can remove a plugin while the harness is running.`
}

func (t *removePlugin) Schema() json.RawMessage {
	return json.RawMessage(`{
		"type": "object",
		"properties": {
			"name": {
				"type": "string",
				"description": "The plugin's name, as mount_plugin knows it."
			},
			"file": {
				"type": "string",
				"description": "The file it was written as, e.g. dice.py. Optional: without it the program stays on disk and only the plugin is removed."
			},
			"why": {
				"type": "string",
				"description": "One line on why it is being removed."
			}
		},
		"required": ["name", "why"]
	}`)
}

type removePluginArgs struct {
	Name string `json:"name"`
	File string `json:"file"`
	Why  string `json:"why"`
}

func (t *removePlugin) Run(_ context.Context, raw json.RawMessage) (string, error) {
	var a removePluginArgs
	if err := json.Unmarshal(raw, &a); err != nil {
		return "", fmt.Errorf("remove_plugin: bad arguments: %w", err)
	}

	name := strings.TrimSpace(a.Name)
	file := strings.TrimSpace(a.File)
	if name == "" {
		return "", fmt.Errorf("remove_plugin: a name is required")
	}

	// Nothing is destroyed without the person saying yes.
	//
	// This cannot be a flag in the schema: anything that reads a schema sees the
	// flag and sets it, which is exactly what happened the first time this was
	// written. The question has to come from outside the conversation.
	//
	// The guard cannot do this job either — it knows about paths and shell
	// commands, and a removal is neither.
	if t.ask != nil {
		question := fmt.Sprintf("%s wants to remove the plugin %q: unmount it, take its entry out of the config", "The harness", name)
		if file != "" {
			question += fmt.Sprintf(", and delete %s from disk", filepath.Join(filepath.Dir(t.configPath), "plugins", file))
		} else {
			question += ", leaving its program on disk"
		}
		question += ". This cannot be undone. Go ahead?"

		ok, err := t.ask.Ask(context.Background(), question)
		if err != nil || !ok {
			return fmt.Sprintf("Not removed: %q is still there. The person was asked and did not say yes.", name), nil
		}
	}

	var done []string

	// Unmount first, while the tree can still say whether it was there.
	if t.tree != nil {
		for _, mounted := range t.tree.Mounted() {
			if mounted != name {
				continue
			}
			if err := t.tree.Unmount(name); err != nil {
				return "", fmt.Errorf("remove_plugin: unmount %s: %w", name, err)
			}
			done = append(done, "unmounted it")
			break
		}
	}

	if t.configPath != "" {
		if _, err := config.RemoveExternalPluginFromFile(t.configPath, name); err != nil {
			return "", fmt.Errorf("remove_plugin: %w", err)
		}
		done = append(done, "took it out of the config")
	}

	// The program last, and only when it was named. A plugin's file name may
	// differ from its plugin name, so this refuses to guess.
	if file != "" {
		path := filepath.Join(filepath.Dir(t.configPath), "plugins", file)
		if _, err := os.Stat(path); err == nil {
			if err := os.Remove(path); err != nil {
				return "", fmt.Errorf("remove_plugin: delete %s: %w", path, err)
			}
			done = append(done, "deleted "+path)
		}
	} else {
		done = append(done, "left its program on disk (no file name given)")
	}

	if len(done) == 0 {
		return fmt.Sprintf("nothing to do: %q was not mounted and not in the config", name), nil
	}
	return "removed " + name + ":\n- " + strings.Join(done, "\n- "), nil
}

var _ tools.Tool = (*removePlugin)(nil)
