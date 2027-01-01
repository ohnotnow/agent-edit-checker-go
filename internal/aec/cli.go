package aec

import (
	"fmt"
	"io"
	"path/filepath"
	"slices"
)

// loadForCLI returns the user's rules for a command, with warnings on
// stderr about parts of the file that do nothing. It writes no files. With
// no rules.toml it says so on stdout and returns nil, and the command has
// nothing more to do. Unlike in the hooks, a broken file is an error.
func loadForCLI(stdout, stderr io.Writer) (*Config, error) {
	path, err := RulesPath()
	if err != nil {
		return nil, err
	}
	cfg, err := LoadConfig(path)
	if err != nil {
		return nil, validationErr("%v", err)
	}
	if cfg == nil {
		printNoRules(stdout, path)
		return nil, nil
	}
	for _, name := range cfg.Disabled {
		if !cfg.has(name) {
			fmt.Fprintf(stderr, "aec: %s: disabled lists %q, which is not in the file\n", path, name)
		}
	}
	for _, key := range cfg.Undecoded {
		fmt.Fprintf(stderr, "aec: %s: unknown key %q; ignored\n", path, key)
	}
	return cfg, nil
}

// has reports whether the file holds a rule, or settings for a nudge
// signal, with this name.
func (c *Config) has(name string) bool {
	return slices.ContainsFunc(c.Rules, func(r Rule) bool { return r.Name == name }) ||
		slices.ContainsFunc(c.Signals, func(s Signal) bool { return s.Name == name })
}

// examplesPath is where aec install writes the example rules, beside the
// rules.toml at rulesPath.
func examplesPath(rulesPath string) string { return rulesPath + ".example" }

// printNoRules tells someone with no rules.toml at path how to get one.
func printNoRules(w io.Writer, path string) {
	home, _ := userHomeDir()
	example := tildePath(home, examplesPath(path))
	fmt.Fprintln(w, "aec has no rules yet, so it will not do anything.")
	if isRegularFile(examplesPath(path)) {
		fmt.Fprintf(w, "Example rules: %s\n", example)
	} else {
		fmt.Fprintf(w, "Run aec install to write example rules to %s\n", example)
	}
	fmt.Fprintf(w, "Copy it to %s in the same folder and keep what suits you.\n", filepath.Base(path))
}
