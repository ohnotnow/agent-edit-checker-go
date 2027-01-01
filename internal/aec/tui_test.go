package aec

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

func TestDisabledNames(t *testing.T) {
	rules := []Rule{
		{Name: "a", Enabled: false},
		{Name: "b", Enabled: true},
		{Name: "c", Enabled: false},
	}
	if got := disabledNames(rules); !slices.Equal(got, []string{"a", "c"}) {
		t.Errorf("got %v", got)
	}
	if got := disabledNames(nil); got != nil {
		t.Errorf("nil rules should give nil, got %v", got)
	}
}

func TestTruncate(t *testing.T) {
	if got := truncate("hello world", 8); got != "hello..." {
		t.Errorf("got %q", got)
	}
	if got := truncate("short", 8); got != "short" {
		t.Errorf("got %q", got)
	}
	if got := truncate("x", 0); got != "" {
		t.Errorf("got %q", got)
	}
}

func TestTuiToggleWritesDisabledList(t *testing.T) {
	dir := useTempConfig(t)
	path := filepath.Join(dir, "aec", "rules.toml")
	rules := testRules(t, contentRules)
	before := "# mine\ndisabled = [\"not-in-file\"]\n" + contentRules
	writeRules(t, dir, before)
	m := tuiModel{rules: rules, unlisted: []string{"not-in-file"}, path: path, width: 80, height: 24}
	m.cursor = 1

	next, _ := m.Update(tea.KeyMsg{Type: tea.KeySpace})
	m = next.(tuiModel)
	if m.rules[1].Enabled || m.status != "saved" {
		t.Errorf("toggle: enabled=%v status=%q", m.rules[1].Enabled, m.status)
	}
	want := strings.Replace(before, "disabled = [\"not-in-file\"]", "disabled = [\"everywhere\", \"not-in-file\"]", 1)
	if data, _ := os.ReadFile(path); string(data) != want {
		t.Errorf("file:\n%s\nwant:\n%s", data, want)
	}
	const payload = `{"tool_input":{"file_path":"x.md","content":"foo"}}`
	if code, _ := run(t, payload, "hook", "edit"); code != 0 {
		t.Errorf("the next hook call ran a disabled rule: code=%d", code)
	}

	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = next.(tuiModel)
	if data, _ := os.ReadFile(path); !m.rules[1].Enabled || string(data) != before {
		t.Errorf("toggle back: enabled=%v file:\n%s", m.rules[1].Enabled, data)
	}
	if code, _ := run(t, payload, "hook", "edit"); code != 2 {
		t.Errorf("rule still off after toggling back: code=%d", code)
	}
	if !strings.Contains(m.View(), "[x] everywhere") {
		t.Errorf("view missing the row:\n%s", m.View())
	}
}

func TestTuiWriteFailureRevertsToggle(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "rules.toml")
	os.WriteFile(path, []byte("disabled = [\n"), 0o644)
	m := tuiModel{rules: examples(t), path: path}
	m = m.toggle()
	if !m.rules[0].Enabled || !m.failed || !strings.HasPrefix(m.status, "write failed: ") {
		t.Errorf("enabled=%v failed=%v status=%q", m.rules[0].Enabled, m.failed, m.status)
	}
}

func TestTuiRowShowsFirstLineOfMessage(t *testing.T) {
	m := tuiModel{rules: []Rule{{Name: "ask", Enabled: true, Message: "first line\nsecond line"}}, width: 80}
	row := m.row(0)
	if strings.Contains(row, "\n") || strings.Contains(row, "second") || !strings.Contains(row, "first line") {
		t.Errorf("row = %q", row)
	}
}

// tuiConfig is a prompt rule, a file rule and two of the signals.
func tuiConfig(t *testing.T) *Config {
	t.Helper()
	cfg, err := parseConfig([]byte(`
disabled = ["no-dd", "elsewhere"]

[[rules]]
name = "ask-first"
prompt = true
pattern = '/\?/'
message = "Answer first."

[[rules]]
name = "no-dd"
files = ["php"]
pattern = '/\bdd\(/'
message = "No dd()."

[nudge]
dirty_threshold = 3
test_files = 8
test_agent = "test-quality-checker"

[nudge.models]
opus = 7
`))
	if err != nil {
		t.Fatal(err)
	}
	return cfg
}

func TestTuiGroupsRowsUnderHeadings(t *testing.T) {
	m := newTuiModel(tuiConfig(t), "", true)
	m.height = 100
	view := m.View()
	order := []string{"Blocking rules", "[ ] no-dd", "Prompt rules", "[x] ask-first", "Nudges", "state-load", "test-quality"}
	last := -1
	for _, want := range order {
		at := strings.Index(view, want)
		if at <= last {
			t.Fatalf("%q missing or out of order in:\n%s", want, view)
		}
		last = at
	}
	if strings.Contains(view, "confidence-check") {
		t.Errorf("listed a signal with no settings:\n%s", view)
	}
	if !slices.Equal(m.unlisted, []string{"elsewhere"}) {
		t.Errorf("unlisted = %v", m.unlisted)
	}
}

func TestTuiNudgeDetails(t *testing.T) {
	cfg := tuiConfig(t)
	m := newTuiModel(cfg, "", true)
	m.height, m.width = 100, 200
	view := m.View()
	for _, want := range []string{"at 3 files; by model: opus 7", "every 8 test files, reviewed by test-quality-checker"} {
		if !strings.Contains(view, want) {
			t.Errorf("view lacks %q:\n%s", want, view)
		}
	}
	if strings.Contains(view, "agent not found") {
		t.Errorf("warned about an installed agent:\n%s", view)
	}

	m = newTuiModel(cfg, "", false)
	m.height, m.width = 100, 200
	if !strings.Contains(m.View(), "agent not found") {
		t.Errorf("no warning for a missing agent:\n%s", m.View())
	}
}

func TestTuiScrollKeepsNudgeDetailInView(t *testing.T) {
	m := newTuiModel(tuiConfig(t), "", true)
	m.height, m.width = 7, 120
	m.cursor = len(m.rules) + len(m.signals) - 1
	if view := m.View(); !strings.Contains(view, "every 8 test files") {
		t.Errorf("last row's detail scrolled off:\n%s", view)
	}
}

func TestTuiViewShowsRuleAsToml(t *testing.T) {
	m := newTuiModel(tuiConfig(t), "", false)
	if strings.Contains(m.View(), "pattern = ") {
		t.Fatal("view open before v was pressed")
	}
	next, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("v")})
	m = next.(tuiModel)
	if !strings.Contains(m.View(), m.rules[0].Pattern) || !strings.Contains(m.View(), "[[rules]]") {
		t.Errorf("pattern not shown:\n%s", m.View())
	}
}

func TestTuiShowsRulesPathUnderHelp(t *testing.T) {
	home := t.TempDir()
	old := userHomeDir
	userHomeDir = func() (string, error) { return home, nil }
	t.Cleanup(func() { userHomeDir = old })
	m := newTuiModel(&Config{}, filepath.Join(home, ".config", "aec", "rules.toml"), true)
	lines := strings.Split(m.View(), "\n")
	if !strings.Contains(lines[1], "rules: ~/.config/aec/rules.toml") {
		t.Errorf("second line: %q", lines[1])
	}
}
