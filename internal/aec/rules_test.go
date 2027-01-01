package aec

import (
	"slices"
	"strings"
	"testing"
)

// examples returns the example rules, all enabled.
func examples(t *testing.T) []Rule {
	t.Helper()
	cfg, err := loadExamples()
	if err != nil {
		t.Fatal(err)
	}
	return cfg.Rules
}

// parseRules parses a rules.toml holding only rules.
func parseRules(data []byte) ([]Rule, error) {
	cfg, err := parseConfig(append(slices.Clone(data), "\n[log]\n"...))
	if err != nil {
		return nil, err
	}
	return cfg.Rules, nil
}

func TestExamplesLoad(t *testing.T) {
	cfg, err := loadExamples()
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Undecoded) != 0 || len(cfg.Disabled) != 0 {
		t.Errorf("unknown keys %v, disabled %v", cfg.Undecoded, cfg.Disabled)
	}
	if cfg.Log != (LogSettings{ToolUse: true, ToolFails: true, Nudges: true}) {
		t.Errorf("log = %+v", cfg.Log)
	}
	if got := signalStates(cfg.Signals); len(got) != len(allSignals) {
		t.Errorf("signals = %v", got)
	}
	rules := cfg.Rules
	if len(rules) == 0 {
		t.Fatal("no rules loaded")
	}
	if rules[0].Name != "one-test-at-a-time" {
		t.Errorf("first rule = %q, want file order kept", rules[0].Name)
	}
	for _, r := range rules {
		if r.re == nil {
			t.Errorf("rule %q: pattern not compiled", r.Name)
		}
		if (r.Command != "") != (r.commandRe != nil) {
			t.Errorf("rule %q: command compiled state does not match command field", r.Name)
		}
	}
}

const validRule = `
[[rules]]
name = "ok"
files = ["php"]
pattern = '/x/'
message = "m"
`

func TestParseRulesValid(t *testing.T) {
	rules, err := parseRules([]byte(validRule))
	if err != nil {
		t.Fatal(err)
	}
	if len(rules) != 1 || rules[0].MaxMatches != nil || rules[0].Type != "" {
		t.Errorf("unexpected rule: %+v", rules[0])
	}
}

func TestParseRulesValidation(t *testing.T) {
	cases := []struct {
		label, toml, want string
	}{
		{"empty name", "[[rules]]\nfiles=['php']\npattern='/x/'\nmessage='m'\n", "name is empty"},
		{"bad name", "[[rules]]\nname='Bad_Name'\nfiles=['php']\npattern='/x/'\nmessage='m'\n", `rule "Bad_Name": name must be`},
		{"duplicate name", validRule + validRule, `rule "ok": duplicate name`},
		{"empty pattern", "[[rules]]\nname='p'\nfiles=['php']\nmessage='m'\n", `rule "p": pattern is empty`},
		{"empty message", "[[rules]]\nname='p'\nfiles=['php']\npattern='/x/'\n", `rule "p": message is empty`},
		{"no files or command", "[[rules]]\nname='p'\npattern='/x/'\nmessage='m'\n", `rule "p": needs one of files, command or prompt`},
		{"prompt false only", "[[rules]]\nname='p'\nprompt=false\npattern='/x/'\nmessage='m'\n", `rule "p": needs one of files, command or prompt`},
		{"prompt with files", "[[rules]]\nname='p'\nprompt=true\nfiles=['php']\npattern='/x/'\nmessage='m'\n", `rule "p": prompt rules cannot also have files or command`},
		{"prompt with command", "[[rules]]\nname='p'\nprompt=true\ncommand='/x/'\npattern='/x/'\nmessage='m'\n", `rule "p": prompt rules cannot also have files or command`},
		{"prompt with require", "[[rules]]\nname='p'\nprompt=true\ntype='require'\npattern='/x/'\nmessage='m'\n", `rule "p": type "require" needs command`},
		{"prompt with max_matches", "[[rules]]\nname='p'\nprompt=true\nmax_matches=1\npattern='/x/'\nmessage='m'\n", `rule "p": max_matches needs files`},
		{"bad type", "[[rules]]\nname='p'\ncommand='/x/'\ntype='maybe'\npattern='/x/'\nmessage='m'\n", `rule "p": type "maybe" must be`},
		{"require without command", "[[rules]]\nname='p'\nfiles=['php']\ntype='require'\npattern='/x/'\nmessage='m'\n", `rule "p": type "require" needs command`},
		{"max_matches without files", "[[rules]]\nname='p'\ncommand='/x/'\nmax_matches=1\npattern='/x/'\nmessage='m'\n", `rule "p": max_matches needs files`},
		{"bad pattern", "[[rules]]\nname='p'\nfiles=['php']\npattern='/(/'\nmessage='m'\n", `rule "p": pattern "/(/"`},
		{"bad command", "[[rules]]\nname='p'\ncommand='no-delims'\npattern='/x/'\nmessage='m'\n", `rule "p": command pattern "no-delims"`},
	}
	for _, c := range cases {
		t.Run(c.label, func(t *testing.T) {
			_, err := parseRules([]byte(c.toml))
			if err == nil {
				t.Fatal("expected an error")
			}
			if !strings.Contains(err.Error(), c.want) {
				t.Errorf("error %q does not contain %q", err.Error(), c.want)
			}
		})
	}
}

