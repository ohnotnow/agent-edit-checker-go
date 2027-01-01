package aec

import (
	"flag"
	"fmt"
	"io"
	"slices"
	"strings"
)

// rulesMigrate converts a rules.toml written for an older aec, which held
// only changes to its built-in rules, into one that holds every rule the
// older aec ran, so what runs does not change.
func rulesMigrate(args []string, stdin io.Reader, stdout, _ io.Writer) error {
	fs := flag.NewFlagSet("rules migrate", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	var yes bool
	fs.BoolVar(&yes, "yes", false, "")
	fs.BoolVar(&yes, "y", false, "")
	if err := fs.Parse(args); err != nil {
		return usageErr("rules migrate: %v", err)
	}
	if fs.NArg() != 0 {
		return usageErr("rules migrate takes no arguments")
	}
	path, err := RulesPath()
	if err != nil {
		return err
	}
	ov, err := LoadOverlay(path)
	if err != nil {
		return validationErr("%v", err)
	}
	if ov == nil {
		fmt.Fprintf(stdout, "%s does not exist, so there is nothing to convert.\n", path)
		return nil
	}
	if ov.Log != nil {
		fmt.Fprintf(stdout, "%s has a [log] table, so it is already converted. Nothing was changed.\n", path)
		return nil
	}
	examples, err := loadExamples()
	if err != nil {
		return err
	}
	merged, err := Merge(examples, ov)
	if err != nil {
		return validationErr("%s: %v", path, err)
	}

	backup := path + ".backup-" + now().Format("20060102-150405")
	fmt.Fprintf(stdout, "%s\n\n", path)
	fmt.Fprintln(stdout, "An older aec ran its built-in rules as well as what is in this file. Now only")
	fmt.Fprintln(stdout, "the file counts, so converting writes the built-in rules into it. What runs")
	fmt.Fprintln(stdout, "stays the same as it was.")
	fmt.Fprintf(stdout, "\n  rules to write: %d\n  backup:         %s\n\n", len(merged.Rules), backup)
	for _, name := range merged.Stale {
		fmt.Fprintf(stdout, "Left out, since it did nothing before: %s\n", name)
	}
	for _, key := range ov.Undecoded {
		fmt.Fprintf(stdout, "Left out, an unknown key: %s\n", key)
	}
	fmt.Fprintln(stdout, "Your own comments are not carried over; they stay in the backup.")
	if !yes {
		fmt.Fprint(stdout, "\nConvert it? [y/N] ")
		if !readYes(stdin) {
			fmt.Fprintln(stdout, "Aborted, nothing changed.")
			return nil
		}
	}

	out, err := convertedRules(merged, backup)
	if err != nil {
		return err
	}
	if err := copyFile(path, backup); err != nil {
		return fmt.Errorf("could not write a backup to %s: %w", backup, err)
	}
	if err := replaceFile(path, out); err != nil {
		return err
	}
	if err := checkConverted(path, merged); err != nil {
		if rerr := copyFile(backup, path); rerr != nil {
			return fmt.Errorf("%w; could not restore %s from %s: %v", err, path, backup, rerr)
		}
		return fmt.Errorf("%w; the original file has been put back", err)
	}
	fmt.Fprintln(stdout, "\nConverted. Run aec rules list to see what is running.")
	return nil
}

// convertedRules is the new rules.toml for m. All three logs are on
// because an older aec always wrote them.
func convertedRules(m Merged, backup string) (string, error) {
	var b strings.Builder
	fmt.Fprintf(&b, `# aec rules. Only what is in this file runs.
#
# Converted by aec rules migrate. The file as it was before is in
# %s
#
# aec install writes rules.toml.example beside this file, which explains
# each setting. aec rules diff compares the two.

disabled = %s

`, backup, stringList(m.disabled()))
	for _, r := range m.Rules {
		if err := emitRule(&b, r); err != nil {
			return "", err
		}
	}
	if err := emitNudge(&b, m.Nudge); err != nil {
		return "", err
	}
	b.WriteString("# Each log is off unless it is true here. tool-use.log holds every Bash\n" +
		"# command exactly as the agent ran it, including any passwords or keys.\n")
	err := emitLog(&b, LogSettings{ToolUse: true, ToolFails: true, Nudges: true})
	return b.String(), err
}

// disabled lists the rules and signals the overlay switched off.
func (m Merged) disabled() []string {
	names := disabledNames(m.Rules)
	for _, s := range m.Signals {
		if !s.Enabled {
			names = append(names, s.Name)
		}
	}
	return names
}

// checkConverted loads the file at path and compares it with m.
func checkConverted(path string, m Merged) error {
	cfg, err := LoadConfig(path)
	if err != nil {
		return fmt.Errorf("the converted file does not load: %w", err)
	}
	if !slices.EqualFunc(cfg.Rules, m.Rules, func(a, b Rule) bool {
		return a.Name == b.Name && a.Enabled == b.Enabled && len(ruleDiff(a, b)) == 0
	}) {
		return fmt.Errorf("the converted file does not hold the same rules")
	}
	if !slices.Equal(cfg.Signals, m.Signals) || len(nudgeDiff(cfg.Nudge, m.Nudge)) != 0 {
		return fmt.Errorf("the converted file does not hold the same nudge settings")
	}
	return nil
}
