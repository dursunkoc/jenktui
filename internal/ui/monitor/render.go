package monitor

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/dursunkoc/jenktui/internal/jenkins"
	"github.com/dursunkoc/jenktui/internal/ui/core"
	"github.com/dursunkoc/jenktui/internal/ui/widgets"
)

// View is the body; an open confirm prompt takes its last line.
func (m *model) View() string {
	v := m.body()
	if m.confirm == nil {
		return v
	}
	rows := strings.Split(v, "\n")
	if m.h > 0 {
		for len(rows) < m.h {
			rows = append(rows, "")
		}
		rows = rows[:m.h-1]
	}
	return strings.Join(append(rows, m.fit(m.th.Selected.Render(m.confirm.text)+" "+m.th.MutedTxt.Render("y/n"))), "\n")
}

func (m *model) body() string {
	if m.overlay != nil {
		return m.overlay.view(m.w, m.h)
	}
	if m.log != nil {
		return m.logView()
	}
	if len(m.runs) == 0 {
		return m.th.NoticeView("Nothing to monitor", "This collection has no jobs. esc to go back.")
	}
	if m.load.Active() && m.unpolled() {
		text := "Loading builds…"
		if m.name != "" {
			text = "Loading " + m.name + "…"
		}
		return m.load.Modal(text, m.w, m.h)
	}
	vis := m.visible()
	if len(vis) == 0 {
		return m.th.NoticeView(fmt.Sprintf("All %d jobs succeeded", len(m.runs)), "Press s to show them, esc to go back.")
	}
	if m.details {
		return m.detailView()
	}
	cells := m.allCells()
	cw := m.widthsOf(cells)
	// The list is a flat run of lines so it can scroll by line: one line per
	// build, and the Stage Graph under every expanded build. The cursor
	// build's graph gets what is left of the screen after the other lines;
	// over it, its connector lines are dropped.
	blocks := make([][]string, len(vis))
	others := 0
	for vi, i := range vis {
		blocks[vi] = []string{m.rowAt(vi, i, cells[i], cw)}
		if vi != m.cursor {
			g, _ := m.graphFor(i, 0)
			blocks[vi] = append(blocks[vi], g...)
		}
		if vi != m.cursor {
			others += len(blocks[vi])
		}
	}
	budget := 0
	if m.h > 0 {
		budget = m.h - 2 - others - 1
	}
	var all []string
	cursorLine, graphEnd, focus := 0, 0, -1
	for vi, i := range vis {
		if vi == m.cursor {
			cursorLine = len(all)
			g, f := m.graphFor(i, budget)
			if f >= 0 {
				focus = len(all) + 1 + f
			}
			blocks[vi] = append(blocks[vi], g...)
		}
		all = append(all, blocks[vi]...)
		if vi == m.cursor {
			graphEnd = len(all)
		}
	}
	// Window the lines so the cursor build stays visible (one line is the
	// blank line under the title; the status line is the Subtitle). A graph
	// taller than that scrolls to keep its running stage in view.
	avail := m.h - 2
	start := 0
	if m.h > 0 {
		for start < cursorLine && graphEnd-start > avail {
			start++
		}
		if focus >= start+avail {
			start = min(focus+2, graphEnd-1) - avail + 1
		}
	}
	out := []string{"", m.fit("  " + m.th.MutedTxt.Render(runTable.Header(cw)))}
	out = append(out, all[start:]...)
	if m.h > 0 && len(out) > m.h {
		out = out[:m.h]
	}
	return strings.Join(out, "\n")
}

// header is the filter line above the list.
// Subtitle is the status line shown on the title row while the runs list is
// on screen (not over the details view, a notice or the first-load modal).
func (m *model) Subtitle() string {
	if m.noticeShown() {
		return m.notice
	}
	if len(m.runs) == 0 || m.details || m.log != nil || m.load.Active() && m.unpolled() || len(m.visible()) == 0 {
		return ""
	}
	return m.header()
}

func (m *model) header() string {
	h := m.baseHeader()
	// The spinner is for the first load and for R; automatic polls stay quiet.
	if m.load.Active() && (m.manual || m.modal) {
		h += " · " + m.load.View("refreshing…")
	}
	return h
}

