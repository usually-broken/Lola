package providers

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/usually-broken/lola/core/llm"
)

// recorder is a provider that remembers which entry it was built for, so a
// switch can be shown to reach the next call rather than the next restart.
type recorder struct {
	entry Entry
	key   string
	reply string
}

func (r *recorder) Name() string { return "recorder" }

func (r *recorder) Complete(context.Context, llm.Request) (llm.Response, error) {
	return llm.Response{Content: r.entry.Name + ":" + r.reply}, nil
}

func newRecorderBuilder(built *[]Entry) Builder {
	return func(e Entry, key string) llm.Provider {
		*built = append(*built, e)
		return &recorder{entry: e, key: key, reply: "answered"}
	}
}

func TestTheFirstProviderIsTheOneInUse(t *testing.T) {
	var built []Entry
	r, err := New(newRecorderBuilder(&built),
		Entry{Name: "local", URL: "http://127.0.0.1:11434/v1"},
		Entry{Name: "cloud", URL: "https://example.invalid/v1"},
	)
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	if got := r.Current(); got != "local" {
		t.Fatalf("current = %q, want local", got)
	}
}

// The point of the seam: a switch has to reach the next call, or the endpoint is
// still fixed in practice.
func TestSwitchingReachesTheNextCall(t *testing.T) {
	var built []Entry
	r, err := New(newRecorderBuilder(&built),
		Entry{Name: "local", URL: "http://127.0.0.1:11434/v1"},
		Entry{Name: "cloud", URL: "https://example.invalid/v1"},
	)
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	res, err := r.Complete(context.Background(), llm.Request{})
	if err != nil {
		t.Fatalf("Complete: %v", err)
	}
	if !strings.HasPrefix(res.Content, "local:") {
		t.Fatalf("the first call went to %q, want local", res.Content)
	}

	if err := r.Set("cloud"); err != nil {
		t.Fatalf("Set: %v", err)
	}

	res, err = r.Complete(context.Background(), llm.Request{})
	if err != nil {
		t.Fatalf("Complete after the switch: %v", err)
	}
	if !strings.HasPrefix(res.Content, "cloud:") {
		t.Fatalf("the call after the switch went to %q, want cloud", res.Content)
	}
}

func TestAnUnknownProviderIsRefusedAndChangesNothing(t *testing.T) {
	var built []Entry
	r, err := New(newRecorderBuilder(&built), Entry{Name: "local", URL: "http://127.0.0.1:11434/v1"})
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	if err := r.Set("nonsense"); err == nil {
		t.Fatal("switching to an unknown provider was allowed")
	}
	if got := r.Current(); got != "local" {
		t.Fatalf("current = %q, want it left alone", got)
	}
}

func TestAKeyIsReadFromTheEnvironmentAtCallTime(t *testing.T) {
	const name = "provtest"

	t.Setenv(KeyEnvFor(name), "secret-value")

	var built []Entry
	keys := map[string]string{}
	build := func(e Entry, key string) llm.Provider {
		built = append(built, e)
		keys[e.Name] = key
		return &recorder{entry: e}
	}

	r, err := New(build, Entry{Name: name, URL: "https://example.invalid/v1", KeyEnv: KeyEnvFor(name)})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if _, err := r.Complete(context.Background(), llm.Request{}); err != nil {
		t.Fatalf("Complete: %v", err)
	}

	if keys[name] != "secret-value" {
		t.Fatalf("the key handed to the provider was %q", keys[name])
	}

	// The key is a value in the environment, not something the harness stores
	// or lists: it is nowhere in the entries.
	for _, e := range r.All() {
		if strings.Contains(e.KeyEnv, "secret-value") {
			t.Fatal("the key leaked into the entry")
		}
	}
}

func TestMissingKeyIsNotAnErrorSoLocalEndpointsStillWork(t *testing.T) {
	os.Unsetenv(KeyEnvFor("nokey"))

	var built []Entry
	r, err := New(newRecorderBuilder(&built), Entry{Name: "nokey", URL: "http://127.0.0.1:11434/v1", KeyEnv: KeyEnvFor("nokey")})
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	if _, err := r.Complete(context.Background(), llm.Request{}); err != nil {
		t.Fatalf("a local endpoint with no key should still work: %v", err)
	}
}

func TestNewRefusesWhatItCannotUse(t *testing.T) {
	cases := []struct {
		what    string
		entries []Entry
	}{
		{"nothing at all", nil},
		{"an entry with no name", []Entry{{URL: "http://127.0.0.1:11434/v1"}}},
		{"an entry with no url", []Entry{{Name: "local"}}},
		{"the same name twice", []Entry{{Name: "local", URL: "a"}, {Name: "local", URL: "b"}}},
	}

	for _, c := range cases {
		if _, err := New(nil, c.entries...); err == nil {
			t.Errorf("New accepted %s", c.what)
		}
	}
}

func TestParseSpecReadsNameAndURLAndNamesTheKeyVariable(t *testing.T) {
	e, err := ParseSpec("  openrouter = https://openrouter.ai/api/v1  ")
	if err != nil {
		t.Fatalf("ParseSpec: %v", err)
	}
	if e.Name != "openrouter" || e.URL != "https://openrouter.ai/api/v1" {
		t.Fatalf("parsed %+v", e)
	}
	if e.KeyEnv != "OPENROUTER_API_KEY" {
		t.Fatalf("keyEnv = %q, want OPENROUTER_API_KEY", e.KeyEnv)
	}

	for _, bad := range []string{"", "local", "=http://x", "local="} {
		if _, err := ParseSpec(bad); err == nil {
			t.Errorf("ParseSpec accepted %q", bad)
		}
	}
}
