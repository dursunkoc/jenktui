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

	"github.com/dursunkoc/jenktui/internal/jenkins"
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
// defines defs, one plain-text line each, sorted by parameter name and cut to
// at most width runes (width <= 0 means no cut).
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

	var diff, pw []string
	for _, n := range sorted {
		d, known := byName[n]
		v, has := values[n]
		switch {
		case known && d.Type == "password":
			pw = append(pw, cut(n+" = ", askedLater, "", width))
		case !has:
		case !known:
			diff = append(diff, cut(n+" = ", flat(v), notParameter, width))
		case d.Type == "choice" && !slices.Contains(d.Choices, v):
			diff = append(diff, cut(n+" = ", flat(v), notChoice, width))
		case d.Type == "bool":
			if !strings.EqualFold(v, "true") && !strings.EqualFold(v, "false") {
				diff = append(diff, cut(n+" = ", flat(v), notChoice, width))
				continue
			}
			if v = strings.ToLower(v); v != strings.ToLower(d.Default) {
				diff = append(diff, cut(n+" = ", v, "", width))
			}
		case v != d.Default:
			diff = append(diff, cut(n+" = ", flat(v), "", width))
		}
	}
	if len(diff) == 0 {
		diff = []string{sameDefaults}
	}
	return append(diff, pw...)
}

// flat puts a value on one line; an empty one is shown as (empty).
func flat(v string) string {
	if v == "" {
		return "(empty)"
	}
	return strings.ReplaceAll(strings.ReplaceAll(v, "\r", ""), "\n", "⏎")
}

// cut joins head, value and flag, shortening the value with … so the line
// fits width runes, keeping the flag. A line that still does not fit is cut
// whole.
func cut(head, value, flag string, width int) string {
	line := head + value + flag
	if width <= 0 || len([]rune(line)) <= width {
		return line
	}
	room := width - len([]rune(head)) - len([]rune(flag))
	if room >= 2 {
		return head + string([]rune(value)[:room-1]) + "…" + flag
	}
	return string([]rune(line)[:max(width-1, 0)]) + "…"
}
