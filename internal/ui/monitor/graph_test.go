package monitor

import (
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/dursunkoc/jenktui/internal/jenkins"
	"github.com/dursunkoc/jenktui/internal/ui/core"
)

var graphNow = time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)

func graphStages() []jenkins.Stage {
	return []jenkins.Stage{
		{Name: "Provision", Status: jenkins.StageSuccess, Duration: 12 * time.Second},
		{Name: "Test", Status: jenkins.StageRunning, StartTime: graphNow.Add(-62 * time.Second), Children: []jenkins.Stage{
			{Name: "unit", Parallel: true, Status: jenkins.StageSuccess, Duration: 20 * time.Second},
			{Name: "integration", Parallel: true, Status: jenkins.StageRunning, StartTime: graphNow.Add(-42 * time.Second), Children: []jenkins.Stage{
				{Name: "setup", Status: jenkins.StageSuccess, Duration: 5 * time.Second},
				{Name: "run", Status: jenkins.StageRunning},
			}},
		}},
		{Name: "Deploy", Status: jenkins.StageNotExecuted},
	}
}

func graphText(lines []graphLine) []string {
	var out []string
	for _, l := range lines {
		out = append(out, ansi.Strip(l.Text))
	}
	return out
}

func TestGraphDrawsNodesBranchesAndChain(t *testing.T) {
	m := columnsModel(100)
	got := strings.Join(graphText(m.stageGraph(graphStages(), graphOpts{Width: 60, Connectors: true, Now: graphNow})), "\n")
	// a branch that is not the last keeps the │ down its chain
	st := graphStages()
	st[1].Children = append(st[1].Children, jenkins.Stage{Name: "lint", Parallel: true, Status: jenkins.StageNotExecuted})
	if g := graphText(m.stageGraph(st, graphOpts{Width: 60, Now: graphNow})); !strings.HasPrefix(g[4], "│  ✔ setup") || g[6] != "└─ ○ lint" {
		t.Fatalf("chain under a middle branch: %q", g)
	}
	want := strings.Join([]string{
		"●─ Provision        12s",
		"│",
		"◉─ Test           1m02s",
		"├─ ✔ unit           20s",
		"└─ ⟳ integration    42s",
		"   ✔ setup           5s",
		"   ⟳ run",
		"│",
		"○─ Deploy",
	}, "\n")
	if got != want {
		t.Fatalf("graph:\n%s\nwant:\n%s", got, want)
	}
}

func TestGraphLastBranchAndNoConnectors(t *testing.T) {
	m := columnsModel(100)
	st := []jenkins.Stage{{Name: "Test", Status: jenkins.StageRunning, Children: []jenkins.Stage{
		{Name: "a", Parallel: true, Status: jenkins.StageSuccess},
		{Name: "b", Parallel: true, Status: jenkins.StageFailed, Children: []jenkins.Stage{{Name: "c", Status: jenkins.StageFailed}}},
	}}, {Name: "Next", Status: jenkins.StageNotExecuted}}
	got := graphText(m.stageGraph(st, graphOpts{Width: 40, Now: graphNow}))
	want := []string{"◉─ Test", "├─ ✔ a", "└─ ✘ b", "   ✘ c", "○─ Next"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("got %q want %q", got, want)
	}
}

func TestGraphColumnsLineUp(t *testing.T) {
	m := columnsModel(100)
	st := graphStages()
	st[0].Name = "日本語ステージ"
	lines := m.stageGraph(st, graphOpts{Width: 60, Connectors: true, Now: graphNow})
	node := map[string]int{}
	var ends = map[int]bool{}
	for _, l := range lines {
		s := ansi.Strip(l.Text)
		if strings.HasSuffix(s, "s") && strings.ContainsAny(s, "0123456789") && l.Path != nil {
			ends[lipgloss.Width(s)] = true
		}
		// the node (or connector) column is the first column on every row
		r := []rune(s)
		node[string(r[0])]++
	}
	if len(ends) != 1 {
		t.Errorf("durations do not end in one column: %v\n%s", ends, strings.Join(graphText(lines), "\n"))
	}
	for g := range node {
		if !strings.Contains("●│◉├○└ ", g) {
			t.Errorf("unexpected first column glyph %q", g)
		}
	}
	for _, l := range lines {
		if strings.HasSuffix(ansi.Strip(l.Text), " ") {
			t.Errorf("trailing space: %q", ansi.Strip(l.Text))
		}
	}
}

