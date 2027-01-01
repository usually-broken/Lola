package creator

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/usually-broken/lola/core/plugin"
	"github.com/usually-broken/lola/core/registry/config"
	"github.com/usually-broken/lola/core/tools"
)

// writePlugin is the tool that writes a plugin.
//
// It does one job and one job only: put a program on disk where the harness
// keeps external plugins, and record how to run it. It does not mount it — that
// is mount_plugin's job, and keeping them apart means a plugin can be written,
// checked, and then mounted deliberately rather than appearing the moment it
// exists.
//
// Nothing here knows what C is. A plugin arrives as a file name with an
// extension and a command that turns it into something running, and that
// command is run. A language the harness has never heard of works exactly as
// well as one it has, because the only thing that knows how to build the file
// is the line the caller supplied.
type writePlugin struct {
	configPath string
	tree       plugin.Plugins
}

func (t *writePlugin) Name() string { return "write_plugin" }

func (t *writePlugin) Description() string {
	return `Write a new external plugin: a program the harness starts and talks to over a pipe. It is saved to ~/.lola/plugins/ and recorded in the config, but NOT mounted until mount_plugin is called.

Any language works. You supply two things: a file name WITH its extension, and a "run" command that turns that file into something running. The harness runs your command and nothing else — it has no list of languages and no special cases.

Examples of run commands:
  dice.py  → python3 {path}
  dice.go  → go build -o {dir}/dice {path} && {dir}/dice
  dice.c   → cc -o {dir}/dice {path} && {dir}/dice
  dice.rs  → rustc -o {dir}/dice {path} && {dir}/dice
  dice.sh  → bash {path}
{path} is replaced with the file's full path and {dir} with the folder it is in. The command runs in that folder, so relative paths work too.

The program MUST speak this protocol, or the harness will refuse it:

1. On the first line, print ONE JSON object and flush it — the handshake:
   {"protocol":1,"name":"<plugin name>","tools":[...],"parts":[...],"panes":[...],"contributions":[...]}
   protocol must be 1. Both lists are optional.
   A tool is {"name":"...","description":"...","schema":{<JSON Schema>}}
   A part is {"name":"...","text":"..."} for fixed text, or {"name":"...","live":true} to be asked for its text each time the prompt is assembled.
   A pane is {"slot":"details","title":"...","rows":[{"label":"...","value":"..."}]} — a titled panel on the page.
   A contribution is {"place":"above-composer","kind":"chip","name":"...","label":"..."} — a small control above the message box.
   For panes, chips and fragments in full, read the manual: docs_read "external-plugins.md".

2. Then read one line at a time from stdin. Each line is a request:
   {"id":"1","method":"call","tool":"<tool name>","args":{...}}   to run a tool
   {"id":"2","method":"part","tool":"<part name>"}                to ask a live part for its text

3. For each request, print ONE JSON line and flush it:
   {"id":"<same id>","result":"<text>"}    on success
   {"id":"<same id>","error":"<why>"}      on failure

Flush after every line or the harness will wait forever. Never print anything except these JSON lines on stdout — use stderr for anything else. Exit when stdin closes.

The plugin is started once after being written, to prove it says hello. If it does not, what you get back is what the program actually said — usually the compiler or interpreter telling you exactly what is wrong.

A complete working example, a Python plugin called dice with one tool:

file "dice.py":
import json, sys, random
print(json.dumps({"protocol":1,"name":"dice","tools":[{"name":"roll","description":"Roll a die from 1 to 10.","schema":{"type":"object","properties":{}}}]}), flush=True)
for line in sys.stdin:
    req = json.loads(line)
    print(json.dumps({"id":req["id"],"result":str(random.randint(1,10))}), flush=True)

run command:
python3 {path}`
}

