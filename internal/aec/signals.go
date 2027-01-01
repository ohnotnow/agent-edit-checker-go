package aec

import "slices"

// Signal is one of the nudge hook's signals. Its name shares the rule
// namespace so the disabled list and the TUI switch it off like a rule.
type Signal struct {
	Name    string
	Summary string
	Enabled bool
}

var allSignals = []Signal{
	{Name: "state-load", Summary: "Re-read files edited but not re-read once enough pile up"},
	{Name: "confidence-check", Summary: "Verify something after a long run of edits with no Read"},
	{Name: "test-quality", Summary: "Suggest a fresh-eyes test review after enough test files (Laravel)"},
}

func isSignalName(name string) bool {
	return slices.ContainsFunc(allSignals, func(s Signal) bool { return s.Name == name })
}

// configuredSignals returns the signals that n holds settings for, enabled
// unless disabled names them. A signal without settings is off.
func configuredSignals(n NudgeSettings, disabled []string) []Signal {
	return slices.DeleteFunc(mergeSignals(disabled), func(s Signal) bool {
		switch s.Name {
		case "state-load":
			return n.DirtyThreshold == 0
		case "confidence-check":
			return n.ConfidenceStreak == 0
		case "test-quality":
			return n.TestFiles == 0
		}
		return true
	})
}

// mergeSignals returns every signal, enabled unless disabled names it.
func mergeSignals(disabled []string) []Signal {
	out := slices.Clone(allSignals)
	for i := range out {
		out[i].Enabled = !slices.Contains(disabled, out[i].Name)
	}
	return out
}
