package widgets

import (
	"slices"
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"
)

func TestTableWidthsCoverEveryRowAndTitle(t *testing.T) {
	tb := Table{Columns: []Column{{Title: "Name"}, {Title: "Num", Align: Right}}, Gap: "  "}
	rows := [][]string{{"a", "1"}, {"longer", "123"}, {"日本語", ""}}
	if got, want := tb.Widths(rows, 100), []int{6, 3}; !slices.Equal(got, want) {
		t.Fatalf("widths = %v, want %v", got, want)
	}
	// title is the minimum
	if got, want := tb.Widths([][]string{{"a", "1"}}, 100), []int{4, 3}; !slices.Equal(got, want) {
		t.Fatalf("widths = %v, want %v", got, want)
	}
}

func TestTableWidthsMaxCapsColumn(t *testing.T) {
	tb := Table{Columns: []Column{{Title: "A", Max: 5}, {Title: "B"}}, Gap: " "}
	if got := tb.Widths([][]string{{"abcdefghij", "x"}}, 100); got[0] != 5 {
		t.Fatalf("widths = %v, want first 5", got)
	}
}

func TestTableAllEmptyColumnIsDropped(t *testing.T) {
	tb := Table{Columns: []Column{{Title: "A"}, {Title: "B"}, {Title: "C"}}, Gap: "  "}
	w := tb.Widths([][]string{{"x", "", "z"}, {"y", "", "w"}}, 100)
	if !slices.Equal(w, []int{1, 0, 1}) {
		t.Fatalf("widths = %v", w)
	}
	if got := tb.Row([]string{"x", "", "z"}, w); got != "x  z" {
		t.Fatalf("row = %q", got)
	}
	if got := tb.Header(w); got != "A  C" {
		t.Fatalf("header = %q", got)
	}
}

func TestTableRowAlignsAndHasNoTrailingSpaces(t *testing.T) {
	tb := Table{Columns: []Column{{Title: "Name"}, {Title: "Num", Align: Right}, {Title: "Note"}}, Gap: "  "}
	rows := [][]string{{"ab", "5", "hi"}, {"日本", "123", ""}, {"abcd", "", ""}}
	w := tb.Widths(rows, 100)
	want := []string{
		"ab      5  hi",
		"日本  123",
		"abcd",
	}
	for i, r := range rows {
		got := tb.Row(r, w)
		if got != want[i] {
			t.Errorf("row %d = %q, want %q", i, got, want[i])
		}
		if strings.HasSuffix(got, " ") {
			t.Errorf("row %d has trailing space: %q", i, got)
		}
	}
	// a padded last column of an empty trailing cell must not leave spaces either
	if got := tb.Header(w); got != "Name  Num  Note" {
		t.Errorf("header = %q", got)
	}
}

func TestTableStyledAndWideCellsMeasuredByScreenWidth(t *testing.T) {
	tb := Table{Columns: []Column{{Title: "A"}, {Title: "B"}}, Gap: "  "}
	styled := lipgloss.NewStyle().Bold(true).Render("ab")
	rows := [][]string{{styled, "x"}, {"日本語", "y"}}
	w := tb.Widths(rows, 100)
	if w[0] != 6 {
		t.Fatalf("widths = %v", w)
	}
	for _, r := range rows {
		if lipgloss.Width(tb.Row(r, w)) != 6+2+1 {
			t.Errorf("row %q width %d", r, lipgloss.Width(tb.Row(r, w)))
		}
	}
}

func TestTableCutsCellsWithEllipsis(t *testing.T) {
	tb := Table{Columns: []Column{{Title: "A", Max: 4}, {Title: "B"}}, Gap: " "}
	w := tb.Widths([][]string{{"abcdefgh", "z"}}, 100)
	if got := tb.Row([]string{"abcdefgh", "z"}, w); got != "abc… z" {
		t.Fatalf("row = %q", got)
	}
}

func TestTableShrinkOrderMinAndHide(t *testing.T) {
	tb := Table{Gap: " ", Columns: []Column{
		{Title: "N", Shrink: 2, Min: 4},
		{Title: "M", Shrink: 1, Hide: true},
		{Title: "S"},
	}}
	rows := [][]string{{"0123456789", "abcdef", "s"}}
	// fits
	if got := tb.Widths(rows, 100); !slices.Equal(got, []int{10, 6, 1}) {
		t.Fatalf("fits: %v", got)
	}
	// the Hide column goes first, whole
	if got := tb.Widths(rows, 12); !slices.Equal(got, []int{10, 0, 1}) {
		t.Fatalf("hide: %v", got)
	}
	// then N shrinks, not below Min
	if got := tb.Widths(rows, 8); !slices.Equal(got, []int{6, 0, 1}) {
		t.Fatalf("shrink: %v", got)
	}
	if got := tb.Widths(rows, 3); !slices.Equal(got, []int{4, 0, 1}) {
		t.Fatalf("min: %v", got)
	}
}

