package aec

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"github.com/BurntSushi/toml"
)

// configDir returns the directory aec keeps its files in. Tests replace it.
var configDir = defaultConfigDir

// defaultConfigDir is $XDG_CONFIG_HOME or ~/.config, except on Windows.
func defaultConfigDir() (string, error) {
	if runtime.GOOS == "windows" {
		return os.UserConfigDir()
	}
	if dir := os.Getenv("XDG_CONFIG_HOME"); dir != "" {
		return dir, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".config"), nil
}

// RulesPath is where the user's rules.toml lives.
func RulesPath() (string, error) {
	dir, err := configDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "aec", "rules.toml"), nil
}

// Config is everything rules.toml says. Nothing else runs: the example
// rules in the binary are never applied. A nil *Config means there is no
// file, and then aec does nothing at all.
type Config struct {
	Rules     []Rule        // file order; Enabled is false when Disabled names the rule
	Signals   []Signal      // the signals [nudge] gives settings for; Enabled as for Rules
	Nudge     NudgeSettings // only the keys given; the rest are zero
	Log       LogSettings
	Disabled  []string
	Undecoded []string // keys in the file that nothing reads, for the CLI to warn about

	dir string // the directory holding rules.toml, where logs and state go
}

// LogSettings is the [log] table. Every log is off unless it is turned on.
type LogSettings struct {
	ToolUse   bool `toml:"tool_use"`
	ToolFails bool `toml:"tool_fails"`
	Nudges    bool `toml:"nudges"`
}

type configFile struct {
	Disabled []string     `toml:"disabled"`
	Rules    []Rule       `toml:"rules"`
	Nudge    nudgeTable   `toml:"nudge"`
	Log      *LogSettings `toml:"log"`
}

// LoadConfig reads the rules.toml at path. A missing file is nil, nil. Any
// fault in the file is an error naming the file, and then no rules run.
func LoadConfig(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	cfg, err := parseConfig(data)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	cfg.dir = filepath.Dir(path)
	return cfg, nil
}

func parseConfig(data []byte) (*Config, error) {
	var f configFile
	md, err := toml.Decode(string(data), &f)
	if err != nil {
		return nil, err
	}
	if f.Log == nil {
		if err := checkOldFormat(string(data), f.Rules); err != nil {
			return nil, err
		}
	}
	if err := prepareRules(f.Rules); err != nil {
		return nil, err
	}
	cfg := &Config{Rules: f.Rules, Disabled: f.Disabled}
	if f.Log != nil {
		cfg.Log = *f.Log
	}
	for i := range cfg.Rules {
		cfg.Rules[i].Enabled = !slices.Contains(f.Disabled, cfg.Rules[i].Name)
	}
	given := f.Nudge.apply(&cfg.Nudge)
	if err := cfg.Nudge.validate(given); err != nil {
		return nil, err
	}
	cfg.Signals = configuredSignals(cfg.Nudge, f.Disabled)
	for _, k := range md.Undecoded() {
		cfg.Undecoded = append(cfg.Undecoded, k.String())
	}
	return cfg, nil
}

// oldFormatLine opened every rules.toml that aec used to write itself, when
// the file held only changes to rules built into the binary.
const oldFormatLine = "# aec overlay. The rules live in the aec binary; this file only lists"

// checkOldFormat returns an error for a file written in that older format,
// which would now run only a few of the rules its owner expects. The
// caller has already ruled out files with a [log] table, which the older
// format never had.
func checkOldFormat(src string, rules []Rule) error {
	for line := range strings.SplitSeq(src, "\n") {
		if strings.TrimSpace(line) == oldFormatLine {
			return errors.New("written for an older aec, which ran its built-in rules as well; run aec rules migrate to convert it")
		}
	}
	for _, r := range rules {
		missing := "pattern"
		if r.Pattern != "" {
			missing = "message"
		}
		if r.Pattern == "" || r.Message == "" {
			return fmt.Errorf("rule %q has no %s. Every rule must be complete. If this file was written for an older aec, where a rule could give only the keys it changed, run aec rules migrate to convert it", r.Name, missing)
		}
	}
	return nil
}

// loadHookConfig is LoadConfig for the hooks: nil with no error means the
// hook has nothing to do.
func loadHookConfig() (*Config, error) {
	path, err := RulesPath()
	if err != nil {
		return nil, err
	}
	return LoadConfig(path)
}

// signalOn reports whether the named nudge signal is configured and not
// disabled.
func (c *Config) signalOn(name string) bool {
	return slices.ContainsFunc(c.Signals, func(s Signal) bool { return s.Name == name && s.Enabled })
}

func (c *Config) anySignalOn() bool {
	return slices.ContainsFunc(c.Signals, func(s Signal) bool { return s.Enabled })
}
