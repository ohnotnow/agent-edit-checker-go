package aec

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCommandsWithoutRulesFile(t *testing.T) {
	for _, args := range [][]string{{"rules", "list"}, {"rules", "diff"}, {"tui"}} {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			dir := useTempConfig(t)
			code, stdout, stderr := runOut(t, "", args...)
			if code != 0 || stderr != "" || !strings.HasPrefix(stdout, "aec has no rules yet") ||
				!strings.Contains(stdout, "Run aec install to write example rules to "+filepath.Join(dir, "aec", "rules.toml.example")) {
				t.Errorf("code=%d stdout=%q stderr=%q", code, stdout, stderr)
			}
			if got := filesUnder(t, dir); len(got) != 0 {
				t.Errorf("created %v", got)
			}
		})
	}
}

func TestCommandsPointAtExamplesOnceInstalled(t *testing.T) {
	dir := useTempConfig(t)
	example := filepath.Join(dir, "aec", "rules.toml.example")
	os.MkdirAll(filepath.Dir(example), 0o755)
	os.WriteFile(example, exampleRulesTOML, 0o644)
	_, stdout, _ := runOut(t, "", "rules", "list")
	if !strings.Contains(stdout, "Example rules: "+example+"\n") {
		t.Errorf("stdout=%q", stdout)
	}
}

func TestTuiWithNothingToToggle(t *testing.T) {
	dir := useTempConfig(t)
	writeRules(t, dir, "disabled = []\n")
	code, stdout, stderr := runOut(t, "", "tui")
	if code != 0 || stderr != "" || !strings.Contains(stdout, "no rules or nudges to toggle") {
		t.Errorf("code=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
}

func TestLoadForCLIWarnings(t *testing.T) {
	cases := []struct{ label, src, want string }{
		{"disabled name not in the file", "disabled = [\"gone\"]\n" + noPanicRule, `disabled lists "gone", which is not in the file`},
		{"unknown key", noPanicRule + "enabled = false\n", `unknown key "rules.enabled"; ignored`},
		{"top-level typo", "disabld = []\n" + noPanicRule, `unknown key "disabld"; ignored`},
	}
	for _, c := range cases {
		t.Run(c.label, func(t *testing.T) {
			dir := useTempConfig(t)
			writeRules(t, dir, c.src)
			var stdout, stderr bytes.Buffer
			cfg, err := loadForCLI(&stdout, &stderr)
			if err != nil {
				t.Fatal(err)
			}
			if strings.Count(stderr.String(), "\n") != 1 || !strings.Contains(stderr.String(), c.want) {
				t.Errorf("stderr=%q want %q", stderr.String(), c.want)
			}
			if len(cfg.Rules) != 1 || !cfg.Rules[0].Enabled {
				t.Errorf("rules = %+v", cfg.Rules)
			}
		})
	}
}

func TestLoadForCLIBrokenFile(t *testing.T) {
	for _, src := range []string{"disabled = [\n", "[[rules]]\nname = \"half\"\n", oldFormatLine + "\n"} {
		dir := useTempConfig(t)
		writeRules(t, dir, src)
		_, err := loadForCLI(&bytes.Buffer{}, &bytes.Buffer{})
		var ce *cliError
		if !errors.As(err, &ce) || ce.code != exitValidation || !strings.Contains(ce.msg, filepath.Join(dir, "aec", "rules.toml")) {
			t.Errorf("%q: err=%v", src, err)
		}
	}
}
