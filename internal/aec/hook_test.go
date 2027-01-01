package aec

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// useTempConfig points configDir at a fresh directory and returns it.
func useTempConfig(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	old := configDir
	configDir = func() (string, error) { return dir, nil }
	t.Cleanup(func() { configDir = old })
	return dir
}

// useExamples is useTempConfig with the example file copied to rules.toml.
func useExamples(t *testing.T) string {
	t.Helper()
	dir := useTempConfig(t)
	writeRules(t, dir, string(exampleRulesTOML))
	return dir
}

// writeRules writes src as the rules.toml under the config directory dir.
func writeRules(t *testing.T, dir, src string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(dir, "aec"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "aec", "rules.toml"), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
}

func run(t *testing.T, stdin string, args ...string) (int, string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := Run(args, strings.NewReader(stdin), &stdout, &stderr)
	if stdout.Len() != 0 {
		t.Errorf("stdout should be empty, got %q", stdout.String())
	}
	return code, stderr.String()
}

const tryPHP = `{"tool_input":{"file_path":"app/X.php","content":"try {"}}`

func TestHookEdit(t *testing.T) {
	useExamples(t)
	code, stderr := run(t, tryPHP, "hook", "edit")
	if code != 2 || !strings.Contains(stderr, "\u274c Blocked: Don't add try/catch blocks") {
		t.Errorf("code=%d stderr=%q", code, stderr)
	}
	code, stderr = run(t, `{"tool_input":{"file_path":"x.py","content":"try {"}}`, "hook", "edit")
	if code != 0 || stderr != "" {
		t.Errorf("py: code=%d stderr=%q", code, stderr)
	}
}

func TestHookEditContentSelection(t *testing.T) {
	useExamples(t)
	code, _ := run(t, `{"tool_input":{"file_path":"x.php","old_string":"a","new_string":"try {"}}`, "hook", "edit")
	if code != 2 {
		t.Errorf("new_string should be checked, code=%d", code)
	}
	code, _ = run(t, `{"tool_input":{"file_path":"x.php","content":"ok","new_string":"try {"}}`, "hook", "edit")
	if code != 0 {
		t.Errorf("content should win over new_string, code=%d", code)
	}
}

func TestHookBash(t *testing.T) {
	dir := useExamples(t)
	useFixedClock(t)
	code, stderr := run(t, `{"tool_input":{"command":"npm install foo"}}`, "hook", "bash")
	if code != 2 || !strings.Contains(stderr, "Never run npm install") {
		t.Errorf("code=%d stderr=%q", code, stderr)
	}
	code, stderr = run(t, `{"tool_input":{"command":"npm run build"}}`, "hook", "bash")
	if code != 0 || stderr != "" {
		t.Errorf("code=%d stderr=%q", code, stderr)
	}
	log, err := os.ReadFile(filepath.Join(dir, "aec", "tool-use.log"))
	if err != nil {
		t.Fatal(err)
	}
	if want := "2026-10-09T19:30:12+01:00 | denied | npm install foo\n" +
		"2026-10-09T19:30:12+01:00 | allowed | npm run build\n"; string(log) != want {
		t.Errorf("log=%q want %q", log, want)
	}
}

func TestHookInvalidJSON(t *testing.T) {
	useExamples(t)
	for _, kind := range []string{"edit", "bash"} {
		code, stderr := run(t, "not json", "hook", kind)
		if code != 0 || stderr != "" {
			t.Errorf("%s: code=%d stderr=%q", kind, code, stderr)
		}
	}
}

// everyHook is a payload for each hook that the example rules would act on.
var everyHook = map[string]string{
	"edit":       tryPHP,
	"bash":       `{"tool_input":{"command":"npm install foo"}}`,
	"prompt":     `{"prompt":"ready?"}`,
	"tool-fails": `{"tool_name":"Bash","tool_input":{"command":"ls"},"error":"x"}`,
	"nudge":      `{"tool_name":"Write","session_id":"s","tool_input":{"file_path":"/x/f.go"}}`,
}

