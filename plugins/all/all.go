// Package all blank-imports every plugin so that their factories register.
//
// This is the only file that lists plugins at compile time. A new plugin is
// added here so the compiler includes it; which plugins actually mount is
// decided by lola.yaml, not by this file.
//
//go:generate go run ./internal/gen
package all

import (
	// The catalog. Keep sorted.
	_ "github.com/usually-broken/lola/plugins/agentloop"
	_ "github.com/usually-broken/lola/plugins/creator"
	_ "github.com/usually-broken/lola/plugins/greet"
	_ "github.com/usually-broken/lola/plugins/openai"
	_ "github.com/usually-broken/lola/plugins/readfile"
	_ "github.com/usually-broken/lola/plugins/runshell"
	_ "github.com/usually-broken/lola/plugins/standard"
	_ "github.com/usually-broken/lola/plugins/tui"
	_ "github.com/usually-broken/lola/plugins/web"
	_ "github.com/usually-broken/lola/plugins/writefile"
)