func TestGraphMinWidthDropsDurationsBeforeCuttingNames(t *testing.T) {
	m := columnsModel(100)
	st := []jenkins.Stage{
		{Name: "Provision", Status: jenkins.StageSuccess, Duration: 12 * time.Second},
		{Name: "Test", Status: jenkins.StageRunning, StartTime: graphNow.Add(-62 * time.Second)},
	}
	// "●─ Provision" is 12 wide; with durations the table needs 12+2+5.
	got := graphText(m.stageGraph(st, graphOpts{Width: 14, Now: graphNow}))
	if strings.Join(got, "|") != "●─ Provision|◉─ Test" {
		t.Fatalf("durations dropped, names whole: %q", got)
	}
	got = graphText(m.stageGraph(st, graphOpts{Width: 8, Now: graphNow}))
	if got[0] != "●─ Prov…" {
		t.Fatalf("names cut only after durations: %q", got)
	}
	got = graphText(m.stageGraph(st, graphOpts{Width: core.MinWidth - 4, Now: graphNow}))
	for _, l := range got {
		if lipgloss.Width(l) > core.MinWidth-4 {
			t.Fatalf("line too wide at MinWidth: %q", l)
		}
	}
}

func TestGraphPausedAndShapesWithoutColour(t *testing.T) {
	m := columnsModel(100)
	st := []jenkins.Stage{
		{Name: "a", Parallel: true, Status: jenkins.StageSuccess}, {Name: "b", Status: jenkins.StageRunning},
		{Name: "c", Status: jenkins.StageNotExecuted}, {Name: "d", Status: jenkins.StageFailed},
		{Name: "e", Status: jenkins.StageUnstable}, {Name: "f", Status: jenkins.StagePaused},
		{Name: "g", Status: jenkins.StageAborted}, {Name: "h", Status: jenkins.StageUnknown},
	}
	got := graphText(m.stageGraph(st, graphOpts{Width: 60, Now: graphNow}))
	shapes := map[string]string{}
	for _, l := range got {
		r := []rune(l)
		g := string(r[0])
		// success and unstable share ● by spec; every other state has its own shape
		shapes[g] += string(r[3])
	}
	if len(shapes) != 7 || shapes["●"] != "ae" {
		t.Fatalf("shapes %v\n%s", shapes, strings.Join(got, "\n"))
	}
	if got[5] != "⏸─ f waiting for input" {
		t.Fatalf("paused row %q", got[5])
	}
}

func TestGraphPathsAndSelectable(t *testing.T) {
	m := columnsModel(100)
	lines := m.stageGraph(graphStages(), graphOpts{Width: 60, Connectors: true, Now: graphNow})
	n := 0
	for _, l := range lines {
		if l.Path != nil {
			n++
		}
	}
	if n != 7 || len(lines) != 9 {
		t.Fatalf("selectable %d of %d lines", n, len(lines))
	}
	if p := lines[5].Path; len(p) != 3 || p[0] != 1 || p[1] != 1 || p[2] != 0 {
		t.Fatalf("chain path %v", lines[5].Path)
	}
}

func graphListModel(w, h int) *model {
	m := columnsModel(w)
	m.h = h
	m.runs[0].phase, m.runs[0].result, m.runs[0].num = phRunning, "", 7
	m.runs[0].build = jenkins.Build{Number: 7, Building: true, Timestamp: graphNow.Add(-time.Minute)}
	m.runs[0].stages = graphStages()
	m.runs[1].stages = []jenkins.Stage{
		{Name: "Build", Status: jenkins.StageSuccess}, {Name: "Lint", Status: jenkins.StageSuccess},
		{Name: "Verify", Status: jenkins.StageRunning}, {Name: "Ship", Status: jenkins.StageNotExecuted},
		{Name: "Done", Status: jenkins.StageNotExecuted},
	}
	return m
}

func TestListShowsGraphOfExpandedBuildsAndNoteForCollapsed(t *testing.T) {
	m := graphListModel(120, 40)
	m.cursor = 0
	pressArrow(m, tea.KeyRight)
	v := ansi.Strip(m.body())
	for _, w := range []string{"●─ Provision", "◉─ Test", "○─ Deploy", "Verify · 3 of 5"} {
		if !strings.Contains(v, w) {
			t.Errorf("missing %q:\n%s", w, v)
		}
	}
	if strings.Contains(v, "Test · 2 of 3") {
		t.Errorf("the expanded build keeps its graph, not the Note summary:\n%s", v)
	}
	if strings.Contains(v, "●─ Build") {
		t.Errorf("only the expanded build draws a graph:\n%s", v)
	}
	// The graph stays where it is when the cursor moves on.
	m.cursor = 1
	v = ansi.Strip(m.body())
	if !strings.Contains(v, "◉─ Test") || !strings.Contains(v, "Verify · 3 of 5") || strings.Contains(v, "◉─ Verify") {
		t.Errorf("cursor on the second build:\n%s", v)
	}
}

