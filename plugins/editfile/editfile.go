// Package editfile is the edit_file tool plugin. It changes part of a file
// rather than replacing the whole thing.
//
// Replacing a whole file works, and it is what write_file does — but it means
// sending the entire contents to change one line, and a model that mistypes any
// part of the untouched text silently reverts someone else's work. Editing in
// place is smaller to ask for and impossible to lose the rest of the file to.
package editfile

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"github.com/usually-broken/lola/core"
	"github.com/usually-broken/lola/core/plugin"
	"github.com/usually-broken/lola/core/tools"
	"github.com/usually-broken/lola/core/workspace"
)

func init() {
	plugin.Register("edit_file", func(d plugin.Deps) (core.Plugin, error) {
		return New(d.Tools, d.Workspace), nil
	})
}

// Plugin is the edit_file tool, mounted into the tree like any other plugin.
type Plugin struct {
	registry  *tools.Registry
	workspace *workspace.Roots
}

// New returns the plugin wired to a tool registry and, optionally, a set of
// allowed roots. A nil workspace means no bounding.
func New(reg *tools.Registry, ws *workspace.Roots) *Plugin {
	return &Plugin{registry: reg, workspace: ws}
}

// Name identifies this plugin.
func (p *Plugin) Name() string { return "edit_file" }

// About says what this is, for the plugins screen.
func (p *Plugin) About() plugin.About {
	return plugin.About{
		Kind: plugin.KindTool,
		What: "Edits part of a file in place, and reports how many lines changed.",
	}
}

// Setup registers the tool and returns its teardown.
func (p *Plugin) Setup() (func() error, error) {
	return p.registry.Register(p)
}

// Description tells the model what this tool does.
func (p *Plugin) Description() string {
	return `Change part of a file without rewriting it. Give the text to find and the text to put in its place.

The old text must appear exactly once — not zero times, and not twice. That is deliberate: an edit that matches nothing means the file has moved on and the edit is stale, and an edit that matches twice would change a place nobody chose. Both are refused rather than guessed at.

The reply says how many lines were added and removed, so a change can be checked without reading the whole file back.`
}

// Schema is the JSON Schema of the tool's arguments.
func (p *Plugin) Schema() json.RawMessage {
	return json.RawMessage(`{
		"type": "object",
		"properties": {
			"path": {
				"type": "string",
				"description": "The file to change."
			},
			"old": {
				"type": "string",
				"description": "The exact text to replace. Must appear exactly once in the file, including its indentation."
			},
			"new": {
				"type": "string",
				"description": "What to put in its place. Empty deletes the old text."
			}
		},
		"required": ["path", "old"]
	}`)
}

type args struct {
	Path string `json:"path"`
	Old  string `json:"old"`
	New  string `json:"new"`
}

// Run performs the edit.
func (p *Plugin) Run(_ context.Context, raw json.RawMessage) (string, error) {
	var a args
	if err := json.Unmarshal(raw, &a); err != nil {
		return "", fmt.Errorf("edit_file: bad arguments: %w", err)
	}

	path := strings.TrimSpace(a.Path)
	if path == "" {
		return "", fmt.Errorf("edit_file: a path is required")
	}
	if a.Old == "" {
		return "", fmt.Errorf("edit_file: the old text is required — to create a file, use write_file")
	}

	// Resolved against the workspace so a relative path means the same thing
	// wherever the harness was started.
	if p.workspace != nil {
		resolved, err := p.workspace.Resolve(path)
		if err != nil {
			return "", fmt.Errorf("edit_file: %w", err)
		}
		path = resolved
		if err := p.workspace.Check(path); err != nil {
			return "", fmt.Errorf("edit_file: %w", err)
		}
	}

	before, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("edit_file: %w", err)
	}
	body := string(before)

	count := strings.Count(body, a.Old)
	switch count {
	case 0:
		return "", fmt.Errorf("edit_file: that text is not in %s — it may have changed already, so read it again rather than guessing", path)
	case 1:
		// Exactly what was asked for.
	default:
		return "", fmt.Errorf("edit_file: that text appears %d times in %s — include more of the surrounding lines so it names one place", count, path)
	}

	after := strings.Replace(body, a.Old, a.New, 1)
	if err := os.WriteFile(path, []byte(after), 0o644); err != nil {
		return "", fmt.Errorf("edit_file: %w", err)
	}

	added, removed := lineDelta(a.Old, a.New)
	return fmt.Sprintf("Edited %s: %s, %s.", path, plural(added, "line added", "lines added"), plural(removed, "line removed", "lines removed")), nil
}

// lineDelta counts how many lines the swap added and took away.
//
// It counts newlines rather than lines, so changing one line in place reads as
// one added and one removed — equal numbers, which is the honest report for a
// replacement. A model adding a whole block sees the imbalance, which is the
// signal that it changed more than it meant to.
func lineDelta(old, new string) (added, removed int) {
	removed = countLines(old)
	added = countLines(new)
	return added, removed
}

func countLines(s string) int {
	if s == "" {
		return 0
	}
	n := strings.Count(s, "\n")
	if !strings.HasSuffix(s, "\n") {
		n++
	}
	return n
}

func plural(n int, one, many string) string {
	if n == 1 {
		return fmt.Sprintf("%d %s", n, one)
	}
	return fmt.Sprintf("%d %s", n, many)
}
