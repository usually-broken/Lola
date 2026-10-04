// Package openai implements llm.Provider for any OpenAI-compatible
// /chat/completions endpoint. Ollama's local server and hosted gateways such
// as OpenRouter speak the same shape, so pointing the harness at a different
// backend is a matter of changing BaseURL and APIKey.
package openai

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/usually-broken/lola/core/llm"
)

// DefaultBaseURL is the local Ollama server.
const DefaultBaseURL = "http://127.0.0.1:11434/v1"

// Provider talks to an OpenAI-compatible chat completions endpoint.
type Provider struct {
	baseURL string
	apiKey  string
	client  *http.Client
}

// Options configures a Provider.
type Options struct {
	// BaseURL is the endpoint root, without /chat/completions. Defaults to
	// DefaultBaseURL when empty.
	BaseURL string

	// APIKey is sent as a bearer token when non-empty. Local servers usually
	// do not need one.
	APIKey string

	// HTTPClient overrides the default client. Useful in tests.
	HTTPClient *http.Client
}

// New returns a Provider for an OpenAI-compatible endpoint.
func New(opts Options) *Provider {
	baseURL := opts.BaseURL
	if baseURL == "" {
		baseURL = DefaultBaseURL
	}

	client := opts.HTTPClient
	if client == nil {
		client = &http.Client{Timeout: 120 * time.Second}
	}

	return &Provider{
		baseURL: strings.TrimRight(baseURL, "/"),
		apiKey:  opts.APIKey,
		client:  client,
	}
}

// Name identifies this provider.
func (p *Provider) Name() string { return "openai" }

type chatRequest struct {
	Model       string        `json:"model"`
	Messages    []llm.Message `json:"messages"`
	Temperature *float64      `json:"temperature,omitempty"`
	Stream      bool          `json:"stream"`
}

type chatResponse struct {
	Choices []struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
	} `json:"choices"`
	Error *struct {
		Message string `json:"message"`
	} `json:"error"`
}

// Complete sends the conversation to the endpoint and returns the reply.
func (p *Provider) Complete(ctx context.Context, req llm.Request) (llm.Response, error) {
	body, err := json.Marshal(chatRequest{
		Model:       req.Model,
		Messages:    req.Messages,
		Temperature: req.Temperature,
	})
	if err != nil {
		return llm.Response{}, fmt.Errorf("openai: encode request: %w", err)
	}

	httpReq, err := http.NewRequestWithContext(
		ctx, http.MethodPost, p.baseURL+"/chat/completions", bytes.NewReader(body),
	)
	if err != nil {
		return llm.Response{}, fmt.Errorf("openai: build request: %w", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")
	if p.apiKey != "" {
		httpReq.Header.Set("Authorization", "Bearer "+p.apiKey)
	}

	httpResp, err := p.client.Do(httpReq)
	if err != nil {
		return llm.Response{}, fmt.Errorf("openai: send request: %w", err)
	}
	defer httpResp.Body.Close()

	var parsed chatResponse
	if err := json.NewDecoder(httpResp.Body).Decode(&parsed); err != nil {
		return llm.Response{}, fmt.Errorf("openai: decode response (status %s): %w", httpResp.Status, err)
	}

	if parsed.Error != nil {
		return llm.Response{}, fmt.Errorf("openai: %s", parsed.Error.Message)
	}
	if httpResp.StatusCode != http.StatusOK {
		return llm.Response{}, fmt.Errorf("openai: unexpected status %s", httpResp.Status)
	}
	if len(parsed.Choices) == 0 {
		return llm.Response{}, fmt.Errorf("openai: response contained no choices")
	}

	return llm.Response{Content: parsed.Choices[0].Message.Content}, nil
}