// unpolled reports whether no row has a result yet (the first cycle is in flight).
func (m *model) unpolled() bool {
	for _, r := range m.runs {
		if r.phase != phUnpolled {
			return false
		}
	}
	return true
}

func (m *model) baseHeader() string {
	ok, remaining := 0, 0
	for _, r := range m.runs {
		if r.success() {
			ok++
		} else {
			remaining++
		}
	}
	if m.hideSuccess {
		return fmt.Sprintf("hiding %d successful (s to show) · %d remaining", ok, remaining)
	}
	return fmt.Sprintf("showing all (s to hide successful) · %d remaining", remaining)
}

func lines(bs [][]string) (n int) {
	for _, b := range bs {
		n += len(b)
	}
	return
}

// availW is the screen width for table layout; unknown (0) means no limit.
func (m *model) availW() int {
	if m.w <= 0 {
		return 1 << 20
	}
	return m.w
}

func (m *model) fit(s string) string {
	if m.w <= 0 {
		return s
	}
	return ansi.Truncate(s, m.w, "…")
}

// runTable lays out the run rows: Status, Pipeline, Build, Duration, Age,
// History, Note. When the row does not fit, the note is cut down to 8 columns
// (below that it is hidden), then the history is hidden, then the Pipeline
// shrinks to 12.
var runTable = widgets.Table{Gap: "  ", Columns: []widgets.Column{
	{Title: "Status"},
	{Title: "Pipeline", Min: 12, Shrink: 3},
	{Title: "Build", Align: widgets.Right},
	{Title: "Duration", Align: widgets.Right},
	{Title: "Age", Align: widgets.Right},
	{Title: "History", Hide: true, Shrink: 2},
	{Title: "Note", Hide: true, Min: 8, Shrink: 1},
}}

// cells are the table cells of one run, styled; empty ones stay blank.
func (m *model) cells(st runState, pad string) []string {
	c := make([]string, 7)
	c[0], c[1] = m.badge(st), pad+m.jobName(st.run.Job)
	if st.num > 0 {
		c[2] = fmt.Sprintf("#%d", st.num)
	}
	if d, ok := m.elapsed(st); ok {
		c[3] = m.th.MutedTxt.Render(m.durText(st, d))
	}
	if t := m.ageText(st); t != "" {
		c[4] = m.th.MutedTxt.Render(t)
	}
	c[5] = m.dots(st)
	if t := m.note(st); t != "" {
		c[6] = m.th.MutedTxt.Render(t)
	}
	return c
}

// allCells are the cells of every run, computed once per render.
func (m *model) allCells() [][]string {
	rows := make([][]string, len(m.runs))
	room := slices.ContainsFunc(m.runs, runState.expandable)
	for i, st := range m.runs {
		pad := ""
		if room {
			pad = m.marker(st)
		}
		rows[i] = m.cells(st, pad)
		// A collapsed running build summarises its stages in the Note
		// column; an expanded one draws its graph instead.
		if st.phase == phRunning && st.pollErr == nil && !m.expanded(st) {
			if t := m.stageSummary(st.stages); t != "" {
				rows[i][6] = m.th.MutedTxt.Render(t)
			}
		}
	}
	return rows
}

// widthsOf sizes the columns over every run (not only the visible ones).
func (m *model) widthsOf(rows [][]string) []int {
	avail := 1 << 20
	if m.w > 0 {
		avail = m.w - 2
	}
	return runTable.Widths(rows, avail)
}

func (m *model) colWidths() []int { return m.widthsOf(m.allCells()) }

// block is run i drawn on its own (the widths come from all runs).
func (m *model) block(vi, i int) []string {
	cells := m.allCells()
	return m.blockAt(vi, i, cells[i], m.widthsOf(cells))
}

// blockAt is run i's row, with its Stage Graph under it when it is expanded
// (drawn with connectors and without a height limit).
func (m *model) blockAt(vi, i int, cells []string, w []int) []string {
	g, _ := m.graphFor(i, 0)
	return append([]string{m.rowAt(vi, i, cells, w)}, g...)
}

// rowAt is the one-line row of run i.
func (m *model) rowAt(vi, i int, cells []string, w []int) string {
	cur := "  "
	if vi == m.cursor {
		cur = m.th.Selected.Render("▸ ")
	}
	return m.fit(cur + runTable.Row(cells, w))
}

