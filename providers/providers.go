// Package providers is the seam for where model calls go: a list of
// OpenAI-compatible endpoints, and which one is in use.
//
// The point of it is that the endpoint is not fixed at startup. The runtime
// holds a registry, and the registry looks up the endpoint in force for every
// call — so changing provider takes effect on the next call rather than the
// next restart. That is what makes it possible to work against a small local
// model for plumbing and switch to a sharp one for the job in hand.
//
// Keys never live here. An entry names an endpoint and the environment variable
// its key comes from, and the key is read at the moment a call is made. So no
// key is ever written into a config file, handed to a page, or listed anywhere.
package providers

import (
	"context"
	"fmt"
	"os"
	"sort"
	"strings"
	"sync"

	"github.com/usually-broken/lola/core/llm"
)

// Entry is one endpoint the harness can talk to.
type Entry struct {
	// Name is what a person sees: "local", "openrouter".
	Name string `json:"name"`

	// URL is the endpoint root, without /chat/completions.
	URL string `json:"url"`

	// KeyEnv names the environment variable this endpoint's key is read from.
	// A variable's name is not a secret; its value never leaves this package
	// except as an Authorization header.
	KeyEnv string `json:"keyEnv,omitempty"`
}

// Builder makes the provider for an entry, given the key read for it. It is
// supplied by whoever wires the harness up, so this package does not depend on
// any particular adapter.
type Builder func(Entry, string) llm.Provider

// Registry holds the endpoints and which one is in use. It is itself a
// provider, which is what makes a switch take effect without rewiring anything.
type Registry struct {
	mu      sync.RWMutex
	entries []Entry
	current string
	build   Builder
}

// New builds the registry. The first entry is the one in use, so the config
// decides where the harness starts rather than the core guessing.
func New(build Builder, entries ...Entry) (*Registry, error) {
	if len(entries) == 0 {
		return nil, fmt.Errorf("providers: none configured")
	}

	seen := make(map[string]bool, len(entries))
	for _, e := range entries {
		if e.Name == "" {
			return nil, fmt.Errorf("providers: an entry has no name")
		}
		if e.URL == "" {
			return nil, fmt.Errorf("providers: %s has no url", e.Name)
		}
		if seen[e.Name] {
			return nil, fmt.Errorf("providers: duplicate provider %q", e.Name)
		}
		seen[e.Name] = true
	}

	return &Registry{
		entries: append([]Entry(nil), entries...),
		current: entries[0].Name,
		build:   build,
	}, nil
}

// All lists every endpoint, in the order they were configured.
func (r *Registry) All() []Entry {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return append([]Entry(nil), r.entries...)
}

// Current is the name of the endpoint in use.
func (r *Registry) Current() string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.current
}

// Set changes which endpoint is in use. It takes effect on the next call. An
// unknown name is refused rather than guessed at, and changes nothing.
func (r *Registry) Set(name string) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	if _, ok := r.find(name); !ok {
		return fmt.Errorf("providers: unknown provider %q (known: %v)", name, r.names())
	}
	r.current = name
	return nil
}

// find looks an entry up. The caller holds the lock.
func (r *Registry) find(name string) (Entry, bool) {
	for _, e := range r.entries {
		if e.Name == name {
			return e, true
		}
	}
	return Entry{}, false
}

// names lists the known provider names, sorted. The caller holds the lock.
func (r *Registry) names() []string {
	out := make([]string, 0, len(r.entries))
	for _, e := range r.entries {
		out = append(out, e.Name)
	}
	sort.Strings(out)
	return out
}

// Name identifies this provider.
func (r *Registry) Name() string { return "providers" }

// Complete sends the conversation to the endpoint in use.
func (r *Registry) Complete(ctx context.Context, req llm.Request) (llm.Response, error) {
	p, err := r.provider()
	if err != nil {
		return llm.Response{}, err
	}
	return p.Complete(ctx, req)
}

// Models lists what the endpoint in use offers, so a model can be chosen from a
// list. An endpoint that cannot list them returns none rather than failing.
func (r *Registry) Models(ctx context.Context) ([]string, error) {
	p, err := r.provider()
	if err != nil {
		return nil, err
	}

	lister, ok := p.(interface {
		Models(context.Context) ([]string, error)
	})
	if !ok {
		return nil, nil
	}
	return lister.Models(ctx)
}

// provider builds the provider for the endpoint in use, reading its key from
// the environment as it goes — so a key exported after startup is picked up on
// the next call rather than needing a restart.
//
// A missing key is not an error. Local endpoints need none, and inventing a
// failure for them would be worse than letting an endpoint that does need one
// say so itself.
func (r *Registry) provider() (llm.Provider, error) {
	r.mu.RLock()
	e, ok := r.find(r.current)
	build := r.build
	r.mu.RUnlock()

	if !ok {
		return nil, fmt.Errorf("providers: nothing in use")
	}
	if build == nil {
		return nil, fmt.Errorf("providers: no builder, so %q cannot be used", e.Name)
	}

	var key string
	if e.KeyEnv != "" {
		key = os.Getenv(e.KeyEnv)
	}
	return build(e, key), nil
}

// KeyEnvFor is the environment variable a provider's key is read from: the
// provider's name, upper-cased, with anything that is not a letter or a digit
// turned into an underscore, and _API_KEY on the end. So "openrouter" reads
// OPENROUTER_API_KEY, and there is no syntax for keys on purpose.
func KeyEnvFor(name string) string {
	var b strings.Builder
	for _, r := range strings.ToUpper(name) {
		switch {
		case r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
			b.WriteRune(r)
		default:
			b.WriteRune('_')
		}
	}
	return b.String() + "_API_KEY"
}

// ParseSpec reads one config item: "name=url". Anything else is an error rather
// than a guess, because a provider with no endpoint is no use and a silent
// fallback would send calls somewhere nobody asked for.
func ParseSpec(spec string) (Entry, error) {
	name, url, found := strings.Cut(spec, "=")
	name, url = strings.TrimSpace(name), strings.TrimSpace(url)

	if !found || name == "" || url == "" {
		return Entry{}, fmt.Errorf("providers: %q is not name=url", spec)
	}
	return Entry{Name: name, URL: url, KeyEnv: KeyEnvFor(name)}, nil
}

// ParseSpecs reads a whole config list.
func ParseSpecs(specs []string) ([]Entry, error) {
	out := make([]Entry, 0, len(specs))
	for _, s := range specs {
		e, err := ParseSpec(s)
		if err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, nil
}

// compile-time: the registry is a provider, which is the whole trick.
var _ llm.Provider = (*Registry)(nil)