// filesUnder lists every file and directory under dir, relative to it.
func filesUnder(t *testing.T, dir string) []string {
	t.Helper()
	var out []string
	err := filepath.WalkDir(dir, func(p string, _ os.DirEntry, err error) error {
		if rel, _ := filepath.Rel(dir, p); rel != "." {
			out = append(out, rel)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestHooksDoNothingWithoutRulesFile(t *testing.T) {
	dir := useTempConfig(t)
	for hook, payload := range everyHook {
		code, stdout, stderr := runOut(t, payload, "hook", hook)
		if code != 0 || stdout != "" || stderr != "" {
			t.Errorf("%s: code=%d stdout=%q stderr=%q", hook, code, stdout, stderr)
		}
	}
	if got := filesUnder(t, dir); len(got) != 0 {
		t.Errorf("hooks created %v", got)
	}
}

const noPanicRule = `
[[rules]]
name = "no-panic"
files = ["php"]
pattern = '/panic/'
message = "No panics."
`

func TestHooksRunOnlyWhatTheFileHolds(t *testing.T) {
	dir := useTempConfig(t)
	writeRules(t, dir, noPanicRule)
	for hook, payload := range everyHook {
		code, stdout, stderr := runOut(t, payload, "hook", hook)
		if code != 0 || stdout != "" || stderr != "" {
			t.Errorf("%s ran an example: code=%d stdout=%q stderr=%q", hook, code, stdout, stderr)
		}
	}
	code, stderr := run(t, `{"tool_input":{"file_path":"x.php","content":"panic"}}`, "hook", "edit")
	if code != 2 || !strings.Contains(stderr, "No panics.") {
		t.Errorf("the file's own rule: code=%d stderr=%q", code, stderr)
	}
	if got := filesUnder(t, dir); !slices.Equal(got, []string{"aec", "aec/rules.toml"}) {
		t.Errorf("hooks created files: %v", got)
	}
}

func TestHookRuleSwitchedOff(t *testing.T) {
	const payload = `{"tool_input":{"file_path":"x.php","content":"panic"}}`
	for name, src := range map[string]string{
		"disabled":      "disabled = [\"no-panic\"]\n" + noPanicRule,
		"commented out": strings.ReplaceAll(noPanicRule, "\n", "\n# "),
		"deleted":       "disabled = []\n",
		"empty file":    "",
	} {
		dir := useTempConfig(t)
		writeRules(t, dir, src)
		if code, stderr := run(t, payload, "hook", "edit"); code != 0 || stderr != "" {
			t.Errorf("%s: code=%d stderr=%q", name, code, stderr)
		}
	}
	dir := useTempConfig(t)
	writeRules(t, dir, "disabled = [\"long-gone\"]\n"+noPanicRule)
	if code, _ := run(t, payload, "hook", "edit"); code != 2 {
		t.Errorf("a disabled name matching nothing should not stop other rules: code=%d", code)
	}
}

func TestHooksWithBrokenRulesFile(t *testing.T) {
	for name, c := range map[string]struct{ src, want string }{
		"syntax error":    {"disabled = [\n", "toml: line"},
		"incomplete rule": {noPanicRule + "\n[[rules]]\nname = \"half\"\ncommand = '/x/'\n", `rule "half" has no pattern`},
		"incomplete rule in a file with logs": {
			noPanicRule + "\n[[rules]]\nname = \"half\"\ncommand = '/x/'\n[log]\n", `rule "half": pattern is empty`},
		"bad regex":  {noPanicRule + "\n[[rules]]\nname = \"bad\"\nfiles = [\"php\"]\npattern = '/(/'\nmessage = \"m\"\n", `rule "bad": pattern`},
		"old format": {oldFormatLine + "\n", "run aec rules migrate"},
		"old format with disabled above": {
			"disabled = [\"no-throw\"]\n\n" + oldFormatLine + "\n", "run aec rules migrate"},
	} {
		t.Run(name, func(t *testing.T) {
			dir := useTempConfig(t)
			writeRules(t, dir, c.src)
			for hook, payload := range everyHook {
				code, stdout, stderr := runOut(t, payload, "hook", hook)
				if code != 0 || stderr != "" {
					t.Errorf("%s: code=%d stderr=%q", hook, code, stderr)
				}
				if hook != "prompt" {
					if stdout != "" {
						t.Errorf("%s: stdout=%q", hook, stdout)
					}
					continue
				}
				var out map[string]string
				if err := json.Unmarshal([]byte(stdout), &out); err != nil {
					t.Fatalf("prompt output is not JSON: %v %q", err, stdout)
				}
				msg := out["systemMessage"]
				for _, want := range []string{"aec: no rules are running: ", filepath.Join(dir, "aec", "rules.toml"), c.want} {
					if !strings.Contains(msg, want) {
						t.Errorf("message lacks %q: %q", want, msg)
					}
				}
			}
			if code, _ := run(t, `{"tool_input":{"file_path":"x.php","content":"panic"}}`, "hook", "edit"); code != 0 {
				t.Errorf("a valid rule in a broken file ran: code=%d", code)
			}
			if got := filesUnder(t, dir); len(got) != 2 {
				t.Errorf("hooks created files: %v", got)
			}
		})
	}
}

func TestUsage(t *testing.T) {
	for _, args := range [][]string{nil, {"nonsense"}, {"hook"}, {"hook", "nope"}, {"rules"}, {"rules", "nope"}} {
		code, stderr := run(t, "", args...)
		if code != 64 || !strings.HasPrefix(stderr, "usage:") {
			t.Errorf("%v: code=%d stderr=%q", args, code, stderr)
		}
	}
}
