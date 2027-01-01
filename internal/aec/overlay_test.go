package aec

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestRulesPath(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", "/x/cfg")
	got, err := RulesPath()
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join("/x/cfg", "aec", "rules.toml"); got != want {
		t.Errorf("RulesPath() = %q, want %q", got, want)
	}
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("HOME", "/home/x")
	got, err = RulesPath()
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join("/home/x", ".config", "aec", "rules.toml"); got != want {
		t.Errorf("RulesPath() = %q, want %q", got, want)
	}
}

func TestLoadOverlayMissing(t *testing.T) {
	ov, err := LoadOverlay(filepath.Join(t.TempDir(), "rules.toml"))
	if ov != nil || err != nil {
		t.Errorf("got %v, %v; want nil, nil", ov, err)
	}
}

func TestLoadOverlayInvalid(t *testing.T) {
	path := filepath.Join(t.TempDir(), "rules.toml")
	os.WriteFile(path, []byte("disabled = [\n"), 0o644)
	_, err := LoadOverlay(path)
	if err == nil || !strings.Contains(err.Error(), path) {
		t.Errorf("error should name the file, got %v", err)
	}
}

func decodeOverlay(t *testing.T, src string) *overlayFile {
	t.Helper()
	path := filepath.Join(t.TempDir(), "rules.toml")
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	ov, err := LoadOverlay(path)
	if err != nil {
		t.Fatalf("decode: %v\n%s", err, src)
	}
	return ov
}

func mergeTOML(t *testing.T, src string) (Merged, error) {
	t.Helper()
	builtIn, err := loadExamples()
	if err != nil {
		t.Fatal(err)
	}
	return Merge(builtIn, decodeOverlay(t, src))
}

