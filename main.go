package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/usually-broken/lola/core/agent"
	"github.com/usually-broken/lola/core/frontend"
	"github.com/usually-broken/lola/core/llm"
	"github.com/usually-broken/lola/core/plugin"
	"github.com/usually-broken/lola/core/tools"
	"github.com/usually-broken/lola/plugins/agentloop"
	"github.com/usually-broken/lola/plugins/openai"

	// Blank-imported so every plugin's factory registers. Which plugins
	// actually mount is decided by lola.yaml, not by this import.
	_ "github.com/usually-broken/lola/plugins/all"

	"github.com/usually-broken/lola/registry/config"
)

func main() {
	task := flag.String("task", "", "give the agent a task and run it to completion")
	prompt := flag.String("prompt", "", "ask the model one question and print the reply")
	model := flag.String("model", "gemma4:cloud", "model to use")
	baseURL := flag.String("base-url", "", "OpenAI-compatible endpoint (default: local Ollama)")
	configPath := flag.String("config", config.DefaultPath, "path to the plugin config file")
	tuiMode := flag.Bool("tui", false, "full-screen terminal interface")
	toolName := flag.String("tool", "", "run one tool by name instead of calling a model")
	toolArgs := flag.String("tool-args", "{}", "JSON arguments for -tool")
	listTools := flag.Bool("tools", false, "list the registered tools and exit")
	listPlugins := flag.Bool("plugins", false, "list every plugin available to mount and exit")
	debug := flag.Bool("debug", false, "print the full conversation after an agent run")
	flag.Parse()

	fmt.Println("Lola: an agent harness where everything is a plugin.")

	if *listPlugins {
		for _, name := range plugin.Names() {
			fmt.Printf("  %s\n", name)
		}
		return
	}

	// The tree comes from the config file, not from this program. Adding a
	// plugin is a line in lola.yaml.
	cfg, err := config.LoadResolved(*configPath)
	if err != nil {
		log.Fatalf("failed to load config: %v", err)
	}

	toolRegistry := tools.New()
	tree, err := cfg.Build(plugin.Deps{Tools: toolRegistry})
	if err != nil {
		log.Fatalf("failed to build tree: %v", err)
	}
	defer func() {
		if err := tree.Unmount(); err != nil {
			log.Printf("failed to unmount tree: %v", err)
		}
	}()

	fmt.Println("mounted:", strings.Join(tree.Names(), ", "))

	// The TUI frontend, when asked for. It is a plugin too, reached through
	// the tree like everything else.
	if *tuiMode {
		rt, err := buildRuntime(tree, toolRegistry, *model, *configPath, *baseURL)
		if err != nil {
			log.Fatalf("%v", err)
		}
		fe, err := frontendFromTree(tree)
		if err != nil {
			log.Fatalf("%v", err)
		}
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		if err := fe.Run(ctx, rt); err != nil {
			log.Fatalf("tui: %v", err)
		}
		return
	}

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

	if *prompt == "" && *task == "" {
		return
	}

	// The model adapter is mounted as a plugin too, so it is reached through
	// the tree rather than built here.
	provider, err := modelProvider(tree, *baseURL)
	if err != nil {
		log.Fatalf("%v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	if *prompt != "" {
		resp, err := provider.Complete(ctx, llm.Request{
			Model:    *model,
			Messages: []llm.Message{{Role: llm.RoleUser, Content: *prompt}},
		})
		if err != nil {
			log.Fatalf("model call failed: %v", err)
		}
		fmt.Println(resp.Content)
		return
	}

	// The agent loop is mounted as a plugin too, so the loop driving this run
	// is the one the config chose.
	loop, err := agentFromTree(tree)
	if err != nil {
		log.Fatalf("%v", err)
	}

	// Watch it work, when it's our default loop.
	if al, ok := loop.(*agentloop.Plugin); ok {
		al.OnStep = func(step int, msg llm.Message) {
			if len(msg.ToolCalls) == 0 {
				fmt.Printf("  step %d: model answered\n", step)
				return
			}
			for _, call := range msg.ToolCalls {
				fmt.Printf("  step %d: calls %s %s\n", step, call.Name, string(call.Arguments))
			}
		}
	}

	res, err := loop.Run(ctx, provider, *model, *task)
	if err != nil {
		log.Fatalf("agent run failed: %v", err)
	}

	if *debug {
		for i, m := range res.Messages {
			b, _ := json.Marshal(m)
			fmt.Printf("  [%d] %s\n", i, string(b))
		}
	}

	fmt.Printf("finished in %d step(s)\n", res.Steps)
	fmt.Println(res.Content)
}

// modelProvider pulls the model adapter out of the mounted tree. If the tree
// has no adapter, it says so plainly.
func modelProvider(tree *config.Tree, baseURL string) (llm.Provider, error) {
	p, ok := tree.Get("openai")
	if !ok {
		return nil, fmt.Errorf("no model adapter mounted: add 'openai' to %s", config.DefaultPath)
	}
	adapter, ok := p.(*openai.Plugin)
	if !ok {
		return nil, fmt.Errorf("mounted openai plugin is not a model adapter")
	}
	if baseURL != "" {
		return openai.New(openai.Options{BaseURL: baseURL}), nil
	}
	return adapter.Provider(), nil
}

// agentFromTree pulls the agent loop out of the mounted tree.
func agentFromTree(tree *config.Tree) (agent.Agent, error) {
	p, ok := tree.Get("agent_loop")
	if !ok {
		return nil, fmt.Errorf("no agent loop mounted: add 'agent_loop' to %s", config.DefaultPath)
	}
	a, ok := p.(agent.Agent)
	if !ok {
		return nil, fmt.Errorf("mounted agent_loop plugin is not an agent")
	}
	return a, nil
}

// frontendFromTree pulls the TUI frontend out of the mounted tree.
func frontendFromTree(tree *config.Tree) (frontend.Frontend, error) {
	p, ok := tree.Get("tui")
	if !ok {
		return nil, fmt.Errorf("no frontend mounted: add 'tui' to %s", config.DefaultPath)
	}
	f, ok := p.(interface{ Frontend() frontend.Frontend })
	if !ok {
		return nil, fmt.Errorf("mounted tui plugin is not a frontend")
	}
	return f.Frontend(), nil
}

// buildRuntime assembles what a frontend needs from the mounted tree.
func buildRuntime(tree *config.Tree, toolRegistry *tools.Registry, model, configPath, baseURL string) (frontend.Runtime, error) {
	provider, err := modelProvider(tree, baseURL)
	if err != nil {
		return frontend.Runtime{}, err
	}
	loop, err := agentFromTree(tree)
	if err != nil {
		return frontend.Runtime{}, err
	}
	return frontend.Runtime{
		Agent:      loop,
		Provider:   provider,
		Tools:      toolRegistry,
		Plugins:    tree.Names(),
		Model:      model,
		ConfigPath: configPath,
	}, nil
}
