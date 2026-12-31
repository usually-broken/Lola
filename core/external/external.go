// Package external runs a plugin as a separate process that speaks JSON over
// its own standard input and output.
//
// The point is that a plugin does not have to be compiled into the harness.
// Anything that can hold a conversation down a pipe — Go, Rust, Python, a
// shell script, something written for a laugh — can be a plugin, because the
// harness never looks inside it. It asks what it offers, and then calls it.
//
// Why a handshake rather than a manifest: a manifest is a second place to be
// wrong. It says "I offer a tool called read_file", and the process has to
// actually be that, and the two drift apart. Here the process is the only
// source of truth — it says what it offers when it connects, and the harness
// registers exactly that, and nothing can be stale because nothing is written
// down twice.
//
// The cost is that every external plugin is a process that has to start before
// the harness knows what it can do. That is why the parts that run on every
// turn — the agent loop, the router, the sessions — stay compiled, and only
// things with a job of their own go out to a pipe.
package external

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os/exec"
	"sync"
	"time"

	"github.com/usually-broken/lola/core/plugin"
)

// Protocol version. A plugin that speaks something else is refused rather than
// half-understood, because a mismatch discovered halfway through a turn is
// worse than one discovered at startup.
const Protocol = 1

// Handshake is the first line a plugin writes after it starts. It says what
// the process offers, and nothing else happens until the harness has read it.
type Handshake struct {
	// Protocol is the version of this conversation the plugin speaks.
	Protocol int `json:"protocol"`

	// Name identifies the plugin in logs and in the tree.
	Name string `json:"name"`

	// Tools are the tools it contributes, described exactly as the harness
	// would describe one of its own.
	Tools []ToolSpec `json:"tools,omitempty"`

	// Parts are the things it wants added to the prompt — text the model is
	// told before anything else. A part marked live is asked for its text each
	// time the prompt is assembled rather than once at mount.
	Parts []PartSpec `json:"parts,omitempty"`

	// Contributions are the small things it wants on the interface: a chip
	// above the composer, a fragment of markup, a selector.
	//
	// A chip or a selector travels as data and is drawn by the frontend. A
	// fragment cannot travel as data, because it is markup — so a fragment here
	// is asked for its text by the same request a live prompt part uses, and the
	// harness fills it in when the page asks what to draw.
	Contributions []plugin.Contribution `json:"contributions,omitempty"`

	// Panes are sections it wants drawn in the interface, described as plain
	// data: a slot, a title, and rows of label and value.
	//
	// Data rather than markup on purpose. A frontend lays rows out however it
	// likes, so the same pane reads correctly in a page, a terminal and a window
	// — and a plugin does not have to know which one is looking.
	Panes []plugin.Pane `json:"panes,omitempty"`
}

// PartSpec is one prompt part a plugin offers.
type PartSpec struct {
	// Name identifies it. Two parts with one name are a mistake, not a merge.
	Name string `json:"name"`

	// Order places it: lower comes first.
	Order int `json:"order,omitempty"`

	// Text is what the model is told. Empty for a live part, which answers
	// when asked instead.
	Text string `json:"text,omitempty"`

	// Live means the plugin is asked for the text each time the prompt is
	// assembled. A part describing something that changes — the time, what is
	// running — has to be able to answer later rather than once.
	Live bool `json:"live,omitempty"`

	// About is one line for a screen, so a person can see why it is there.
	About string `json:"about,omitempty"`
}

// ToolSpec is one tool a plugin offers. It carries the same three things a
// compiled tool exposes: a name, a description, and a schema.
type ToolSpec struct {
	Name        string          `json:"name"`
	Description string          `json:"description"`
	Schema      json.RawMessage `json:"schema"`
}

// Request is a line the harness writes to a plugin.
type Request struct {
	// ID ties a reply to its request, so a plugin may answer out of order or
	// work on several at once without the harness confusing them.
	ID string `json:"id"`

	// Method is what to do. For now: "call" runs a tool.
	Method string `json:"method"`

	// Tool names the tool for "call".
	Tool string `json:"tool,omitempty"`

	// Args are the model-supplied arguments, as raw JSON.
	Args json.RawMessage `json:"args,omitempty"`
}

