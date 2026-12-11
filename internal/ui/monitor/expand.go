package monitor

import (
	"github.com/charmbracelet/bubbles/key"
	tea "github.com/charmbracelet/bubbletea"
)

// Expand and collapse: each job in the list can show its Stage Graph under
// its row. A job is collapsed until the user expands it with →; ← collapses
// it again. Several jobs can be expanded at once.
var (
	keyExpand   = key.NewBinding(key.WithKeys("right"), key.WithHelp("→", "expand stages"))
	keyCollapse = key.NewBinding(key.WithKeys("left"), key.WithHelp("←", "collapse stages"))
)

// Markers in front of the job name, in the Pipeline cell. ASCII on purpose:
// the cursor mark that leads every row is ▸, and a triangle here would be
// taken for it.
const (
	markCollapsed = "+"
	markExpanded  = "-"
)

// expandable reports whether a build can show a Stage Graph: a running build
// with stages, or a finished build that is not successful and has (or can
// still be asked for) stages. Queued builds, successful builds and builds
// without stage information cannot.
func (s runState) expandable() bool {
	if s.num == 0 {
		return false
	}
	switch s.phase {
	case phRunning:
		return len(s.stages) > 0
	case phFinished:
		return !s.success() && !s.noStages
	}
	return false
}

// expanded reports whether the user has the build's Stage Graph open. The
// choice belongs to a build number: a new build of the job starts collapsed.
func (m *model) expanded(st runState) bool {
	n, ok := m.open[st.run.Job]
	return ok && n == st.num && st.expandable()
}

// marker is the Pipeline cell's lead: the expand/collapse marker, or blanks
// of the same width so names line up on every row. The lead is only there
// while some job in the list can be expanded (allCells), so a list of
// successful builds keeps its full width.
func (m *model) marker(st runState) string {
	switch {
	case !st.expandable():
		return "  "
	case m.expanded(st):
		return m.th.MutedTxt.Render(markExpanded) + " "
	}
	return m.th.MutedTxt.Render(markCollapsed) + " "
}

// expandKey handles → and ← on the row under the cursor. Expanding a failed
// build whose stages are not fetched yet fetches them.
func (m *model) expandKey(expand bool) tea.Cmd {
	i := m.selected()
	if i < 0 || !m.runs[i].expandable() {
		return nil
	}
	st := m.runs[i]
	if !expand {
		delete(m.open, st.run.Job)
		return nil
	}
	if m.open == nil {
		m.open = map[string]int{}
	}
	m.open[st.run.Job] = st.num
	return m.detailStages()
}
