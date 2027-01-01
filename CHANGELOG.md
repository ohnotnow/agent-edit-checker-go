# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

## [0.6.0] - 2027-01-01

**If you already use `aec`, run `aec rules migrate` straight after updating. Until you do, your rules do not run.** Your `rules.toml` used to hold only your changes to a set of built-in rules. Now it holds all of them, and `migrate` converts it so you keep the behaviour you had.

### Added
- `aec rules migrate` converts an older `rules.toml`, backing it up first.
- `aec install` writes `rules.toml.example`, a commented file of example rules to copy from.
- A `[log]` table in `rules.toml` turns each of the three logs on.
- When `rules.toml` has a mistake in it, Claude Code shows you what is wrong each time you submit a prompt.
- `aec self-update` reminds you that the example rules may have changed.

### Changed
- Only the rules in `rules.toml` run. The rules that come with `aec` are now examples, and with no `rules.toml` it does nothing.
- Nudges and logs are off unless `rules.toml` turns them on.
- A mistake in `rules.toml` stops all the rules, where before `aec` fell back to the built-in ones.
- `aec install` no longer creates `rules.toml`.
- `aec rules list` and `aec tui` show only what is in your file, and `aec rules diff` compares it with the examples.

### Removed
- The `p` (publish) key in `aec tui`, since every rule it lists is already in your file.

### Fixed
- `aec tui` keeps the link when `rules.toml` is a symlink, where before it replaced it with a plain file.
- `aec tui` keeps names in `disabled` that match no rule in the file, such as one you have commented out.

## [0.5.1] - 2026-12-25

## [0.5.0] - 2026-11-16

## [0.4.3] - 2026-10-10

## [0.4.2] - 2026-10-09

## [0.4.1] - 2026-10-09

## [0.4.0] - 2026-10-09

## [0.3.0] - 2026-10-09

## [0.2.0] - 2026-10-09

## [0.1.1] - 2026-09-18

## [0.1.0] - 2026-09-18

[Unreleased]: https://github.com/ohnotnow/agent-edit-checker-go/compare/v0.6.0...HEAD
[0.6.0]: https://github.com/ohnotnow/agent-edit-checker-go/compare/v0.5.1...v0.6.0
[0.5.1]: https://github.com/ohnotnow/agent-edit-checker-go/compare/v0.5.0...v0.5.1
[0.5.0]: https://github.com/ohnotnow/agent-edit-checker-go/compare/v0.4.3...v0.5.0
[0.4.3]: https://github.com/ohnotnow/agent-edit-checker-go/compare/v0.4.2...v0.4.3
[0.4.2]: https://github.com/ohnotnow/agent-edit-checker-go/compare/v0.4.1...v0.4.2
[0.4.1]: https://github.com/ohnotnow/agent-edit-checker-go/compare/v0.4.0...v0.4.1
[0.4.0]: https://github.com/ohnotnow/agent-edit-checker-go/compare/v0.3.0...v0.4.0
[0.3.0]: https://github.com/ohnotnow/agent-edit-checker-go/compare/v0.2.0...v0.3.0
[0.2.0]: https://github.com/ohnotnow/agent-edit-checker-go/compare/v0.1.1...v0.2.0
[0.1.1]: https://github.com/ohnotnow/agent-edit-checker-go/compare/v0.1.0...v0.1.1
[0.1.0]: https://github.com/ohnotnow/agent-edit-checker-go/releases/tag/v0.1.0
