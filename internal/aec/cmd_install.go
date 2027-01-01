package aec

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Seams for tests.
var (
	executablePath = os.Executable
	workDir        = os.Getwd
	now            = time.Now
)

// installHook is one hook entry the installer manages. An empty matcher
// means the group has no matcher key and runs for every tool.
type installHook struct {
	event   string
	matcher string
	sub     string // the word after "aec hook"
}

var installHooks = []installHook{
	{event: "PreToolUse", matcher: "Write|Edit", sub: "edit"},
	{event: "PreToolUse", matcher: "Bash", sub: "bash"},
	{event: "PostToolUseFailure", sub: "tool-fails"},
	{event: "UserPromptSubmit", sub: "prompt"},
	{event: "PostToolUse", matcher: "Write|Edit|Read|Agent", sub: "nudge"},
}

// phpHooks are the predecessor scripts; the installer reports them and
// leaves them alone.
var phpHooks = []string{"check.php", "tool-use.php", "tool-fails.php", "prompt-context.php", "state-nudge.php"}

// install wires the hooks into a Claude Code settings file and writes the
// example rules. It never creates or changes rules.toml: until the user
// does, the hooks do nothing.
func install(args []string, stdin io.Reader, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("install", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	var dryRun, yes bool
	var scope, settings string
	fs.BoolVar(&dryRun, "dry-run", false, "")
	fs.BoolVar(&yes, "yes", false, "")
	fs.BoolVar(&yes, "y", false, "")
	fs.StringVar(&scope, "scope", "user", "")
	fs.StringVar(&settings, "settings", "", "")
	if err := fs.Parse(args); err != nil {
		return usageErr("install: %v", err)
	}
	if fs.NArg() != 0 {
		return usageErr("install takes no arguments")
	}

	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	path, err := settingsPath(scope, settings, home)
	if err != nil {
		return err
	}
	exe, err := hookCommandPrefix(home)
	if err != nil {
		return err
	}
	rules, err := RulesPath()
	if err != nil {
		return err
	}

	doc, existed, err := readSettings(path)
	if err != nil {
		return err
	}
	plan, changes, err := planHooks(doc, exe, path)
	if err != nil {
		return err
	}
	plan = append(plan, "[write]  example rules -> "+examplesPath(rules))
	plan = append(plan, phpNotes(doc)...)

	fmt.Fprintln(stdout, "aec installer")
	created := ""
	if !existed {
		created = " (will be created)"
	}
	fmt.Fprintf(stdout, "  settings: %s%s\n", path, created)
	fmt.Fprintf(stdout, "  rules:    %s\n\n", rules)
	fmt.Fprintln(stdout, "Planned changes:")
	for _, line := range plan {
		fmt.Fprintf(stdout, "  %s\n", line)
	}
	fmt.Fprintln(stdout)

	if dryRun {
		fmt.Fprintln(stdout, "Dry run, no files were changed.")
		return nil
	}
	if changes == 0 {
		fmt.Fprintln(stdout, "The hooks are already wired up.")
		return finishInstall(rules, stdout)
	}

	if yes {
		fmt.Fprintln(stdout, "Proceeding without confirmation (--yes).")
	} else {
		fmt.Fprintf(stdout, "Proceed? This will back up and update %s. [y/N] ", path)
		if !readYes(stdin) {
			fmt.Fprintln(stdout, "Aborted, nothing changed.")
			return nil
		}
	}

	if existed {
		backup := path + ".backup-" + now().Format("20060102-150405")
		if err := copyFile(path, backup); err != nil {
			return fmt.Errorf("could not write a backup to %s: %w", backup, err)
		}
		fmt.Fprintf(stdout, "Backed up existing settings to %s\n", backup)
	} else if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	if err := writeSettings(path, doc); err != nil {
		return err
	}
	fmt.Fprintf(stdout, "Updated %s\n", path)
	if err := finishInstall(rules, stdout); err != nil {
		return err
	}
	fmt.Fprintln(stdout, "\nRestart Claude Code (or start a new session) for the hooks to take effect.")
	return nil
}

// finishInstall writes the example rules beside the rules.toml at path and
// says what to do next.
func finishInstall(path string, stdout io.Writer) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	if err := replaceFile(examplesPath(path), string(exampleRulesTOML)); err != nil {
		return err
	}
	fmt.Fprintf(stdout, "Wrote example rules to %s\n\n", examplesPath(path))
	cfg, err := LoadConfig(path)
	switch {
	case err != nil:
		fmt.Fprintf(stdout, "No rules are running: %v\n", err)
	case cfg == nil:
		printNoRules(stdout, path)
	default:
		fmt.Fprintf(stdout, "Your rules: %s\n", path)
		fmt.Fprintln(stdout, "Run aec rules diff to compare them with the examples, or aec tui to switch them on and off.")
	}
	return nil
}

// settingsPath picks the settings file from --scope, or --settings when
// given.
func settingsPath(scope, explicit, home string) (string, error) {
	if explicit != "" {
		if strings.HasPrefix(explicit, "~/") {
			return filepath.Join(home, explicit[2:]), nil
		}
		return explicit, nil
	}
	switch scope {
	case "user":
		return filepath.Join(home, ".claude", "settings.json"), nil
	case "project", "local":
		cwd, err := workDir()
		if err != nil {
			return "", err
		}
		name := "settings.json"
		if scope == "local" {
			name = "settings.local.json"
		}
		return filepath.Join(cwd, ".claude", name), nil
	}
	return "", usageErr("install: --scope must be user, project or local, not %q", scope)
}

