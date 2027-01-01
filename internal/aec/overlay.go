package aec

import (
	"errors"
	"fmt"
	"maps"
	"os"
	"slices"

	"github.com/BurntSushi/toml"
)

// This file reads the older rules.toml format, an overlay of changes to
// rules built into the binary. Only aec rules migrate uses it.

// overlayFile is an overlay: a list of built-in names to switch off, plus
// rule blocks that override a built-in rule's keys or add a new rule.
type overlayFile struct {
	Disabled []string      `toml:"disabled"`
	Rules    []overlayRule `toml:"rules"`
	Nudge    nudgeTable    `toml:"nudge"`

	// Log is never in an overlay. A file that has it is already converted.
	Log *LogSettings `toml:"log"`

	// Undecoded lists keys in the file that nothing above reads, such as
	// a misspelt key or an enabled flag inside a rule block.
	Undecoded []string `toml:"-"`
}

// overlayRule has every key optional, so "not given" is distinguishable
// from "given as empty".
type overlayRule struct {
	Name       string    `toml:"name"`
	Pattern    *string   `toml:"pattern"`
	Message    *string   `toml:"message"`
	Files      *[]string `toml:"files"`
	Command    *string   `toml:"command"`
	Prompt     *bool     `toml:"prompt"`
	Type       *string   `toml:"type"`
	MaxMatches *int      `toml:"max_matches"`
}

func (o overlayRule) complete() bool {
	return o.Pattern != nil && o.Message != nil && (o.Files != nil || o.Command != nil || o.Prompt != nil && *o.Prompt)
}

// apply copies the keys the overlay gives onto r.
func (o overlayRule) apply(r *Rule) {
	if o.Pattern != nil {
		r.Pattern = *o.Pattern
	}
	if o.Message != nil {
		r.Message = *o.Message
	}
	if o.Files != nil {
		r.Files = *o.Files
	}
	if o.Command != nil {
		r.Command = *o.Command
	}
	if o.Prompt != nil {
		r.Prompt = *o.Prompt
	}
	if o.Type != nil {
		r.Type = *o.Type
	}
	if o.MaxMatches != nil {
		r.MaxMatches = o.MaxMatches
	}
}

// Merged is what an older aec ran for an overlay.
type Merged struct {
	Rules []Rule   // built-in rules in file order, then user rules in overlay order
	Stale []string // overlay names that match no built-in rule and do not form a complete rule

	Signals []Signal      // every nudge signal, enabled unless disabled
	Nudge   NudgeSettings // effective nudge settings
}

// LoadOverlay decodes the overlay at path. A missing file is not an error:
// it returns nil, nil.
func LoadOverlay(path string) (*overlayFile, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var ov overlayFile
	md, err := toml.Decode(string(data), &ov)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	for _, k := range md.Undecoded() {
		ov.Undecoded = append(ov.Undecoded, k.String())
	}
	return &ov, nil
}

// Merge applies the overlay to the example rules by name, and to their
// nudge settings. Before rules.toml became the whole rule set, the examples
// were built-in defaults and this is how every hook found its rules.
func Merge(examples *Config, ov *overlayFile) (Merged, error) {
	rules := slices.Clone(examples.Rules)
	for i := range rules {
		rules[i].Enabled = true
	}
	nudge := examples.Nudge
	nudge.Models = maps.Clone(nudge.Models)
	given := append(ov.Nudge.apply(&nudge), "test_files", "test_agent")
	if err := nudge.validate(given); err != nil {
		return Merged{}, err
	}
	index := make(map[string]int, len(rules))
	for i, r := range rules {
		index[r.Name] = i
	}
	var stale []string
	seen := make(map[string]bool, len(ov.Rules))
	for i, o := range ov.Rules {
		if o.Name == "" {
			return Merged{}, fmt.Errorf("overlay rules[%d] has no name", i)
		}
		if seen[o.Name] {
			return Merged{}, fmt.Errorf("overlay rule %q: duplicate name", o.Name)
		}
		seen[o.Name] = true
		if isSignalName(o.Name) {
			return Merged{}, fmt.Errorf("overlay rule %q: name is reserved for a nudge signal", o.Name)
		}

		if j, ok := index[o.Name]; ok {
			r := rules[j]
			o.apply(&r)
			if err := validateRule(&r); err != nil {
				return Merged{}, fmt.Errorf("overlay %w", err)
			}
			rules[j] = r
			continue
		}
		if !o.complete() {
			stale = append(stale, o.Name)
			continue
		}
		r := Rule{Name: o.Name, Enabled: true}
		o.apply(&r)
		if err := validateRule(&r); err != nil {
			return Merged{}, fmt.Errorf("overlay %w", err)
		}
		index[r.Name] = len(rules)
		rules = append(rules, r)
	}
	for _, name := range ov.Disabled {
		if j, ok := index[name]; ok {
			rules[j].Enabled = false
		} else if !isSignalName(name) && !slices.Contains(stale, name) {
			stale = append(stale, name)
		}
	}
	return Merged{Rules: rules, Stale: stale, Signals: mergeSignals(ov.Disabled), Nudge: nudge}, nil
}
