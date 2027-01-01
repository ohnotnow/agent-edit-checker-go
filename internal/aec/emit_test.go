package aec

import (
	"bytes"
	"strings"
	"testing"
)

func emitOne(t *testing.T, r Rule) string {
	t.Helper()
	var b bytes.Buffer
	if err := emitRule(&b, r); err != nil {
		t.Fatalf("emitRule(%s): %v", r.Name, err)
	}
	return b.String()
}

func sameRule(a, b Rule) bool {
	return a.Name == b.Name && len(ruleDiff(a, b)) == 0
}

func TestEmitRoundTripsExamples(t *testing.T) {
	want := examples(t)
	var b bytes.Buffer
	for _, r := range want {
		if err := emitRule(&b, r); err != nil {
			t.Fatal(err)
		}
	}
	back, err := parseRules(b.Bytes())
	if err != nil {
		t.Fatalf("parse emitted TOML: %v\n%s", err, b.String())
	}
	if len(back) != len(want) {
		t.Fatalf("got %d rules back, want %d", len(back), len(want))
	}
	for i := range want {
		if !sameRule(want[i], back[i]) {
			t.Errorf("rule %q changed:\n%+v\n%+v", want[i].Name, want[i], back[i])
		}
	}
}

func TestEmitKeyOrderAndDelimiters(t *testing.T) {
	one := 1
	out := emitOne(t, Rule{
		Name: "a", Files: []string{"php", ".blade.php"}, Command: `/x/`, Type: "require",
		Pattern: `/it's\s/`, MaxMatches: &one, Message: `say "hi" \ there`,
	})
	want := "[[rules]]\n" +
		"name = \"a\"\n" +
		"files = [\"php\", \".blade.php\"]\n" +
		"command = '/x/'\n" +
		"type = \"require\"\n" +
		"pattern = '''/it's\\s/'''\n" +
		"max_matches = 1\n" +
		"message = 'say \"hi\" \\ there'\n\n"
	if out != want {
		t.Errorf("got:\n%s\nwant:\n%s", out, want)
	}
}

func TestEmitPromptRule(t *testing.T) {
	out := emitOne(t, Rule{Name: "ask", Prompt: true, Pattern: `/\?/`, Message: "first line\n- it's \"quoted\"\n\n- last"})
	want := "[[rules]]\n" +
		"name = \"ask\"\n" +
		"prompt = true\n" +
		"pattern = '/\\?/'\n" +
		"message = '''\nfirst line\n- it's \"quoted\"\n\n- last'''\n\n"
	if out != want {
		t.Errorf("got:\n%s\nwant:\n%s", out, want)
	}
}

func TestEmitMultiLineMessages(t *testing.T) {
	cases := []string{"a\nb", "\nleading newline", "trailing newline\n", "ends with '\nquote'", "back\\slash\n\"q\""}
	for _, msg := range cases {
		out := emitOne(t, Rule{Name: "m", Prompt: true, Pattern: `/x/`, Message: msg})
		back, err := parseRules([]byte(out))
		if err != nil {
			t.Errorf("%q: parse: %v\n%s", msg, err, out)
			continue
		}
		if back[0].Message != msg {
			t.Errorf("%q came back as %q\n%s", msg, back[0].Message, out)
		}
	}
}

func TestEmitOmitsUnsetKeys(t *testing.T) {
	out := emitOne(t, Rule{Name: "b", Command: `/c/`, Pattern: `/p/`, Message: "m"})
	for _, absent := range []string{"files", "prompt", "type", "max_matches"} {
		if strings.Contains(out, absent) {
			t.Errorf("%q should be omitted:\n%s", absent, out)
		}
	}
	if !strings.Contains(out, "command = '/c/'\n") {
		t.Errorf("command missing:\n%s", out)
	}
}

func TestEmitMessageEscapes(t *testing.T) {
	cases := []string{`plain`, `back\slash`, `quote " and it's`, `it's`, `ends with "`}
	for _, msg := range cases {
		out := emitOne(t, Rule{Name: "m", Files: []string{"php"}, Pattern: `/x/`, Message: msg})
		back, err := parseRules([]byte(out))
		if err != nil {
			t.Errorf("%q: parse: %v\n%s", msg, err, out)
			continue
		}
		if back[0].Message != msg {
			t.Errorf("%q came back as %q", msg, back[0].Message)
		}
	}
}

// The literal forms cannot hold these, so they fall back to basic strings.
func TestEmitAwkwardValuesRoundTrip(t *testing.T) {
	values := []string{"a\tb", "a\n\tb", "a\n'''b", "ends with '", "a\nends with '", "cr\r\nlf", "bell\x07 del\x7f", "'''"}
	for _, v := range values {
		want := Rule{Name: "n", Files: []string{"php"}, Command: "/" + v + "/", Pattern: "#" + v + "#", Message: v}
		out := emitOne(t, want)
		back, err := parseRules([]byte(out))
		if err != nil {
			t.Errorf("%q: parse: %v\n%s", v, err, out)
			continue
		}
		if !sameRule(back[0], want) {
			t.Errorf("%q changed: %+v\n%s", v, back[0], out)
		}
	}
}
