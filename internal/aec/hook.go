package aec

import (
	"encoding/json"
	"fmt"
	"io"
	"path/filepath"
)

// payload is the part of Claude Code's PreToolUse JSON the hooks use.
type payload struct {
	ToolInput struct {
		FilePath  string  `json:"file_path"`
		Content   *string `json:"content"`
		NewString *string `json:"new_string"`
		OldString string  `json:"old_string"`
		Command   string  `json:"command"`
	} `json:"tool_input"`
}

func (p payload) content() string {
	if p.ToolInput.Content != nil {
		return *p.ToolInput.Content
	}
	if p.ToolInput.NewString != nil {
		return *p.ToolInput.NewString
	}
	return ""
}

type hookKind int

const (
	hookEdit hookKind = iota
	hookBash
	hookToolFails
	hookPrompt
	hookNudge
)

// hookCommand wraps a hook as a command. The hooks take no arguments.
func hookCommand(kind hookKind) command {
	return func(args []string, stdin io.Reader, stdout, stderr io.Writer) error {
		if len(args) != 0 {
			return usageErr("hook commands take no arguments")
		}
		switch kind {
		case hookToolFails:
			logToolFailure(stdin)
			return nil
		case hookPrompt:
			runPrompt(stdin, stdout)
			return nil
		case hookNudge:
			runNudge(stdin, stdout)
			return nil
		}
		return runHook(kind, stdin, stderr)
	}
}

// runHook decodes the payload, checks it against the user's rules and
// prints any violations. Unreadable input allows the call, as the PHP hooks
// did, and so does a missing or broken rules.toml; the prompt hook is the
// one that reports a broken file. A blocked call returns errBlocked after
// the Blocked lines are printed.
func runHook(kind hookKind, stdin io.Reader, stderr io.Writer) error {
	var p payload
	if err := json.NewDecoder(stdin).Decode(&p); err != nil {
		return nil
	}
	cfg, err := loadHookConfig()
	if cfg == nil || err != nil {
		return nil
	}

	var msgs []string
	switch kind {
	case hookEdit:
		msgs = CheckContent(cfg.Rules, FileType(p.ToolInput.FilePath), p.content(), p.ToolInput.OldString)
	case hookBash:
		msgs = CheckCommand(cfg.Rules, p.ToolInput.Command)
		if cfg.Log.ToolUse {
			LogDecision(filepath.Join(cfg.dir, "tool-use.log"), len(msgs) > 0, p.ToolInput.Command)
		}
	}

	if len(msgs) == 0 {
		return nil
	}
	for _, m := range msgs {
		fmt.Fprintf(stderr, "\u274c Blocked: %s\n", m)
	}
	return errBlocked
}
