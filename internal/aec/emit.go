package aec

import (
	"fmt"
	"io"
	"strings"
)

// emitRule writes r as one [[rules]] block followed by a blank line. Keys
// appear in this order and only when set: name, files, command, prompt,
// type, pattern, max_matches, message. Patterns are literal strings so they
// paste back into rules.toml unchanged.
func emitRule(w io.Writer, r Rule) error {
	var b strings.Builder
	b.WriteString("[[rules]]\n")
	fmt.Fprintf(&b, "name = %s\n", basicString(r.Name))
	if len(r.Files) > 0 {
		fmt.Fprintf(&b, "files = %s\n", stringList(r.Files))
	}
	if r.Command != "" {
		fmt.Fprintf(&b, "command = %s\n", literalString(r.Command))
	}
	if r.Prompt {
		b.WriteString("prompt = true\n")
	}
	if r.Type != "" {
		fmt.Fprintf(&b, "type = %s\n", basicString(r.Type))
	}
	fmt.Fprintf(&b, "pattern = %s\n", literalString(r.Pattern))
	if r.MaxMatches != nil {
		fmt.Fprintf(&b, "max_matches = %d\n", *r.MaxMatches)
	}
	fmt.Fprintf(&b, "message = %s\n\n", messageString(r.Message))
	_, err := io.WriteString(w, b.String())
	return err
}

// emitLog writes the [log] table.
func emitLog(w io.Writer, l LogSettings) error {
	_, err := fmt.Fprintf(w, "[log]\ntool_use = %t\ntool_fails = %t\nnudges = %t\n", l.ToolUse, l.ToolFails, l.Nudges)
	return err
}

// stringList writes values as a one-line TOML array of basic strings.
func stringList(values []string) string {
	quoted := make([]string, len(values))
	for i, v := range values {
		quoted[i] = basicString(v)
	}
	return "[" + strings.Join(quoted, ", ") + "]"
}

// literalString quotes s as a TOML literal string, so backslashes read as
// written: single-quote delimiters when s has no single quote, triple-quote
// delimiters otherwise. The few values a literal string cannot hold come
// out as a basic string.
func literalString(s string) string {
	switch {
	case hasControl(s), strings.Contains(s, "'''"), strings.HasSuffix(s, "'"):
		return basicString(s)
	case strings.Contains(s, "'"):
		return "'''" + s + "'''"
	}
	return "'" + s + "'"
}

// basicString quotes s as a TOML basic string, escaping backslash, double
// quote and control characters.
func basicString(s string) string {
	var b strings.Builder
	b.WriteByte('"')
	for _, c := range s {
		switch {
		case c == '\\' || c == '"':
			b.WriteByte('\\')
			b.WriteRune(c)
		case c == '\n':
			b.WriteString(`\n`)
		case c == '\t':
			b.WriteString(`\t`)
		case isControl(c):
			fmt.Fprintf(&b, `\u%04X`, c)
		default:
			b.WriteRune(c)
		}
	}
	b.WriteByte('"')
	return b.String()
}

// messageString quotes a message. Messages with line breaks use the
// multi-line literal form, opening on a line of its own; messages with a
// double quote use the literal form so they read as written; the rest, and
// any those forms cannot hold, are basic strings.
func messageString(s string) string {
	switch {
	case strings.Contains(s, "\n"):
		if !strings.Contains(s, "'''") && !strings.HasSuffix(s, "'") && !hasControl(strings.ReplaceAll(s, "\n", "")) {
			return "'''\n" + s + "'''"
		}
	case strings.Contains(s, `"`):
		return literalString(s)
	}
	return basicString(s)
}

func isControl(c rune) bool { return c < 0x20 || c == 0x7f }

func hasControl(s string) bool { return strings.ContainsFunc(s, isControl) }
