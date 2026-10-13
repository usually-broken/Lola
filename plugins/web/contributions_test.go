package web

import (
	"bytes"
	"encoding/json"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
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

// A contribution asking for a place this interface does not have is not handed
// to the page: the page would have nowhere to draw it and no way to say so.
func TestAContributionForAPlaceWeDoNotHaveIsDropped(t *testing.T) {
	seam := &offered{}
	seam.Add(plugin.Contribution{Place: "above-composer", Kind: plugin.KindChip, Name: "fine", Label: "Fine"})
	seam.Add(plugin.Contribution{Place: "nowhere-at-all", Kind: plugin.KindChip, Name: "lost", Label: "Lost"})

	u := &ui{contributions: seam}
	rec := httptest.NewRecorder()
	u.contributionsGet(rec, httptest.NewRequest(http.MethodGet, "/api/contributions", nil))

	var got []plugin.Contribution
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("the reply was not readable: %v", err)
	}
	if len(got) != 1 {
		t.Fatalf("got %d contributions, want only the one we can place", len(got))
	}
	if got[0].Name != "fine" {
		t.Fatalf("got %q, want fine", got[0].Name)
	}
}

// The drop is said out loud, naming the plugin and the place, so a control that
// never appears is a line of output rather than a mystery. It is said once, not
// on every poll.
func TestAMissingPlaceIsSaidOutLoudOnce(t *testing.T) {
	var said bytes.Buffer
	log.SetOutput(&said)
	defer log.SetOutput(os.Stderr)

	seam := &offered{}
	seam.Add(plugin.Contribution{
		Owner: "modechip",
		Place: "nowhere-at-all",
		Kind:  plugin.KindChip,
		Name:  "lost",
		Label: "Lost",
	})

	u := &ui{contributions: seam}
	for i := 0; i < 3; i++ {
		rec := httptest.NewRecorder()
		u.contributionsGet(rec, httptest.NewRequest(http.MethodGet, "/api/contributions", nil))
	}

	out := said.String()
	if !strings.Contains(out, "modechip") {
		t.Errorf("the output does not name the plugin that asked: %q", out)
	}
	if !strings.Contains(out, "nowhere-at-all") {
		t.Errorf("the output does not name the place that was asked for: %q", out)
	}
	if n := strings.Count(out, "nowhere-at-all"); n != 1 {
		t.Fatalf("said it %d times across three reads, want once", n)
	}
}

// Every place this interface claims to have must have somewhere in the page to
// put it. Without this, the list here and the markers in the page drift apart
// and a contribution goes missing with nothing to show for it.
func TestEveryPlaceHasSomewhereInThePage(t *testing.T) {
	page, err := assets.ReadFile("index.html")
	if err != nil {
		t.Fatalf("could not read the page: %v", err)
	}

	for _, place := range places {
		marker := `data-place="` + place + `"`
		if !strings.Contains(string(page), marker) {
			t.Errorf("the interface claims place %q but the page has no %s", place, marker)
		}
	}
}