func TestListDropsConnectorsThenScrolls(t *testing.T) {
	m := graphListModel(120, 40)
	m.cursor = 0
	pressArrow(m, tea.KeyRight)
	full := len(strings.Split(m.body(), "\n"))
	// 4 runs, graph 9 lines with connectors, 7 without. Header takes 2.
	m.h = 2 + 4 + 9 - 1 // one line short with connectors
	v := ansi.Strip(m.body())
	if strings.Contains(v, "│\n") || strings.Count(v, "\n")+1 > m.h {
		t.Fatalf("connectors dropped, graph fits (full=%d h=%d):\n%s", full, m.h, v)
	}
	if !strings.Contains(v, "○─ Deploy") || !strings.Contains(v, "●─ Provision") {
		t.Fatalf("whole compact graph shown:\n%s", v)
	}
	m.h = 2 + 4 + 4 // too short even compact: scroll by line
	v = ansi.Strip(m.body())
	if got := len(strings.Split(v, "\n")); got > m.h {
		t.Fatalf("%d lines > h=%d", got, m.h)
	}
	if !strings.Contains(v, "⟳ run") {
		t.Fatalf("scrolled to keep the running stage in view:\n%s", v)
	}
}

func TestStageSummaryNote(t *testing.T) {
	m := graphListModel(120, 40)
	if got := m.stageSummary(m.runs[1].stages); got != "Verify · 3 of 5" {
		t.Fatal(got)
	}
	if got := m.stageSummary(nil); got != "" {
		t.Fatal(got)
	}
}

func detailsGraphModel() *model {
	m := &model{th: core.NewTheme(), details: true, cursor: 0, w: 80, h: 30}
	m.deps.Now = time.Now
	m.runs = []runState{{run: Run{Job: "a"}, phase: phFinished, result: "FAILURE", stages: []jenkins.Stage{
		{Name: "Build", Status: jenkins.StageSuccess, Duration: 5 * time.Second},
		{Name: "Test", Status: jenkins.StageFailed, Duration: 70 * time.Second, Children: []jenkins.Stage{
			{Name: "unit", Parallel: true, Status: jenkins.StageSuccess, Duration: 20 * time.Second},
			{Name: "it", Parallel: true, Status: jenkins.StageFailed, Duration: 50 * time.Second},
		}},
		{Name: "Deploy", Status: jenkins.StageNotExecuted},
	}}}
	return m
}

func TestDetailsStageCursorSkipsConnectors(t *testing.T) {
	m := detailsGraphModel()
	m.stageCur = 0
	want := []string{"Build", "Test", "unit", "it", "Deploy"}
	for n, name := range want {
		m.stageCur = n
		var marked []string
		for _, l := range strings.Split(ansi.Strip(m.detailView()), "\n") {
			if strings.HasPrefix(l, "▸ ") {
				marked = append(marked, l)
			}
		}
		if len(marked) != 1 || !strings.Contains(marked[0], name) {
			t.Fatalf("cursor %d: marked %q, want %s", n, marked, name)
		}
	}
	if got := len(stagePaths(m.runs[0].stages)); got != 5 {
		t.Fatalf("selectable rows %d, want 5 (connectors excluded)", got)
	}
}

func TestDetailsGraphDurationsAlignWithoutFolding(t *testing.T) {
	m := detailsGraphModel()
	kids := make([]jenkins.Stage, 9)
	for i := range kids {
		kids[i] = jenkins.Stage{Parallel: true, Name: "b" + string(rune('a'+i)), Status: jenkins.StageSuccess, Duration: time.Duration(i+1) * time.Second}
	}
	m.runs[0].stages[1].Children = kids
	v := ansi.Strip(m.detailView())
	if strings.Contains(v, "more succeeded") {
		t.Fatalf("details must not fold branches:\n%s", v)
	}
	ends := map[int]bool{}
	for _, l := range strings.Split(v, "\n") {
		if strings.HasSuffix(l, "s") && strings.Contains(l, "─ ") || strings.Contains(l, "✔ b") {
			ends[lipgloss.Width(l)] = true
		}
	}
	if len(ends) != 1 {
		t.Fatalf("durations end at different columns %v:\n%s", ends, v)
	}
	for _, n := range []string{"ba", "bi"} {
		if !strings.Contains(v, "✔ "+n) {
			t.Fatalf("branch %s missing:\n%s", n, v)
		}
	}
}

