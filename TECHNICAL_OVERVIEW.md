# Technical Overview

Last updated: 2027-01-01

## What This Is

`aec` is a single Go binary that Claude Code runs as hooks: it blocks Write/Edit content and Bash commands that break regex rules, adds context to prompts, logs failed tool calls, and nudges the agent to re-read files and review its work. It replaces the PHP hook scripts in `ohnotnow/agent-edit-checker`.

## Stack

- Go 1.27 (module `github.com/ohnotnow/agent-edit-checker-go`)
- `github.com/dlclark/regexp2` - PHP/PCRE-compatible regexes (lookaheads etc.), 1s match timeout
- `github.com/BurntSushi/toml` - `rules.toml` and the embedded examples
- `github.com/charmbracelet/bubbletea` + `lipgloss` - the `aec tui` toggler

## Directory Structure

```
cmd/aec/main.go          one line: os.Exit(aec.Run(...))
internal/aec/            everything else, one flat package
  rules.toml             the example rules, embedded with go:embed and written out as rules.toml.example
  testdata/fixtures/     JSON hook payloads per rule: edit/, bash/, prompt/
scripts/release-notes.sh prints a version's CHANGELOG.md section, used as the GitHub release notes
scripts/php-parity.sh    runs every fixture through Go and the old PHP hooks, reports disagreements
.github/workflows/release.yml   on a v* tag: test job (changelog section, vet, test, govulncheck) gates a 6-target cross-compile on latest stable Go
```

## Core Concepts

```
~/.config/aec/rules.toml  ── LoadConfig() ──> *Config{Rules, Signals, Nudge, Log, Disabled}
                             (config.go)      every hook and command uses this, and nothing else runs
  disabled = [...]           - names switch off rules AND nudge signals
  [[rules]]                  - complete rules only
  [nudge] / [nudge.models]   - a signal is on only if its settings are here
  [log]                      - each log is off unless true here

internal/aec/rules.toml   ── loadExamples() ──> *Config
  (embedded)                 (rules.go)       only for rules show, rules diff, rules migrate and install
```

- No `rules.toml`: `LoadConfig` returns `nil, nil`, and every hook returns without printing or creating anything.
- Any fault in the file (TOML syntax, incomplete rule, bad regex, bad nudge setting) is an error, and then no rules run.
- A file in the older overlay format is also an error, pointing at `aec rules migrate`. `checkOldFormat` recognises it by the first line aec used to write, or a rule with no `pattern` or `message`. A file with a `[log]` table is never treated as old, because the older format had none.

A **Rule** (`rules.go`) has exactly one kind of target:

| Kind | Key | Hook | Effect |
|------|-----|------|--------|
| file | `files = ["php", ".blade.php", "migration.php", "*"]` | `hook edit` | block (exit 2) |
| command | `command = '/regex/'` gates; `type = forbid\|require` | `hook bash` | block (exit 2) |
| prompt | `prompt = true` | `hook prompt` | print message to stdout (context), never blocks |

Patterns are PHP-style delimited strings (`/body/flags`, `#body#flags`, flags `i m s` only), compiled by `CompilePattern` in `pattern.go`. `max_matches` (file rules only) compares match counts in new vs old content, which is how `one-test-at-a-time` allows editing a file that already holds many tests.

A **Signal** (`signals.go`) is a nudge-hook trigger: `state-load`, `confidence-check`, `test-quality`. Signal names share the rule namespace, so rule names may not collide with them.

## The Five Hooks

Wired by `aec install` (`cmd_install.go`, `installHooks`):

| Event | Matcher | Command | Source | Output |
|-------|---------|---------|--------|--------|
| PreToolUse | `Write\|Edit` | `aec hook edit` | `hook.go`, `check.go` | stderr `❌ Blocked: msg`, exit 2 |
| PreToolUse | `Bash` | `aec hook bash` | `hook.go`, `command.go` | as above; decisions go to `tool-use.log` if that log is on |
| PostToolUseFailure | (all) | `aec hook tool-fails` | `toolfails.go` | appends to `tool-fails.log` if that log is on, always exit 0 |
| UserPromptSubmit | (all) | `aec hook prompt` | `prompt.go` | matching messages on stdout, or a JSON `systemMessage` when `rules.toml` is broken |
| PostToolUse | `Write\|Edit\|Read\|Agent` | `aec hook nudge` | `nudge_hook.go`, `nudge.go`, `nudge_extras.go` | JSON `additionalContext` when a signal fires |

Fail-open everywhere: invalid JSON or a broken `rules.toml` allows the call, and the nudge hook swallows any error or panic. Only `hook prompt` reports a broken file, once per prompt: Claude Code shows a `systemMessage` to the user, but hides stderr from a hook that exits 0.

## Nudge Hook Internals

With no signal on, `runNudge` returns without writing anything. Otherwise it keeps state per session (plus `--<agent_id>` for subagents) in `~/.config/aec/state/<key>.json`, `flock`ed (`lock_unix.go`; no-op on Windows). `nudgeState` JSON field names match the PHP hook's.

