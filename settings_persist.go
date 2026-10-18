package main

import (
	"log"

	"github.com/usually-broken/lola/core/home"
	"github.com/usually-broken/lola/core/settings"
)

// persistSettings keeps the choices a person makes from an interface, and
// applies the ones they made last time.
//
// It is here rather than inside the settings package because the location of
// the file is the harness's business: the settings view is handed a path like
// it is handed everything else, which keeps it testable without a home folder.
//
// A file that cannot be read is reported and ignored. The harness starts on its
// defaults, which are the safe ones, rather than refusing to start at all.
func persistSettings(s *settings.Settings) *settings.Settings {
	path := home.SettingsPath()
	if err := s.PersistTo(path); err != nil {
		log.Printf("settings: could not read %s: %v — starting on defaults", path, err)
	}
	return s
}