func (t *writePlugin) Schema() json.RawMessage {
	return json.RawMessage(`{
		"type": "object",
		"properties": {
			"name": {
				"type": "string",
				"description": "The plugin's name: letters, digits, dashes and underscores. This is what mount_plugin uses."
			},
			"file": {
				"type": "string",
				"description": "The file name WITH its extension, e.g. dice.py, dice.go, dice.c. The language is chosen here, by you, not by the harness."
			},
			"run": {
				"type": "string",
				"description": "The command that turns the file into something running, run in a shell from the plugins folder. {path} becomes the file's full path, {dir} its folder. For a compiled language, build and then run the binary in the same command."
			},
			"contents": {
				"type": "string",
				"description": "The whole program."
			},
			"overwrite": {
				"type": "boolean",
				"description": "Replace a plugin of the same name that is already there. Without this an existing name is refused and nothing is touched."
			}
		},
		"required": ["name", "file", "run", "contents", "why"]
	}`)
}

type writePluginArgs struct {
	Name      string `json:"name"`
	File      string `json:"file"`
	Run       string `json:"run"`
	Contents  string `json:"contents"`
	Overwrite bool   `json:"overwrite"`
}

func (t *writePlugin) Run(ctx context.Context, raw json.RawMessage) (string, error) {
	var a writePluginArgs
	if err := json.Unmarshal(raw, &a); err != nil {
		return "", fmt.Errorf("write_plugin: bad arguments: %w", err)
	}

	name := strings.TrimSpace(a.Name)
	file := strings.TrimSpace(a.File)
	run := strings.TrimSpace(a.Run)

	if name == "" {
		return "", fmt.Errorf("write_plugin: a name is required")
	}
	if file == "" {
		return "", fmt.Errorf("write_plugin: a file name with its extension is required, e.g. dice.py")
	}
	if run == "" {
		return "", fmt.Errorf("write_plugin: a run command is required, or there is no way to know how to start this")
	}
	if strings.TrimSpace(a.Contents) == "" {
		return "", fmt.Errorf("write_plugin: the program itself is required")
	}
	if t.configPath == "" {
		return "", fmt.Errorf("write_plugin: this harness has no config file to record a plugin in")
	}

	dir := filepath.Join(filepath.Dir(t.configPath), "plugins")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", fmt.Errorf("write_plugin: make %s: %w", dir, err)
	}

	source := filepath.Join(dir, file)
	command := strings.NewReplacer("{path}", quotePath(source), "{dir}", quotePath(dir)).Replace(run)

	// Refuse to overwrite a program somebody wrote unless asked. A tool that
	// quietly replaces work is worse than one that stops and says so.
	existing := false
	if _, err := os.Stat(source); err == nil {
		if !a.Overwrite {
			return "", fmt.Errorf("write_plugin: %s already exists, so nothing was written. Pass overwrite to replace it", source)
		}
		existing = true
	}

	previous, _ := os.ReadFile(source)

	if err := os.WriteFile(source, []byte(a.Contents), 0o755); err != nil {
		return "", fmt.Errorf("write_plugin: write %s: %w", source, err)
	}

	// Prove it before recording it. A plugin that cannot say hello is not a
	// plugin, and finding that out now — with what the program actually said —
	// is the difference between one clear error and a dozen confusing ones.
	if err := probe(ctx, dir, command); err != nil {
		if existing && len(previous) > 0 {
			_ = os.WriteFile(source, previous, 0o755)
		} else {
			_ = os.Remove(source)
		}
		return "", fmt.Errorf("write_plugin: the plugin did not start, so nothing was recorded:\n%w", err)
	}

	// The harness starts it through a shell, because the run command may be
	// several steps — build then run — and pretending otherwise was what glued
	// a file path onto the end of somebody's command.
	if _, err := config.AddExternalPlugin(t.configPath, name, "sh", []string{"-c", command}); err != nil {
		if existing && len(previous) > 0 {
			_ = os.WriteFile(source, previous, 0o755)
		} else {
			_ = os.Remove(source)
		}
		return "", fmt.Errorf("write_plugin: %w", err)
	}

	// Tell the running tree as well. The config alone is not enough: the tree
	// only knows what it was built with, so a plugin written now would be
	// unknown until the harness restarted — which is the whole thing this is
	// meant to avoid.
	//
	// A tree that refuses it has lost nothing: the config is already saved, so
	// the plugin is there at the next start. That is said plainly rather than
	// dressed up as a failure, because it is not one.
	live := true
	if t.tree != nil {
		if err := t.tree.AddExternal(name, "sh", []string{"-c", command}); err != nil {
			live = false
		}
	}

	var b strings.Builder
	fmt.Fprintf(&b, "wrote %s and recorded it as %q", source, name)
	fmt.Fprintf(&b, "\nrun command: %s", command)
	if live {
		b.WriteString("\nnot mounted yet: call mount_plugin with this name to start it now")
	} else {
		b.WriteString("\nsaved, but this running harness did not take it: it will load at the next start")
	}
	return b.String(), nil
}

