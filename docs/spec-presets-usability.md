# Spec: Preset usability and the Presets screen

Status: agreed with the owner on 2026-12-01 in a design interview (every decision below was put to the owner and accepted). Follows [spec-presets.md](spec-presets.md), whose behaviour stays unless this spec changes it. Implemented on the branch `feature/presets-usability` (unreleased; it ships as `v0.5.0` when the owner asks), tested against the fake Jenkins, not yet checked on a real one.

## Problem Statement

Presets work, but they are hard to use day to day:

- In the preset step a preset is only a name. The user cannot see what it holds before choosing it, so they choose, read the summary, and back out if it was the wrong one.
- Reaching a preset takes many keys: Menu, Collections, find the job, `t`, move off "No preset", `Enter`, confirm. The cursor always starts on "No preset", even when the user picks the same preset every time.
- There is no place to see every preset, and no way to rename one. A preset whose job no longer exists can only be removed by editing `presets.toml` by hand.
- Updating a preset means typing its name again on save, and saving over an existing name replaces it without a word.

## Solution

- The preset step shows a **preview** of the highlighted preset's values, starts on the **last used** preset, numbers its rows so `1`–`9` choose one in a keystroke, and can **rename** a preset with `r`.
- The save prompt starts with the name of the applied preset and says when it will replace one.
- The **Jump** (`Ctrl+P`) lists every preset as a row per Job, so a preset is two keys from any screen.
- A new **Presets screen**, from the Menu, lists every preset grouped by Job, with the same preview, and triggers, renames and deletes them, including those of Jobs that no longer exist.

A preset name never groups Jobs: presets that share a name on different Jobs are separate, and are applied together only when those Jobs are triggered together. Every new entry point therefore works on one Job's preset.

## User Stories

### Preset step

1. As a developer, I want to see the highlighted preset's values in the preset step, so that I know what I am about to apply before I choose it.
2. As a developer, I want the preview to show only the values that differ from the job's defaults, so that the few values that matter stand out.
3. As a developer triggering several jobs, I want the preview grouped by job, so that I can see what each job will get.
4. As a developer, I want a password parameter shown as `(asked when triggering)` in the preview, so that I know the preset does not hold it and I will be asked.
5. As a developer, I want a value for a parameter the job no longer has flagged as `(no longer a parameter)`, so that I can spot a stale preset before triggering.
6. As a developer, I want a value that is no longer one of a choice parameter's options flagged as `(no longer a choice)`, so that I know the default will be used instead.
7. As a developer, I want a preset whose values all equal the defaults shown as `(same as defaults)`, so that an empty-looking preview is not mistaken for an error.
8. As a developer, I want long values cut with `…` in the preview, so that the preview stays readable in a narrow terminal.
9. As a developer, I want the cursor to start on the preset I last used for these jobs, so that triggering the usual way is just `Enter`, `y`.
10. As a developer triggering several jobs, I want the step to start on the most recently used preset among them, so that the default is the one I most likely want.
11. As a developer, I want the presets to stay sorted by name, so that each one keeps its place and I can learn where it is.
12. As a developer, I want a preset to count as used only when a trigger with it actually starts, so that browsing or backing out does not change which one comes first.
13. As a developer, I want a preset to count as used even when I edited some values before triggering, so that "last used" means the preset I started from.
14. As a developer, I want the rows numbered `1`–`9` and `0` for "No preset", so that I can choose with one key.
15. As a developer, I want a number key to choose at once, the same as moving there and pressing `Enter`, so that choosing is one keystroke.
16. As a developer with more than nine presets on a job, I want the later ones simply unnumbered, so that the numbering stays single keys.
17. As a developer, I want `r` to rename the highlighted preset, so that I can fix a typo or a name that no longer fits without editing a file.
18. As a developer triggering several jobs, I want a rename to apply only to the jobs shown, as delete does, so that a same-named preset on another job is untouched.
19. As a developer, I want a rename to a name one of those jobs already uses to be refused with `"<name>" already exists for <job>`, so that I never merge two presets by accident.
20. As a developer, I want a rename that only changes letter case to be allowed, so that I can fix `Prod` to `prod`.