// hookCommandPrefix is the path of the running binary, tilde-relative
// when it lies under the home directory.
func hookCommandPrefix(home string) (string, error) {
	exe, err := executablePath()
	if err != nil {
		return "", fmt.Errorf("resolve executable: %w", err)
	}
	if real, err := filepath.EvalSymlinks(exe); err == nil {
		exe = real
	}
	return tildePath(home, exe), nil
}

// tildePath writes p relative to "~" when it lies under home.
func tildePath(home, p string) string {
	if home != "" && strings.HasPrefix(p, home+string(filepath.Separator)) {
		return "~" + p[len(home):]
	}
	return p
}

// readSettings decodes the settings file. A missing file gives an empty
// document and existed == false.
func readSettings(path string) (map[string]any, bool, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return map[string]any{}, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	if strings.TrimSpace(string(data)) == "" {
		return map[string]any{}, true, nil
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return nil, true, validationErr("%s: not valid JSON (%v); leaving it untouched", path, err)
	}
	doc, ok := v.(map[string]any)
	if !ok {
		return nil, true, validationErr("%s: top level is not a JSON object; leaving it untouched", path)
	}
	return doc, true, nil
}

// planHooks adds or updates the aec hooks in doc and returns the plan
// lines and the number of changes made.
func planHooks(doc map[string]any, exe, path string) ([]string, int, error) {
	hooks, ok := doc["hooks"].(map[string]any)
	if doc["hooks"] != nil && !ok {
		return nil, 0, validationErr("%s: \"hooks\" is not a JSON object; leaving it untouched", path)
	}
	if hooks == nil {
		hooks = map[string]any{}
		doc["hooks"] = hooks
	}
	for _, h := range installHooks {
		if _, ok := hooks[h.event].([]any); hooks[h.event] != nil && !ok {
			return nil, 0, validationErr("%s: \"hooks.%s\" is not a JSON array; leaving it untouched", path, h.event)
		}
	}

	var plan []string
	changes := 0
	for _, h := range installHooks {
		groups, _ := hooks[h.event].([]any)
		desired := exe + " hook " + h.sub
		found := false
		var updates []string
		for _, g := range groups {
			group, _ := g.(map[string]any)
			entries, _ := group["hooks"].([]any)
			for _, e := range entries {
				entry, _ := e.(map[string]any)
				cmd, _ := entry["command"].(string)
				if !isAecHook(cmd, h.sub) {
					continue
				}
				found = true
				if cmd != desired {
					entry["command"] = desired
					updates = append(updates, "path -> "+desired)
				}
				if matcher, _ := group["matcher"].(string); len(entries) == 1 && matcher != h.matcher {
					if h.matcher == "" {
						delete(group, "matcher")
						updates = append(updates, "matcher removed")
					} else {
						group["matcher"] = h.matcher
						updates = append(updates, "matcher -> "+h.matcher)
					}
				}
			}
		}
		switch {
		case found && len(updates) > 0:
			plan = append(plan, fmt.Sprintf("[update] %s: hook %s: %s", h.event, h.sub, strings.Join(updates, ", ")))
			changes++
		case found:
			plan = append(plan, fmt.Sprintf("[ok]     %s: hook %s: already present and correct", h.event, h.sub))
		default:
			group := map[string]any{"hooks": []any{map[string]any{"type": "command", "command": desired}}}
			where := h.event
			if h.matcher != "" {
				group["matcher"] = h.matcher
				where += " (matcher: " + h.matcher + ")"
			}
			hooks[h.event] = append(groups, group)
			plan = append(plan, fmt.Sprintf("[add]    %s -> %s", where, desired))
			changes++
		}
	}
	return plan, changes, nil
}

// isAecHook reports whether cmd is "<something>/aec hook <sub>".
func isAecHook(cmd, sub string) bool {
	prefix, ok := strings.CutSuffix(cmd, " hook "+sub)
	if !ok {
		return false
	}
	base := prefix[strings.LastIndexAny(prefix, `/\`)+1:]
	return strings.TrimSuffix(base, ".exe") == "aec"
}

// phpNotes lists the predecessor PHP hooks still present anywhere in doc.
func phpNotes(doc map[string]any) []string {
	var notes []string
	hooks, _ := doc["hooks"].(map[string]any)
	for event, v := range hooks {
		groups, _ := v.([]any)
		for _, g := range groups {
			group, _ := g.(map[string]any)
			entries, _ := group["hooks"].([]any)
			for _, e := range entries {
				entry, _ := e.(map[string]any)
				cmd, _ := entry["command"].(string)
				for _, php := range phpHooks {
					if strings.Contains(cmd, php) {
						notes = append(notes, fmt.Sprintf("[note]   %s: %s is still installed; it will run alongside aec. Remove it by hand if you no longer want it.", event, cmd))
					}
				}
			}
		}
	}
	return notes
}

func readYes(stdin io.Reader) bool {
	line, err := bufio.NewReader(stdin).ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return false
	}
	answer := strings.ToLower(strings.TrimSpace(line))
	return answer == "y" || answer == "yes"
}

func copyFile(src, dst string) error {
	data, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	return os.WriteFile(dst, data, 0o644)
}

// writeSettings encodes doc and moves it over path via a sibling temp
// file, so a half-written file never replaces the real one.
func writeSettings(path string, doc map[string]any) error {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(doc); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, buf.Bytes(), 0o644); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		os.Remove(tmp)
		return err
	}
	return nil
}
