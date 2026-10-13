package web

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/usually-broken/lola/core/plugin"
)

// offered is a stand-in for the contributions seam, so the endpoint can be
// tested without mounting a plugin to fill it.
type offered struct{ items []plugin.Contribution }

func (o *offered) Add(c plugin.Contribution)  { o.items = append(o.items, c) }
func (o *offered) All() []plugin.Contribution { return o.items }

// What a plugin offered is what the page is told, with the place and the kind
// intact, because the page decides both how to draw it and where.
func TestThePageIsToldWhatPluginsOffered(t *testing.T) {
	seam := &offered{}
	seam.Add(plugin.Contribution{
		Place:   "above-composer",
		Kind:    plugin.KindSelect,
		Name:    "mode",
		Label:   "Mode",
		Value:   "standard",
		Options: []string{"standard", "creator"},
		Action:  "/api/modes/set",
	})

	u := &ui{contributions: seam}
	rec := httptest.NewRecorder()
	u.contributionsGet(rec, httptest.NewRequest(http.MethodGet, "/api/contributions", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("got status %d, want 200", rec.Code)
	}

	var got []plugin.Contribution
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("the reply was not readable: %v", err)
	}
	if len(got) != 1 {
		t.Fatalf("got %d contributions, want 1", len(got))
	}
	if got[0].Place != "above-composer" || got[0].Kind != plugin.KindSelect {
		t.Fatalf("got place %q kind %q", got[0].Place, got[0].Kind)
	}
	if got[0].Value != "standard" || len(got[0].Options) != 2 {
		t.Fatalf("got value %q with %d options", got[0].Value, len(got[0].Options))
	}
}

// With nothing collecting contributions the page gets an empty list rather
// than an error, because nothing offering anything is an ordinary state.
func TestThePageGetsAnEmptyListWithNothingOffered(t *testing.T) {
	u := &ui{}
	rec := httptest.NewRecorder()
	u.contributionsGet(rec, httptest.NewRequest(http.MethodGet, "/api/contributions", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("got status %d, want 200", rec.Code)
	}
	if body := rec.Body.String(); body != "[]" {
		t.Fatalf("got %q, want []", body)
	}
}
