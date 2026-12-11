package monitor

import (
	"fmt"
	"math/rand"
	"slices"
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

// A stage's Parallel children are its branches; its other children (stages
// nested in it, steps) are drawn under it as a chain, and a branch's children
// as its chain. Nothing is left out of the drawing.
func TestGraphDrawsNonParallelChildrenAsNestedChain(t *testing.T) {
	m := columnsModel(100)
	st := []jenkins.Stage{{Name: "Test", Status: jenkins.StageRunning, Children: []jenkins.Stage{
		{Name: "step", Status: jenkins.StageSuccess},
		{Name: "a", Parallel: true, Status: jenkins.StageRunning, Children: []jenkins.Stage{
			{Name: "inner", Status: jenkins.StageRunning}, {Name: "nested", Parallel: true, Status: jenkins.StageRunning}}},
	}}}
	got := graphText(m.stageGraph(st, graphOpts{Width: 40, Now: graphNow}))
	want := []string{"◉─ Test", "│  ✔ step", "└─ ⟳ a", "   ⟳ inner", "   ⟳ nested"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("got %q want %q", got, want)
	}
	if p := stagePaths(st); len(p) != 5 || !slices.Equal(p[1], []int{0, 0}) || !slices.Equal(p[4], []int{0, 1, 1}) {
		t.Fatalf("selectable rows %v", p)
	}
}

func TestGraphSequentialStagesNestedInAStage(t *testing.T) {
	m := columnsModel(100)
	st := []jenkins.Stage{{Name: "Outer", Status: jenkins.StageFailed, Children: []jenkins.Stage{
		{Name: "inner-a", Status: jenkins.StageSuccess, Duration: 3 * time.Second},
		{Name: "inner-b", Status: jenkins.StageFailed, Children: []jenkins.Stage{{Name: "deep", Status: jenkins.StageFailed}}},
	}}, {Name: "After", Status: jenkins.StageNotExecuted}}
	got := graphText(m.stageGraph(st, graphOpts{Width: 40, Connectors: true, Now: graphNow}))
	want := []string{"✘─ Outer", "│  ✔ inner-a  3s", "   ✘ inner-b", "     ✘ deep", "│", "○─ After"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("got %q want %q", got, want)
	}
}

func countStages(ss []jenkins.Stage) int {
	n := 0
	for _, s := range ss {
		n += 1 + countStages(s.Children)
	}
	return n
}

// Every stage of a tree is a drawn line and a selectable row, and the drawn
// rows and stagePaths agree, whatever the shape of the tree.
func TestGraphDrawsEveryStageAndPathsMatch(t *testing.T) {
	m := columnsModel(100)
	r := rand.New(rand.NewSource(1))
	var gen func(depth int) []jenkins.Stage
	gen = func(depth int) []jenkins.Stage {
		var out []jenkins.Stage
		for i, n := 0, r.Intn(4); i < n && depth < 4; i++ {
			out = append(out, jenkins.Stage{Name: "s", Parallel: r.Intn(3) == 0, Status: jenkins.StageSuccess, Children: gen(depth + 1)})
		}
		return out
	}
	for i := 0; i < 300; i++ {
		st := gen(0)
		for j := range st {
			st[j].Parallel = false
		}
		var drawn [][]int
		for _, l := range m.stageGraph(st, graphOpts{Connectors: true, Width: 80}) {
			if l.Path != nil {
				drawn = append(drawn, l.Path)
			}
		}
		if p := stagePaths(st); !slices.EqualFunc(p, drawn, slices.Equal[[]int]) || len(p) != countStages(st) {
			t.Fatalf("paths %v, drawn %v, stages %d", p, drawn, countStages(st))
		}
	}
}

func TestStageAtResolvesNestedStage(t *testing.T) {
	m := detailsGraphModel()
	m.runs[0].stages = []jenkins.Stage{{ID: "1", Name: "Outer", Status: jenkins.StageFailed, Children: []jenkins.Stage{
		{ID: "2", Name: "inner-a", Status: jenkins.StageSuccess},
		{ID: "3", Name: "inner-b", Status: jenkins.StageFailed, Children: []jenkins.Stage{{ID: "4", Name: "deep", Status: jenkins.StageFailed}}},
	}}}
	st := m.runs[0]
	for cur, want := range map[int][2]string{
		1: {"stage inner-a (Outer)", "2"},
		3: {"stage deep (inner-b, Outer)", "4"},
	} {
		m.stageCur = cur
		what, nodes := m.stageAt(st)
		if what != want[0] || len(nodes) != 1 || nodes[0].id != want[1] {
			t.Fatalf("row %d: %q %v", cur, what, nodes)
		}
	}
	m.stageCur = 2 // inner-b: the output of its own chain
	if _, nodes := m.stageAt(st); len(nodes) != 1 || nodes[0].id != "4" {
		t.Fatalf("inner-b nodes %v", nodes)
	}
}

// detailsFull is a run with n sequential stages (the last failed) in a Details
// view of the given height.
func detailsFull(n, h int) *model {
	m := detailsGraphModel()
	m.w, m.h = core.MinWidth, h
	var st []jenkins.Stage
	for i := 0; i < n; i++ {
		st = append(st, jenkins.Stage{Name: fmt.Sprintf("S%02d", i), Status: jenkins.StageSuccess})
	}
	st[n-1].Status = jenkins.StageFailed
	m.runs[0].stages = st
	return m
}

func TestDetailsDropsConnectorsBeforeScrolling(t *testing.T) {
	// the header takes 2 of the 13 lines: 11 stages fit one per line, not two
	m := detailsFull(11, core.MinHeight-3)
	v := ansi.Strip(m.detailView())
	if strings.Contains(v, "more") || strings.Contains(v, "│") {
		t.Fatalf("11 stages fit once the connectors are dropped:\n%s", v)
	}
	for i := 0; i < 11; i++ {
		if !strings.Contains(v, fmt.Sprintf("S%02d", i)) {
			t.Fatalf("stage %d missing:\n%s", i, v)
		}
	}
	m = detailsFull(3, 30)
	if v := ansi.Strip(m.detailView()); !strings.Contains(v, "│") {
		t.Fatalf("connectors dropped though the graph fits:\n%s", v)
	}
}

func TestDetailsScrollHintsStayInBudgetAndEveryStageIsReachable(t *testing.T) {
	for _, n := range []int{25, 80} {
		for _, h := range []int{core.MinHeight - 3, 20} {
			m := detailsFull(n, h)
			seen := map[string]bool{}
			for step := 0; step < n; step++ {
				m.stageCur = step
				lines := strings.Split(ansi.Strip(m.detailView()), "\n")
				if len(lines) > h {
					t.Fatalf("n=%d h=%d cur=%d: %d lines:\n%s", n, h, step, len(lines), strings.Join(lines, "\n"))
				}
				marked := 0
				for _, l := range lines {
					if strings.HasPrefix(l, "▸ ") {
						marked++
						seen[strings.TrimSpace(strings.TrimPrefix(l, "▸ "))[len("●─ "):][:3]] = true
					}
				}
				if marked != 1 {
					t.Fatalf("n=%d h=%d cur=%d: %d marked rows:\n%s", n, h, step, marked, strings.Join(lines, "\n"))
				}
			}
			if len(seen) != n {
				t.Fatalf("n=%d h=%d: cursor showed %d stages", n, h, len(seen))
			}
		}
	}
}

func TestDetailsScrollHintsCountHiddenStages(t *testing.T) {
	m := detailsFull(25, core.MinHeight-3)
	m.stageCur = 0
	lines := strings.Split(ansi.Strip(m.detailView()), "\n")
	last := strings.TrimSpace(lines[len(lines)-1])
	if !strings.HasPrefix(last, "↓ ") || !strings.HasSuffix(last, " more") || strings.Contains(strings.Join(lines, "\n"), "↑") {
		t.Fatalf("top of the list:\n%s", strings.Join(lines, "\n"))
	}
	m.stageCur = 24
	lines = strings.Split(ansi.Strip(m.detailView()), "\n")
	first := ""
	for _, l := range lines {
		if strings.Contains(l, "↑") {
			first = strings.TrimSpace(l)
		}
	}
	if !strings.HasPrefix(first, "↑ ") || strings.Contains(strings.Join(lines, "\n"), "↓") {
		t.Fatalf("bottom of the list:\n%s", strings.Join(lines, "\n"))
	}
	// the hint counts the stages hidden on that side: 12 rows shown, hidden above
	shown := 0
	for _, l := range lines {
		if strings.Contains(l, "S") && strings.Contains(l, "─ S") {
			shown++
		}
	}
	if want := fmt.Sprintf("↑ %d more", 25-shown); first != want {
		t.Fatalf("hint %q, want %q (shown %d)", first, want, shown)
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
