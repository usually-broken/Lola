package config

import (
	"fmt"
	"strings"
)

// Adding an external plugin to the config
//
// Same rule as SetPluginSetting: the file is hand-edited, so it is not
// rewritten from a parsed struct. Comments, blank lines, ordering and every
// section this code does not understand survive. The writer edits the text in
// place and only touches the lines it was asked to change.
//
// The safety property is the same one, and it is the reason this returns text
// rather than writing it: the caller parses the result back before putting it
// on disk. A bug here leaves the real config exactly as it was.

// SetExternalPlugin adds one entry under external:, or replaces the entry with
// the same name if there is one.
//
// Replacing rather than appending a second entry with the same name matters:
// the parser refuses duplicates, so appending would turn a working config into
// one that will not load at all.
func SetExternalPlugin(existing []byte, name, command string, args []string) ([]byte, error) {
	name = strings.TrimSpace(name)
	command = strings.TrimSpace(command)
	if name == "" {
		return nil, fmt.Errorf("config: an external plugin needs a name")
	}
	if command == "" {
		return nil, fmt.Errorf("config: external plugin %q needs a command", name)
	}
	if err := checkExternalName(name); err != nil {
		return nil, err
	}
	if err := checkCommand(command); err != nil {
		return nil, err
	}

	var block []string
	block = append(block, fmt.Sprintf("  - name: %s", name))
	block = append(block, fmt.Sprintf("    command: %s", command))
	if len(args) > 0 {
		quoted := make([]string, 0, len(args))
		for _, arg := range args {
			if err := checkArg(arg); err != nil {
				return nil, err
			}
			quoted = append(quoted, quoteArg(arg))
		}
		block = append(block, "    args: "+strings.Join(quoted, " "))
	}

	lines := strings.Split(string(existing), "\n")

	sectionAt := -1
	for i, raw := range lines {
		if strings.HasPrefix(strings.TrimSpace(raw), "external:") {
			sectionAt = i
			break
		}
	}

	// No section at all: add one at the end, with this entry in it.
	if sectionAt < 0 {
		out := strings.TrimRight(string(existing), "\n")
		out += "\n\n# Plugins that are not compiled in: the harness starts them and talks to"
		out += "\n# them over a pipe.\nexternal:\n"
		out += strings.Join(block, "\n") + "\n"
		return []byte(out), nil
	}

	// Find where the section ends: the first line at column zero after it.
	sectionEnd := len(lines)
	for i := sectionAt + 1; i < len(lines); i++ {
		raw := lines[i]
		if strings.TrimSpace(raw) == "" {
			continue
		}
		if !strings.HasPrefix(raw, " ") && !strings.HasPrefix(raw, "\t") {
			sectionEnd = i
			break
		}
	}

	// Look for an existing entry with this name, so it is replaced in place
	// rather than duplicated.
	for i := sectionAt + 1; i < sectionEnd; i++ {
		if !strings.HasPrefix(strings.TrimSpace(lines[i]), "- name:") {
			continue
		}
		existingName := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(lines[i]), "- name:"))
		existingName = strings.Trim(existingName, `"'`)
		if existingName != name {
			continue
		}

		// The entry runs to the next "- name:" or the end of the section.
		entryEnd := sectionEnd
		for j := i + 1; j < sectionEnd; j++ {
			if strings.HasPrefix(strings.TrimSpace(lines[j]), "- name:") {
				entryEnd = j
				break
			}
		}

		var out []string
		out = append(out, lines[:i]...)
		out = append(out, block...)
		out = append(out, lines[entryEnd:]...)
		return []byte(strings.Join(out, "\n")), nil
	}

	// Not there: append it to the end of the section, keeping whatever follows.
	var out []string
	out = append(out, lines[:sectionEnd]...)
	out = append(out, block...)
	if sectionEnd < len(lines) {
		out = append(out, lines[sectionEnd:]...)
	}
	return []byte(strings.Join(out, "\n")), nil
}