// graphFor is the Stage Graph lines of run i, indented 4 columns, and the
// index of its first running line (-1 if none). budget is the lines it may
// take (0 = no limit): over it, the connector lines are dropped.
func (m *model) graphFor(i, budget int) ([]string, int) {
	st := m.runs[i]
	if !m.expanded(st) || len(st.stages) == 0 {
		return nil, -1
	}
	o := graphOpts{Connectors: true, FoldBranches: true, Now: m.deps.Now()}
	if m.w > 0 {
		o.Width = max(m.w-4, 1)
	}
	g := m.stageGraph(st.stages, o)
	if budget > 0 && len(g) > budget {
		o.Connectors = false
		g = m.stageGraph(st.stages, o)
	}
	out, focus := make([]string, len(g)), -1
	for n, l := range g {
		out[n] = m.fit("    " + l.Text)
		if focus < 0 && l.Running {
			focus = n
		}
	}
	return out, focus
}

func (m *model) note(st runState) string {
	switch st.phase {
	case phFailedStart:
		return "failed to start: " + errText(st.run.Err)
	case phLeftQueue:
		return "left queue"
	case phQueued:
		return st.why
	case phNotBuilt:
		return "never built"
	case phMissing:
		return "no longer in the catalog"
	}
	if st.why != "" {
		return st.why
	}
	if st.pollErr != nil {
		return "poll error: " + errText(st.pollErr)
	}
	return ""
}

func errText(err error) string {
	if err == nil {
		return "unknown error"
	}
	return strings.ReplaceAll(err.Error(), "\n", " ")
}

func (m *model) badge(st runState) string {
	switch st.phase {
	case phFailedStart:
		return m.th.Badge(core.StatusFailed)
	case phLeftQueue:
		return m.th.Badge(core.StatusUnknown)
	case phQueued:
		return m.th.Badge(core.StatusQueued)
	case phMissing:
		return m.th.Badge(core.StatusMissing)
	case phNotBuilt:
		return lipgloss.NewStyle().Bold(true).Foreground(m.th.Muted).Render("● NOT BUILT")
	case phUnpolled:
		return lipgloss.NewStyle().Foreground(m.th.Muted).Render("● …")
	case phRunning:
		return m.th.Badge(core.StatusRunning)
	}
	switch st.result {
	case "SUCCESS":
		return m.th.Badge(core.StatusSuccess)
	case "FAILURE":
		return m.th.Badge(core.StatusFailed)
	case "UNSTABLE":
		return m.th.Badge(core.StatusUnstable)
	case "ABORTED":
		return m.th.Badge(core.StatusAborted)
	}
	return lipgloss.NewStyle().Bold(true).Foreground(m.th.Muted).Render("● " + strings.ToUpper(st.result))
}

// elapsed is time running (live) or the final duration (finished).
func (m *model) elapsed(st runState) (time.Duration, bool) {
	switch st.phase {
	case phFinished:
		if st.build.Duration > 0 {
			return st.build.Duration, true
		}
	case phRunning:
		if !st.build.Timestamp.IsZero() {
			return m.deps.Now().Sub(st.build.Timestamp), true
		}
		return m.deps.Now().Sub(m.since(st)), true
	case phQueued:
		return m.deps.Now().Sub(m.since(st)), true
	}
	return 0, false
}

// since is when the run was added to the monitor.
func (m *model) since(st runState) time.Time {
	if st.at.IsZero() {
		return m.triggered
	}
	return st.at
}

func fmtDur(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	s := int(d.Round(time.Second) / time.Second)
	switch {
	case s >= 3600:
		return fmt.Sprintf("%dh%02dm", s/3600, s%3600/60)
	case s >= 60:
		return fmt.Sprintf("%dm%02ds", s/60, s%60)
	}
	return fmt.Sprintf("%ds", s)
}

func icon(s jenkins.StageStatus) string {
	switch s {
	case jenkins.StageSuccess:
		return "✔"
	case jenkins.StageFailed:
		return "✘"
	case jenkins.StageRunning:
		return "⟳"
	case jenkins.StagePaused:
		return "⏸"
	case jenkins.StageAborted:
		return "⊘"
	case jenkins.StageUnstable:
		return "⚠"
	case jenkins.StageNotExecuted:
		return "○"
	}
	return "?"
}

