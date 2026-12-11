# Spec: Aligned columns in every table-like view

Status: decisions agreed with the owner on 2026-12-11 (a grilling session, every recommendation accepted). Implemented and merged into `main` (unreleased: the latest release is `v0.6.1`); `widgets.Table` is the shared column helper.

## Problem Statement

Only the screens built on `widgets.List` (the Job Catalog, the Collections job picker, the move/copy destination list and the `Ctrl+P` palette) draw their rows as titled, aligned columns. Every other row with several fields is joined with plain spaces, so fields start at a different column on each row:

- **Run Monitor:** the badge ranges from 3 columns (`● …`) to 11 or more (`● NOT BUILT`), so the job name, `#num`, duration, age and history dots never line up. A missing field (no build number yet, no age) shifts everything after it.
- **Run Monitor details:** stage durations follow the stage name, and commit messages follow the author.
- **Collections tree:** it has a private copy of the List's column code but no column titles. Its widths are measured over the expanded rows only, so columns jump when a folder opens or closes.
- **Presets screen:** "N jobs" and `MISSING` follow the name directly.
- **Overview:** a Collection's summary leaves out any status with a zero count, so the parts shift from row to row.
- **Trigger:** the summary's `name = value` lines are ragged and run past the screen edge. The preset choice pads names by counting characters, not screen columns.
- **Preset preview:** the `=` signs don't line up, and values are cut by counting characters, so wide characters overshoot.

Three List users also render oddly. The destination list shows a "Pipeline" title over folder names. Palette preset rows put the branch inside the name (`app / feature/login ▸ p`), and the name formatting then turns every `/` into a `›`.

## Solution

1. **One shared helper.** A public column helper in `internal/ui/widgets` lays out any row of cells. `widgets.List` and the Collections tree use it in place of their own column code, and every screen in scope is moved onto it.
2. **One set of rules** for every table:
   - A column is as wide as its widest value across all rows, not only the visible ones.
   - Width is measured in screen columns (`lipgloss.Width`), never by counting bytes or characters.
   - Numbers and durations are right-aligned; text is left-aligned.
   - An empty cell stays blank and keeps its width, so later columns don't move.
   - Overlong text is cut with `…`.
3. **The rule is written down** in `docs/ui-contract.md`: any row with several fields uses the shared column helper.

## The column helper

New file `internal/ui/widgets/table.go`, with tests in `table_test.go`. A sketch of the API:

```go
type Align int

const (
	Left Align = iota
	Right
)

// Column describes one column of a Table.
type Column struct {
	Title  string // shown by Header; also the column's minimum width
	Align  Align
	Max    int // widest the column may be; 0 = no cap
	Min    int // narrowest it shrinks to when space runs out
	Shrink int // order in which columns give way (1 first); 0 = never
	Hide   bool // when its turn comes, drop the column instead of shrinking it
}

type Table struct {
	Columns []Column
	Gap     string // between columns; "  " everywhere today
}

// Widths sizes every column to its widest cell over all rows (wide
// characters included), at least its title, at most Max. A column whose cells
// are all empty gets width 0 and is left out of the row, with its gap.
// When the total exceeds avail, columns give way in Shrink order: down
// to Min, or dropped if Hide.
func (t Table) Widths(rows [][]string, avail int) []int

// Row lays out cells at the given widths. Cells are padded or cut with "…"
// to their width, aligned per column. The last drawn column is not padded,
// so rows have no trailing spaces.
func (t Table) Row(cells []string, widths []int) string

// Header is the titles laid out like a row (callers style it, e.g. muted).
func (t Table) Header(widths []int) string

// Cell is s cut with "…" or padded to exactly w columns, aligned by a.
func Cell(s string, w int, a Align) string
```

Notes:

- **Gutter and checkbox stay outside the table.** The cursor mark (`▸`, `›`, `>`) and checkbox are drawn by the caller, who passes `avail = width − lead`. That keeps the List's "cursor row stays aligned" behaviour unchanged.
- **Indent belongs to the cell.** Tree depth and the parallel-stage indent are written into the first cell's text, so they count towards that column's width and later columns stay in line at every depth.
- **Styled cells are fine.** Cells may carry ANSI styling, because widths are measured with `lipgloss.Width` and cut with `ansi.Truncate`.
- **The List's private `cell`, `columns` and `colGap`** become calls to the helper. The List keeps its own rules (a branch with no badge after it does not widen the branch column) by building cells accordingly.

## Screens

### Run Monitor rows (`monitor/render.go` `block`)

- **Columns, in order:** Status · Pipeline · Build · Duration · Age · History · Note. The note moves from before the history dots to the end, because it is free text of any length.
- **Titles:** one muted header row above the runs, aligned with the columns.
- **Alignment:**
  - Build (`#123`), Duration and Age are right-aligned.
  - Duration stays one cell: `1m36s / ~4m` for a running build, `4m02s` for a finished one.
  - Status is padded to the widest badge in the monitor.
- **Empty cells:** stay blank (a queued build has no `#num`, a build that never started has no age).
- **When the row doesn't fit:**
  1. Note: cut with `…`.
  2. History: hidden.
  3. Pipeline: shrinks, down to 12 columns.

  Status, Build, Duration and Age are never cut.
- **Running stage row:** superseded by the Stage Graph ([spec-stage-graph.md](spec-stage-graph.md)): the horizontal stage line is gone, and the graph's name and duration are two columns of `graphTable` on `widgets.Table`.

### Run Monitor details: stage durations (`monitor/render.go` `detailLine`)

