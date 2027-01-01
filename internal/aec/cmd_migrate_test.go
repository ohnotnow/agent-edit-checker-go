package aec

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// oldRules is a rules.toml for an older aec with each kind of change: a
// disabled rule and signal, a reworded rule, a new rule, and a nudge
// setting. half-done did nothing, and enabled was never a key.
const oldRules = `
disabled = ["no-throw", "confidence-check", "gone"]

[[rules]]
name = "no-try-catch" # my comment
message = "reworded"
enabled = true

[[rules]]
name = "no-panic"
files = ["go"]
pattern = '/panic\(/'
message = "no\tpanics"

[[rules]]
name = "half-done"
command = '/x/'

[nudge]
dirty_threshold = 6

[nudge.models]
"opus-5-5" = 9
`

// migrateEnv writes src as rules.toml and returns its path.
func migrateEnv(t *testing.T, src string) string {
	t.Helper()
	dir := useTempConfig(t)
	useFixedClock(t)
	writeRules(t, dir, src)
	return filepath.Join(dir, "aec", "rules.toml")
}

func TestMigrateKeepsBehaviour(t *testing.T) {
	path := migrateEnv(t, oldRules)
	before := mustMerge(t, oldRules)

	code, stdout, stderr := runOut(t, "", "rules", "migrate", "--yes")
	if code != 0 || stderr != "" {
		t.Fatalf("code=%d stdout=%s stderr=%q", code, stdout, stderr)
	}
	for _, want := range []string{"rules to write: 26\n", "did nothing before: half-done\n", "did nothing before: gone\n", "unknown key: rules.enabled\n", "Converted."} {
		if !strings.Contains(stdout, want) {
			t.Errorf("output lacks %q:\n%s", want, stdout)
		}
	}
	backups, _ := filepath.Glob(path + ".backup-*")
	if len(backups) != 1 || !strings.Contains(stdout, backups[0]) {
		t.Fatalf("backups = %v\n%s", backups, stdout)
	}
	if data, _ := os.ReadFile(backups[0]); string(data) != oldRules {
		t.Errorf("backup differs from the original:\n%s", data)
	}

	cfg, err := LoadConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Undecoded) != 0 || cfg.Log != (LogSettings{true, true, true}) {
		t.Errorf("undecoded %v, log %+v", cfg.Undecoded, cfg.Log)
	}
	if got := strings.Join(cfg.Disabled, " "); got != "no-throw confidence-check" {
		t.Errorf("disabled = %q", got)
	}
	if cfg.Nudge.ThresholdFor("claude-opus-5-5") != 9 || cfg.Nudge.ThresholdFor("claude-fable-5-1") != 10 || cfg.Nudge.DirtyThreshold != 6 {
		t.Errorf("nudge = %+v", cfg.Nudge)
	}

	// The same decisions through the real hooks as the old merge gives.
	for _, kind := range []string{"edit", "bash", "prompt"} {
		for name, f := range loadFixtures(t, kind) {
			_, stdout, stderr := runOut(t, string(f.Payload), "hook", kind)
			if got, want := stdout+stderr, oldOutput(t, before.Rules, kind, f.Payload); got != want {
				t.Errorf("%s/%s: got %q, want %q", kind, name, got, want)
			}
		}
	}
}

// oldOutput is what the hook printed for a payload when rules was the
// merged rule set.
func oldOutput(t *testing.T, rules []Rule, kind string, data []byte) string {
	t.Helper()
	var p struct {
		payload
		Prompt string `json:"prompt"`
	}
	if err := json.Unmarshal(data, &p); err != nil {
		t.Fatal(err)
	}
	var msgs []string
	switch kind {
	case "prompt":
		if msgs = CheckPrompt(rules, p.Prompt); len(msgs) > 0 {
			return strings.Join(msgs, "\n\n") + "\n"
		}
	case "edit":
		msgs = CheckContent(rules, FileType(p.ToolInput.FilePath), p.content(), p.ToolInput.OldString)
	case "bash":
		msgs = CheckCommand(rules, p.ToolInput.Command)
	}
	out := ""
	for _, m := range msgs {
		out += "❌ Blocked: " + m + "\n"
	}
	return out
}

func TestMigrateChangesNothing(t *testing.T) {
	cases := map[string]struct {
		src, answer string
		args        []string
		code        int
		want        string
	}{
		"answered no":       {oldRules, "n\n", nil, 0, "Aborted, nothing changed."},
		"no answer":         {oldRules, "", nil, 0, "Aborted, nothing changed."},
		"already converted": {noPanicRule + "[log]\n", "", []string{"--yes"}, 0, "already converted"},
		"copied example":    {string(exampleRulesTOML), "", []string{"--yes"}, 0, "already converted"},
		"syntax error":      {"disabled = [\n", "", []string{"--yes"}, 65, "rules.toml: toml:"},
		"bad rule":          {"[[rules]]\nname = \"no-throw\"\npattern = '/(/'\n", "", []string{"--yes"}, 65, `rule "no-throw"`},
		"extra argument":    {oldRules, "", []string{"now"}, 64, "takes no arguments"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			path := migrateEnv(t, c.src)
			code, stdout, stderr := runOut(t, c.answer, append([]string{"rules", "migrate"}, c.args...)...)
			if code != c.code || !strings.Contains(stdout+stderr, c.want) {
				t.Errorf("code=%d stdout=%q stderr=%q", code, stdout, stderr)
			}
			if data, _ := os.ReadFile(path); string(data) != c.src {
				t.Errorf("rules.toml changed:\n%s", data)
			}
			if got := filesUnder(t, filepath.Dir(path)); len(got) != 1 {
				t.Errorf("files: %v", got)
			}
		})
	}
}

func TestMigrateWithoutRulesFile(t *testing.T) {
	dir := useTempConfig(t)
	code, stdout, _ := runOut(t, "", "rules", "migrate", "--yes")
	if code != 0 || !strings.Contains(stdout, "nothing to convert") || len(filesUnder(t, dir)) != 0 {
		t.Errorf("code=%d stdout=%q files=%v", code, stdout, filesUnder(t, dir))
	}
}

func TestMigrateRestoresOnMismatch(t *testing.T) {
	path := migrateEnv(t, oldRules)
	old := writeFile
	writeFile = func(name string, _ []byte, perm os.FileMode) error {
		return os.WriteFile(name, []byte(noPanicRule), perm)
	}
	t.Cleanup(func() { writeFile = old })
	code, _, stderr := runOut(t, "y\n", "rules", "migrate")
	if code != 1 || !strings.Contains(stderr, "does not hold the same rules; the original file has been put back") {
		t.Errorf("code=%d stderr=%q", code, stderr)
	}
	if data, _ := os.ReadFile(path); string(data) != oldRules {
		t.Errorf("not restored:\n%s", data)
	}
}
