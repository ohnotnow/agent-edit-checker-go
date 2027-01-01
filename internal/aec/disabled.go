package aec

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// setDisabled returns src with its top-level disabled line replaced by one
// listing names, or with that line inserted at the top when src has none.
// Every other byte of src is unchanged.
func setDisabled(src string, names []string) (string, error) {
	lines := strings.Split(src, "\n")
	start, end := -1, -1
	for i, l := range lines {
		t := strings.TrimLeft(l, " \t")
		if strings.HasPrefix(t, "[") {
			break
		}
		if !isDisabledKey(t) {
			continue
		}
		start = i
		end = arrayEnd(lines, i)
		if end < 0 {
			return "", fmt.Errorf("disabled list starting on line %d is never closed", i+1)
		}
		break
	}
	line := disabledLine(names)
	if start < 0 {
		return line + "\n\n" + src, nil
	}
	out := append(slices.Clone(lines[:start]), line)
	out = append(out, lines[end+1:]...)
	return strings.Join(out, "\n"), nil
}

func isDisabledKey(trimmed string) bool {
	rest, ok := strings.CutPrefix(trimmed, "disabled")
	if !ok {
		return false
	}
	return strings.HasPrefix(strings.TrimLeft(rest, " \t"), "=")
}

// arrayEnd returns the index of the line on which the array value that
// starts on line i closes, or -1. Brackets inside strings and comments do
// not count.
func arrayEnd(lines []string, i int) int {
	depth := 0
	seen := false
	pos := strings.Index(lines[i], "=") + 1
	for ; i < len(lines); i++ {
		l := lines[i]
		var quote byte
		for j := pos; j < len(l); j++ {
			c := l[j]
			switch {
			case quote != 0:
				if c == quote {
					quote = 0
				}
			case c == '"' || c == '\'':
				quote = c
			case c == '#':
				j = len(l)
			case c == '[':
				depth++
				seen = true
			case c == ']':
				depth--
				if seen && depth == 0 {
					return i
				}
			}
		}
		pos = 0
	}
	return -1
}

func disabledLine(names []string) string {
	return "disabled = " + stringList(names)
}

// writeFile is os.WriteFile; tests replace it to corrupt a write.
var writeFile = os.WriteFile

// WriteDisabled rewrites the rules.toml at path so its disabled list is
// names, leaving every other line alone, then loads the file again and
// checks the list matches. It changes nothing when the file is missing or
// broken.
func WriteDisabled(path string, names []string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if _, err := LoadConfig(path); err != nil {
		return err
	}
	out, err := setDisabled(string(data), names)
	if err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	if err := replaceFile(path, out); err != nil {
		return err
	}
	cfg, err := LoadConfig(path)
	if err != nil {
		return fmt.Errorf("verify after write: %w", err)
	}
	if !sameSet(cfg.Disabled, names) {
		return fmt.Errorf("%s: wrote disabled = %v but read back %v", path, names, cfg.Disabled)
	}
	return nil
}

// replaceFile writes data to a sibling temp file and renames it over path.
// When path is a symlink, as in a dotfiles setup, the file it points to is
// replaced and the link is kept.
func replaceFile(path, data string) error {
	if target, err := filepath.EvalSymlinks(path); err == nil {
		path = target
	}
	tmp := path + ".tmp"
	if err := writeFile(tmp, []byte(data), 0o644); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		os.Remove(tmp)
		return err
	}
	return nil
}

func sameSet(a, b []string) bool {
	a, b = slices.Clone(a), slices.Clone(b)
	slices.Sort(a)
	slices.Sort(b)
	return slices.Equal(slices.Compact(a), slices.Compact(b))
}