// Response is a line a plugin writes back.
type Response struct {
	// ID echoes the request it answers.
	ID string `json:"id"`

	// Result is what the tool returned, on success.
	Result string `json:"result,omitempty"`

	// Error is why it failed. A plugin that fails a call is not a broken
	// plugin — the error goes to the model, in place of a result.
	Error string `json:"error,omitempty"`
}

// Process is a running external plugin: the pipe to it, and the bookkeeping
// needed to ask it things and know which answer belongs to which question.
//
// One goroutine reads its output and hands each response to whoever is waiting
// for that ID. Everything else writes, under a lock, so two tools called at
// once cannot interleave half a line each.
type Process struct {
	name  string
	cmd   *exec.Cmd
	stdin io.WriteCloser
	hand  Handshake

	mu      sync.Mutex
	nextID  int
	waiting map[string]chan Response

	writeMu sync.Mutex

	done     chan struct{}
	closeErr error
}

// HandshakeTimeout is how long a plugin has to say what it offers. A plugin
// that starts but never speaks would hang the first turn that used it, so it is
// given a few seconds and then refused rather than left to stall the harness.
const HandshakeTimeout = 5 * time.Second

// Start launches a plugin and reads its handshake.
//
// It returns only once the plugin has said what it offers, or has failed to
// say it. A plugin that starts but never speaks is a plugin that would hang the
// first turn that used it, so it is refused here instead.
func Start(name, path string, args ...string) (*Process, error) {
	cmd := exec.Command(path, args...)

	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, fmt.Errorf("external %s: stdin: %w", name, err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, fmt.Errorf("external %s: stdout: %w", name, err)
	}
	// The plugin's own noise goes to the harness's stderr, so a plugin that
	// prints to stderr for debugging does not corrupt the protocol, which is
	// carried on stdout and nothing else.
	cmd.Stderr = cmd.Stdout

	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("external %s: start: %w", name, err)
	}

	p := &Process{
		name:    name,
		cmd:     cmd,
		stdin:   stdin,
		waiting: make(map[string]chan Response),
		done:    make(chan struct{}),
	}

	reader := bufio.NewReader(stdout)

	// Read the handshake with a deadline. The read itself cannot be given one,
	// so it happens in a goroutine and the timeout abandons it.
	type handResult struct {
		line []byte
		err  error
	}
	handCh := make(chan handResult, 1)
	go func() {
		line, err := reader.ReadBytes('\n')
		handCh <- handResult{line: line, err: err}
	}()

	var hr handResult
	select {
	case hr = <-handCh:
	case <-time.After(HandshakeTimeout):
		_ = cmd.Process.Kill()
		return nil, fmt.Errorf("external %s: said nothing in %s", name, HandshakeTimeout)
	}

	if hr.err != nil {
		_ = cmd.Process.Kill()
		return nil, fmt.Errorf("external %s: no handshake: %w", name, hr.err)
	}
	if err := json.Unmarshal(hr.line, &p.hand); err != nil {
		_ = cmd.Process.Kill()
		return nil, fmt.Errorf("external %s: handshake is not JSON: %w", name, err)
	}
	if p.hand.Protocol != Protocol {
		_ = cmd.Process.Kill()
		return nil, fmt.Errorf("external %s: speaks protocol %d, this harness speaks %d",
			name, p.hand.Protocol, Protocol)
	}
	if p.hand.Name == "" {
		p.hand.Name = name
	}

	go p.read(reader)
	return p, nil
}

// Handshake is what the plugin said it offers.
func (p *Process) Handshake() Handshake { return p.hand }

// Name is the plugin's own name, or the one it was started under when it did
// not give one.
func (p *Process) Name() string { return p.hand.Name }

