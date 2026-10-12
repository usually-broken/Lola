package registry

import (
	"errors"
	"reflect"
	"testing"

	"github.com/usually-broken/lola/core"
)

// fake is a test plugin that records when it is set up and torn down, so the
// registry's ordering guarantees can be asserted directly.
type fake struct {
	name      string
	setupErr  error
	events    *[]string
	teardown  func() error
	noTearDow bool
}

func (f *fake) Name() string { return f.name }

func (f *fake) Setup() (func() error, error) {
	if f.setupErr != nil {
		return nil, f.setupErr
	}
	*f.events = append(*f.events, "up:"+f.name)
	if f.noTearDow {
		return nil, nil
	}
	return func() error {
		*f.events = append(*f.events, "down:"+f.name)
		if f.teardown != nil {
			return f.teardown()
		}
		return nil
	}, nil
}

func TestMountThenUnmountRunsInReverse(t *testing.T) {
	var events []string
	r := New()

	a := &fake{name: "a", events: &events}
	b := &fake{name: "b", events: &events}
	c := &fake{name: "c", events: &events}

	if err := r.Mount(a, b, c); err != nil {
		t.Fatalf("Mount: %v", err)
	}
	if err := r.Unmount(); err != nil {
		t.Fatalf("Unmount: %v", err)
	}

	want := []string{"up:a", "up:b", "up:c", "down:c", "down:b", "down:a"}
	if !reflect.DeepEqual(events, want) {
		t.Fatalf("events = %v, want %v", events, want)
	}
}

func TestNamesAreInMountOrder(t *testing.T) {
	var events []string
	r := New()
	if err := r.Mount(&fake{name: "a", events: &events}, &fake{name: "b", events: &events}); err != nil {
		t.Fatalf("Mount: %v", err)
	}
	if got, want := r.Names(), []string{"a", "b"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("Names() = %v, want %v", got, want)
	}
}

func TestDuplicateNameUnwindsEverything(t *testing.T) {
	var events []string
	r := New()

	err := r.Mount(
		&fake{name: "a", events: &events},
		&fake{name: "a", events: &events},
	)
	if !errors.Is(err, core.ErrDuplicatePlugin) {
		t.Fatalf("err = %v, want ErrDuplicatePlugin", err)
	}
	if got, want := events, []string{"up:a", "down:a"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("events = %v, want %v", events, want)
	}
	if len(r.Names()) != 0 {
		t.Fatalf("registry should be empty after a failed mount, got %v", r.Names())
	}
}

func TestSetupFailureUnwindsEarlierPlugins(t *testing.T) {
	var events []string
	r := New()
	boom := errors.New("boom")

	err := r.Mount(
		&fake{name: "a", events: &events},
		&fake{name: "b", events: &events, setupErr: boom},
		&fake{name: "c", events: &events},
	)
	if !errors.Is(err, boom) {
		t.Fatalf("err = %v, want boom", err)
	}
	if got, want := events, []string{"up:a", "down:a"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("events = %v, want %v", events, want)
	}
	if len(r.Names()) != 0 {
		t.Fatalf("registry should be empty after a failed mount, got %v", r.Names())
	}
}

func TestUnmountAttemptsEveryTeardown(t *testing.T) {
	var events []string
	r := New()
	bad := errors.New("bad teardown")

	if err := r.Mount(
		&fake{name: "a", events: &events},
		&fake{name: "b", events: &events, teardown: func() error { return bad }},
		&fake{name: "c", events: &events},
	); err != nil {
		t.Fatalf("Mount: %v", err)
	}

	err := r.Unmount()
	if !errors.Is(err, bad) {
		t.Fatalf("err = %v, want bad", err)
	}
	// c tears down, b fails, a still tears down.
	want := []string{"up:a", "up:b", "up:c", "down:c", "down:b", "down:a"}
	if !reflect.DeepEqual(events, want) {
		t.Fatalf("events = %v, want %v", events, want)
	}
}

func TestPluginMayReturnNilTeardown(t *testing.T) {
	var events []string
	r := New()

	if err := r.Mount(&fake{name: "a", events: &events, noTearDow: true}); err != nil {
		t.Fatalf("Mount: %v", err)
	}
	if err := r.Unmount(); err != nil {
		t.Fatalf("Unmount: %v", err)
	}
	if got, want := events, []string{"up:a"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("events = %v, want %v", events, want)
	}
}
