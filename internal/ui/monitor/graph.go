package monitor

import (
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"

	"github.com/dursunkoc/jenktui/internal/jenkins"
	"github.com/dursunkoc/jenktui/internal/ui/widgets"
)

// graphOpts are the drawing options of the Stage Graph.
type graphOpts struct {
	Width      int       // columns the graph may use; 0 = no limit
	Connectors bool      // draw the │ line between stages (dropped when space is short)
	Now        time.Time // the running stage's elapsed time is Now minus its StartTime
	// FoldBranches folds the finished successful branches of a stage with
	// more than foldOver branches into one "✔ N more succeeded" line (the
	// list does; the Details view draws every branch).
	FoldBranches bool
}

// foldOver is the branch count above which a list folds finished branches.
const foldOver = 6

// graphLine is one line of a drawn Stage Graph.
type graphLine struct {
	Text    string // styled, already fitted to Width, no trailing spaces
	Path    []int  // index path of the stage ([i]), branch ([i j]) or chain stage ([i j k]); nil for a connector line
	Running bool   // the line is a running stage, branch or chain stage
}

// graphTable lays out the graph: the name cell (node, connector and indent
// inside it) and a right-aligned duration. When the width runs out the
// durations go first, then names are cut with "…".
var graphTable = widgets.Table{Gap: "  ", Columns: []widgets.Column{
	{Min: 4, Shrink: 2},
	{Align: widgets.Right, Hide: true, Shrink: 1},
}}

// stageGraph draws stages as a vertical Stage Graph: one node per stage,
// a connector between stages (when o.Connectors), each stage's parallel
// branches stacked under it and a branch's chain of stages nested under the
// branch. The node, connector and duration columns line up on every line.
// The list and the Details view both draw through it.
func (m *model) stageGraph(stages []jenkins.Stage, o graphOpts) []graphLine {
	type row struct {
		cells []string
		line  graphLine
	}
	var rows []row
	add := func(name, dur string, path []int, running bool) {
		rows = append(rows, row{[]string{name, dur}, graphLine{Path: path, Running: running}})
	}
	for i, s := range stages {
		if i > 0 && o.Connectors {
			add(m.stageStyle(stages[i-1].Status).Render("│"), "", nil, false)
		}
		st := m.stageStyle(s.Status)
		name := st.Render(nodeGlyph(s.Status)+"─") + " " + m.stageName(s)
		add(name, m.stageDur(s, o.Now), []int{i}, s.Status == jenkins.StageRunning)
		branches := drawnChildren(stageDepth, s)
		drawn := foldBranches(s.Children, branches)
		if !o.FoldBranches {
			drawn = drawn[:0]
			for _, j := range branches {
				drawn = append(drawn, drawnBranch{index: j})
			}
		}
		for n, d := range drawn {
			tee, pipe := "├─ ", "│  "
			if n == len(drawn)-1 {
				tee, pipe = "└─ ", "   "
			}
			if d.folded > 0 {
				add(st.Render(tee)+m.stageStyle(jenkins.StageSuccess).Render(icon(jenkins.StageSuccess))+" "+m.th.MutedTxt.Render(fmt.Sprintf("%d more succeeded", d.folded)), "", nil, false)
				continue
			}
			j := d.index
			b := s.Children[j]
			add(st.Render(tee)+m.branchName(b), m.stageDur(b, o.Now), []int{i, j}, b.Status == jenkins.StageRunning)
			for _, k := range drawnChildren(branchDepth, b) {
				c := b.Children[k]
				add(st.Render(pipe)+m.branchName(c), m.stageDur(c, o.Now), []int{i, j, k}, c.Status == jenkins.StageRunning)
			}
		}
	}
	cells := make([][]string, len(rows))
	for i, r := range rows {
		cells[i] = r.cells
	}
	avail := o.Width
	if avail <= 0 {
		avail = 1 << 20
	}
	w := graphTable.Widths(cells, avail)
	out := make([]graphLine, len(rows))
	for i, r := range rows {
		r.line.Text = graphTable.Row(r.cells, w)
		out[i] = r.line
	}
	return out
}

// Depths of the graph for drawnAt and drawnChildren: the depth of the parent
// whose children are asked about.
const (
	stageDepth  = 1 // a top-level stage: its children are branches
	branchDepth = 2 // a branch: its children are the chain of stages in it
)