### Saving

21. As a developer who applied a preset and changed a value, I want the save prompt to start with that preset's name, so that updating it is `s`, `Enter`.
22. As a developer, I want the prompt to show `replaces "<name>" for <job>` (`for N jobs` when it matches several) while the typed name matches an existing preset, so that I know I am overwriting before I press `Enter`.
23. As a developer who applied no preset, I want the save prompt to start empty, as today.

### Jump

24. As a developer, I want every preset listed in the Jump as `<job> ▸ <preset>`, so that I can reach any preset from any screen.
25. As a developer, I want the Jump filter to match both the job name and the preset name, so that typing either finds it.
26. As a developer, I want preset rows after the Collections and before the jobs, so that the Jump's existing order stays familiar.
27. As a developer, I want a preset whose job is gone from the catalog left out of the Jump, so that the Jump never offers something that cannot run.
28. As a developer, I want a preset I saved a moment ago to be in the Jump the next time I open it, so that the list is never stale.
29. As a developer, I want choosing a preset row to open that job's Trigger summary with the values filled in, so that I still review and confirm before anything starts.
30. As a developer, I want the build started from the Jump to show in the Selection Run Monitor, so that it lands somewhere predictable whatever folders the job is in.
31. As a developer, I want `Esc` from that summary to go to the job's form and `Esc` again to return to the screen I opened the Jump over, so that backing out is the same as elsewhere.

### Presets screen

32. As a developer, I want a **Presets** item on the Menu, after Overview, so that I can see all my presets in one place.
33. As a developer, I want the presets grouped under their job, jobs in catalog order and presets by name, so that I can find a job's presets quickly.
34. As a developer, I want `/` to filter on job name and preset name, so that a long list stays usable.
35. As a developer, I want the same preview as in the preset step under the list, so that I can read any preset without triggering it.
36. As a developer, I want the screen to load a job's parameter definitions the first time I highlight one of its presets, and keep them while the screen is open, so that the preview can flag defaults and stale values without loading every job up front.
37. As a developer, I want `Enter` on a preset to open the job's Trigger summary with the values filled in, the run going to the Selection Run Monitor, so that the screen is also a launcher.
38. As a developer, I want `r` to rename the highlighted preset for that one job, so that I can tidy names.
39. As a developer, I want `d` to delete the highlighted preset after a `y`/`n` question, so that I can remove one I no longer need.
40. As a developer, I want `Space` to select several presets and `d` to delete them all after one question that gives the count, so that cleanup is quick.
41. As a developer, I want to change a preset's values by opening its summary, editing, saving with `s`, `Enter` and leaving with `Esc` without triggering, so that I edit values with the forms I already know.
42. As a developer, I want presets of jobs that are no longer in the catalog listed with `MISSING` on the job, so that I can see and remove what is left over.
43. As a developer, I want `Enter` and `r` to do nothing on a missing job's preset while `d` still deletes it, so that I can clean up but not run something that cannot run.
44. As a developer, I want the screen to show my changes when I come back to it from a trigger, so that a preset I just saved or updated is listed as it now is.
45. As a developer, I want the screen's keys listed in the help bar and the `?` panel like other screens, so that I do not have to remember them.

### Safety

46. As a developer, I want passwords to stay out of `presets.toml` whatever screen I save from, so that the rule "jenktui stores no secrets" still holds.
47. As a developer with an older `presets.toml`, I want it to load unchanged, its presets counting as never used, so that upgrading loses nothing.
48. As a developer running two jenktui processes, I want a rename, delete or "last used" update to re-read the file before writing, so that one process does not undo the other's changes.

## Implementation Decisions

