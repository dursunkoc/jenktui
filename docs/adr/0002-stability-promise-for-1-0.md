# ADR 0002: A stability promise for 1.0

Status: accepted. The owner decided on 2026-12-11 to release 1.0.0 directly instead of 0.7.0; this record was written while preparing it.

## Context

Until 0.6.1 nothing was promised: files and flags could change between releases. People now keep `config.toml`, `collections.toml` (their curated Collections, with job keys that include URL-encoded branch names), `presets.toml` and a `token_command` that reaches their secret store, and run `jenktui <collection>` from scripts and shell aliases. Version 1.0 tells them they can depend on these. The promise is hard to reverse: breaking it later costs trust and means a 2.0 with a migration.

## Decision

Promise [docs/STABILITY.md](../STABILITY.md): the documented `config.toml` keys, the formats of `collections.toml` and `presets.toml`, the `token_command` semantics, the command line with its exit codes, the documented key bindings and the credential rule. Minor releases only add; a file written by any 1.x release stays readable by every later one; unknown keys in `config.toml` are ignored (go-toml's default, which the loader keeps), so files can gain keys. Breaking changes wait for 2.0 with a migration note. A change to a stable surface needs a new ADR. `internal/config/compat_test.go` and its v0.6.1 fixtures guard it.

Left free, so the app can keep improving: screen layout, columns, wording, colours, glyphs, the Stage Graph's drawing, internal packages (this is an application, not a library), the fake Jenkins and the `update-check` state file.

## What was given up

- **Renaming mistakes in the config.** Keys such as `notify` and values such as `"failures"` stay, even where a better name exists. A better name is added next to the old one, and the old one is read forever (or until 2.0).
- **Free redesign of the UI.** Documented keys keep their action, so a keymap clean-up waits for 2.0. Layout and wording stay free to avoid freezing the screens.
- **Round-tripping hand edits.** Comments and unknown keys are not preserved when jenktui rewrites a file; the promise is about reading, not about keeping unknown content.

## Consequences

- Every new setting is a commitment: add it only with its documentation and a fixture line in `internal/config/testdata`.
- Fixtures of released formats are only ever added, never edited; a change that breaks them is a breaking change.
- Releases need a short check against STABILITY.md (the 1.0.0 checklist in TODO.md has the first one).