// drawnAt reports whether child is drawn under a parent that sits depth
// levels down the graph (stageDepth, branchDepth): a stage's Parallel
// children are its branches, a branch's other children its chain.
func drawnAt(depth int, child jenkins.Stage) bool { return child.Parallel == (depth == stageDepth) }

// drawnChildren is the traversal rule of the graph, in one place: the indexes
// of the children of parent (at depth) that are drawn, in order.
func drawnChildren(depth int, parent jenkins.Stage) []int {
	var out []int
	for i, c := range parent.Children {
		if drawnAt(depth, c) {
			out = append(out, i)
		}
	}
	return out
}

// drawnBranch is one line under a stage: the branch at index, or, when folded
// is above zero, the line that stands for that many folded branches.
type drawnBranch struct {
	index  int
	folded int
}

// foldBranches turns the drawn branch indexes of a stage into its lines. A
// stage with more than foldOver branches shows its successful ones as one
// "N more succeeded" line, put where the first of them was.
func foldBranches(branches []jenkins.Stage, drawn []int) []drawnBranch {
	out := make([]drawnBranch, 0, len(drawn))
	if len(drawn) <= foldOver {
		for _, j := range drawn {
			out = append(out, drawnBranch{index: j})
		}
		return out
	}
	foldAt, folded := -1, 0
	for _, j := range drawn {
		if branches[j].Status == jenkins.StageSuccess {
			if folded == 0 {
				foldAt = len(out)
				out = append(out, drawnBranch{})
			}
			folded++
			continue
		}
		out = append(out, drawnBranch{index: j})
	}
	if folded > 0 {
		out[foldAt].folded = folded
	}
	return out
}

// stageName is a stage's name, bold while it runs, with the paused text.
func (m *model) stageName(s jenkins.Stage) string {
	switch s.Status {
	case jenkins.StageRunning:
		return lipgloss.NewStyle().Bold(true).Render(s.Name)
	case jenkins.StagePaused:
		return s.Name + " " + m.th.WarnTxt.Render("waiting for input")
	}
	return s.Name
}

// branchName is a branch (or chain stage) with its state icon.
func (m *model) branchName(s jenkins.Stage) string {
	t := m.stageStyle(s.Status).Render(icon(s.Status)) + " " + s.Name
	if s.Status == jenkins.StagePaused {
		t += " " + m.th.WarnTxt.Render("waiting for input")
	}
	return t
}

// stageDur is the muted duration cell: the final time of a finished stage,
// the elapsed time of the running one, nothing for one that has not run.
func (m *model) stageDur(s jenkins.Stage, now time.Time) string {
	d := s.Duration
	if s.Status == jenkins.StageRunning && !s.StartTime.IsZero() && !now.IsZero() {
		d = now.Sub(s.StartTime)
	}
	if d <= 0 {
		return ""
	}
	return m.th.MutedTxt.Render(fmtDur(d))
}

// nodeGlyph is the node shape of a stage; the shapes alone tell the states
// apart without colour (success and unstable share one, as colour is the
// only difference the spec draws between them).
func nodeGlyph(s jenkins.StageStatus) string {
	switch s {
	case jenkins.StageSuccess, jenkins.StageUnstable:
		return "●"
	case jenkins.StageRunning:
		return "◉"
	case jenkins.StageFailed:
		return "✘"
	case jenkins.StagePaused:
		return "⏸"
	case jenkins.StageAborted:
		return "⊘"
	case jenkins.StageNotExecuted:
		return "○"
	}
	return "?"
}

// stageStyle is the colour of a stage's node, icon and the connector below it.
func (m *model) stageStyle(s jenkins.StageStatus) lipgloss.Style {
	switch s {
	case jenkins.StageSuccess:
		return lipgloss.NewStyle().Foreground(m.th.OK)
	case jenkins.StageRunning:
		return lipgloss.NewStyle().Foreground(m.th.Running)
	case jenkins.StageFailed:
		return m.th.FailTxt
	case jenkins.StageUnstable, jenkins.StagePaused:
		return m.th.WarnTxt
	}
	return m.th.MutedTxt
}

// stageSummary is "<running stage> · <k> of <n>" for the Note column of a
// running build that is not under the cursor; "" without a running stage.
func (m *model) stageSummary(stages []jenkins.Stage) string {
	for i, s := range stages {
		if s.Status == jenkins.StageRunning {
			return fmt.Sprintf("%s · %d of %d", strings.TrimSpace(s.Name), i+1, len(stages))
		}
	}
	return ""
}