func mustMerge(t *testing.T, src string) Merged {
	t.Helper()
	m, err := mergeTOML(t, src)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func ruleByName(t *testing.T, rules []Rule, name string) Rule {
	t.Helper()
	for _, r := range rules {
		if r.Name == name {
			return r
		}
	}
	t.Fatalf("no rule %q", name)
	return Rule{}
}

func TestMergeEmptyOverlay(t *testing.T) {
	m := mustMerge(t, "")
	if len(m.Rules) != len(examples(t)) || len(m.Stale) != 0 || len(m.disabled()) != 0 {
		t.Errorf("got %d rules, stale %v, disabled %v", len(m.Rules), m.Stale, m.disabled())
	}
}

func TestMergeDisabled(t *testing.T) {
	m := mustMerge(t, `disabled = ["no-try-catch"]`)
	for _, r := range m.Rules {
		if r.Enabled == (r.Name == "no-try-catch") {
			t.Errorf("%s: enabled=%v", r.Name, r.Enabled)
		}
	}
	if got := CheckContent(m.Rules, "php", "try {", ""); len(got) != 0 {
		t.Errorf("disabled rule still fired: %v", got)
	}
}

func TestMergeOverridePattern(t *testing.T) {
	m := mustMerge(t, "[[rules]]\nname = \"no-try-catch\"\npattern = '/catch/'\n")
	r := ruleByName(t, m.Rules, "no-try-catch")
	if !strings.HasPrefix(r.Message, "Don't add try/catch") {
		t.Errorf("message changed: %q", r.Message)
	}
	if matches(r.re, "try {") || !matches(r.re, "catch") {
		t.Error("compiled pattern not replaced")
	}
}

func TestMergeOverrideMessageOnly(t *testing.T) {
	m := mustMerge(t, "[[rules]]\nname = \"no-try-catch\"\nmessage = \"nope\"\n")
	r := ruleByName(t, m.Rules, "no-try-catch")
	if r.Message != "nope" || !matches(r.re, "try {") {
		t.Errorf("got %+v", r)
	}
}

func TestMergeNameOnlyBlock(t *testing.T) {
	m := mustMerge(t, "[[rules]]\nname = \"no-try-catch\"\n")
	if r := ruleByName(t, m.Rules, "no-try-catch"); !sameRule(r, exampleRule(t, "no-try-catch")) {
		t.Errorf("rule changed: %+v", r)
	}
}

func TestMergeEnabledKeyIgnored(t *testing.T) {
	m := mustMerge(t, "disabled = [\"no-try-catch\"]\n[[rules]]\nname = \"no-try-catch\"\nenabled = true\n")
	if r := ruleByName(t, m.Rules, "no-try-catch"); r.Enabled {
		t.Error("an enabled key should do nothing")
	}
}

func TestMergeUserRules(t *testing.T) {
	m := mustMerge(t, `
disabled = ["second", "ghost", "half"]

[[rules]]
name = "half"
message = "only a message"

[[rules]]
name = "first"
files = ["py"]
pattern = '/print\(/'
message = "no print"

[[rules]]
name = "second"
command = '/./s'
pattern = '/x/'
message = "x"
`)
	n := len(m.Rules)
	first, second := m.Rules[n-2], m.Rules[n-1]
	if first.Name != "first" || second.Name != "second" {
		t.Fatalf("user rules should be last in overlay order, got %s, %s", first.Name, second.Name)
	}
	if !first.Enabled {
		t.Error("first should be enabled")
	}
	if second.Enabled {
		t.Error("disabled should switch off a user rule")
	}
	if want := []string{"half", "ghost"}; !slices.Equal(m.Stale, want) {
		t.Errorf("stale = %v, want %v", m.Stale, want)
	}
	if got := CheckContent(m.Rules, "py", "print('x')", ""); !slices.Equal(got, []string{"no print"}) {
		t.Errorf("user rule did not fire: %v", got)
	}
}

func TestMergePromptRules(t *testing.T) {
	m := mustMerge(t, `
[[rules]]
name = "mine"
prompt = true
pattern = '/\bdeploy\b/'
message = "Check the runbook first."
`)
	mine := m.Rules[len(m.Rules)-1]
	if mine.Name != "mine" || !mine.Prompt || len(m.Stale) != 0 {
		t.Fatalf("user prompt rule: %+v stale=%v", mine, m.Stale)
	}

	builtIn := &Config{Rules: testRules(t, "[[rules]]\nname='ask'\nprompt=true\npattern='/x/'\nmessage='m'\n"), Nudge: exampleNudge(t)}
	m, err := Merge(builtIn, decodeOverlay(t, "[[rules]]\nname = \"ask\"\npattern = '/y/'\nmessage = \"n\"\n"))
	if err != nil {
		t.Fatal(err)
	}
	if r := m.Rules[0]; !r.Prompt || r.Pattern != "/y/" || r.Message != "n" {
		t.Errorf("overridden prompt rule: %+v", r)
	}

	_, err = Merge(builtIn, decodeOverlay(t, "[[rules]]\nname = \"ask\"\nfiles = ['php']\n"))
	if err == nil || !strings.Contains(err.Error(), "prompt rules cannot also have") {
		t.Errorf("adding files to a prompt rule: err=%v", err)
	}
}

func TestMergeErrors(t *testing.T) {
	cases := []struct{ label, src, want string }{
		{"bad regex", "[[rules]]\nname = \"no-try-catch\"\npattern = '/(/'\n", `rule "no-try-catch"`},
		{"unknown flag", "[[rules]]\nname = \"no-try-catch\"\npattern = '/x/z'\n", `'z'`},
		{"files emptied", "[[rules]]\nname = \"no-try-catch\"\nfiles = []\n", `rule "no-try-catch": needs one of files, command or prompt`},
		{"bad type", "[[rules]]\nname = \"npm-install\"\ntype = \"maybe\"\n", `rule "npm-install": type "maybe"`},
		{"duplicate", "[[rules]]\nname = \"a\"\n[[rules]]\nname = \"a\"\n", `rule "a": duplicate`},
		{"nameless", "[[rules]]\nname = \"a\"\n[[rules]]\nmessage = \"m\"\n", "rules[1] has no name"},
		{"bad user rule", "[[rules]]\nname = \"mine\"\nfiles = ['php']\npattern = '/(/'\nmessage = 'm'\n", `rule "mine"`},
	}
	for _, c := range cases {
		t.Run(c.label, func(t *testing.T) {
			_, err := mergeTOML(t, c.src)
			if err == nil {
				t.Fatal("expected an error")
			}
			if !strings.Contains(err.Error(), c.want) {
				t.Errorf("error %q does not contain %q", err, c.want)
			}
		})
	}
}
