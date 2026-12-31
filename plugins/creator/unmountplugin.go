package creator

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/usually-broken/lola/core/plugin"
)

// unmountPlugin stops a plugin without destroying it.
//
// This is the middle setting between leaving something mounted and removing it
// for good: the plugin stops contributing tools and prompt text, and its program
// and config entry stay exactly where they are. Mounting it again brings it back,
// which is what makes this safe to do on a whim rather than only when tidying up.
//
// Before this existed, the only way to stop a plugin was remove_plugin, and using
// a sledgehammer to put something down is how things get lost.
type unmountPlugin struct {
	tree plugin.Plugins
	ask  plugin.Asker
}

func (t *unmountPlugin) Name() string { return "unmount_plugin" }

func (t *unmountPlugin) Description() string {
	return `Stop a plugin without removing it. It stops offering its tools and its prompt text, and stays in the config with its program on disk, so mount_plugin brings it straight back.

Use this to try something without committing, or to take a noisy plugin out of the way for a while. Use remove_plugin only when it is going for good.`
}

func (t *unmountPlugin) Schema() json.RawMessage {
	return json.RawMessage(`{
		"type": "object",
		"properties": {
			"name": {
				"type": "string",
				"description": "The plugin's name, as list_plugins knows it."
			},
			"why": {
				"type": "string",
				"description": "One line on why it is being stopped."
			}
		},
		"required": ["name", "why"]
	}`)
}

func (t *unmountPlugin) Run(_ context.Context, raw json.RawMessage) (string, error) {
	var a struct {
		Name string `json:"name"`
		Why  string `json:"why"`
	}
	if err := json.Unmarshal(raw, &a); err != nil {
		return "", fmt.Errorf("unmount_plugin: bad arguments: %w", err)
	}

	name := strings.TrimSpace(a.Name)
	if name == "" {
		return "", fmt.Errorf("unmount_plugin: a name is required")
	}

	if t.tree == nil {
		return "", fmt.Errorf("unmount_plugin: the tree is not available")
	}

	// Checked before asking: a question about something that is not there is a
	// wasted prompt, and the answer would not help.
	mounted := false
	for _, m := range t.tree.Mounted() {
		if m == name {
			mounted = true
			break
		}
	}
	if !mounted {
		return fmt.Sprintf("%q is not mounted, so there was nothing to stop.", name), nil
	}

	// Asking, because stopping a plugin takes something out of the conversation
	// mid-turn. Undoing it is easy, but the person should still be the one who
	// decides.
	if t.ask != nil {
		ok, err := t.ask.Ask(context.Background(),
			fmt.Sprintf("The harness wants to stop the plugin %q. It stays in the config with its program on disk, "+
				"and mount_plugin brings it back. Stop it for now?", name))
		if err != nil || !ok {
			return fmt.Sprintf("Left alone: %q is still mounted. The person was asked and did not say yes.", name), nil
		}
	}

	if err := t.tree.Unmount(name); err != nil {
		return "", fmt.Errorf("unmount_plugin: %w", err)
	}

	return fmt.Sprintf("Stopped %q. Its program and config entry are untouched; mount_plugin brings it back.", name), nil
}
