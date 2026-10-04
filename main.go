package main

import (
	"fmt"
	"log"

	"github.com/usually-broken/lola/plugins/greet"
	"github.com/usually-broken/lola/registry"
)

func main() {
	fmt.Println("Lola: an agent harness where everything is a plugin.")

	r := registry.New()

	// The tree. Every line here is a plugin; adding capability means adding
	// a line, not editing the core.
	if err := r.Mount(
		&greet.Plugin{},
	); err != nil {
		log.Fatalf("failed to mount tree: %v", err)
	}

	fmt.Println("mounted:", r.Names())

	if err := r.Unmount(); err != nil {
		log.Fatalf("failed to unmount tree: %v", err)
	}
}