// RemoveExternalPlugin takes one entry out of external:, and takes the section
// out too when that was the only one in it.
func RemoveExternalPlugin(existing []byte, name string) ([]byte, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, fmt.Errorf("config: need a name to remove")
	}

	lines := strings.Split(string(existing), "\n")

	sectionAt := -1
	for i, raw := range lines {
		if strings.HasPrefix(strings.TrimSpace(raw), "external:") {
			sectionAt = i
			break
		}
	}
	if sectionAt < 0 {
		return []byte(string(existing)), nil
	}

	sectionEnd := len(lines)
	for i := sectionAt + 1; i < len(lines); i++ {
		raw := lines[i]
		if strings.TrimSpace(raw) == "" {
			continue
		}
		if !strings.HasPrefix(raw, " ") && !strings.HasPrefix(raw, "\t") {
			sectionEnd = i
			break
		}
	}

	for i := sectionAt + 1; i < sectionEnd; i++ {
		if !strings.HasPrefix(strings.TrimSpace(lines[i]), "- name:") {
			continue
		}
		existingName := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(lines[i]), "- name:"))
		existingName = strings.Trim(existingName, `"'`)
		if existingName != name {
			continue
		}

		entryEnd := sectionEnd
		for j := i + 1; j < sectionEnd; j++ {
			if strings.HasPrefix(strings.TrimSpace(lines[j]), "- name:") {
				entryEnd = j
				break
			}
		}

		out := make([]string, 0, len(lines))
		out = append(out, lines[:i]...)
		out = append(out, lines[entryEnd:]...)

		// An empty external: block left behind would parse as a section with no
		// entries, which is harmless but untidy. Take it out with the last one.
		keptAfter := strings.Join(out[sectionAt:], "\n")
		if !strings.Contains(keptAfter, "- name:") {
			rest := out[sectionAt:]
			trimmed := make([]string, 0, len(rest))
			for _, l := range rest {
				if strings.HasPrefix(strings.TrimSpace(l), "external:") {
					continue
				}
				trimmed = append(trimmed, l)
			}
			out = append(out[:sectionAt], trimmed...)
		}

		return []byte(strings.Join(out, "\n")), nil
	}

	return []byte(string(existing)), nil
}

// checkExternalName refuses a name that would not survive being read back, or
// that could be mistaken for structure in the file.
//
// A space is refused for a reason worth writing down: the parser splits a
// field on the first colon and keeps the rest, so "has space" would be read
// back as a plugin called "has" with a stray word after it. It would parse,
// quietly, under the wrong name.
func checkExternalName(name string) error {
	if strings.ContainsAny(name, " 	\n\r:\"'#") {
		return fmt.Errorf("config: %q is not a usable plugin name", name)
	}
	if strings.HasPrefix(name, "-") {
		return fmt.Errorf("config: %q is not a usable plugin name", name)
	}
	return nil
}

// checkCommand refuses a command that would break the line it is written on.
//
// A newline is the dangerous one: it would end the field and start whatever
// came after it as real config, which is how writing one plugin becomes
// changing another.
func checkCommand(command string) error {
	if strings.ContainsAny(command, "\n\r") {
		return fmt.Errorf("config: a command may not contain a line break")
	}
	return nil
}

// checkArg refuses an argument that cannot be written on one line.
func checkArg(arg string) error {
	if strings.ContainsAny(arg, "\n\r") {
		return fmt.Errorf("config: an argument may not contain a line break")
	}
	return nil
}

// quoteArg wraps an argument in quotes when it contains anything that would
// otherwise be read as several arguments or as a comment.
func quoteArg(arg string) string {
	if arg == "" || strings.ContainsAny(arg, " \t\"'#") {
		return `"` + strings.ReplaceAll(arg, `"`, `\"`) + `"`
	}
	return arg
}
