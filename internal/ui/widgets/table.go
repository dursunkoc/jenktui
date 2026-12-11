package widgets

import (
	"slices"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

// Align is how a cell sits in its column.
type Align int

const (
	Left Align = iota
	Right
)

// Column describes one column of a Table.
type Column struct {
	Title  string // shown by Header; also the column's minimum width
	Align  Align
	Max    int  // widest the column may be; 0 = no cap
	Min    int  // narrowest it shrinks to when space runs out
	Shrink int  // order in which columns give way (1 first); 0 = never
	Hide   bool // on its turn, drop the column instead of shrinking it (below Min if set)
}

// Table lays out rows of cells so every column starts at the same screen
// column on every row. It holds no data: callers pass the cells.
type Table struct {
	Columns []Column
	Gap     string // between columns
}

// Widths sizes every column to its widest cell over all rows (wide
// characters included), at least its title, at most Max. A column whose
// cells are all empty gets width 0 and is left out of a row, with its gap.
// When the total exceeds avail, columns give way in Shrink order: down to
// Min, or dropped if Hide (a Hide column with a Min shrinks to Min, and is
// dropped only when that is still too wide).
func (t Table) Widths(rows [][]string, avail int) []int {
	w := make([]int, len(t.Columns))
	for c, col := range t.Columns {
		for _, r := range rows {
			if c < len(r) {
				w[c] = max(w[c], lipgloss.Width(r[c]))
			}
		}
		if w[c] == 0 {
			continue
		}
		w[c] = max(w[c], lipgloss.Width(col.Title))
		if col.Max > 0 {
			w[c] = min(w[c], col.Max)
		}
	}
	order := make([]int, 0, len(t.Columns))
	for c, col := range t.Columns {
		if col.Shrink > 0 {
			order = append(order, c)
		}
	}
	slices.SortStableFunc(order, func(a, b int) int { return t.Columns[a].Shrink - t.Columns[b].Shrink })
	for _, c := range order {
		excess := t.Total(w) - avail
		if excess <= 0 {
			break
		}
		if w[c] == 0 {
			continue
		}
		if t.Columns[c].Hide {
			// A Hide column with a Min shrinks to it first and is dropped
			// only when even that does not fit.
			if shrunk := w[c] - excess; shrunk >= t.Columns[c].Min && t.Columns[c].Min > 0 {
				w[c] = shrunk
			} else {
				w[c] = 0
			}
			continue
		}
		w[c] = max(w[c]-excess, min(w[c], t.Columns[c].Min))
	}
	return w
}

// Total is the width of a row drawn at widths w, gaps included.
func (t Table) Total(w []int) int {
	sum, drawn := 0, 0
	for _, x := range w {
		if x > 0 {
			sum += x
			drawn++
		}
	}
	if drawn > 1 {
		sum += (drawn - 1) * lipgloss.Width(t.Gap)
	}
	return sum
}

// Row lays out cells at the given widths. Cells are padded or cut with "…"
// to their width, aligned per column. A row has no trailing spaces; a right-aligned
// cell keeps its left padding.
func (t Table) Row(cells []string, widths []int) string {
	var b strings.Builder
	first := true
	for c, w := range widths {
		if w <= 0 || c >= len(t.Columns) {
			continue
		}
		if !first {
			b.WriteString(t.Gap)
		}
		first = false
		s := ""
		if c < len(cells) {
			s = cells[c]
		}
		b.WriteString(Cell(s, w, t.Columns[c].Align))
	}
	return strings.TrimRight(b.String(), " ")
}

// Header is the titles laid out like a row (callers style it, e.g. muted).
func (t Table) Header(widths []int) string {
	titles := make([]string, len(t.Columns))
	for c, col := range t.Columns {
		titles[c] = col.Title
	}
	return t.Row(titles, widths)
}

// Cell is s cut with "…" or padded to exactly w columns, aligned by a.
func Cell(s string, w int, a Align) string {
	s = ansi.Truncate(s, w, "…")
	pad := strings.Repeat(" ", max(w-lipgloss.Width(s), 0))
	if a == Right {
		return pad + s
	}
	return s + pad
}
