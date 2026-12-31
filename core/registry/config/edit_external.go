package config

import (
	"fmt"
	"os"
	"strings"
)

// ExternalFileOf reports which file an external plugin runs from, asked of the
// config rather than guessed from the name.
//
// A plugin's name and its file name can differ — "dice" running dice.py, "both"
// running a compiled binary called both — so anything that edits a plugin's
// program has to ask where it is rather than assume.
func ExternalFileOf(path, name string) (string, error) {
	if path == "" {
		return "", fmt.Errorf("no config path")
	}
	body, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("read %s: %w", path, err)
	}
	cfg, err := Parse(body)
	if err != nil {
		return "", err
	}

	for _, e := range cfg.External {
		if e.Name != name {
			continue
		}
		if file := fileFromSpec(e); file != "" {
			return file, nil
		}
		return "", fmt.Errorf("%q runs from a command rather than a file, so it cannot be edited in place", name)
	}
	return "", fmt.Errorf("no external plugin called %q", name)
}

// fileFromSpec works out which file a spec runs.
//
// The cases that matter: a file run directly (a compiled binary, or a script with
// a shebang), or an interpreter given the file as its last argument. Anything
// else — a shell -c string, a piped command — has no single file to edit, and
// saying so is better than picking one at random.
func fileFromSpec(e ExternalSpec) string {
	command := strings.TrimSpace(e.Command)
	if command == "" {
		return ""
	}

	// An interpreter with the file as its only argument: python3 dice.py.
	if len(e.Args) == 1 && !strings.HasPrefix(e.Args[0], "-") && strings.Contains(e.Args[0], ".") {
		return e.Args[0]
	}
	if len(e.Args) > 0 {
		if strings.HasPrefix(e.Args[0], "-c") {
			return "" // a shell string, not a file
		}
		return ""
	}

	// Run directly, so the command is the file.
	return command
}

// RenameExternalInFile changes a plugin's name and the file it runs from, in one
// edit, and refuses to write anything that would not parse.
//
// Both together because a half-renamed plugin — config saying one name, disk
// saying another — cannot be found again by either.
func RenameExternalInFile(path, from, to, newFile string) ([]byte, error) {
	if path == "" {
		return nil, fmt.Errorf("config: no path to write to")
	}
	if err := checkExternalName(to); err != nil {
		return nil, err
	}

	existing, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("config: read %s: %w", path, err)
	}

	candidate, err := renameExternal(existing, from, to, newFile)
	if err != nil {
		return nil, err
	}

	// Parse before writing. The same rule as everywhere else here: a bug in the
	// writer leaves the real file alone.
	if _, err := Parse(candidate); err != nil {
		return nil, fmt.Errorf("config: the rename would not load, so it was not written: %w", err)
	}

	if err := writeAtomic(path, candidate); err != nil {
		return nil, err
	}
	return candidate, nil
}

// renameExternal does the text edit for RenameExternalInFile.
func renameExternal(existing []byte, from, to, newFile string) ([]byte, error) {
	lines := strings.Split(string(existing), "\n")

	inEntry := false
	done := false
	for i, line := range lines {
		trimmed := strings.TrimSpace(line)

		if strings.HasPrefix(trimmed, "- name:") {
			inEntry = strings.TrimSpace(strings.TrimPrefix(trimmed, "- name:")) == from
			if inEntry {
				lines[i] = strings.Replace(line, "- name:"+strings.TrimSpace(strings.TrimPrefix(trimmed, "- name:")),
					"- name: "+to, 1)
				done = true
			}
			continue
		}

		if !inEntry {
			continue
		}
		// Past the entry once a new one starts.
		if strings.HasPrefix(trimmed, "- ") && !strings.HasPrefix(trimmed, "- name:") {
			inEntry = false
			continue
		}

		// The file is either the command (run directly) or the last argument.
		if strings.HasPrefix(trimmed, "args:") {
			lines[i] = strings.Replace(line, from, to, 1)
			continue
		}
		if strings.HasPrefix(trimmed, "command:") && newFile != "" {
			// Only when the command is the file itself, not an interpreter.
			if !strings.Contains(trimmed, "python") && !strings.Contains(trimmed, "sh") &&
				!strings.Contains(trimmed, "node") {
				old := strings.TrimSpace(strings.TrimPrefix(trimmed, "command:"))
				lines[i] = strings.Replace(line, old, newFile, 1)
			}
		}
	}

	if !done {
		return nil, fmt.Errorf("config: no external plugin called %q", from)
	}
	return []byte(strings.Join(lines, "\n")), nil
}
