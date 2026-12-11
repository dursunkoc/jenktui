package trigger

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/dursunkoc/jenktui/internal/jenkins"
)

// colOf is the screen column where sub starts in line, or -1.
func colOf(line, sub string) int {
	i := strings.Index(line, sub)
	if i < 0 {
		return -1
	}
	return lipgloss.Width(line[:i])
}

func TestPresetChoiceColumnsAlignWithWideNames(t *testing.T) {
	st := &fakeStore{data: pm{
		"team/a": {"日本語の名前": {"ENV": "1"}, "a": {"ENV": "1"}, "a-much-longer-preset-name": {"ENV": "1"}},
		"team/b": {"a": {"ENV": "1"}},
		"team/c": {"a-much-longer-preset-name": {"ENV": "1"}},
	}}
	h := startWith(t, threeJobs(st), "team/a", "team/b", "team/c")
	var cols []int
	for _, l := range strings.Split(h.view(), "\n") {
		if c := colOf(l, " of 3 jobs"); c >= 0 {
			cols = append(cols, c)
			if w := lipgloss.Width(l); w > 100 {
				t.Errorf("row overshoots: %d: %q", w, l)
			}
		}
	}
	if len(cols) != 3 {
		t.Fatalf("want 3 preset rows, got %d:\n%s", len(cols), h.view())
	}
	// "N of 3 jobs" is right-aligned, so its end (and so its start) is fixed.
	for _, c := range cols {
		if c != cols[0] {
			t.Fatalf("count column moves: %v\n%s", cols, h.view())
		}
	}
}

func TestPresetChoiceLongNameCutAtScreenEdge(t *testing.T) {
	st := &fakeStore{data: pm{
		"team/a": {strings.Repeat("宽", 60): {"ENV": "1"}},
		"team/b": {"x": {"ENV": "1"}},
	}}
	h := startWith(t, threeJobs(st), "team/a", "team/b")
	h.send(tea.WindowSizeMsg{Width: 40, Height: 40})
	for _, l := range strings.Split(h.view(), "\n") {
		if w := lipgloss.Width(l); w > 40 {
			t.Errorf("line %d columns wide: %q", w, l)
		}
	}
	h.wantView("…")
}

func TestSummaryEqualsSignsAlignAndLongValuesCut(t *testing.T) {
	defs := []jenkins.ParamDef{
		{Name: "A", Type: "string"}, {Name: "名前です", Type: "string"},
		{Name: "LONGER_NAME", Type: "string"}, {Name: "E", Type: "string", Default: "d"},
	}
	st := &fakeStore{data: pm{"app": {"p": {
		"A": "1", "名前です": "日本語", "LONGER_NAME": strings.Repeat("v", 300), "E": "",
	}}}}
	d := Deps{Client: fakeClient{defs: map[string][]jenkins.ParamDef{"app": defs}}, Presets: st}
	h := startWith(t, d, "app")
	h.keys("down", "enter")
	h.wantView("Ready to trigger")
	var cols []int
	for _, l := range strings.Split(h.view(), "\n") {
		if c := colOf(l, " = "); c >= 0 && strings.HasPrefix(l, "  ") {
			cols = append(cols, c)
			if w := lipgloss.Width(l); w > 100 {
				t.Errorf("summary line overshoots: %d", w)
			}
		}
	}
	if len(cols) != 4 {
		t.Fatalf("want 4 lines, got %v:\n%s", cols, h.view())
	}
	for _, c := range cols {
		if c != cols[0] {
			t.Fatalf("= moves: %v\n%s", cols, h.view())
		}
	}
	h.wantView("…")
}
