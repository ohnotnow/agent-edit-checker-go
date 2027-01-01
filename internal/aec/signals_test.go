package aec

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

func signalStates(sigs []Signal) []string {
	var out []string
	for _, s := range sigs {
		state := "on"
		if !s.Enabled {
			state = "off"
		}
		out = append(out, s.Name+"="+state)
	}
	return out
}

func TestMergeSignals(t *testing.T) {
	all := []string{"state-load=on", "confidence-check=on", "test-quality=on"}
	if got := signalStates(mustMerge(t, "").Signals); !slices.Equal(got, all) {
		t.Errorf("empty overlay: %v", got)
	}
	m := mustMerge(t, `disabled = ["confidence-check", "no-throw"]`)
	if got := signalStates(m.Signals); !slices.Equal(got, []string{"state-load=on", "confidence-check=off", "test-quality=on"}) {
		t.Errorf("got %v", got)
	}
	if len(m.Stale) != 0 {
		t.Errorf("signal name reported stale: %v", m.Stale)
	}
}

func TestReservedSignalNames(t *testing.T) {
	_, err := parseRules([]byte("[[rules]]\nname='test-quality'\nfiles=['php']\npattern='/x/'\nmessage='m'\n"))
	if err == nil || !strings.Contains(err.Error(), `rule "test-quality": name is reserved for a nudge signal`) {
		t.Errorf("default: err=%v", err)
	}
	for _, src := range []string{
		"[[rules]]\nname = \"state-load\"\nmessage = \"only a message\"\n",
		"[[rules]]\nname = \"state-load\"\nfiles = ['php']\npattern = '/x/'\nmessage = 'm'\n",
	} {
		_, err := mergeTOML(t, src)
		if err == nil || !strings.Contains(err.Error(), `rule "state-load": name is reserved for a nudge signal`) {
			t.Errorf("%q: err=%v", src, err)
		}
	}
}

func TestConfiguredSignals(t *testing.T) {
	cases := []struct {
		src  string
		want []string
	}{
		{"", nil},
		{"[nudge]\n", nil},
		{"[nudge]\nconfidence_streak = 3\n", []string{"confidence-check=on"}},
		{"[nudge]\ntest_files = 3\ntest_agent = \"a\"\n", []string{"test-quality=on"}},
		{"disabled = [\"state-load\", \"confidence-check\"]\n[nudge]\ndirty_threshold = 3\n", []string{"state-load=off"}},
		{`disabled = ["test-quality"]` + allNudges, []string{"state-load=on", "confidence-check=on", "test-quality=off"}},
	}
	for _, c := range cases {
		cfg, err := parseConfig([]byte(c.src))
		if err != nil {
			t.Fatalf("%q: %v", c.src, err)
		}
		if got := signalStates(cfg.Signals); !slices.Equal(got, c.want) {
			t.Errorf("%q: got %v, want %v", c.src, got, c.want)
		}
	}
}

func TestRulesListShowsSignals(t *testing.T) {
	dir := useTempConfig(t)
	writeRules(t, dir, "disabled = [\"confidence-check\"]\n[nudge]\ndirty_threshold = 3\nconfidence_streak = 4\n")
	_, stdout, _ := runOut(t, "", "rules", "list")
	for _, s := range []string{"# nudge state-load: enabled\n", "# nudge confidence-check: disabled\n"} {
		if !strings.Contains(stdout, s) {
			t.Errorf("missing %q", s)
		}
	}
	if strings.Contains(stdout, "test-quality") {
		t.Errorf("listed a signal with no settings:\n%s", stdout)
	}
}

func TestTuiTogglesSignals(t *testing.T) {
	dir := useTempConfig(t)
	path := filepath.Join(dir, "aec", "rules.toml")
	writeRules(t, dir, allNudges)
	cfg, err := LoadConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	m := newTuiModel(cfg, path, true)
	m.width, m.height = 100, 100
	if !strings.Contains(m.View(), "[x] test-quality") {
		t.Fatalf("view lacks signal rows:\n%s", m.View())
	}
	for range 2 {
		next, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("j")})
		m = next.(tuiModel)
	}
	next, _ := m.Update(tea.KeyMsg{Type: tea.KeySpace})
	m = next.(tuiModel)
	cfg, err = LoadConfig(path)
	if err != nil || !slices.Equal(cfg.Disabled, []string{"test-quality"}) || m.signals[2].Enabled {
		t.Fatalf("toggle: %v %v enabled=%v", cfg, err, m.signals[2].Enabled)
	}
	if row := m.row(len(m.rules) + 2); !strings.Contains(row, "[ ] test-quality") || !strings.Contains(row, "test review") {
		t.Errorf("row = %q", row)
	}
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("j")})
	m = next.(tuiModel)
	if m.cursor != len(m.rules)+2 {
		t.Errorf("cursor moved past the last row: %d", m.cursor)
	}
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeySpace})
	m = next.(tuiModel)
	cfg, _ = LoadConfig(path)
	if len(cfg.Disabled) != 0 || !m.signals[2].Enabled {
		t.Errorf("toggle back: %v", cfg.Disabled)
	}
}
