// Package docs offers the manual, so a model can read how to build a plugin
// instead of guessing at it from a tool description.
//
// The documentation is embedded at build time, so a distributed binary carries
// its own manual. It is also read from disk when the files are there — the
// embedded copy is the fallback, not the truth. That means a doc edited while
// the harness runs is read as it is now, without a rebuild, which is the point:
// documentation that can only be corrected by recompiling is documentation
// that goes stale.
package docs

import (
	"embed"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/usually-broken/lola/core"
	"github.com/usually-broken/lola/core/plugin"
	"github.com/usually-broken/lola/core/prompt"
)

// Dir is where the documentation lives inside this package. It sits under the
// plugin rather than at the repository root because //go:embed cannot reach
// outside its own directory — and because the manual shipping beside the thing
// it describes is the right shape anyway.
const Dir = "docs"

// Index is the file that names each document and says what it is for. It is
// JSON rather than a header line in each file, so adding a document means one
// edit instead of a convention to remember.
const Index = "index.json"

//go:embed docs
var embedded embed.FS

// entry is one line of the contents page.
type entry struct {
	File  string `json:"file"`
	About string `json:"about"`
}

// Plugin mounts the documentation.
type Plugin struct {
	prompt *prompt.Registry
	tool   *readTool
	root   string
}

// New builds the plugin. The root is where the repository lives, so the docs
// can be read from disk when they are there; empty means the embedded copy.
func New(root string) core.Plugin { return &Plugin{root: root} }

func init() {
	plugin.Register("docs", func(d plugin.Deps) (core.Plugin, error) {
		p := &Plugin{prompt: d.Prompt}
		p.tool = &readTool{registry: d.Tools, docs: p}
		return p, nil
	})
}

// Name is how the tree knows this plugin.
func (p *Plugin) Name() string { return "docs" }

// Setup adds the contents page to the prompt and hands back its removal.
func (p *Plugin) Setup() (func() error, error) {
	if p.prompt == nil {
		return nil, fmt.Errorf("docs: nothing to add the contents to")
	}

	part := prompt.Part{
		Name:  "docs",
		Order: 950,
		About: "The contents page of the manual, so the model knows what it can read.",
		Live:  p.contents,
	}
	if err := p.prompt.Add(part); err != nil {
		return nil, err
	}

	// The tool is registered by its own Setup, and taken back out by the same
	// teardown, so unmounting leaves nothing behind.
	toolTeardown, err := p.tool.Setup()
	if err != nil {
		p.prompt.Remove("docs")
		return nil, err
	}

	// A part that outlives its plugin lies about what is mounted — the clock
	// plugin had exactly this bug.
	return func() error {
		p.prompt.Remove("docs")
		return toolTeardown()
	}, nil
}

// read returns a document by name.
//
// Any file in the folder may be read, not only the ones named in the index.
// The index is a contents page, not a lock: a document added without updating
// it should still be readable rather than stranded.
func (p *Plugin) read(name string) (string, error) {
	clean := filepath.Base(strings.TrimSpace(name))
	if clean != strings.TrimSpace(name) || clean == "." || clean == "" {
		return "", fmt.Errorf("docs: %q is not a document name", name)
	}
	if !strings.HasSuffix(clean, ".md") {
		clean += ".md"
	}

	if body, ok := p.fromDisk(clean); ok {
		return body, nil
	}
	body, err := fs.ReadFile(embedded, filepath.Join(Dir, clean))
	if err != nil {
		return "", fmt.Errorf("docs: no document called %q", clean)
	}
	return string(body), nil
}

// fromDisk reads a document from the working tree, which is what makes an edit
// visible without a rebuild.
func (p *Plugin) fromDisk(name string) (string, bool) {
	if p.root == "" {
		return "", false
	}
	body, err := os.ReadFile(filepath.Join(p.root, "plugins", "docs", Dir, name))
	if err != nil {
		return "", false
	}
	return string(body), true
}

// contents is the index as the prompt sees it: one line per document, with
// what it is for. Short on purpose — it is in every prompt, so every word here
// is paid for on every turn.
func (p *Plugin) contents() string {
	entries, err := p.index()
	if err != nil || len(entries) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("The manual. Use docs_read with a file name to read one in full.\n")
	for _, e := range entries {
		b.WriteString("- " + e.File + " — " + e.About + "\n")
	}
	return strings.TrimRight(b.String(), "\n")
}

// index reads the contents page, preferring the working tree.
func (p *Plugin) index() ([]entry, error) {
	var body []byte
	if raw, ok := p.fromDisk(Index); ok {
		body = []byte(raw)
	} else {
		raw, err := fs.ReadFile(embedded, filepath.Join(Dir, Index))
		if err != nil {
			return nil, err
		}
		body = raw
	}
	var entries []entry
	if err := json.Unmarshal(body, &entries); err != nil {
		return nil, fmt.Errorf("docs: %s is not a list of documents: %w", Index, err)
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].File < entries[j].File })
	return entries, nil
}
