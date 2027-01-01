package aec

import (
	"cmp"
	"fmt"
	"io"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// NudgeSettings tunes the nudge signals; a zero field is not set. Models
// maps a substring of a model id to the state-load threshold for that model.
type NudgeSettings struct {
	DirtyThreshold   int
	ConfidenceStreak int
	TestFiles        int
	TestAgent        string
	Models           map[string]int
}

// ThresholdFor returns the state-load threshold for a model id: the value
// of the longest Models key the id contains, ties going to the lexically
// smaller key, or DirtyThreshold when none matches.
func (s NudgeSettings) ThresholdFor(model string) int {
	best, threshold := "", s.DirtyThreshold
	if model == "" {
		return threshold
	}
	for _, key := range slices.Sorted(maps.Keys(s.Models)) {
		if strings.Contains(model, key) && len(key) > len(best) {
			best, threshold = key, s.Models[key]
		}
	}
	return threshold
}

// lowestThreshold is the smallest state-load threshold any model can get.
func (s NudgeSettings) lowestThreshold() int {
	lowest := s.DirtyThreshold
	for _, v := range s.Models {
		lowest = min(lowest, v)
	}
	return lowest
}

// validate checks the keys named in given; see nudgeTable.apply. Every key
// is optional, but [nudge.models] needs dirty_threshold for the models it
// does not list, and test_files and test_agent only work together.
func (s NudgeSettings) validate(given []string) error {
	has := func(key string) bool { return slices.Contains(given, key) }
	for _, v := range []struct {
		key string
		val int
	}{{"dirty_threshold", s.DirtyThreshold}, {"confidence_streak", s.ConfidenceStreak}, {"test_files", s.TestFiles}} {
		if has(v.key) && v.val < 1 {
			return fmt.Errorf("nudge: %s must be at least 1", v.key)
		}
	}
	if has("test_agent") && s.TestAgent == "" {
		return fmt.Errorf("nudge: test_agent is empty")
	}
	for _, key := range slices.Sorted(maps.Keys(s.Models)) {
		if key == "" {
			return fmt.Errorf("nudge: model key is empty")
		}
		if s.Models[key] < 1 {
			return fmt.Errorf("nudge: models.%s must be at least 1", key)
		}
	}
	switch {
	case len(s.Models) > 0 && s.DirtyThreshold == 0:
		return fmt.Errorf("nudge: [nudge.models] needs dirty_threshold, for models it does not list")
	case has("test_files") && !has("test_agent"):
		return fmt.Errorf("nudge: test_files needs test_agent")
	case has("test_agent") && !has("test_files"):
		return fmt.Errorf("nudge: test_agent needs test_files")
	}
	return nil
}

// nudgeTable is a [nudge] table as written; every key is optional.
type nudgeTable struct {
	DirtyThreshold   *int           `toml:"dirty_threshold"`
	ConfidenceStreak *int           `toml:"confidence_streak"`
	TestFiles        *int           `toml:"test_files"`
	TestAgent        *string        `toml:"test_agent"`
	Models           map[string]int `toml:"models"`
}

// apply copies the keys given onto s, including into its Models map, and
// returns their names; model keys are "models.<key>".
func (o nudgeTable) apply(s *NudgeSettings) []string {
	var changed []string
	setInt := func(key string, dst *int, src *int) {
		if src != nil {
			*dst = *src
			changed = append(changed, key)
		}
	}
	setInt("dirty_threshold", &s.DirtyThreshold, o.DirtyThreshold)
	setInt("confidence_streak", &s.ConfidenceStreak, o.ConfidenceStreak)
	setInt("test_files", &s.TestFiles, o.TestFiles)
	if o.TestAgent != nil {
		s.TestAgent = *o.TestAgent
		changed = append(changed, "test_agent")
	}
	for _, key := range slices.Sorted(maps.Keys(o.Models)) {
		if s.Models == nil {
			s.Models = map[string]int{}
		}
		s.Models[key] = o.Models[key]
		changed = append(changed, "models."+key)
	}
	return changed
}

var bareKeyRe = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)

// emitNudge writes the settings that are set as [nudge] and [nudge.models]
// tables, model keys sorted, or nothing when none are.
func emitNudge(w io.Writer, s NudgeSettings) error {
	var b strings.Builder
	line := func(key, value string) { b.WriteString(key + " = " + value + "\n") }
	number := func(key string, v int) {
		if v != 0 {
			line(key, strconv.Itoa(v))
		}
	}
	number("dirty_threshold", s.DirtyThreshold)
	number("confidence_streak", s.ConfidenceStreak)
	number("test_files", s.TestFiles)
	if s.TestAgent != "" {
		line("test_agent", basicString(s.TestAgent))
	}
	if b.Len() == 0 {
		return nil
	}
	if len(s.Models) > 0 {
		b.WriteString("\n[nudge.models]\n")
	}
	for _, key := range slices.Sorted(maps.Keys(s.Models)) {
		label := key
		if !bareKeyRe.MatchString(key) {
			label = basicString(key)
		}
		number(label, s.Models[key])
	}
	_, err := io.WriteString(w, "[nudge]\n"+b.String()+"\n")
	return err
}

// nudgeDiff lists the settings that differ between a and b, models last. A
// setting one of them lacks shows as "unset".
func nudgeDiff(a, b NudgeSettings) []keyDiff {
	var out []keyDiff
	add := func(key, x, y string) {
		if x != y {
			out = append(out, keyDiff{key, cmp.Or(x, "unset"), cmp.Or(y, "unset")})
		}
	}
	number := func(v int) string {
		if v == 0 {
			return ""
		}
		return strconv.Itoa(v)
	}
	add("dirty_threshold", number(a.DirtyThreshold), number(b.DirtyThreshold))
	add("confidence_streak", number(a.ConfidenceStreak), number(b.ConfidenceStreak))
	add("test_files", number(a.TestFiles), number(b.TestFiles))
	add("test_agent", a.TestAgent, b.TestAgent)
	keys := slices.AppendSeq(slices.Collect(maps.Keys(a.Models)), maps.Keys(b.Models))
	slices.Sort(keys)
	for _, key := range slices.Compact(keys) {
		add("models."+key, number(a.Models[key]), number(b.Models[key]))
	}
	return out
}
