package aec

import (
	"encoding/json"
	"io"
	"strings"
)

// CheckPrompt returns the messages of every enabled prompt rule whose
// pattern matches the prompt, in rule order.
func CheckPrompt(rules []Rule, prompt string) []string {
	var msgs []string
	for _, r := range rules {
		if r.Enabled && r.Prompt && matches(r.re, prompt) {
			msgs = append(msgs, r.Message)
		}
	}
	return msgs
}

// runPrompt prints the messages of the prompt rules that match the
// submitted prompt on stdout, a blank line between them, for Claude Code
// to add to the agent's context. It never blocks: unreadable input or no
// match prints nothing.
//
// When rules.toml is broken no hook runs any rules, so this one says so in
// a systemMessage, which Claude Code shows to the user. It is the hook that
// reports because it runs once per prompt, not on every tool call.
func runPrompt(stdin io.Reader, stdout io.Writer) {
	var p struct {
		Prompt string `json:"prompt"`
	}
	if err := json.NewDecoder(stdin).Decode(&p); err != nil {
		return
	}
	cfg, err := loadHookConfig()
	if err != nil {
		_ = json.NewEncoder(stdout).Encode(map[string]string{"systemMessage": "aec: no rules are running: " + err.Error()})
		return
	}
	if cfg == nil {
		return
	}
	if msgs := CheckPrompt(cfg.Rules, p.Prompt); len(msgs) > 0 {
		_, _ = io.WriteString(stdout, strings.Join(msgs, "\n\n")+"\n")
	}
}