// read takes each line the plugin writes and hands it to whoever is waiting.
//
// It is also how the harness notices the plugin has gone: when the pipe closes,
// everything still waiting is told, rather than waiting forever for an answer
// that is never coming.
func (p *Process) read(r *bufio.Reader) {
	defer close(p.done)

	for {
		line, err := r.ReadBytes('\n')
		if err != nil {
			p.fail(err)
			return
		}
		if len(line) == 0 {
			continue
		}

		var resp Response
		if err := json.Unmarshal(line, &resp); err != nil {
			// A plugin that writes something unreadable has broken the
			// protocol. Its callers are told, and the process stops being
			// useful — but this does not take the harness with it.
			p.fail(fmt.Errorf("external %s: unreadable reply: %w", p.name, err))
			return
		}

		p.mu.Lock()
		ch, ok := p.waiting[resp.ID]
		delete(p.waiting, resp.ID)
		p.mu.Unlock()

		if ok {
			ch <- resp
		}
	}
}

// fail wakes everyone still waiting, with the reason the plugin stopped.
func (p *Process) fail(err error) {
	p.mu.Lock()
	p.closeErr = err
	waiting := p.waiting
	p.waiting = make(map[string]chan Response)
	p.mu.Unlock()

	for _, ch := range waiting {
		ch <- Response{Error: fmt.Sprintf("plugin stopped: %v", err)}
	}
	for _, ch := range waiting {
		close(ch)
	}
}

// Call runs one of the plugin's tools and returns what it said.
func (p *Process) Call(ctx context.Context, tool string, args json.RawMessage) (string, error) {
	return p.send(ctx, Request{Method: "call", Tool: tool, Args: args})
}

// Part asks a live prompt part for its text. It is the same conversation as a
// tool call, with a different method, because a part that answers late is
// exactly a function the harness has to ring up.
func (p *Process) Part(ctx context.Context, name string) (string, error) {
	return p.send(ctx, Request{Method: "part", Tool: name})
}

// send writes one request and waits for the answer that carries its id.
func (p *Process) send(ctx context.Context, req Request) (string, error) {
	p.mu.Lock()
	p.nextID++
	id := fmt.Sprintf("%d", p.nextID)
	ch := make(chan Response, 1)
	p.waiting[id] = ch
	p.mu.Unlock()

	req.ID = id
	line, err := json.Marshal(req)
	if err != nil {
		p.forget(id)
		return "", fmt.Errorf("external %s: encode request: %w", p.name, err)
	}
	line = append(line, '\n')

	p.writeMu.Lock()
	_, werr := p.stdin.Write(line)
	p.writeMu.Unlock()
	if werr != nil {
		p.forget(id)
		return "", fmt.Errorf("external %s: write: %w", p.name, werr)
	}

	select {
	case resp, ok := <-ch:
		if !ok {
			return "", fmt.Errorf("external %s: stopped before answering", p.name)
		}
		if resp.Error != "" {
			return "", fmt.Errorf("%s", resp.Error)
		}
		return resp.Result, nil
	case <-ctx.Done():
		p.forget(id)
		return "", ctx.Err()
	case <-p.done:
		return "", fmt.Errorf("external %s: stopped", p.name)
	}
}

// forget drops a request nobody is waiting for any more.
func (p *Process) forget(id string) {
	p.mu.Lock()
	delete(p.waiting, id)
	p.mu.Unlock()
}

// Stop asks the plugin to finish, then makes sure it has.
//
// Killing it is not a failure: a plugin that will not close its own stdin is
// exactly what a kill is for, so the resulting error is swallowed. Only a
// failure to reap the process is reported, because that would leave a zombie.
func (p *Process) Stop() error {
	_ = p.stdin.Close()

	select {
	case <-p.done:
		// It noticed the closed pipe and finished by itself.
	case <-time.After(2 * time.Second):
		// It did not, so stop asking.
	}

	if p.cmd.Process != nil {
		_ = p.cmd.Process.Kill()
	}
	if err := p.cmd.Wait(); err != nil {
		// Anything that is not the kill we just did is worth saying.
		if _, isExit := err.(*exec.ExitError); !isExit {
			return err
		}
	}
	return nil
}