func TestStageAtResolvesBranchAndStage(t *testing.T) {
	m := detailsGraphModel()
	st := m.runs[0]
	m.stageCur = 3 // branch "it" of Test
	if what, nodes := m.stageAt(st); !strings.Contains(what, "it") || len(nodes) != 1 {
		t.Fatalf("%q %v", what, nodes)
	}
	m.stageCur = 4
	if what, _ := m.stageAt(st); what != "stage Deploy" {
		t.Fatalf("%q", what)
	}
}

// Only Parallel children of a stage are branches; its other children (steps
// or nested stages that are not parallel) are not drawn or selectable.
func TestGraphDrawsOnlyParallelChildrenAsBranches(t *testing.T) {
	m := columnsModel(100)
	st := []jenkins.Stage{{Name: "Test", Status: jenkins.StageRunning, Children: []jenkins.Stage{
		{Name: "step", Status: jenkins.StageSuccess},
		{Name: "a", Parallel: true, Status: jenkins.StageRunning, Children: []jenkins.Stage{
			{Name: "inner", Status: jenkins.StageRunning}, {Name: "nested", Parallel: true, Status: jenkins.StageRunning}}},
	}}}
	got := graphText(m.stageGraph(st, graphOpts{Width: 40, Now: graphNow}))
	if len(got) != 3 || !strings.HasPrefix(got[1], "└─ ⟳ a") || !strings.HasPrefix(got[2], "   ⟳ inner") {
		t.Fatalf("got %q", got)
	}
	if p := stagePaths(st); len(p) != 3 {
		t.Fatalf("selectable rows %v", p)
	}
}

func manyBranches(n int, mod func(i int, b *jenkins.Stage)) []jenkins.Stage {
	var kids []jenkins.Stage
	for i := 0; i < n; i++ {
		b := jenkins.Stage{Name: "b" + string(rune('a'+i)), Parallel: true, Status: jenkins.StageSuccess, Duration: time.Duration(i+1) * time.Second}
		if mod != nil {
			mod(i, &b)
		}
		kids = append(kids, b)
	}
	return []jenkins.Stage{{Name: "Test", Status: jenkins.StageRunning, Children: kids}}
}

func TestGraphFoldsFinishedBranchesInTheListOnly(t *testing.T) {
	m := columnsModel(100)
	st := manyBranches(10, func(i int, b *jenkins.Stage) {
		if i >= 8 {
			b.Status = jenkins.StageRunning
		}
	})
	got := graphText(m.stageGraph(st, graphOpts{Width: 60, Now: graphNow, FoldBranches: true}))
	want := []string{"◉─ Test", "├─ ✔ 8 more succeeded", "├─ ⟳ bi                 9s", "└─ ⟳ bj                10s"}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("folded:\n%s", strings.Join(got, "\n"))
	}
	lines := m.stageGraph(st, graphOpts{Width: 60, Now: graphNow, FoldBranches: true})
	if lines[1].Path != nil || lines[1].Running {
		t.Fatalf("fold line must not be selectable: %+v", lines[1])
	}
	if n := len(m.stageGraph(st, graphOpts{Width: 60, Now: graphNow})); n != 11 {
		t.Fatalf("details draws every branch, got %d lines", n)
	}
}

func TestGraphSixBranchesNeverFold(t *testing.T) {
	m := columnsModel(100)
	if n := len(m.stageGraph(manyBranches(6, nil), graphOpts{Width: 60, Now: graphNow, FoldBranches: true})); n != 7 {
		t.Fatalf("lines = %d, want 7", n)
	}
}

func TestGraphSevenBranchesKeepsFailedAndFoldsRest(t *testing.T) {
	m := columnsModel(100)
	st := manyBranches(7, func(i int, b *jenkins.Stage) {
		if i == 3 {
			b.Status = jenkins.StageFailed
		}
	})
	got := graphText(m.stageGraph(st, graphOpts{Width: 60, Now: graphNow, FoldBranches: true}))
	want := []string{"◉─ Test", "├─ ✔ 6 more succeeded", "└─ ✘ bd                4s"}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("folded:\n%s", strings.Join(got, "\n"))
	}
	lines := m.stageGraph(st, graphOpts{Width: 60, Now: graphNow, FoldBranches: true})
	if p := lines[2].Path; len(p) != 2 || p[1] != 3 {
		t.Fatalf("kept branch keeps its own index path: %v", p)
	}
}
