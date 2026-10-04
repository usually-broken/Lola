package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/usually-broken/lola/core/llm"
	"github.com/usually-broken/lola/core/tools"
	"github.com/usually-broken/lola/plugins/greet"
	"github.com/usually-broken/lola/plugins/openai"
	"github.com/usually-broken/lola/plugins/readfile"
	"github.com/usually-broken/lola/plugins/runshell"
	"github.com/usually-broken/lola/plugins/writefile"
	"github.com/usually-broken/lola/registry"
)

func main() {
	prompt := flag.String("prompt", "", "ask the model one question and print the reply")
	model := flag.String("model", "gemma4:cloud", "model to send the prompt to")
	baseURL := flag.String("base-url", "", "OpenAI-compatible endpoint (default: local Ollama)")
	toolName := flag.String("tool", "", "run one tool by name instead of calling a model")
	toolArgs := flag.String("tool-args", "{}", "JSON arguments for -tool")
	listTools := flag.Bool("tools", false, "list the registered tools and exit")
	flag.Parse()

	fmt.Println("Lola: an agent harness where everything is a plugin.")

	toolRegistry := tools.New()

	r := registry.New()

	// The tree. Every line here is a plugin; adding capability means adding a
	// line, not editing the core.
	if err := r.Mount(
		&greet.Plugin{},
		readfile.New(toolRegistry),
		writefile.New(toolRegistry),
		runshell.New(toolRegistry),
	); err != nil {
		log.Fatalf("failed to mount tree: %v", err)
	}
	defer func() {
		if err := r.Unmount(); err != nil {
			log.Printf("failed to unmount tree: %v", err)
		}
	}()

	fmt.Println("mounted:", strings.Join(r.Names(), ", "))

	if *listTools {
		for _, t := range toolRegistry.Names() {
			tool, _ := toolRegistry.Get(t)
			fmt.Printf("  %-12s %s\n", t, tool.Description())
		}
		return
	}

	if *toolName != "" {
		out, err := toolRegistry.Run(context.Background(), *toolName, json.RawMessage(*toolArgs))
		if err != nil {
			log.Fatalf("tool call failed: %v", err)
		}
		fmt.Println(out)
		return
	}

	if *prompt == "" {
		return
	}

	// The seam in use: this code knows only llm.Provider, never the concrete
	// adapter behind it.
	provider := openai.New(openai.Options{BaseURL: *baseURL})

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	resp, err := provider.Complete(ctx, llm.Request{
		Model: *model,
		Messages: []llm.Message{
			{Role: llm.RoleUser, Content: *prompt},
		},
	})
	if err != nil {
		log.Fatalf("model call failed: %v", err)
	}

	fmt.Println(resp.Content)
}
