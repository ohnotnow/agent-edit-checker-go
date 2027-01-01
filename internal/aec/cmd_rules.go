package aec

import (
	"cmp"
	"fmt"
	"io"
	"slices"
	"strings"
)

// rulesList prints what rules.toml holds as TOML: each rule, marked when it
// is disabled, then the nudge settings and logs.
func rulesList(args []string, _ io.Reader, stdout, stderr io.Writer) error {
	if len(args) != 0 {
		return usageErr("rules list takes no arguments")
	}
	cfg, err := loadForCLI(stdout, stderr)
	if cfg == nil || err != nil {
		return err
	}
	for _, r := range cfg.Rules {
		if !r.Enabled {
			fmt.Fprintln(stdout, "# disabled")
		}
		if err := emitRule(stdout, r); err != nil {
			return err
		}
	}
	for _, s := range cfg.Signals {
		state := "enabled"
		if !s.Enabled {
			state = "disabled"
		}
		fmt.Fprintf(stdout, "# nudge %s: %s\n", s.Name, state)
	}
	if err := emitNudge(stdout, cfg.Nudge); err != nil {
		return err
	}
	return emitLog(stdout, cfg.Log)
}

// rulesShow prints one example rule as TOML, for pasting into rules.toml.
func rulesShow(args []string, _ io.Reader, stdout, _ io.Writer) error {
	if len(args) != 1 {
		return usageErr("rules show needs exactly one rule name")
	}
	examples, err := loadExamples()
	if err != nil {
		return err
	}
	i := ruleIndex(examples.Rules, args[0])
	if i < 0 {
		return notFoundErr("no example rule named %q", args[0])
	}
	return emitRule(stdout, examples.Rules[i])
}

func ruleIndex(rules []Rule, name string) int {
	return slices.IndexFunc(rules, func(r Rule) bool { return r.Name == name })
}

// rulesDiff compares rules.toml with the examples in this binary: the keys
// that differ in rules both have, nudge settings that differ, then the
// names of rules only one of them has.
func rulesDiff(args []string, _ io.Reader, stdout, stderr io.Writer) error {
	if len(args) != 0 {
		return usageErr("rules diff takes no arguments")
	}
	cfg, err := loadForCLI(stdout, stderr)
	if cfg == nil || err != nil {
		return err
	}
	examples, err := loadExamples()
	if err != nil {
		return err
	}

	same := true
	section := func(title string, diffs []keyDiff) {
		if len(diffs) == 0 {
			return
		}
		same = false
		fmt.Fprintln(stdout, title)
		for _, d := range diffs {
			fmt.Fprintf(stdout, "  %s\n    example: %s\n    yours:   %s\n", d.key, d.example, d.yours)
		}
		fmt.Fprintln(stdout)
	}
	var missing, own []string
	for _, e := range examples.Rules {
		if i := ruleIndex(cfg.Rules, e.Name); i >= 0 {
			section(e.Name, ruleDiff(e, cfg.Rules[i]))
		} else {
			missing = append(missing, e.Name)
		}
	}
	for _, r := range cfg.Rules {
		if ruleIndex(examples.Rules, r.Name) < 0 {
			own = append(own, r.Name)
		}
	}
	section("nudge settings", nudgeDiff(examples.Nudge, cfg.Nudge))
	if len(missing) > 0 {
		same = false
		fmt.Fprintf(stdout, "examples you do not have: %s\n", strings.Join(missing, ", "))
	}
	if len(own) > 0 {
		same = false
		fmt.Fprintf(stdout, "rules only you have: %s\n", strings.Join(own, ", "))
	}
	if same {
		fmt.Fprintln(stdout, "no differences from the examples")
	}
	return nil
}

type keyDiff struct{ key, example, yours string }

// ruleDiff lists the keys whose value differs between an example rule and
// the user's, in the emitter's key order, with both values rendered for
// reading.
func ruleDiff(example, yours Rule) []keyDiff {
	var out []keyDiff
	add := func(key, x, y string) {
		if x != y {
			out = append(out, keyDiff{key, cmp.Or(x, "unset"), cmp.Or(y, "unset")})
		}
	}
	add("files", strings.Join(example.Files, ", "), strings.Join(yours.Files, ", "))
	add("command", example.Command, yours.Command)
	add("prompt", promptKey(example), promptKey(yours))
	add("type", ruleType(example), ruleType(yours))
	add("pattern", example.Pattern, yours.Pattern)
	add("max_matches", maxMatches(example), maxMatches(yours))
	add("message", example.Message, yours.Message)
	return out
}

func promptKey(r Rule) string {
	if r.Prompt {
		return "true"
	}
	return ""
}

func ruleType(r Rule) string {
	if r.Type == "" {
		return "forbid"
	}
	return r.Type
}

func maxMatches(r Rule) string {
	if r.MaxMatches == nil {
		return ""
	}
	return fmt.Sprint(*r.MaxMatches)
}
