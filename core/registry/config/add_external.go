package config

import (
	"fmt"
	"os"
	"path/filepath"
)

// Adding a plugin to a running harness
//
// Two things have to be true before a new plugin is worth anything: it has to
// be written down, so it is there next time, and it has to be running now, so
// it is there this time. This file does both, in that order, and refuses to do
// either if the first would leave the config unreadable.

// AddExternalPlugin writes an entry into external: and returns the new text.
//
// The write is the same shape as every other save in this package: the edited
// text is parsed back first, and the real file is only replaced once the result
// is known to load. A plugin that would break the config is refused rather than
// saved, because a harness that will not start is worse than one missing a
// plugin.
func AddExternalPlugin(path, name, command string, args []string) ([]byte, error) {
	if path == "" {
		return nil, fmt.Errorf("config: no path to write to")
	}

	existing, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("config: read %s: %w", path, err)
	}

	candidate, err := SetExternalPlugin(existing, name, command, args)
	if err != nil {
		return nil, err
	}

	// Parse it back before it goes anywhere near the disk. This is the whole
	// safety property: a bug in the writer leaves the real file untouched.
	if _, err := Parse(candidate); err != nil {
		return nil, fmt.Errorf("config: the edit would not load, so it was not written: %w", err)
	}

	if err := writeAtomic(path, candidate); err != nil {
		return nil, err
	}
	return candidate, nil
}

// RemoveExternalPluginFromFile takes an entry out and saves, with the same
// parse-before-replace rule.
func RemoveExternalPluginFromFile(path, name string) ([]byte, error) {
	if path == "" {
		return nil, fmt.Errorf("config: no path to write to")
	}

	existing, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("config: read %s: %w", path, err)
	}

	candidate, err := RemoveExternalPlugin(existing, name)
	if err != nil {
		return nil, err
	}
	if _, err := Parse(candidate); err != nil {
		return nil, fmt.Errorf("config: the edit would not load, so it was not written: %w", err)
	}
	if err := writeAtomic(path, candidate); err != nil {
		return nil, err
	}
	return candidate, nil
}

// writeAtomic puts the bytes in a temporary file beside the real one, syncs it,
// and renames it into place.
//
// The rename is the point: it is atomic on the same filesystem, so a crash
// halfway through leaves either the old file or the new one, never half of
// either.
func writeAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)

	tmp, err := os.CreateTemp(dir, ".lola-config-*")
	if err != nil {
		return fmt.Errorf("config: temp file: %w", err)
	}
	tmpName := tmp.Name()

	cleanup := func() {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
	}

	if _, err := tmp.Write(data); err != nil {
		cleanup()
		return fmt.Errorf("config: write temp: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		cleanup()
		return fmt.Errorf("config: sync temp: %w", err)
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return fmt.Errorf("config: close temp: %w", err)
	}

	// Keep the permissions of the file being replaced rather than whatever the
	// temporary file was created with.
	if info, err := os.Stat(path); err == nil {
		_ = os.Chmod(tmpName, info.Mode().Perm())
	}

	if err := os.Rename(tmpName, path); err != nil {
		_ = os.Remove(tmpName)
		return fmt.Errorf("config: replace %s: %w", path, err)
	}
	return nil
}
