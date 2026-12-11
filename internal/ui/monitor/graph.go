package monitor

import (
	"fmt"
	"slices"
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
	Path    []int  // index path of the stage ([i]) or of a nested one ([i j], [i j k], ...); nil for a connector line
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
// a connector between stages (when o.Connectors), each stage's children
// stacked under it (Parallel children are its branches, the others stages
// nested in it) and a child's own children nested under it, one level deeper.
// Every stage of the tree is drawn. The node, connector and duration columns line up on every line.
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
	// chain draws the children of s (at path), each as a line under prefix
	// with its own children one level deeper.
	var chain func(s jenkins.Stage, path []int, prefix string)
	chain = func(s jenkins.Stage, path []int, prefix string) {
		for k, c := range s.Children {
			p := append(slices.Clone(path), k)
			add(prefix+m.branchName(c), m.stageDur(c, o.Now), p, c.Status == jenkins.StageRunning)
			chain(c, p, prefix+"  ")
		}
	}
	for i, s := range stages {
		if i > 0 && o.Connectors {
			add(m.stageStyle(stages[i-1].Status).Render("│"), "", nil, false)
		}
		st := m.stageStyle(s.Status)
		name := st.Render(nodeGlyph(s.Status)+"─") + " " + m.stageName(s)
		add(name, m.stageDur(s, o.Now), []int{i}, s.Status == jenkins.StageRunning)
		drawn := foldBranches(s.Children)
		if !o.FoldBranches {
			drawn = drawn[:0]
			for j := range s.Children {
				drawn = append(drawn, drawnBranch{index: j})
			}
		}
		for n, d := range drawn {
			tee, pipe := "├─ ", "│  "
			last := n == len(drawn)-1
			if last {
				tee, pipe = "└─ ", "   "
			}
			if d.folded > 0 {
				add(st.Render(tee)+m.stageStyle(jenkins.StageSuccess).Render(icon(jenkins.StageSuccess))+" "+m.th.MutedTxt.Render(fmt.Sprintf("%d more succeeded", d.folded)), "", nil, false)
				continue
			}
			j := d.index
			c := s.Children[j]
			lead, under := st.Render(tee), st.Render(pipe)
			if !c.Parallel {
				// a stage nested in the stage hangs under it like a chain, and
				// its own children one level deeper
				lead, under = st.Render(pipe), st.Render(pipe)+"  "
			}
			add(lead+m.branchName(c), m.stageDur(c, o.Now), []int{i, j}, c.Status == jenkins.StageRunning)
			chain(c, []int{i, j}, under)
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

// drawnBranch is one line under a stage: the branch at index, or, when folded
// is above zero, the line that stands for that many folded branches.
type drawnBranch struct {
	index  int
	folded int
}

// foldBranches turns the children of a stage into its lines. A stage with
// more than foldOver children shows its successful branches as one
// "N more succeeded" line, put where the first of them was.
func foldBranches(children []jenkins.Stage) []drawnBranch {
	out := make([]drawnBranch, 0, len(children))
	if len(children) <= foldOver {
		for j := range children {
			out = append(out, drawnBranch{index: j})
		}
		return out
	}
	foldAt, folded := -1, 0
	for j, c := range children {
		if c.Parallel && c.Status == jenkins.StageSuccess {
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
