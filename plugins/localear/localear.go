// Package localear runs the recogniser on this machine.
//
// The harness reaches a transcription endpoint over HTTP, which is the same whether that
// endpoint is a service or something running here. This plugin is the "something running
// here": it starts a command when the harness starts and stops it when the harness goes,
// so the ear has the lifetime the resident worker used to have.
//
// It is not part of the public tree. The command it runs is specific to one machine.
package localear

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/usually-broken/lola/core"
	"github.com/usually-broken/lola/core/plugin"
)

func init() {
	plugin.Register("localear", func(d plugin.Deps) (core.Plugin, error) {
		return &Plugin{}, nil
	})
}

// Plugin supervises one process.
type Plugin struct {
	cmd *exec.Cmd
}

func (p *Plugin) Name() string { return "localear" }

func (p *Plugin) About() plugin.About {
	return plugin.About{
		Kind: plugin.KindVoice,
		What: "Runs the recogniser on this machine, for the ear to post to.",
	}
}

// command is what to run, read from the voice settings so it is edited where the rest of
// voice is edited rather than in a shell profile.
func command() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	body, err := os.ReadFile(filepath.Join(home, ".lola", "voice.json"))
	if err != nil {
		return ""
	}
	var settings struct {
		Command string `json:"listenCommand"`
		URL     string `json:"listenUrl"`
	}
	if json.Unmarshal(body, &settings) != nil {
		return ""
	}
	return strings.TrimSpace(settings.Command)
}

// Setup starts the process and hands back something that stops it.
func (p *Plugin) Setup() (func() error, error) {
	line := command()
	if line == "" {
		return func() error { return nil }, nil
	}

	cmd := exec.Command("/bin/sh", "-c", line)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("localear: %w", err)
	}
	p.cmd = cmd

	return func() error {
		if p.cmd != nil && p.cmd.Process != nil {
			p.cmd.Process.Kill()
			p.cmd.Wait()
		}
		return nil
	}, nil
}

var _ core.Plugin = (*Plugin)(nil)