- **Columns:** stage (icon and name, with the 4-space indent of a parallel stage's children inside the cell) · duration.
- **Alignment:** the duration is right-aligned in its own column. Because the indent counts towards the stage column's width, parent and child durations line up.
- **No titles.**

### Run Monitor details: commits (`monitor/history.go` `contextLines`)

- **Columns:** SHA (7 characters) · author · message. The `author:` colon goes; the column gap separates them.
- **Author width:** the widest author, at most 20 columns. Longer names are cut with `…`.
- **Lines that aren't commits:** causes and the "… and N more commits" line stay as single full-width lines.
- **No titles.**

### Collections tree (`collections/tree.go`)

- **Columns:** Name · Branch · Status, with a muted header row as in the List.
- **Name cell:** the indent, the `▸`/`▾` marker and the name. The `›` folder separator becomes muted, as in the List.
- **Folder rows:** "N folders · M jobs" (muted) is a padded cell in the Branch column.
- **Widths:** measured over every node in the tree, collapsed folders and filtered-out rows included, so opening, closing or filtering never moves the columns.
- **Narrow terminals:** shrink the same way as the List: Name first, down to 12, then Branch, down to 8.
- **Code:** the private `cell` and `colGap` copies are removed.

### Presets screen (`presets/presets.go` `line`)

- **Columns:** the existing lead (cursor, the job rows' 2-space indent, arrow and checkbox) and name, then a right-aligned count ("3 jobs") on preset rows, or `MISSING` on job rows.
- **Width:** the name column is measured over all rows, including the job rows of collapsed presets.
- **No titles.**

### Overview (`overview/overview.go` `summary`)

- **Columns:** Collection name, then a fixed column per status: jobs · failed · running · queued · missing · unreadable. Each cell is a right-aligned number with its word (`3 failed`), styled as today.
- **Zero counts:** the cell is blank.
- **Unused statuses:** a status that is zero in every Collection gets no column.
- **Old summaries replaced:**
  - "no jobs" becomes `0 jobs`, with every other cell blank.
  - "N jobs, nothing failed or running" becomes the jobs cell alone.
- **Name width:** stays capped at a third of the screen.
- **No titles,** because the cells carry their own words.

### Trigger: preset choice (`trigger/presets.go` `presetView`)

- **Columns:** number key · preset name · right-aligned "i of n jobs".
- **Width:** the name column is measured with `lipgloss.Width` (today it counts characters, `len([]rune(name))`).
- **Overflow:** names wider than the screen allows are cut with `…` (today they are not cut at all).

### `name = value` lists

These are the trigger summary (`trigger/trigger.go`, built where `s.summary` is filled) and the preset preview (`internal/presetview/presetview.go`, `Lines` and `cut`).

- **Columns:** name · `=` · value. Names are padded so the `=` signs line up within each job's block.
- **Name width:** at most a third of the screen. Longer names are cut with `…`.
- **Values:** cut with `…` to the rest of the width. This is new for the trigger summary, whose long values run past the screen edge today.
- **Measurement:** `presetview.cut` stops counting characters and uses `ansi.Truncate` and `lipgloss.Width`.

### List widget fixes

- **Destination list** (`collections/dest.go`): the title over folder names reads "Folder". `widgets.Options` gets a `NameTitle string`, defaulting to "Pipeline".
- **Palette preset rows** (`palette/palette.go`): the branch moves into the Branch column (`Item.Branch`), and the name is `<job> ▸ <preset>`. The name formatting stops turning the branch's own `/` into `›`.

## Out of scope

- **Screens:** the console log (its line numbers are already right-aligned), the help panel (columns within each group, by design), the parameter form and the test report (no columns).
- **Wrapping:** wrapping a long cell onto a second line. Cells are cut, never wrapped.
- **Custom columns:** users choosing, hiding or reordering columns.
- **Sorting** by a column.

## Tests

- **`widgets/table_test.go`:**
  - Widths over all rows, including a row that is not drawn.
  - Title as minimum width, and Max cap.
  - Right alignment.
  - Empty cells keep their width, and an all-empty column is left out.
  - Wide characters (CJK, emoji) and styled (ANSI) cells.
  - Shrink order, Min and Hide.
  - No trailing spaces.
- **Per screen:** a test that draws rows with fields of different lengths (a short and a long job name, `● …` next to `● NOT BUILT`, a missing build number, a wide-character name) and checks that each column starts at the same screen column on every row. Screens covered:
  - Run Monitor rows, stage details and commits.
  - Collections tree: depth 0 and depth 3, and before and after expanding a folder.
  - Presets screen, Overview, trigger preset choice, trigger summary and preset preview.
  - Destination list title and palette preset rows.
- **Narrow terminal:** at `core.MinWidth`, the Run Monitor drops the note, then the history dots, then shrinks the job name. The badge, build number, duration and age stay whole.
- **Existing tests** that assert the old text (for example the Overview's "nothing failed or running", or the Run Monitor's order with the note before the dots) are updated, not deleted.
- **Screenshots:** the README screenshots are regenerated (see HANDOFF).

## Docs in the same change

- **README:** describe the Run Monitor's new column order and titles, the Overview columns, and the tree titles.
- **`docs/ui-contract.md`:**
  - The general rule: any row with several fields uses `widgets.Table`; widths come from all rows; numbers are right-aligned; empty cells keep their width.
  - The `NameTitle` option.
- **`docs/HANDOFF.md`:** add `widgets/table.go` to the layout table, record the rule as a convention, and update the List description.
- **GLOSSARY:** nothing new, unless a term changes.
- **Wiki:** update the screen pages that describe the Run Monitor, the Overview and the Collections tree.

## Delivery

- **Branch:** `aligned-columns`.
- **Commits:** first the helper with the List and tree moved onto it, then one commit per screen, each with its docs.
- **Checks before each commit:** `gofmt -l .`, `go vet ./...` and `go test -count=1 ./...`.
- **Merge and release:** merged into `main` and released as `v0.7.0` only when the owner asks.
