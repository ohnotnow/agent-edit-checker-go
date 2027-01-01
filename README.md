# agent-edit-checker-go

`aec` is a single Go binary that sits in Claude Code's hooks and keeps an agent on your conventions. It does five jobs:

- **Blocks edits** that break a rule, such as a `try/catch` in PHP, a Mockery mock, or an em dash in any file.
- **Blocks Bash commands** that break a rule, such as reading `.env`, installing a package without asking, or a commit message with an AI attribution line.
- **Adds context to your prompts**, such as a reminder to answer rather than act when your prompt contains a question mark.
- **Nudges the agent** mid-session to re-read files it has been editing from memory, to stop and verify after a long run of edits, and to get its tests reviewed.
- **Logs failed tool calls** so you can see where agents keep calling tools wrongly.

You choose the rules. `aec` runs only what is in your `rules.toml`, and until you write one it does nothing at all: nothing is blocked, added to a prompt or logged. It comes with a file of example rules to copy from. They are one developer's, mostly for Laravel and PHP, so take what suits you and leave the rest.

## What each part is for

### Blocking rules

Before Claude Code runs a Write or Edit, `aec` checks the new content against the rules for that file type. Before it runs a Bash command, `aec` checks the command. If a rule matches, the call is blocked and the agent is shown the rule's message, so it learns why and can try again properly. `aec rules list` shows every rule you are running and its message.

### Prompt rules

These match the prompt you submit and add their message to the agent's context. They never block. The examples are:

- `question-pause`: a `?` reminds the agent to answer and recommend, not start editing.
- `verify-claims`: typing `kk` tells it to check facts against a real source before answering.
- `grounded-recommendation`: "which approach" or "what do you recommend" tells it to read the code before giving an opinion.

### Nudges