func TestTableShrinkOnlyAsMuchAsNeeded(t *testing.T) {
	tb := Table{Gap: "  ", Columns: []Column{
		{Title: "N", Shrink: 1, Min: 3},
		{Title: "B", Shrink: 2, Min: 3},
	}}
	rows := [][]string{{"0123456789", "abcdefghij"}}
	if got := tb.Widths(rows, 20); !slices.Equal(got, []int{8, 10}) {
		t.Fatalf("got %v", got)
	}
	if got := tb.Widths(rows, 12); !slices.Equal(got, []int{3, 7}) {
		t.Fatalf("got %v", got)
	}
}

func TestCellAlignment(t *testing.T) {
	if got := Cell("ab", 5, Right); got != "   ab" {
		t.Errorf("right = %q", got)
	}
	if got := Cell("ab", 5, Left); got != "ab   " {
		t.Errorf("left = %q", got)
	}
	if got := Cell("abcdef", 4, Right); got != "abc…" {
		t.Errorf("cut = %q", got)
	}
}

// Every column starts at the same screen column on every row, whatever the
// length of the cells: short, long, wide characters and an empty cell.
func TestTableColumnsStartAtTheSameScreenColumn(t *testing.T) {
	tb := Table{Columns: []Column{{Title: "Name"}, {Title: "Branch"}, {Title: "N", Align: Right}}, Gap: "  "}
	rows := [][]string{
		{"a", "main", "1"},
		{"a-much-longer-name", "x", "22"},
		{"日本語の名前", "", "333"},
	}
	w := tb.Widths(rows, 100)
	for _, r := range rows {
		line := tb.Row(r, w)
		if r[1] != "" {
			if got := lipgloss.Width(line[:strings.Index(line, r[1])]); got != w[0]+2 {
				t.Errorf("branch of %q starts at %d, want %d", line, got, w[0]+2)
			}
		}
		if got := lipgloss.Width(line); got != w[0]+2+w[1]+2+w[2] {
			t.Errorf("row %q is %d wide", line, got)
		}
	}
}

func TestTableRowNeverEndsInSpaces(t *testing.T) {
	tb := Table{Columns: []Column{{Title: "A"}, {Title: "N", Align: Right}}, Gap: "  "}
	w := []int{5, 4}
	if got := tb.Row([]string{"ab", ""}, w); got != "ab" {
		t.Errorf("empty right-aligned last cell: %q", got)
	}
	// a non-empty right-aligned cell keeps its left padding
	if got := tb.Row([]string{"ab", "7"}, w); got != "ab        7" {
		t.Errorf("right-aligned last cell: %q", got)
	}
}

func TestTableTotalIsTheDrawnWidth(t *testing.T) {
	tb := Table{Columns: []Column{{}, {}, {}}, Gap: "  "}
	if got := tb.Total([]int{5, 0, 3}); got != 10 {
		t.Errorf("total = %d, want 10", got)
	}
	if got := tb.Total([]int{0, 0, 3}); got != 3 {
		t.Errorf("total = %d, want 3", got)
	}
	if got := tb.Total([]int{0, 0, 0}); got != 0 {
		t.Errorf("total = %d, want 0", got)
	}
}

func TestTableHideWithMinShrinksThenDrops(t *testing.T) {
	tb := Table{Gap: " ", Columns: []Column{{}, {Hide: true, Min: 4, Shrink: 1}}}
	rows := [][]string{{"aaaa", "bbbbbbbbbb"}}
	if got, want := tb.Widths(rows, 12), []int{4, 7}; !slices.Equal(got, want) {
		t.Errorf("widths = %v, want %v", got, want)
	}
	if got, want := tb.Widths(rows, 9), []int{4, 4}; !slices.Equal(got, want) {
		t.Errorf("at Min: widths = %v, want %v", got, want)
	}
	if got, want := tb.Widths(rows, 8), []int{4, 0}; !slices.Equal(got, want) {
		t.Errorf("below Min: widths = %v, want %v", got, want)
	}
}
