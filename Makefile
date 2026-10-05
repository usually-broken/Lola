# Lola — build and install.
#
# Everything Lola needs at runtime lives under one folder, ~/.lola (or
# $LOLA_HOME). `make install` puts the binary in ~/.lola/bin and the default
# config in ~/.lola/lola.yaml.

LOLA_HOME ?= $(HOME)/.lola

.PHONY: build test install uninstall clean run

build:
	go build -o lola .

test:
	go test ./...

# Install the binary and a default config into the Lola home directory.
install: build
	@mkdir -p $(LOLA_HOME)/bin
	@cp lola $(LOLA_HOME)/bin/lola
	@if [ ! -f $(LOLA_HOME)/lola.yaml ]; then \
		cp lola.yaml $(LOLA_HOME)/lola.yaml; \
		echo "installed default config to $(LOLA_HOME)/lola.yaml"; \
	else \
		echo "kept existing config at $(LOLA_HOME)/lola.yaml"; \
	fi
	@echo "installed $(LOLA_HOME)/bin/lola"
	@echo "add $(LOLA_HOME)/bin to your PATH to run 'lola' from anywhere"

uninstall:
	@rm -f $(LOLA_HOME)/bin/lola
	@echo "removed $(LOLA_HOME)/bin/lola"

clean:
	@rm -f lola

run: build
	./lola