Long-running agents lose track of the state they are working in, and they lose it quietly. The paper [World-Model Collapse as a Phase Transition](https://arxiv.org/abs/2606.31399) (Song and Cai) found that an agent's internal picture of the world holds up well as load increases, then collapses suddenly near a critical point. The world state goes wrong before the actions do, so the agent ends up acting confidently on a corrupted picture. Stronger models move that point further out, but it is still there.

The nudge hook watches for the conditions that lead there. When one is met, it adds a short message to the agent's context once, and stays quiet until it re-arms:

- `state-load`: too many files edited but not re-read since. It lists them and asks the agent to re-read them. The threshold depends on the model.
- `confidence-check`: a long run of edits with no Read in between. It asks the agent to name and verify the riskiest thing it has assumed, and to sweep what it has written for real hostnames, names and secrets.
- `test-quality`: in a Laravel project, once enough test files have been edited since the last review, it asks the agent to hand them to a reviewer subagent you name (the example uses `test-quality-checker`, from [agentic-stuff](https://github.com/ohnotnow/agentic-stuff)). It only fires if that agent is installed. Launching the agent resets the count.

If the project has an [`ait`](https://github.com/ohnotnow/agent-issue-tracker) issue database (`.ait/ait.db`), each nudge also lists the in-progress issues, so the agent can check it is still working towards the goal.

Agents that have been nudged mid-loop tend to say it helped. Because the nudge arrives unexpectedly, partway through a run, it gets attention where a standing instruction in CLAUDE.md would not.

### Tool failure log

With this log turned on, every failed tool call is added to `~/.config/aec/tool-fails.log`, except calls you interrupt with escape. Check it now and then for patterns: a flag that changed between versions of a tool, a command the agent always gets wrong the first time, a tool it misuses. Each pattern is a hint that belongs in CLAUDE.md or a skill, for example "in ripgrep 1.2.3 `--thing` became `--thang`".

## Install

Download the binary for your platform from the [latest release](https://github.com/ohnotnow/agent-edit-checker-go/releases/latest), make it executable and put it somewhere on your path. Or, with Go installed:

```bash
go install github.com/ohnotnow/agent-edit-checker-go/cmd/aec@latest
```

Then wire the hooks into Claude Code:

```bash
aec install
```

This shows what it plans to change and asks before writing anything. If you say yes, it backs up `~/.claude/settings.json` to a timestamped copy, writes the example rules to `~/.config/aec/rules.toml.example`, and adds five hooks:

| Event | Tools | Job |
|-------|-------|-----|
| `PreToolUse` | `Write\|Edit` | blocking file rules |
| `PreToolUse` | `Bash` | blocking command rules |
| `UserPromptSubmit` | all | prompt rules |
| `PostToolUse` | `Write\|Edit\|Read\|Agent` | nudges |
| `PostToolUseFailure` | all | tool failure log |

The hooks do nothing until you [add some rules](#choosing-your-rules). `aec install` never creates or changes `rules.toml`.

It never removes or edits other hooks either. If the old PHP hooks are still there it says so and leaves them alone, since you may have customised them.

Flags: `--dry-run` shows the plan and changes nothing, `--yes` skips the prompt, `--scope project` or `--scope local` writes to the current project's `.claude/settings.json` or `.claude/settings.local.json` instead of the user file, and `--settings <path>` names any other file. `rules.toml` is global whatever the scope.

Restart Claude Code, or start a new session, for the hooks to take effect.

### Updating from a version with built-in rules

Older versions ran a set of built-in rules, and `rules.toml` held only your changes to them. Now `rules.toml` is the whole rule set, so run this once, straight after updating:

```bash
aec rules migrate
```

It writes the built-in rules into your `rules.toml` along with your changes, so you keep the behaviour you had. It backs up the old file first and asks before writing (`--yes` skips the question). Your own comments are not carried over, but they are in the backup.

Until you run it, no rules run. `aec` recognises most older files and tells you so each time you submit a prompt. It cannot recognise a short one written by hand, such as a file with only a `disabled` line, so run the command whether you see the message or not.

If you never had a `rules.toml`, there is nothing to convert. To get the old behaviour back, run `aec install` and copy the examples as below.

## Choosing your rules

Your rules live in `~/.config/aec/rules.toml` (or under `$XDG_CONFIG_HOME` if set). To start from the examples, copy them all and delete what you don't want:

```bash
cp ~/.config/aec/rules.toml.example ~/.config/aec/rules.toml
```

Or start with an empty `rules.toml` and paste in the rules you like. `aec rules show <name>` prints one example, and the example file explains every setting. The next tool call uses whatever is in the file, with no restart.

```toml
# Switch a rule or nudge off without deleting it.
disabled = ["no-dd"]

# A file rule: checks what the agent is about to write or edit.
[[rules]]
name = "no-dd"
files = ["php"]
pattern = '/\bdd\(/'
message = "Don't use dd(). Use Log::debug() and check the log."

# A command rule: checks the Bash command it is about to run.
[[rules]]
name = "no-svn"
command = '/\bsvn\s/'
pattern = '/\bsvn\s+(checkout|co|commit|ci|update|up)\b/'
message = "It's 2026 - take a good look at yourself."

# A prompt rule: adds its message to the agent's context. This one matches
# every prompt; text that should always apply usually belongs in CLAUDE.md.
[[rules]]
name = "british-english"
prompt = true
pattern = '/.*/s'
message = "Use British English spelling."
```

Every rule needs a `name`, a `pattern`, a `message` and one of the three targets below. One mistake in the file stops all the rules, and `aec` tells you what is wrong each time you submit a prompt until you fix it.

Patterns are PHP-style regexes with delimiters and flags (`i`, `m`, `s`), so anything from the PHP hooks pastes in unchanged. Use single quotes around them in TOML so backslashes are taken literally.

Each rule targets one of three things:

- `files`: Write and Edit content for those file types (`php`, `.blade.php`, `migration.php`, or `*` for every file). `max_matches` blocks only when the new content adds more than that many matches, which is how `one-test-at-a-time` allows editing a file that already has tests in it.
- `command`: Bash commands matching that regex. `type = "forbid"` (the default) blocks when `pattern` matches; `type = "require"` blocks when it does not.
- `prompt = true`: the prompt you submit. A match adds the message to the agent's context. It never blocks and cannot be combined with `files` or `command`.

For prompt context that needs a script, such as a nudge on one prompt in ten, add your own `UserPromptSubmit` hook alongside `aec`.

### Switching things off

`aec tui` lists every rule and nudge in your file, grouped under blocking rules, prompt rules and nudges. Press space to toggle one, v to see a rule in full, j/k to move and q to quit. The change is written straight away, so the next tool call sees it. It only ever edits the `disabled` line.

Under each nudge are its settings. If the `test-quality` reviewer agent cannot be found globally or in the current project, the TUI says so, since that nudge stays quiet without it.

### Nudges

Each nudge runs only when its settings are in the `[nudge]` table:

```toml
[nudge]
dirty_threshold = 5      # state-load
confidence_streak = 12   # confidence-check
test_files = 8           # test-quality, which needs both of these
test_agent = "test-quality-checker"

[nudge.models]           # optional: state-load threshold per model
haiku = 5
opus = 7
fable = 10
```

A model key matches any model id containing it, and the longest matching key wins, so `"opus-5-5" = 9` tunes one release without touching the rest. Models you don't list, and all subagents, use `dirty_threshold`.

### Logs

Each log is off unless you turn it on:

```toml
[log]
tool_use = true     # tool-use.log: every Bash command, allowed or denied
tool_fails = true   # tool-fails.log: failed tool calls
nudges = true       # state-nudge.log: each nudge that fired, and why
```

The logs are never rotated, and `tool-use.log` holds commands exactly as the agent ran them, including anything secret passed inline.

### Keeping up with the examples

Updating `aec` never changes what runs. After an update, `aec install` refreshes `rules.toml.example`, and `aec rules diff` shows how the examples differ from your rules. Copy over anything you like the look of.

The `rules` and `tui` commands also warn on stderr about keys `aec` does not know and `disabled` names that are not in the file. The hooks ignore both.

## Commands

```
aec rules list         what your rules.toml runs, as TOML
aec rules show <name>  one example rule as TOML, ready to paste into rules.toml
aec rules diff         how your rules.toml differs from the examples
aec rules migrate      convert a rules.toml written for an older aec
aec tui                toggle rules and nudge signals interactively
aec install            wire the hooks into Claude Code and write the example rules
aec version            print the version and check for a newer release
aec self-update        download and install the latest release
aec hook edit          the Write|Edit hook (Claude Code runs these, you do not)
aec hook bash          the Bash hook
aec hook prompt        the UserPromptSubmit hook
aec hook nudge         the PostToolUse hook
aec hook tool-fails    the PostToolUseFailure hook
```

`aec self-update` fetches the release for your platform, checks it against the published `SHA256SUMS`, shows the release notes and asks before swapping the binary. `--yes` skips the prompt and `--check` only reports, exiting 0 when current, 1 when an update exists and 2 when it could not look. Binaries installed by Homebrew or `go install` are pointed at those tools instead. Dev builds never self-update.

## Files

Everything lives in `~/.config/aec/`:

| File | Contents |
|------|----------|
| `rules.toml` | your rules; only you, `aec tui` and `aec rules migrate` change it |
| `rules.toml.example` | the example rules, overwritten by `aec install` |
| `tool-use.log` | every Bash command the agent ran, marked allowed or denied |
| `tool-fails.log` | `timestamp \| tool \| command, file path or tool input \| error` |
| `state-nudge.log` | each nudge that fired, and why |
| `state/` | per-session nudge state; files untouched for 48 hours are pruned |

Everything but the first two appears only when `rules.toml` turns on a log or a nudge.

## Hook contract

Claude Code sends the tool call as JSON on stdin.

- With no `rules.toml`, every hook exits 0 and prints and writes nothing.
- `hook edit` and `hook bash` exit 0 to allow the call. To block it they print one `❌ Blocked: <message>` line per rule that fired on stderr and exit 2. Invalid JSON allows the call.
- `hook prompt` prints the message of every matching prompt rule on stdout, separated by blank lines, and always exits 0.
- `hook nudge` prints JSON `additionalContext` when a signal fires and always exits 0.
- `hook tool-fails` prints nothing and always exits 0.

When `rules.toml` is broken, no rules run. `hook prompt` prints JSON with a `systemMessage` saying what is wrong, which Claude Code shows to you, and the other hooks allow the call and print nothing.

Other commands exit 0 on success, 64 for a usage error, 65 for a bad file, 66 when a name is not found and 1 for anything else, with one `aec: <message>` line on stderr.

## Coming from the PHP hooks

`aec` replaces the PHP scripts in [agent-edit-checker](https://github.com/ohnotnow/agent-edit-checker). There, the rules live inside the source, so switching one off for five minutes means editing the script and remembering to put it back, and pulling rule improvements conflicts with your local tweaks. Here your rules are in a file of your own that updates never touch. The regex syntax is the same, and `scripts/php-parity.sh <path-to-php-repo>` checks that both give the same decision on every test fixture.

## Building from source

```bash
git clone https://github.com/ohnotnow/agent-edit-checker-go.git
cd agent-edit-checker-go
go test ./...
go build -o aec ./cmd/aec
```

Releases are built by GitHub Actions on a `v*` tag, with the version stamped in at build time. The release notes are that version's section of `CHANGELOG.md`, and the release stops if there isn't one. See `TECHNICAL_OVERVIEW.md` for how the code fits together.

## License

MIT, see [LICENSE](LICENSE).
