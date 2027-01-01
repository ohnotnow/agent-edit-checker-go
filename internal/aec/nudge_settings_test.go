package aec

import (
	"reflect"
	"slices"
	"strings"
	"testing"
)

func exampleNudge(t *testing.T) NudgeSettings {
	t.Helper()
	cfg, err := loadExamples()
	if err != nil {
		t.Fatal(err)
	}
	return cfg.Nudge
}

func TestExampleNudgeSettings(t *testing.T) {
	want := NudgeSettings{
		DirtyThreshold: 5, ConfidenceStreak: 12, TestFiles: 8, TestAgent: "test-quality-checker",
		Models: map[string]int{"haiku": 5, "opus": 7, "fable": 10, "mythos": 10},
	}
	if got := exampleNudge(t); !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v", got)
	}
}

func TestThresholdFor(t *testing.T) {
	s := exampleNudge(t)
	cases := map[string]int{"claude-opus-5-5": 7, "claude-haiku-4-5": 5, "claude-fable-5-1": 10, "something-else": 5, "": 5}
	for model, want := range cases {
		if got := s.ThresholdFor(model); got != want {
			t.Errorf("ThresholdFor(%q) = %d, want %d", model, got, want)
		}
	}
	s.Models["opus-5-5"] = 9
	if got := s.ThresholdFor("claude-opus-5-5"); got != 9 {
		t.Errorf("longest match should win, got %d", got)
	}
	if got := s.ThresholdFor("claude-opus-4-1"); got != 7 {
		t.Errorf("shorter key should still apply elsewhere, got %d", got)
	}
	tie := NudgeSettings{DirtyThreshold: 5, Models: map[string]int{"ab": 2, "bc": 3}}
	if got := tie.ThresholdFor("abc"); got != 2 {
		t.Errorf("equal-length tie should go to the lexically smaller key, got %d", got)
	}
}

func TestMergeNudgeWithoutSettings(t *testing.T) {
	if m := mustMerge(t, "disabled = []\n"); !reflect.DeepEqual(m.Nudge, exampleNudge(t)) {
		t.Errorf("got %+v", m.Nudge)
	}
}

func TestMergeNudgeOverrides(t *testing.T) {
	m := mustMerge(t, "[nudge]\nconfidence_streak = 20\ndirty_threshold = 5\n\n[nudge.models]\nopus = 9\n\"opus-5-5\" = 11\n")
	if m.Nudge.ConfidenceStreak != 20 || m.Nudge.TestFiles != 8 || m.Nudge.Models["opus"] != 9 ||
		m.Nudge.Models["opus-5-5"] != 11 || m.Nudge.Models["haiku"] != 5 {
		t.Errorf("got %+v", m.Nudge)
	}
}

func TestNudgeSettingErrors(t *testing.T) {
	cases := map[string]string{
		"[nudge]\nconfidence_streak = 0\n":                    "nudge: confidence_streak must be at least 1",
		"[nudge]\ndirty_threshold = -1\n":                     "nudge: dirty_threshold must be at least 1",
		"[nudge]\ntest_files = 0\ntest_agent = \"a\"\n":       "nudge: test_files must be at least 1",
		"[nudge]\ntest_files = 1\ntest_agent = \"\"\n":        "nudge: test_agent is empty",
		"[nudge]\ndirty_threshold = 1\nmodels = {opus = 0}\n": "nudge: models.opus must be at least 1",
		"[nudge]\ndirty_threshold = 1\nmodels = {\"\" = 3}\n": "nudge: model key is empty",
		"[nudge.models]\nopus = 3\n":                          "nudge: [nudge.models] needs dirty_threshold",
		"[nudge]\ntest_files = 3\n":                           "nudge: test_files needs test_agent",
		"[nudge]\ntest_agent = \"a\"\n":                       "nudge: test_agent needs test_files",
	}
	for src, want := range cases {
		_, err := parseConfig([]byte(src))
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: err=%v, want %q", src, err, want)
		}
	}
	if _, err := mergeTOML(t, "[nudge]\nconfidence_streak = 0\n"); err == nil {
		t.Error("an overlay with a bad setting should not merge")
	}
}

func TestNudgeUnknownKeyWarns(t *testing.T) {
	dir := useTempConfig(t)
	writeRules(t, dir, "[nudge]\nconfidense_streak = 3\n")
	code, _, stderr := runOut(t, "", "rules", "list")
	if code != 0 || !strings.Contains(stderr, `unknown key "nudge.confidense_streak"`) {
		t.Errorf("code=%d stderr=%q", code, stderr)
	}
}

const tunedNudge = "[nudge]\ndirty_threshold = 5\nconfidence_streak = 20\n\n[nudge.models]\nhaiku = 5\nopus = 7\nfable = 10\nmythos = 10\n\"opus.5\" = 9\n"

func TestRulesListShowsNudge(t *testing.T) {
	dir := useTempConfig(t)
	writeRules(t, dir, tunedNudge)
	_, stdout, _ := runOut(t, "", "rules", "list")
	back, err := parseConfig([]byte(stdout))
	if err != nil {
		t.Fatalf("rules list output does not load: %v\n%s", err, stdout)
	}
	want, _ := parseConfig([]byte(tunedNudge))
	if !reflect.DeepEqual(back.Nudge, want.Nudge) {
		t.Errorf("round trip: %+v\n%s", back.Nudge, stdout)
	}
	if strings.Contains(stdout, "test_files") {
		t.Errorf("printed a setting the file does not have:\n%s", stdout)
	}
}

func TestNudgeDiff(t *testing.T) {
	yours, err := parseConfig([]byte(tunedNudge))
	if err != nil {
		t.Fatal(err)
	}
	want := []keyDiff{
		{"confidence_streak", "12", "20"},
		{"test_files", "8", "unset"},
		{"test_agent", "test-quality-checker", "unset"},
		{"models.opus.5", "unset", "9"},
	}
	if got := nudgeDiff(exampleNudge(t), yours.Nudge); !slices.Equal(got, want) {
		t.Errorf("got %+v", got)
	}
}
