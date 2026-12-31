// Package mcp: a client for Model Context Protocol servers.
//
// MCP is JSON-RPC over a pipe: the server is a program started as a child
// process, one JSON message per line on its stdin, one per line back on its
// stdout. That is the same shape the external-plugin seam already speaks, so
// the working parts here — a process, a pipe, an id-matched waiting map, a
// deadline — are deliberately the same ones, with MCP's method names on them.
//
// Three methods are enough to be useful: initialize, tools/list, tools/call.
// Everything else a server can offer (resources, prompts, subscriptions) is
// left for when something needs it.
package mcp

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os/exec"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// callDeadline bounds one request to a server.
//
// A server that sends malformed output never answers at all — the spec says so
// — so a deadline is the only thing standing between a bad server and a run
// that hangs for ever.
const callDeadline = 60 * time.Second

// protocolVersion is what this client asks for. stdio servers answer with
// whatever they speak; 2025-11-25 is what a current one replies with.
const protocolVersion = "2025-11-25"

// Server is one MCP server running as a child process.
type Server struct {
	name string

	cmd   *exec.Cmd
	stdin io.WriteCloser

	writeMu sync.Mutex

	mu      sync.Mutex
	nextID  int
	waiting map[string]chan response

	// tools is what the server said it offers, filled by listTools.
	tools []ToolSpec

	// description is what the server said about itself in the handshake —
	// "instructions" in MCP's own words. Empty when it said nothing.
	description string

	// gone is set when the process has closed, so a dead server can be told
	// from one that is simply quiet.
	gone atomic.Bool
}

// ToolSpec is one tool as the server describes it.
type ToolSpec struct {
	Name        string          `json:"name"`
	Description string          `json:"description,omitempty"`
	InputSchema json.RawMessage `json:"inputSchema,omitempty"`
}

type request struct {
	JSONRPC string `json:"jsonrpc"`
	ID      any    `json:"id,omitempty"`
	Method  string `json:"method"`
	Params  any    `json:"params,omitempty"`
}

type response struct {
	ID     any             `json:"id"`
	Result json.RawMessage `json:"result"`
	Error  *struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

// Start launches a server and does the handshake.
func Start(ctx context.Context, name, command string, args []string, env map[string]string) (*Server, error) {
	cmd := exec.Command(command, args...)
	for k, v := range env {
		cmd.Env = append(cmd.Env, k+"="+v)
	}

	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, fmt.Errorf("mcp %s: %w", name, err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, fmt.Errorf("mcp %s: %w", name, err)
	}

	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("mcp %s: could not start %q: %w", name, command, err)
	}

	s := &Server{name: name, cmd: cmd, stdin: stdin, waiting: map[string]chan response{}}
	go s.read(stdout)

	if err := s.handshake(ctx); err != nil {
		_ = s.Close()
		return nil, err
	}
	return s, nil
}

// read turns each line from the server into a response, matched by id.
//
// Replies can arrive out of order — requests run concurrently on the other side
// — so the id is the only thing that says which answer is which.
func (s *Server) read(r io.Reader) {
	scanner := bufio.NewScanner(r)
	// A tool result can be large: the default 64K line limit would cut one off.
	scanner.Buffer(make([]byte, 0, 64*1024), 16*1024*1024)

	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || !strings.HasPrefix(line, "{") {
			continue // logs on stdout are a server's mistake, not ours to crash on
		}
		var res response
		if err := json.Unmarshal([]byte(line), &res); err != nil {
			continue
		}

		// A notification has no id and nothing to match it to.
		if res.ID == nil {
			continue
		}
		id := fmt.Sprint(res.ID)

		s.mu.Lock()
		ch, ok := s.waiting[id]
		delete(s.waiting, id)
		s.mu.Unlock()
		if ok {
			ch <- res
		}
	}

	s.gone.Store(true)

	// The server went away. Everyone still waiting is told, rather than left
	// until the deadline.
	s.mu.Lock()
	for id, ch := range s.waiting {
		ch <- response{Error: &struct {
			Code    int    `json:"code"`
			Message string `json:"message"`
		}{Code: -1, Message: "the server closed its output"}}
		delete(s.waiting, id)
	}
	s.mu.Unlock()
}

