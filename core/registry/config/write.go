package config

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Writing settings back
//
// The file is hand-edited, so it is not rewritten from a parsed struct: comments,
// blank lines, ordering and every section this code does not understand have to
// survive a save. The writer therefore edits the text in place, one line at a
// time, and touches only the line it was asked to change.
//
// A save that could leave a broken file is worse than no save at all, so the
// result is written to a temporary file, parsed back, and only then moved into
// place. A bug in this file leaves the real one exactly as it was.

// SetPluginSetting changes one key under plugins-settings for one plugin,
// creating the section, the plugin block, or the key if any of them are missing.
//
// It returns the text it would have written, so a caller can show what changed
// and a test can check it without touching a disk.
func SetPluginSetting(existing []byte, plugin, key string, value any) ([]byte, error) {
	plugin = strings.TrimSpace(plugin)
	key = strings.TrimSpace(key)
	if plugin == "" || key == "" {
		return nil, fmt.Errorf("config: need a plugin name and a key")
	}

	line := fmt.Sprintf("    %s: %s", key, renderSetting(value))
	lines := strings.Split(string(existing), "\n")

	sectionAt := -1
	for i, raw := range lines {
		if strings.HasPrefix(strings.TrimSpace(raw), "plugins-settings:") {
			sectionAt = i
			break
		}
	}

	// No section at all: add one at the end, with this plugin and key in it.
	if sectionAt < 0 {
		out := strings.TrimRight(string(existing), "\n")
		out += "\n\n# Settings for individual plugins, keyed by the name in plugins:\n"
		out += "plugins-settings:\n"
		out += fmt.Sprintf("  %s:\n", plugin)
		out += line + "\n"
		return []byte(out), nil
	}

	// Find the end of the section: the first line at column zero after it.
	sectionEnd := len(lines)
	for i := sectionAt + 1; i < len(lines); i++ {
		raw := lines[i]
		if strings.TrimSpace(raw) == "" {
			continue
		}
		if raw[0] != ' ' && raw[0] != '\t' && raw[0] != '#' {
			sectionEnd = i
			break
		}
	}

	// Find this plugin's block inside the section.
	blockAt := -1
	for i := sectionAt + 1; i < sectionEnd; i++ {
		trimmed := strings.TrimSpace(lines[i])
		if trimmed == plugin+":" {
			blockAt = i
			break
		}
	}

	// No block for this plugin: add one at the end of the section.
	if blockAt < 0 {
		out := make([]string, 0, len(lines)+2)
		out = append(out, lines[:sectionEnd]...)
		out = append(out, fmt.Sprintf("  %s:", plugin), line)
		out = append(out, lines[sectionEnd:]...)
		return []byte(strings.Join(out, "\n")), nil
	}

	// Block exists: replace this key if it is there, else append before the next
	// plugin or the end of the section.
	blockEnd := sectionEnd
	for i := blockAt + 1; i < sectionEnd; i++ {
		trimmed := strings.TrimSpace(lines[i])
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		if len(lines[i]) > 0 && lines[i][0] != ' ' && lines[i][0] != '\t' {
			blockEnd = i
			break
		}
		// A line indented two spaces and ending in a colon is the next plugin.
		if len(lines[i])-len(strings.TrimLeft(lines[i], " ")) == 2 && strings.HasSuffix(trimmed, ":") {
			blockEnd = i
			break
		}
	}

	for i := blockAt + 1; i < blockEnd; i++ {
		trimmed := strings.TrimSpace(lines[i])
		if strings.HasPrefix(trimmed, key+":") {
			lines[i] = line
			return []byte(strings.Join(lines, "\n")), nil
		}
	}

	out := make([]string, 0, len(lines)+1)
	out = append(out, lines[:blockEnd]...)
	out = append(out, line)
	out = append(out, lines[blockEnd:]...)
	return []byte(strings.Join(out, "\n")), nil
}

// renderSetting writes a value the way the reader expects to find it.
func renderSetting(value any) string {
	switch v := value.(type) {
	case string:
		if v == "" {
			return `""`
		}
		// Only what would confuse the reader gets quotes: a value that starts a
		// comment or looks like the start of another key. `glm-5.3-flash:cloud`
		// is unambiguous and reads better bare.
		if strings.HasPrefix(v, "#") || strings.HasPrefix(v, " ") || strings.HasSuffix(v, " ") || strings.Contains(v, ": ") {
			return `"` + strings.ReplaceAll(v, `"`, `\"`) + `"`
		}
		return v
	case bool:
		if v {
			return "true"
		}
		return "false"
	case int:
		return fmt.Sprintf("%d", v)
	default:
		return fmt.Sprintf("%v", v)
	}
}

// SaveSettings writes the edited text back, and only if it still parses.
//
// The new text goes to a temporary file beside the real one, is read back by the
// same parser that will read it at startup, and is moved into place only when
// that succeeds. A failed save leaves the original file untouched, which is the
// only acceptable outcome for a file a person has been editing by hand.
func SaveSettings(path string, updated []byte) error {
	if _, err := Parse(updated); err != nil {
		return fmt.Errorf("config: refusing to save, the result would not parse: %w", err)
	}

	dir := filepath.Dir(path)
	temp, err := os.CreateTemp(dir, ".lola-*.yaml")
	if err != nil {
		return fmt.Errorf("config: %w", err)
	}
	tempName := temp.Name()
	defer os.Remove(tempName)

	if _, err := temp.Write(updated); err != nil {
		temp.Close()
		return fmt.Errorf("config: write: %w", err)
	}
	if err := temp.Sync(); err != nil {
		temp.Close()
		return fmt.Errorf("config: sync: %w", err)
	}
	if err := temp.Close(); err != nil {
		return fmt.Errorf("config: close: %w", err)
	}

	// Temp files are created 0600; the config it replaces may be more open.
	if info, err := os.Stat(path); err == nil {
		_ = os.Chmod(tempName, info.Mode())
	}

	if err := os.Rename(tempName, path); err != nil {
		return fmt.Errorf("config: replace: %w", err)
	}
	return nil
}