func (m *model) detailView() string {
	st := m.runs[m.selected()]
	head := []string{m.fit(m.badge(st) + "  " + m.jobName(st.run.Job) + numSuffix(st))}
	if t := m.note(st); t != "" {
		head = append(head, m.fit(m.th.MutedTxt.Render(t)))
	}
	for _, l := range m.detailHeader(st) {
		head = append(head, m.fit(l))
	}
	head = append(head, "")
	switch {
	case len(st.stages) > 0:
		head = append(head, m.detailGraph(st, len(head))...)
	case st.noStages:
		head = append(head, m.th.MutedTxt.Render("No pipeline stages for this job."))
	case st.success():
		head = append(head, m.th.MutedTxt.Render("Stages are not fetched for successful builds."))
	default:
		head = append(head, m.th.MutedTxt.Render("No stage information yet."))
	}
	if m.h > 0 && len(head) > m.h {
		head = head[:m.h]
	}
	return strings.Join(head, "\n")
}

// detailGraph is the Stage Graph lines of the Details view of st, below the
// used lines of the header. When the graph does not fit the lines left, the
// connector lines are dropped first (one line per stage); when it still does
// not fit, a window around the highlighted stage is shown, with a muted
// "↑ n more" / "↓ n more" line at an edge that hides stages. The hint lines
// come from the same budget and are not selectable.
func (m *model) detailGraph(st runState, used int) []string {
	o := graphOpts{Connectors: true, Now: m.deps.Now(), Width: max(m.availW()-2, 1)}
	g := m.stageGraph(st.stages, o)
	avail := 1 << 20
	if m.h > 0 {
		avail = max(m.h-used, 1)
	}
	if len(g) > avail {
		o.Connectors = false
		g = m.stageGraph(st.stages, o)
	}
	paths := stagePaths(st.stages)
	lines, cur := make([]string, len(g)), 0
	for n, l := range g {
		isCur := l.Path != nil && m.stageCur < len(paths) && slices.Equal(l.Path, paths[m.stageCur])
		if isCur {
			cur = n
		}
		lines[n] = m.fit(m.detailLine(l.Text, isCur))
	}
	if len(lines) <= avail {
		return lines
	}
	off, vis := scrollWindow(len(lines), avail, cur)
	out := make([]string, 0, avail)
	if off > 0 {
		out = append(out, m.fit(m.th.MutedTxt.Render(fmt.Sprintf("  ↑ %d more", off))))
	}
	out = append(out, lines[off:off+vis]...)
	if below := len(lines) - off - vis; below > 0 {
		out = append(out, m.fit(m.th.MutedTxt.Render(fmt.Sprintf("  ↓ %d more", below))))
	}
	return out
}

// scrollWindow picks the part of n lines (n > avail) shown in avail lines
// around line cur: the first line off and the number of lines vis, leaving
// room in avail for a hint line at each edge that hides lines. cur is always
// inside the window.
func scrollWindow(n, avail, cur int) (off, vis int) {
	if avail < 3 {
		// no room for hints: just keep the cursor line in view
		vis = avail
		return min(max(cur-vis+1, 0), n-vis), vis
	}
	if cur < avail-1 { // top: only a "↓" hint
		return 0, avail - 1
	}
	if cur >= n-(avail-1) { // bottom: only a "↑" hint
		return n - (avail - 1), avail - 1
	}
	vis = avail - 2
	off = min(max(cur-vis/2, 1), n-vis-1)
	return off, vis
}

func numSuffix(st runState) string {
	if st.num > 0 {
		return fmt.Sprintf(" #%d", st.num)
	}
	return ""
}

// detailLine is one Stage Graph line of the Details view, with the stage
// marker in front of the highlighted row.
func (m *model) detailLine(text string, cur bool) string {
	lead := "  "
	if cur {
		lead = m.th.Selected.Render("▸ ")
	}
	return lead + text
}

// jobName is how job is shown: from SetNames when known, otherwise relative
// to the Parent Job.
func (m *model) jobName(job string) string {
	if n, ok := m.names[job]; ok {
		return n.Render(m.th)
	}
	return core.RelName(job, m.deps.Parent)
}

// initHooks is where lane MD registers its detail sections; newBase calls it.
func (m *model) initHooks() { m.addDetailSection(m.contextLines) }
