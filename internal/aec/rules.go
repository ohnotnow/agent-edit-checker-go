package aec

import (
	_ "embed"
	"fmt"
	"regexp"

	"github.com/dlclark/regexp2"
)

//go:embed rules.toml
var exampleRulesTOML []byte

// Rule is one check. Files names the file types the rule runs on for
// Write/Edit content; Command is a PHP-style regex a Bash command must match
// for the rule to be consulted. A rule may set both. Prompt marks a rule that
// matches the submitted prompt and adds its message to the agent's context;
// it never blocks and cannot be combined with Files or Command.
type Rule struct {
	Name       string   `toml:"name"`
	Pattern    string   `toml:"pattern"`
	Message    string   `toml:"message"`
	Files      []string `toml:"files"`       // "php", ".blade.php", "migration.php", "*"
	Command    string   `toml:"command"`     // PHP-style regex the Bash command must match
	Prompt     bool     `toml:"prompt"`      // matches the submitted prompt; never blocks
	Type       string   `toml:"type"`        // "forbid" (default when empty) or "require"; command rules only
	MaxMatches *int     `toml:"max_matches"` // files only; nil means any match blocks

	// Enabled is false only when the disabled list names the rule.
	Enabled bool `toml:"-"`

	re        *regexp2.Regexp // compiled Pattern
	commandRe *regexp2.Regexp // compiled Command, nil when Command is ""
}

var nameRe = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

// loadExamples reads the example file embedded in the binary. The examples
// are for copying and comparing; no hook runs them.
func loadExamples() (*Config, error) {
	cfg, err := parseConfig(exampleRulesTOML)
	if err != nil {
		return nil, fmt.Errorf("example rules: %w", err)
	}
	return cfg, nil
}

// prepareRules validates rules, compiles their patterns in place, and
// refuses a repeated name.
func prepareRules(rules []Rule) error {
	seen := make(map[string]bool, len(rules))
	for i := range rules {
		if err := validateRule(&rules[i]); err != nil {
			return err
		}
		if seen[rules[i].Name] {
			return fmt.Errorf("rule %q: duplicate name", rules[i].Name)
		}
		seen[rules[i].Name] = true
	}
	return nil
}

// validateRule checks one rule's fields and compiles its patterns in place.
// Every error names the rule.
func validateRule(r *Rule) error {
	if r.Name == "" {
		return fmt.Errorf("rule with pattern %q: name is empty", r.Pattern)
	}
	if !nameRe.MatchString(r.Name) {
		return fmt.Errorf("rule %q: name must be lower-case kebab-case", r.Name)
	}
	if isSignalName(r.Name) {
		return fmt.Errorf("rule %q: name is reserved for a nudge signal", r.Name)
	}
	fail := func(format string, args ...any) error {
		return fmt.Errorf("rule %q: "+format, append([]any{r.Name}, args...)...)
	}
	if r.Pattern == "" {
		return fail("pattern is empty")
	}
	if r.Message == "" {
		return fail("message is empty")
	}
	if len(r.Files) == 0 && r.Command == "" && !r.Prompt {
		return fail("needs one of files, command or prompt")
	}
	if r.Prompt && (len(r.Files) > 0 || r.Command != "") {
		return fail("prompt rules cannot also have files or command")
	}
	switch r.Type {
	case "", "forbid":
	case "require":
		if r.Command == "" {
			return fail(`type "require" needs command`)
		}
	default:
		return fail(`type %q must be "forbid" or "require"`, r.Type)
	}
	if r.MaxMatches != nil && len(r.Files) == 0 {
		return fail("max_matches needs files")
	}
	re, err := CompilePattern(r.Pattern)
	if err != nil {
		return fail("%v", err)
	}
	r.re = re
	r.commandRe = nil
	if r.Command != "" {
		cre, err := CompilePattern(r.Command)
		if err != nil {
			return fail("command %v", err)
		}
		r.commandRe = cre
	}
	return nil
}

// matches reports whether re matches s. A timeout counts as no match.
func matches(re *regexp2.Regexp, s string) bool {
	ok, err := re.MatchString(s)
	return err == nil && ok
}

// countMatches is preg_match_all: the number of non-overlapping matches.
func countMatches(re *regexp2.Regexp, s string) int {
	n := 0
	m, err := re.FindStringMatch(s)
	for m != nil && err == nil {
		n++
		m, err = re.FindNextMatch(m)
	}
	return n
}