- **Write/Edit** marks the path dirty and extends the edit streak. **Read** clears that path and resets the streak. Paths under `/tmp/`, `/private/`, `/var/folders/` are ignored.
- **state-load** fires when the dirty count reaches the threshold. Threshold is per model: `detectModel` scans the transcript backwards (up to 4 MiB) for the last `"model":"claude-..."`, then `ThresholdFor` picks the longest `[nudge.models]` key contained in the id. Subagents always use `dirty_threshold`.
- **confidence-check** fires at `confidence_streak` consecutive edits with no Read.
- **test-quality** counts distinct `*.php` files under `<laravel-root>/tests/` (root found by walking up to `artisan`). Fires every `test_files` new files, but only if `test_agent` exists in `~/.claude/agents/` or the project's `.claude/agents/`. An `Agent` call with that `subagent_type` resets the count.
- A signal with no settings has a threshold of 0, which `evaluate` and `ratchetTests` treat as never firing.
- Each signal fires once then stays quiet until its count drops below threshold (hysteresis in `evaluate`).
- When anything fires, `aitClause` runs `ait --db <root>/.ait/ait.db list --status in_progress` (3s timeout) and appends the in-progress issues. `lookPath` handles `~/` entries in PATH.
- Firing also prunes state files older than 48h. Firings are logged to `state-nudge.log` if that log is on.

## Files Written at Runtime

All under `~/.config/aec/` (or `$XDG_CONFIG_HOME/aec/`):

| File | Written by | Rotation |
|------|-----------|----------|
| `rules.toml` | the user; `tui` rewrites its `disabled` line, `rules migrate` converts it. Never created by aec | n/a |
| `rules.toml.example` | `install`, overwritten every time | n/a |
| `rules.toml.backup-<timestamp>` | `rules migrate` | none |
| `tool-use.log` | `hook bash`, with `[log] tool_use` | none |
| `tool-fails.log` | `hook tool-fails`, with `[log] tool_fails` | none |
| `state-nudge.log` | `hook nudge`, with `[log] nudges` | none |
| `state/*.json` | `hook nudge` | pruned after 48h |

Log line format (`appendLog`): `RFC3339 | field | field`, CR/LF escaped.

## CLI Commands

Dispatch table in `app.go` (`commands`, with `hook` and `rules` as two-word groups).

| Command | File |
|---------|------|
| `rules list` / `show <name>` / `diff` | `cmd_rules.go`, TOML output via `emit.go`. `show` prints an example; `diff` compares with the embedded examples, not the `.example` file |
| `rules migrate` | `cmd_migrate.go`; converts an overlay with `LoadOverlay` and `Merge` (`overlay.go`, used by nothing else), backs up first, checks the result loads as the same rules and restores the original if not |
| `tui` | `tui.go`; rows grouped blocking / prompt / nudges (`newTuiModel`, headings added in `lines`), each nudge row followed by a read-only threshold line (`detail`), which also warns when `testAgentInstalled` fails for the cwd. Space rewrites only the `disabled` line via `disabled.go` (`setDisabled`, verifies read-back), keeping names that match nothing in the file. `v` shows the cursor's rule as `emitRule` TOML (`ruleView`) |
| `install` | `cmd_install.go`; backs up settings, writes `rules.toml.example`, never touches `rules.toml`, never touches non-aec hooks, reports leftover PHP hooks |
| `version`, `self-update` | `version.go`, `cmd_self_update.go`; GitHub releases, SHA256SUMS check, atomic swap, defers to Homebrew/`go install` |

Exit codes (`exit.go`): 0 ok, 1 internal, 2 blocked (hooks), 64 usage, 65 validation, 66 not found.

## Testing

- Standard `go test ./...`; tests live beside each file in `internal/aec`.
- `parity_test.go` drives every JSON fixture in `testdata/fixtures/` through the real hook path. Fixture fields: `rule`, `why`, `payload`, `expect` (`allow`/`deny` or `inject`/`quiet`), `messages_contain`, `skip_php`.
- Test seams are package vars swapped in tests: `now`, `userHomeDir`, `detectModel`, `runCommand`, `nudgeIgnoredPrefixes`, `workDir`; `useTempConfig(t)` points the config dir at an empty temp dir, and `useExamples(t)` also copies the examples to its `rules.toml`.
- `scripts/php-parity.sh <php-repo>` compares decisions against the PHP originals (needs PHP).

## Adding an Example Rule

1. Add a `[[rules]]` block to `internal/aec/rules.toml` (kebab-case name, not a signal name).
2. Add `<name>-allow.json` and `<name>-deny.json` fixtures (or `-inject`/`-quiet` for prompt rules).
3. `go test ./...` - `loadExamples` validation and the fixture suite both run.

## Local Development

```bash
go test ./...
go build -o aec ./cmd/aec
echo '{"tool_input":{"command":"npm install foo"}}' | ./aec hook bash; echo $?
```
