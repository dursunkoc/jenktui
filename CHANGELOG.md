# Changelog

All notable changes to jenktui. The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/); versions follow [Semantic Versioning](https://semver.org), and from 1.0.0 the promise in [docs/STABILITY.md](docs/STABILITY.md) applies. Release notes with upgrade steps are on the [releases page](https://github.com/dursunkoc/jenktui/releases).

## [Unreleased]

## [1.0.1] - 2026-12-11

### Changed
- The upgrade hint for a Homebrew install is now `brew update && brew upgrade jenktui`: `brew upgrade` alone reads Homebrew's local copy of the tap, which is refreshed only about once a day, so it could miss a new release.

## [1.0.0] - 2026-12-11

The first stable release. It adds no new file formats: files written by 0.6.1 load unchanged.

### Added
- **Stability promise** ([docs/STABILITY.md](docs/STABILITY.md), [ADR 0002](docs/adr/0002-stability-promise-for-1-0.md)): the documented `config.toml` keys, the `collections.toml` and `presets.toml` formats, `token_command`, the command line with its exit codes and the documented key bindings only grow in 1.x. Compatibility tests with v0.6.1 fixtures guard it.
- **Stage Graph**: the Run Monitor draws a build's stages as a vertical graph with parallel branches (read from the Pipeline Graph View or Blue Ocean plugin; without either, a flat list of stages). `→` expands a job's graph in the list, `←` collapses it. Not yet checked against a real Jenkins (see the release notes).
- Aligned, titled columns in every table-like view: the job list, the Collections tree, the Presets screen, the Overview, the Run Monitor rows, details and the trigger's preset lists.

### Changed
- Details view: stages nested in a stage are shown, and a graph taller than the screen is compacted with `↑ N more` / `↓ N more` hints.
- CI runs the whole test suite on Windows as well as Linux and macOS.

### Known limitations
Listed in the README under "Known limitations"; the Stage Graph on a real Jenkins and parallel branches without a graph plugin are the open points.

## [0.6.1] - 2026-12-11

### Fixed
- The Run Monitor's counters are 64-bit on every platform, so 32-bit builds keep each monitor's replies apart.
- `q` quits from the test report, as it does elsewhere outside text fields.

### Added
- ADR 0001 records the choice of Go with Bubble Tea.

## [0.6.0] - 2026-12-09

### Added
- `token_command` in `config.toml`: log in with a token read from a command you configure (a string or an array), on macOS, Linux and Windows. The token stays in memory only.
- A daily check for a newer release (`update_check = false` turns it off); the footer names the new version and the menu shows the upgrade command.
- CI runs tests on macOS and Windows as well.

## [0.5.0] - 2026-12-01

### Added
- Preset usability: a preview of a preset, the cursor on the last-used one, number keys, rename, presets in the `Ctrl+P` jump (`<job> ▸ <preset>`), and starting a trigger from a preset covering several jobs.
- The Presets screen: a tree of preset names with their jobs, with trigger, edit, rename and delete.

## [0.4.1] - 2026-12-01

### Added
- The running version is shown on the footer rule.

## [0.4.0] - 2026-11-27

### Added
- Parameter Presets: save the values of a trigger form under a name per job and reuse them (`presets.toml`; passwords are never saved).

## [0.3.0] - 2026-11-27

### Added
- Collections as a nested tree of folders (expand in place, move and copy jobs and folders); flat files keep working.
- "Remember me" on the login screen saves the username to `config.toml`.
- Terminal notifications (OSC 9/777/99) with a click-through to the failed stage log, an own icon for `notify-send`.

## [0.2.0] - 2026-11-13

### Added
- Open a job or build in the browser and copy its URL; why a build failed (the failed stage's log, causes and commits); test reports with failed cases and stack traces.
- Bell and desktop notifications when a watched build finishes (`notify`).
- Abort a running build or cancel a queued one (`X`), rerun a build with its parameters (`r`).
- Build context and history in the Run Monitor.
- `Ctrl+P` jump palette, the Overview screen, `jenktui <collection>` from the command line.
- Log tools: find, error navigation, wrap, save, copy a line, go to line.
- `NO_COLOR` support.

## [0.1.4] - 2026-11-12

### Added
- Stage navigation in the Run Monitor's details and the console log in a bordered modal with line numbers, find and go to line; `l` shows the log of a stage or step.

## [0.1.3] - 2026-11-12

### Changed
- Homebrew: a formula (`brew install dursunkoc/tap/jenktui`) replaces the cask, which did not work on Linux.

## [0.1.2] - 2026-11-12

### Changed
- UI improvements: job names relative to the parent job, Multibranch branches as `project › branch`, aligned list columns with titles, a help panel (`?`), "Password or API token" on login, a rule above the help bar.
- End-to-end tests of the whole app.

## [0.1.1] - 2026-11-10

### Added
- Homebrew cask and `install.sh` (macOS and Linux, no Go needed).

## [0.1.0] - 2026-11-10

First release: Job Catalog with Multibranch branches, filters and the Branch Filter, Collections, triggering with common and per-job parameters, the per-Collection Run Monitor with stages, `jenktui --version`, and goreleaser archives for macOS, Linux and Windows.

[Unreleased]: https://github.com/dursunkoc/jenktui/compare/v1.0.0...HEAD
[1.0.0]: https://github.com/dursunkoc/jenktui/compare/v0.6.1...v1.0.0
[0.6.1]: https://github.com/dursunkoc/jenktui/compare/v0.6.0...v0.6.1
[0.6.0]: https://github.com/dursunkoc/jenktui/compare/v0.5.0...v0.6.0
[0.5.0]: https://github.com/dursunkoc/jenktui/compare/v0.4.1...v0.5.0
[0.4.1]: https://github.com/dursunkoc/jenktui/compare/v0.4.0...v0.4.1
[0.4.0]: https://github.com/dursunkoc/jenktui/compare/v0.3.0...v0.4.0
[0.3.0]: https://github.com/dursunkoc/jenktui/compare/v0.2.0...v0.3.0
[0.2.0]: https://github.com/dursunkoc/jenktui/compare/v0.1.4...v0.2.0
[0.1.4]: https://github.com/dursunkoc/jenktui/compare/v0.1.3...v0.1.4
[0.1.3]: https://github.com/dursunkoc/jenktui/compare/v0.1.2...v0.1.3
[0.1.2]: https://github.com/dursunkoc/jenktui/compare/v0.1.1...v0.1.2
[0.1.1]: https://github.com/dursunkoc/jenktui/compare/v0.1.0...v0.1.1
[0.1.0]: https://github.com/dursunkoc/jenktui/releases/tag/v0.1.0
