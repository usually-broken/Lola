package docs

import (
	"context"
	"encoding/json"

	"github.com/usually-broken/lola/core/plugin"
	"github.com/usually-broken/lola/core/tools"
)

// readTool hands back one document in full.
//
// The tool exists because the contents page is deliberately short: what is in
// the prompt is the list of what there is, and the words are fetched only when
// they are wanted. A manual that sat in the prompt in full would cost more than
// it was worth on every turn.
type readTool struct {
	registry *tools.Registry
	docs     *Plugin
}

func (t *readTool) Name() string { return "docs_read" }

// About is what the plugins screen shows for this tool.
func (t *readTool) About() plugin.About {
	return plugin.About{
		Kind: plugin.KindTool,
		What: "Reads a page of the manual in full.",
	}
}

func (t *readTool) Description() string {
	return "Read a page of the manual in full. Give the file name from the contents in the prompt, " +
		`e.g. "external-plugins.md". Use it before building a plugin rather than guessing the shape.`
}

func (t *readTool) Schema() json.RawMessage {
	return json.RawMessage(`{
		"type": "object",
		"properties": {
			"file": {"type": "string", "description": "The document's file name, as listed in the contents."}
		},
		"required": ["file"]
	}`)
}

func (t *readTool) Run(ctx context.Context, args json.RawMessage) (string, error) {
	var in struct {
		File string `json:"file"`
	}
	if err := json.Unmarshal(args, &in); err != nil {
		return "", err
	}
	return t.docs.read(in.File)
}

// Setup registers the tool, and hands back its removal.
func (t *readTool) Setup() (func() error, error) {
	if t.registry == nil {
		return func() error { return nil }, nil
	}
	return t.registry.Register(t)
}
