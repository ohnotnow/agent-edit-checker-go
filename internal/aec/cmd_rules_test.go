package aec

import (
	"slices"
	"strings"
	"testing"
)

// mixedRules has a changed example, a disabled one and a rule of its own.
const mixedRules = `
disabled = ["no-spy"]

[[rules]]
name = "no-try-catch"
files = ["php"]
pattern = '/try\s*\{/i'
message = "changed"

[[rules]]
name = "no-spy"
files = ["php"]
pattern = '/\bspy\s*\(/i'
message = "Don't use spies - stop and ask the user what to do."

[[rules]]
name = "my-rule"
files = ["go"]
pattern = '/panic\(/'
message = "no panics"
`

func TestRulesListRoundTripsTheExamples(t *testing.T) {
	useExamples(t)
	code, stdout, stderr := runOut(t, "", "rules", "list")
	if code != 0 || stderr != "" {
		t.Fatalf("code=%d stderr=%q", code, stderr)
	}
	back, err := parseConfig([]byte(stdout))
	if err != nil {
		t.Fatalf("output does not load: %v", err)
	}
	want, _ := loadExamples()
	if len(back.Rules) != len(want.Rules) || back.Log != want.Log {
		t.Fatalf("%d rules, log %+v", len(back.Rules), back.Log)
	}
	for i := range want.Rules {
		if !sameRule(want.Rules[i], back.Rules[i]) {
			t.Errorf("rule %q changed", want.Rules[i].Name)
		}
	}
}

func TestRulesListShowsOnlyTheFile(t *testing.T) {
	dir := useTempConfig(t)
	writeRules(t, dir, mixedRules)
	code, stdout, stderr := runOut(t, "", "rules", "list")
	if code != 0 || stderr != "" {
		t.Fatalf("code=%d stderr=%q", code, stderr)
	}
	if n := strings.Count(stdout, "[[rules]]"); n != 3 {
		t.Errorf("%d rules, want 3:\n%s", n, stdout)
	}
	if strings.Count(stdout, "# disabled\n") != 1 || !strings.Contains(stdout, "# disabled\n[[rules]]\nname = \"no-spy\"\n") {
		t.Errorf("only no-spy should be marked disabled:\n%s", stdout)
	}
}

func TestRulesShow(t *testing.T) {
	dir := useTempConfig(t)
	writeRules(t, dir, mixedRules)
	code, stdout, stderr := runOut(t, "", "rules", "show", "no-try-catch")
	if code != 0 || stderr != "" || !strings.HasPrefix(stdout, "[[rules]]\n") || strings.Count(stdout, "[[rules]]") != 1 {
		t.Fatalf("code=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
	back, err := parseRules([]byte(stdout))
	if err != nil {
		t.Fatal(err)
	}
	if !sameRule(back[0], exampleRule(t, "no-try-catch")) {
		t.Errorf("show should print the example, not the user's rule:\n%s", stdout)
	}
}

func TestRulesShowErrors(t *testing.T) {
	dir := useTempConfig(t)
	code, stderr := run(t, "", "rules", "show", "nope")
	if code != 66 || stderr != "aec: no example rule named \"nope\"\n" {
		t.Errorf("code=%d stderr=%q", code, stderr)
	}
	code, _ = run(t, "", "rules", "show")
	if code != 64 {
		t.Errorf("no name: code=%d", code)
	}
	if got := filesUnder(t, dir); len(got) != 0 {
		t.Errorf("rules show created files: %v", got)
	}
}

func TestRulesDiffNoDifferences(t *testing.T) {
	useExamples(t)
	code, stdout, _ := runOut(t, "", "rules", "diff")
	if code != 0 || stdout != "no differences from the examples\n" {
		t.Errorf("code=%d stdout=%q", code, stdout)
	}
}

func TestRulesDiffSections(t *testing.T) {
	dir := useTempConfig(t)
	writeRules(t, dir, mixedRules+"\n"+tunedNudge)
	code, stdout, _ := runOut(t, "", "rules", "diff")
	if code != 0 {
		t.Fatalf("code=%d", code)
	}
	var missing []string
	for _, name := range exampleRuleNames {
		if name != "no-try-catch" && name != "no-spy" {
			missing = append(missing, name)
		}
	}
	want := "no-try-catch\n  message\n    example: " + exampleRule(t, "no-try-catch").Message + "\n    yours:   changed\n\n" +
		"nudge settings\n" +
		"  confidence_streak\n    example: 12\n    yours:   20\n" +
		"  test_files\n    example: 8\n    yours:   unset\n" +
		"  test_agent\n    example: test-quality-checker\n    yours:   unset\n" +
		"  models.opus.5\n    example: unset\n    yours:   9\n\n" +
		"examples you do not have: " + strings.Join(missing, ", ") + "\n" +
		"rules only you have: my-rule\n"
	if stdout != want {
		t.Errorf("got:\n%s\nwant:\n%s", stdout, want)
	}
}

func TestRuleDiff(t *testing.T) {
	three := 3
	got := ruleDiff(Rule{Prompt: true, Pattern: "/a/"}, Rule{Pattern: "/b/", MaxMatches: &three, Type: "forbid"})
	want := []keyDiff{{"prompt", "true", "unset"}, {"pattern", "/a/", "/b/"}, {"max_matches", "unset", "3"}}
	if !slices.Equal(got, want) {
		t.Errorf("got %+v", got)
	}
}