// handshake says hello and finds out what the server offers.
func (s *Server) handshake(ctx context.Context) error {
	result, err := s.call(ctx, "initialize", map[string]any{
		"protocolVersion": protocolVersion,
		"capabilities":    map[string]any{},
		"clientInfo":      map[string]any{"name": "lola", "version": "0.1"},
	})
	if err != nil {
		return err
	}

	// What the server says about itself. Its own words, so a pane can show them
	// rather than making something up from the name.
	var hello struct {
		Instructions string `json:"instructions"`
		ServerInfo   struct {
			Name    string `json:"name"`
			Version string `json:"version"`
		} `json:"serverInfo"`
	}
	if err := json.Unmarshal(result, &hello); err == nil {
		s.description = hello.Instructions
		if s.description == "" && hello.ServerInfo.Name != "" {
			s.description = hello.ServerInfo.Name
		}
	}

	// No id, no reply: this one is a notification.
	s.notify("notifications/initialized", nil)
	return s.listTools(ctx)
}

// notify sends a message that gets no answer.
func (s *Server) notify(method string, params any) {
	line, err := json.Marshal(request{JSONRPC: "2.0", Method: method, Params: params})
	if err != nil {
		return
	}
	s.writeMu.Lock()
	_, _ = s.stdin.Write(append(line, '\n'))
	s.writeMu.Unlock()
}

// call sends one request and waits for the response with its id.
func (s *Server) call(ctx context.Context, method string, params any) (json.RawMessage, error) {
	s.mu.Lock()
	s.nextID++
	id := fmt.Sprintf("%d", s.nextID)
	ch := make(chan response, 1)
	s.waiting[id] = ch
	s.mu.Unlock()

	defer func() {
		s.mu.Lock()
		delete(s.waiting, id)
		s.mu.Unlock()
	}()

	line, err := json.Marshal(request{JSONRPC: "2.0", ID: s.nextID, Method: method, Params: params})
	if err != nil {
		return nil, fmt.Errorf("mcp %s: %w", s.name, err)
	}

	s.writeMu.Lock()
	_, err = s.stdin.Write(append(line, '\n'))
	s.writeMu.Unlock()
	if err != nil {
		return nil, fmt.Errorf("mcp %s: could not write to %q: %w", s.name, method, err)
	}

	deadline := time.NewTimer(callDeadline)
	defer deadline.Stop()

	select {
	case res := <-ch:
		if res.Error != nil {
			return nil, fmt.Errorf("mcp %s: %s: %s", s.name, method, res.Error.Message)
		}
		return res.Result, nil
	case <-deadline.C:
		return nil, fmt.Errorf("mcp %s: %s did not answer within %s", s.name, method, callDeadline)
	case <-ctx.Done():
		return nil, fmt.Errorf("mcp %s: %s: %w", s.name, method, ctx.Err())
	}
}

// listTools asks what the server offers and keeps the answer.
func (s *Server) listTools(ctx context.Context) error {
	result, err := s.call(ctx, "tools/list", map[string]any{})
	if err != nil {
		return err
	}

	var body struct {
		Tools []ToolSpec `json:"tools"`
	}
	if err := json.Unmarshal(result, &body); err != nil {
		return fmt.Errorf("mcp %s: could not read its tool list: %w", s.name, err)
	}
	s.tools = body.Tools
	return nil
}

// Tools returns what the server offers.
func (s *Server) Tools() []ToolSpec { return s.tools }

// IsRunning reports whether the process is still there.
func (s *Server) IsRunning() bool { return !s.gone.Load() }

// Close stops the server.
func (s *Server) Close() error {
	_ = s.stdin.Close()
	if s.cmd != nil && s.cmd.Process != nil {
		_ = s.cmd.Process.Kill()
		_, _ = s.cmd.Process.Wait()
	}
	return nil
}
