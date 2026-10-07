package guard

import "testing"

func TestFromSpecWithEmptyListsKeepsDefaults(t *testing.T) {
	home := t.TempDir()
	r := FromSpec(home, "", Spec{})

	if len(r.Protected) == 0 {
		t.Error("an empty spec should keep the default protected list")
	}
	if len(r.Dangerous) == 0 {
		t.Error("an empty spec should keep the default dangerous list")
	}
}

func TestFromSpecReplacesLists(t *testing.T) {
	home := t.TempDir()
	r := FromSpec(home, "", Spec{
		Protected: []string{"/custom/protected"},
		Dangerous: []string{"shred-only"},
	})

	if len(r.Protected) != 1 || r.Protected[0] != "/custom/protected" {
		t.Errorf("protected = %v, want the spec's list", r.Protected)
	}
	if len(r.Dangerous) != 1 || r.Dangerous[0] != "shred-only" {
		t.Errorf("dangerous = %v, want the spec's list", r.Dangerous)
	}
}

func TestFromSpecKeepsTheSourceGated(t *testing.T) {
	home := t.TempDir()
	src := t.TempDir()

	r := FromSpec(home, src, Spec{Gated: []string{"/only/this"}})

	found := false
	for _, g := range r.Gated {
		if g == src {
			found = true
		}
	}
	if !found {
		t.Fatalf("the source must stay gated even when the spec lists its own: %v", r.Gated)
	}
}

func TestFromSpecRulesStillProtect(t *testing.T) {
	home := t.TempDir()
	r := FromSpec(home, "", Spec{
		Protected: []string{"/somewhere/sealed"},
	})

	if got := r.Check("write_file", []byte(`{"path":"/somewhere/sealed/x.txt"}`)); got != Deny {
		t.Fatalf("a spec-protected path should be denied, got %s", got)
	}
}
