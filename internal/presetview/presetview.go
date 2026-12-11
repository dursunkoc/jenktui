// Package presetview renders the preview of a Parameter Preset: the values
// that differ from a job's defaults, with flags for what is stale. It takes
// plain data so the preset step, the Jump and the Presets screen share one
// rendering without importing each other.
package presetview

import (
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/dursunkoc/jenktui/internal/jenkins"
	"github.com/dursunkoc/jenktui/internal/ui/widgets"
)

// Existing is a preset a rename must not collide with: its name and how its
// job is shown.
type Existing struct{ Name, Job string }

// RenameRefusal is why renaming a preset from oldName to newName is refused,
// or "" when it may go ahead. existing lists the presets of the jobs the
// rename applies to. A name another preset already has (letter case ignored)
// is refused; a change of letter case alone is not.
func RenameRefusal(oldName, newName string, existing []Existing) string {
	if newName == "" {
		return "preset name is required"
	}
	for _, e := range existing {
		if strings.EqualFold(e.Name, newName) && !strings.EqualFold(e.Name, oldName) {
			return fmt.Sprintf("%q already exists for %s", newName, e.Job)
		}
	}
	return ""
}

const (
	askedLater   = "(asked when triggering)"
	notParameter = " (no longer a parameter)"
	notChoice    = " (no longer a choice)"
	sameDefaults = "(same as defaults)"
)

// Lines is the preview of values (parameter name -> value) for a job that
// defines defs, one plain-text line each, sorted by parameter name and laid out by
// Format (the "=" signs line up) and cut to at most width screen columns
// (width <= 0 means no cut).
//
// Only values that differ from the default are listed. A password parameter
// is always listed as "(asked when triggering)", whatever values holds. A
// value for a parameter the job no longer has, or one that is no longer among
// a choice parameter's options (or no longer true/false for a bool), carries a
// flag. When nothing differs the first line is "(same as defaults)".
func Lines(defs []jenkins.ParamDef, values map[string]string, width int) []string {
	byName := make(map[string]jenkins.ParamDef, len(defs))
	for _, d := range defs {
		byName[d.Name] = d
	}
	names := make(map[string]bool, len(values)+len(defs))
	for n := range values {
		names[n] = true
	}
	for _, d := range defs {
		if d.Type == "password" {
			names[d.Name] = true
		}
	}
	sorted := make([]string, 0, len(names))
	for n := range names {
		sorted = append(sorted, n)
	}
	sort.Strings(sorted)

	var diff, pw []Pair
	for _, n := range sorted {
		d, known := byName[n]
		v, has := values[n]
		switch {
		case known && d.Type == "password":
			pw = append(pw, Pair{Name: n, Value: askedLater, Flag: ""})
		case !has:
		case !known:
			diff = append(diff, Pair{Name: n, Value: flat(v), Flag: notParameter})
		case d.Type == "choice" && !slices.Contains(d.Choices, v):
			diff = append(diff, Pair{Name: n, Value: flat(v), Flag: notChoice})
		case d.Type == "bool":
			if !strings.EqualFold(v, "true") && !strings.EqualFold(v, "false") {
				diff = append(diff, Pair{Name: n, Value: flat(v), Flag: notChoice})
				continue
			}
			if v = strings.ToLower(v); v != strings.ToLower(d.Default) {
				diff = append(diff, Pair{Name: n, Value: v, Flag: ""})
			}
		case v != d.Default:
			diff = append(diff, Pair{Name: n, Value: flat(v), Flag: ""})
		}
	}
	out := Format(append(diff, pw...), width)
	if len(diff) == 0 {
		out = append([]string{sameDefaults}, out...)
	}
	return out
}

// flat puts a value on one line; an empty one is shown as (empty).
func flat(v string) string {
	if v == "" {
		return "(empty)"
	}
	return strings.ReplaceAll(strings.ReplaceAll(v, "\r", ""), "\n", "⏎")
}

// Pair is one name = value line. Flag follows the value and is never cut.
type Pair struct{ Name, Value, Flag string }

// Format lays out pairs as "name = value" lines whose "=" signs line up.
// The name column is as wide as the widest name, at most a third of width;
// longer names are cut with …. Values (which may carry ANSI styling) are cut
// with … to the rest of width, keeping the flag. width <= 0 means no cut.
func Format(pairs []Pair, width int) []string {
	nameW := 0
	for _, p := range pairs {
		nameW = max(nameW, lipgloss.Width(p.Name))
	}
	if width > 0 {
		nameW = min(nameW, max(width/3, 1))
	}
	const sep = " = "
	out := make([]string, 0, len(pairs))
	for _, p := range pairs {
		head := widgets.Cell(p.Name, nameW, widgets.Left) + sep
		line := head + p.Value + p.Flag
		if width > 0 && lipgloss.Width(line) > width {
			room := width - lipgloss.Width(head) - lipgloss.Width(p.Flag)
			if room >= 2 {
				line = head + ansi.Truncate(p.Value, room, "…") + p.Flag
			} else {
				line = ansi.Truncate(line, width, "…")
			}
		}
		out = append(out, line)
	}
	return out
}
