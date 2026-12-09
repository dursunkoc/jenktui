# ADR 0001: Go with Bubble Tea, not Python with Textual

Status: accepted. The owner made the choice before the first commit (2026-11-10); this record was written on 2026-12-10 with the owner's reasons.

## Context

jenktui is a terminal UI that developers keep open all day, often in a tmux pane, to browse Jenkins jobs, trigger them and watch builds. Many of its users are on corporate laptops. Two stacks were considered:

- **Go with Bubble Tea** (and the rest of the Charm libraries: Bubbles, Lip Gloss).
- **Python with Textual.**

Rewriting a TUI later in another stack would mean redoing every screen, so the choice is costly to reverse.

## Decision

Go with Bubble Tea. The owner's reasons:

1. **A single binary.** Each platform gets one static executable. Users install it with Homebrew, `install.sh` or a zip, with no Python, virtual environment or `pip` to manage.
2. **Startup and footprint.** It starts at once and uses little memory, which matters for a tool left running all day.
3. **Familiarity and ecosystem.** The owner knows Go well and preferred the Charm ecosystem.
4. **Corporate machines.** There is no interpreter to install, no admin rights to ask for and no package index to reach through a proxy. The same concern later ruled out a notifier app bundle (see HANDOFF, "No app bundle for notifications").

## What was given up

- **Textual's widgets and layout.** Textual has a large set of ready widgets (data tables, trees, inputs, tabs) and CSS-like layout. With Bubble Tea, jenktui builds its own: the filterable list (`internal/ui/widgets`), the Collections and Presets trees, the Router with its help bar and footer, and every layout is placed by hand with Lip Gloss.
- **Speed of prototyping.** A screen takes more code in Go than in Python with Textual, and there is no equivalent of Textual's dev console and live CSS editing.
- **Textual's extras**, such as mouse support out of the box and the option to serve the same app in a browser.

## Consequences

- **Releases** are cross-compiled by goreleaser into six archives (macOS, Linux and Windows on amd64 and arm64) from one tag, and the Homebrew formula installs a prebuilt binary (see HANDOFF, "Releasing").
- **The Elm architecture shapes the code.** All async work is a `tea.Cmd`; there are no goroutines of our own. Screens drop stale replies with generation counters, and the Router delivers messages only to the top screen, which is why a covered Run Monitor does not poll (see HANDOFF, "Conventions" and `docs/ui-contract.md`).
- **Tests need no terminal.** Screens are driven through `Update` with messages and read through `View`, against the fake Jenkins; the end-to-end suite drives the whole app the same way.
- **Widgets are ours to maintain.** Features that Textual would give for free, such as mouse support (listed under "Later" in TODO.md) or horizontal scrolling in the log, are work here.
- **Going back on this decision** means rewriting every screen. The pure packages (`internal/jenkins`, `internal/config`, `internal/paramsmerge`, `internal/branchfilter`, `internal/tokencmd`, `internal/update`) hold no UI code, but they are Go too.