- **Glossary.** A preset name never groups Jobs; the **Preset** entry now says so and names the three places a preset is chosen (the preset step, the Jump, the Presets screen).
- **Preset store.** The trigger screen's preset store interface grows from load, save and delete to also: rename a preset for given jobs (refusing a name a job already has, case-insensitive, while allowing a case-only change), mark a preset used for given jobs, and list every preset of every job. The presets file type implements all of it; every call re-reads the file and write calls write it back atomically, as today. The trigger screen and the Presets screen both depend on this interface, never on the file type.
- **File format.** Each `[[preset]]` entry gains an optional `last_used` timestamp (RFC 3339). Missing means never used. Nothing else in the format changes.
- **When "used" is recorded.** The trigger screen records a use after the trigger call succeeds for the jobs that got the chosen preset, and only when a preset was chosen (not for "No preset" or a rerun). A failure to record is not shown as an error; the trigger has happened.
- **Shared preview.** The preview is one rendering function used by the preset step and the Presets screen. It takes a job's parameter definitions and a preset's values and produces the lines: values differing from the default, passwords as `(asked when triggering)`, the two stale flags, `(same as defaults)`, values cut to the width. It lives with the trigger screen's preset code or in a small shared package that neither screen imports the other through.
- **Starting a trigger from a preset.** The trigger screen gets an option to start with a given job's preset already chosen: it loads the job's parameters, applies the preset as the preset step would, and opens the summary. The preset step is skipped; `Esc` from the summary goes to the form, and from the form leaves the screen. `main.go` wires this for the Jump and the Presets screen with the Selection Run Monitor as the target.
- **Jump.** The Jump's dependencies gain a preset lister (read each time the Jump opens, in its own command like the Collections and the catalog) and an opener for a preset row. Rows read `<job> ▸ <preset>`; a preset whose job is not in the loaded catalog is not shown. The Jump stays a list with no selection column.
- **Presets screen.** A new screen package, built by `main.go` from its own dependencies (the preset store, the catalog reader, a parameter-definition reader, the trigger opener). It is a Menu item after Overview. It reads the store and the catalog on entry and again when uncovered (it is a Resumer), groups rows under job headers, filters with `/`, selects with `Space`, and keeps the parameter definitions it loads per job for as long as it is open. It is Busy while its first load runs. Screens never import each other: the trigger opener comes in through a constructor.
- **Save prompt.** The prompt is pre-filled with the applied preset's name; while the typed name matches an existing preset (case-insensitive) on any job being saved, the footer shows `replaces "<name>" for <job>` when one job matches and `for N jobs` otherwise, like Saved and Renamed.
- **Rename prompt.** `r` opens a one-line prompt pre-filled with the current name, in the footer, taking every key until `Enter` or `Esc`, like the save prompt. Results show in the footer: `Renamed <old> to <new> for <N> jobs` (or `for <job>`), `preset name is required`, the "already exists" refusal, or the write error.
- **Docs in the same change:** README (Triggering, the key table, the Presets screen, the Jump), GLOSSARY, `docs/ui-contract.md` (Trigger section, `trigger.Deps`, the Jump, a new Presets screen section, Menu items), `docs/HANDOFF.md` (package table), TODO. The wiki pages Triggering, Keyboard-Reference and Configuration are updated and left uncommitted for the owner.

## Testing Decisions

- Tests check what the user sees and what ends up in `presets.toml` and in the triggers the fake Jenkins received, never internal state.
- **End-to-end harness (main seam).** The `main` package harness with the fake Jenkins and a temporary config directory, as in the existing preset end-to-end tests. Covers: the preview contents and flags; the cursor on the last used preset; number keys; rename from the step; the pre-filled save prompt and the "replaces" warning; `last_used` written after a trigger and not after backing out; the Jump's preset rows, filter, hidden missing jobs and the trigger they lead to (landing in the Selection Run Monitor); the Presets screen's grouping, filter, preview, `Enter`, `r`, `d`, bulk delete, missing jobs and refresh after a save.
- **Preset store interface (screen level).** The trigger screen's tests with their fake store, extended for rename, mark-used and list-all, for edge cases that are slow to reach end to end: renaming to a taken name, case-only rename, several jobs with different last-used times, more than nine presets, a load error. The Presets screen gets the same kind of tests with the same fake store.
- **Presets file.** The `internal/config` preset tests cover the format: an old file without `last_used` loads; rename and mark-used change only the named jobs and keep other entries; a refused rename leaves the file unchanged.
- Existing tests stay green; the old preset end-to-end tests change only where the cursor now starts on the last used preset.
- Work test-first, as in the existing preset work. Before committing: `gofmt -l .`, `go vet ./...`, `go test -count=1 ./...`.