func TestParseRulesPrompt(t *testing.T) {
	rules, err := parseRules([]byte("[[rules]]\nname='ask'\nprompt=true\npattern='/\\?/'\nmessage='m'\n"))
	if err != nil {
		t.Fatal(err)
	}
	if !rules[0].Prompt {
		t.Errorf("prompt not set: %+v", rules[0])
	}
	if got := CheckContent(rules, "*", "?", ""); len(got) != 0 {
		t.Errorf("CheckContent fired a prompt rule: %v", got)
	}
	if got := CheckCommand(rules, "echo ?"); len(got) != 0 {
		t.Errorf("CheckCommand fired a prompt rule: %v", got)
	}
}

func TestParseRulesAcceptsTypes(t *testing.T) {
	for _, typ := range []string{"forbid", "require"} {
		src := "[[rules]]\nname='p'\ncommand='/x/'\ntype='" + typ + "'\npattern='/x/'\nmessage='m'\n"
		if _, err := parseRules([]byte(src)); err != nil {
			t.Errorf("type %q: %v", typ, err)
		}
	}
}

var exampleRuleNames = []string{
	"one-test-at-a-time", "no-try-catch", "no-throw", "no-mockery", "no-spy",
	"no-raw-db", "no-raw-methods", "no-database-assertions", "no-select",
	"no-php-blocks", "no-flux-field", "no-float-columns", "no-decimal-columns",
	"pest-compact", "composer-install", "npm-install", "pypi-install",
	"env-access", "git-commit-attribution", "gh-pr-attribution",
	"no-em-dash", "no-disguised-dash",
	"question-pause", "verify-claims", "grounded-recommendation",
}

func TestExampleRuleNamesAndOrder(t *testing.T) {
	rules := examples(t)
	if len(rules) != len(exampleRuleNames) {
		t.Fatalf("got %d rules, want %d", len(rules), len(exampleRuleNames))
	}
	for i, want := range exampleRuleNames {
		if rules[i].Name != want {
			t.Errorf("rule %d = %q, want %q", i, rules[i].Name, want)
		}
	}
	for _, name := range []string{"no-em-dash", "no-disguised-dash"} {
		r := exampleRule(t, name)
		if len(r.Files) != 1 || r.Files[0] != "*" || r.Command != "/./s" {
			t.Errorf("%s: files=%v command=%q, want [*] and /./s", name, r.Files, r.Command)
		}
	}
}

func exampleRule(t *testing.T, name string) Rule {
	t.Helper()
	return ruleByName(t, examples(t), name)
}

func checkRule(t *testing.T, name string, matches, misses []string) {
	t.Helper()
	r := exampleRule(t, name)
	for _, s := range matches {
		if ok, _ := r.re.MatchString(s); !ok {
			t.Errorf("%s should match %q", name, s)
		}
	}
	for _, s := range misses {
		if ok, _ := r.re.MatchString(s); ok {
			t.Errorf("%s should not match %q", name, s)
		}
	}
}

func TestExampleRuleMatches(t *testing.T) {
	dash := func(cp rune) string { return "a" + string(cp) + "b" }
	checkRule(t, "no-em-dash",
		[]string{dash(0x2014), dash(0x2013), dash(0x2012), dash(0x2015), dash(0xFE58)},
		[]string{"a-b", dash(0x2212)})
	checkRule(t, "no-disguised-dash",
		[]string{"&mdash;", "&#8212;", "&#x2014;", "\\u2014", "\\x{2014}", "\\N{EM DASH}",
			"\\xe2\\x80\\x94", "\\342\\200\\224", "chr(8212)", "mb_chr(0x2014)", "String.fromCharCode(8212)"},
		[]string{"&mdashes", "chr(82120)", dash(0x2014)})
	checkRule(t, "no-raw-db", []string{"DB::table("}, []string{"DB::transaction("})
	checkRule(t, "env-access",
		[]string{"cat .env", "export FOO=bar", "env | grep X", "; printenv"},
		[]string{"envsubst < tpl", "echo environment", `--description "export the data"`})
	checkRule(t, "pypi-install",
		[]string{"uv add requests", "pip install x"},
		[]string{"uv run pytest", "python scripts/add_occasion.py"})
	checkRule(t, "composer-install",
		[]string{"composer update"},
		[]string{"composer updated", "composer install"})
}
