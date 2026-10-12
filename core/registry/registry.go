// Package registry mounts and unmounts plugins. It is the only machinery in
// the harness that knows the tree exists: everything else is a plugin that
// has been mounted into it.
package registry

import (
	"errors"

	"github.com/usually-broken/lola/core"
)

// Registry owns an ordered set of mounted plugins. Mount order is preserved
// so that unmount can run in reverse, unwinding the tree the way it was built.
type Registry struct {
	mounted []mountedPlugin
}

type mountedPlugin struct {
	name     string
	teardown func() error
}

// New returns an empty registry.
func New() *Registry {
	return &Registry{}
}

// Mount calls Setup on each plugin in order and remembers their teardowns.
//
// Mounting is all-or-nothing. If any plugin fails to set up, every plugin
// mounted before it is unmounted again, in reverse order, so a failed mount
// leaves nothing behind. The error names the plugin that failed.
func (r *Registry) Mount(plugins ...core.Plugin) error {
	for _, p := range plugins {
		if r.has(p.Name()) {
			r.unwindAll()
			return errors.Join(core.ErrDuplicatePlugin, errors.New(p.Name()))
		}

		teardown, err := p.Setup()
		if err != nil {
			r.unwindAll()
			return err
		}

		r.mounted = append(r.mounted, mountedPlugin{name: p.Name(), teardown: teardown})
	}

	return nil
}

// Unmount unmounts every plugin in reverse mount order, undoing the tree from
// the top down. It returns the first teardown error encountered, but always
// attempts every teardown so that one bad plugin cannot strand the rest.
func (r *Registry) Unmount() error {
	var firstErr error
	for i := len(r.mounted) - 1; i >= 0; i-- {
		if err := r.unwind(i); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	r.mounted = nil
	return firstErr
}

// Names returns the mounted plugin names in mount order.
func (r *Registry) Names() []string {
	names := make([]string, len(r.mounted))
	for i, m := range r.mounted {
		names[i] = m.name
	}
	return names
}

// has reports whether a plugin with the given name is already mounted.
func (r *Registry) has(name string) bool {
	for _, m := range r.mounted {
		if m.name == name {
			return true
		}
	}
	return false
}

// unwind calls the teardown at index i, if the plugin supplied one, and
// removes it from the mounted set.
func (r *Registry) unwind(i int) error {
	m := r.mounted[i]
	if m.teardown == nil {
		return nil
	}
	return m.teardown()
}

// unwindAll unmounts everything mounted so far, in reverse order. Used when a
// later plugin fails part-way through Mount.
func (r *Registry) unwindAll() {
	for i := len(r.mounted) - 1; i >= 0; i-- {
		_ = r.unwind(i)
	}
	r.mounted = nil
}