// probe starts the plugin once and checks it says hello.
//
// The error it returns is what the program actually wrote, not a parse error.
// That distinction matters: a C compiler once said "unknown file type in", and
// this harness reported it as "handshake is not JSON: invalid character 'l'" —
// the compiler's own message read as if the plugin had said it, which sent
// somebody hunting in entirely the wrong place.

// quotePath makes a file path safe to drop into a shell command.
//
// The run command is run through a shell, so an unquoted path is read as shell
// syntax rather than as a name. On Unix that bites when a path contains a space;
// on Windows it bites every time, because the separator is a backslash and the
// shell eats it as an escape — C:\Users\me\dice.py becomes C:Usersmedice.py.
// Single quotes on Unix; on Windows the backslashes are doubled so they survive
// the shell, and the result is quoted as well.
func quotePath(p string) string {
	if runtime.GOOS == "windows" {
		// Forward slashes: Windows takes them everywhere, and then there is no
		// backslash left for the shell to eat.
		return "'" + strings.ReplaceAll(p, "\\", "/") + "'"
	}
	return "'" + strings.ReplaceAll(p, "'", `'\''`) + "'"
}

func probe(ctx context.Context, dir, command string) error {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()

	cmd := exec.CommandContext(ctx, "sh", "-c", command)
	cmd.Dir = dir
	cmd.Stdin = strings.NewReader("")

	var out, errOut strings.Builder
	cmd.Stdout = &out
	cmd.Stderr = &errOut

	runErr := cmd.Run()

	stdout := strings.TrimSpace(out.String())
	stderr := strings.TrimSpace(errOut.String())

	if stdout == "" {
		// Nothing on stdout at all. Whatever the program said about why is far
		// more useful than anything this package could invent.
		if stderr != "" {
			return fmt.Errorf("%s", stderr)
		}
		if runErr != nil {
			return fmt.Errorf("it produced no output and exited: %v", runErr)
		}
		return fmt.Errorf("it produced no output at all, so it never said hello")
	}

	first := strings.SplitN(stdout, "\n", 2)[0]
	var hand struct {
		Protocol int    `json:"protocol"`
		Name     string `json:"name"`
	}
	if err := json.Unmarshal([]byte(first), &hand); err != nil {
		// It said something, but not a handshake. Show what it said, and if it
		// also complained, show that too — the reason is usually in the stderr.
		msg := fmt.Sprintf("its first line is not a handshake: %s", first)
		if stderr != "" {
			msg += "\nand it said: " + stderr
		}
		return fmt.Errorf("%s", msg)
	}
	if hand.Protocol != 1 {
		return fmt.Errorf("it speaks protocol %d, this harness speaks 1", hand.Protocol)
	}
	if hand.Name == "" {
		return fmt.Errorf("its handshake has no name")
	}
	return nil
}

var _ tools.Tool = (*writePlugin)(nil)