## Out of Scope

- Typing to filter in the preset step.
- Copying a preset to another job.
- Creating a preset on the Presets screen without going through a trigger.
- Editing values in place on the Presets screen (values are edited through the Trigger summary).
- A preset name as a group of jobs, in the Jump or anywhere else.
- Presets in a rerun from the Run Monitor (still skipped, as before).
- A release: when the owner asks, this ships as `v0.5.0`.

## Further Notes

- The TODO item "Real-Jenkins check of presets" gains the new checks: preview against a real job's defaults and choices, a trigger from the Jump and from the Presets screen, and rename.
- No ADR: every decision here is cheap to reverse.

## Amendment 2026-12-01: the Presets screen is a tree, with editing

The owner asked to see presets "just like Collections" and to edit them: remove a job, change the parameters, no adding a job. Decided in a short interview; this section replaces the Presets screen layout, keys and "Out of Scope" lines above where they conflict (stories 33, 37-41, 43).

- **Layout.** A tree like the Collections tree. Top-level rows are preset names (same name on several jobs merged, letter case ignored, first spelling shown, sorted by name) with `▸`/`▾` and `N jobs`. Under an open preset: its jobs in catalog order, then jobs the catalog lacks, marked `MISSING`. Every preset starts closed; the open set lasts for the run (as the Collections tree's does, kept by `main.go`). `→`/`l` opens, `←`/`h` closes (on a job: go to its preset), `Enter` on a preset toggles it. Storage is unchanged (per job); the grouping is a view. The Jump and the trigger's preset step are unchanged.
- **Preview.** A job row shows the same preview as before under the list (parameter definitions loaded on first highlight, cached while open). A preset row shows only `N jobs`.
- **`t` trigger.** On a job row: that job's Trigger summary with the preset applied (as `Enter` did), the run going to the Selection Run Monitor. On a preset row: all its jobs that exist, triggered together with the preset applied to each (the existing several-jobs flow, summary first), same target. `Enter` no longer triggers.
- **`e` edit values (job row only).** Opens that job's parameter form filled with the preset's values (defaults for parameters the preset lacks), using the same widgets as the Trigger. Passwords are not shown and never saved. `Enter` on the last field saves the values into the preset for that job only (`last_used` kept); `Esc` cancels. `e` does nothing on a preset row or a `MISSING` job. A failed read of the job's parameters is shown in the footer. Values that equal the defaults are kept as saved today (the same rule as saving from the Trigger summary).
- **`d` remove.** On a job row: removes only that job from the preset after `y`/`n`. Removing a preset's last job removes the preset. On a preset row: deletes the preset for all its jobs, the question giving the job count. On a `MISSING` job it works too. There is no way to add a job to a preset here.
- **`Space` select / bulk `d`.** `Space` selects a job row, or a preset row (every job under it, like a folder); selection acts only on rows the filter shows, as before; `d` removes the selected jobs after one question with the count; `c` clears.
- **`r` rename.** On a preset row: renames it for every job under it (refused when one of those jobs already has the new name, `"<name>" already exists for <job>`; case-only change allowed). On a job row: renames only that job's preset, as before. Same prompt and messages as the preset step.
- **`/` filter.** Matches preset name, job name and job path; keeps matching rows with the presets that lead to them, shown open while it is on; clearing it restores the open set.
- **Unchanged.** Menu item, MISSING handling (only `d`), the catalog warning when the catalog cannot be read (no MISSING marks, `t`, `e` and `r`... do nothing on job rows, `d`, `Space`, `/` work), refresh when the screen is uncovered, `Busy` during the first load, help bar and `?` panel.
- **Out of scope still.** Adding a job to a preset, copying a preset, creating a preset here, editing values shared by all jobs of a preset in one form, type-to-filter in the preset step.
- **Docs and tests** as in the main spec: README, GLOSSARY, `docs/ui-contract.md` (the Presets screen section), `docs/HANDOFF.md`, the wiki pages (uncommitted); end-to-end tests for each key above plus screen-level tests with the fake store.
