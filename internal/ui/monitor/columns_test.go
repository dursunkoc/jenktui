package monitor

import (
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/dursunkoc/jenktui/internal/jenkins"
	"github.com/dursunkoc/jenktui/internal/ui/core"
)

func columnsModel(w int) *model {
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	m, _ := newModel(&fakeClient{}, Run{Job: "a"}, Run{Job: "long-pipeline-name"}, Run{Job: "日本語ジョブ"}, Run{Job: "q"})
	m.deps.Now = func() time.Time { return now }
	m.runs[0].phase, m.runs[0].num = phFinished, 7
	m.runs[0].result = "SUCCESS"
	m.runs[0].build = jenkins.Build{Number: 7, Duration: 4*time.Minute + 2*time.Second, Timestamp: now.Add(-3 * time.Hour)}
	m.runs[1].phase, m.runs[1].num = phRunning, 1234
	m.runs[1].build = jenkins.Build{Number: 1234, Building: true, Timestamp: now.Add(-96 * time.Second), EstimatedDuration: 4 * time.Minute}
	m.runs[2].phase, m.runs[2].num = phFinished, 5
	m.runs[2].result = "FAILURE"
	m.runs[2].build = jenkins.Build{Number: 5, Duration: time.Minute, Timestamp: now.Add(-time.Hour)}
	m.runs[2].why = "boom"
	m.runs[3].phase = phNotBuilt // no number, duration or age
	m.w, m.h = w, 30
	return m
}

func TestRunRowsColumnsStartTogether(t *testing.T) {
	m := columnsModel(120)
	var rows []string
	for i := range m.runs {
		rows = append(rows, ansi.Strip(m.block(0, i)[0]))
	}
	for i, r := range rows {
		// the pipeline column starts after the widest badge (11) + gap + cursor, and the name 2 more columns on for the expand marker
		if got := lipgloss.Width(r[:strings.Index(r, []string{"a", "long", "日本", "q"}[i])]); got != 2+11+2+2 {
			t.Errorf("row %d: pipeline starts at %d, want 17: %q", i, got, r)
		}
	}
	// Build numbers are right-aligned: '#7' and '#1234' end at the same column.
	end := func(r, s string) int { return lipgloss.Width(r[:strings.Index(r, s)+len(s)]) }
	if end(rows[0], "#7") != end(rows[1], "#1234") {
		t.Errorf("build not right-aligned:\n%s\n%s", rows[0], rows[1])
	}
	// Note sits after the age: 'boom' is the last field.
	if !strings.HasSuffix(rows[2], "boom") {
		t.Errorf("note must be last: %q", rows[2])
	}
	if strings.Contains(rows[3], "#") {
		t.Errorf("queued/not built row shows a build: %q", rows[3])
	}
}

func TestRunRowsHeader(t *testing.T) {
	m := columnsModel(120)
	lines := strings.Split(screen(m), "\n")
	if h := lines[1]; !strings.Contains(h, "Status") || strings.Index(h, "Pipeline") != 15 ||
		strings.Index(h, "Build") > strings.Index(h, "Duration") || strings.Index(h, "Age") > strings.Index(h, "Note") {
		t.Errorf("header: %q", h)
	}
}

func TestRunRowsNarrowTerminal(t *testing.T) {
	m := columnsModel(core.MinWidth)
	m.md.hist = map[buildKey][]jenkins.Build{{job: "long-pipeline-name", num: 1234}: {{Number: 1234, Result: "SUCCESS"}, {Number: 1233, Result: "FAILURE"}}}
	for i := range m.runs {
		r := ansi.Strip(m.block(0, i)[0])
		if lipgloss.Width(r) > core.MinWidth {
			t.Errorf("row %d too wide (%d): %q", i, lipgloss.Width(r), r)
		}
	}
	r := ansi.Strip(m.block(0, 2)[0])
	for _, want := range []string{"● FAILED", "#5", "1m00s", "1h ago"} {
		if !strings.Contains(r, want) {
			t.Errorf("narrow row lost %q: %q", want, r)
		}
	}
	if strings.Contains(r, "boom") {
		t.Errorf("note should be cut first: %q", r)
	}
	if h := ansi.Strip(runTable.Header(m.colWidths())); strings.Contains(h, "History") {
		t.Errorf("history should be hidden: %q", h)
	}
	// Only the pipeline is left to give way: it stops at 12 columns.
	m.w = 50
	cw := m.colWidths()
	if cw[colPipeline] != 12 || cw[colHistory] != 0 || cw[colNote] != 0 {
		t.Errorf("at 50 columns: pipeline 12, history and note hidden, got %v", cw)
	}
	for i := range m.runs {
		if r := ansi.Strip(m.block(0, i)[0]); lipgloss.Width(r) > m.w {
			t.Errorf("row %d too wide at %d: %q", i, m.w, r)
		}
	}
}

func TestStageDurationsLineUp(t *testing.T) {
	m := columnsModel(100)
	m.runs[0].stages = []jenkins.Stage{
		{Name: "Build", Status: jenkins.StageSuccess, Duration: 2*time.Minute + 3*time.Second},
		{Name: "日本語ステージ", Status: jenkins.StageSuccess, Duration: 9 * time.Second, Children: []jenkins.Stage{
			{Name: "unit", Parallel: true, Status: jenkins.StageSuccess, Duration: 12 * time.Minute},
			{Name: "lint", Parallel: true, Status: jenkins.StageSuccess},
		}},
		{Name: "Deploy", Status: jenkins.StageSuccess, Duration: 45 * time.Second},
	}
	m.cursor = 0
	var rows []string
	for _, l := range strings.Split(ansi.Strip(m.detailView()), "\n") {
		for _, n := range []string{"Build", "ステージ", "unit", "lint", "Deploy"} {
			if strings.Contains(l, n) {
				rows = append(rows, l)
				break
			}
		}
	}
	if len(rows) != 5 {
		t.Fatalf("rows = %q", rows)
	}
	ends := map[int]bool{}
	for _, r := range rows {
		if strings.Contains(r, "lint") { // empty duration cell: no trailing spaces
			if strings.HasSuffix(r, " ") {
				t.Errorf("trailing spaces after a blank cell: %q", r)
			}
			continue
		}
		ends[lipgloss.Width(r)] = true
	}
	if len(ends) != 1 {
		t.Errorf("durations do not end in one column: %q", rows)
	}
}

func TestCommitColumnsStartTogether(t *testing.T) {
	m, _ := mdModel(nil, jenkins.BuildContext{
		Causes: []jenkins.Cause{{Text: "Started by user x"}},
		Changes: []jenkins.Change{
			{ID: "abcdef0123", Author: "Al", Message: "first"},
			{ID: "1234567890", Author: "A very long author name indeed", Message: "second\nbody"},
			{ID: "fedcba9876", Author: "日本語の作者", Message: "third"},
			{ID: "0000000000", Author: "", Message: "fourth"},
			{ID: "1111111111", Author: "Bo", Message: "fifth"},
			{ID: "2222222222", Author: "Cy", Message: "sixth"},
		},
	})
	st := runState{run: Run{Job: "a"}, phase: phFinished, num: 5, result: "SUCCESS", build: jenkins.Build{Number: 5}}
	m.runs[0] = st
	runMD(m, m.fetchContext(st))
	var l []string
	for _, x := range m.contextLines(st) {
		l = append(l, ansi.Strip(x))
	}
	if len(l) != 7 || l[0] != "Started by user x" || l[6] != "… and 1 more commits" {
		t.Fatalf("lines = %q", l)
	}
	for i, want := range []string{"first", "second", "third", "fourth", "fifth"} {
		r := l[1+i]
		if got := lipgloss.Width(r[:strings.Index(r, want)]); got != 7+2+20+2 {
			t.Errorf("message %q starts at %d, want 31: %q", want, got, r)
		}
		if strings.Contains(r, ":") {
			t.Errorf("colon left in %q", r)
		}
	}
	if !strings.Contains(l[2], "A very long author …") {
		t.Errorf("author not cut: %q", l[2])
	}
}

// colIdx names the run table columns used below.
const (
	colPipeline = 1
	colHistory  = 5
	colNote     = 6
)

func TestRunColumnsGiveWayInOrder(t *testing.T) {
	m := columnsModel(200)
	m.runs[2].why = "the integration suite failed twice"
	m.md.hist = map[buildKey][]jenkins.Build{{job: "long-pipeline-name", num: 1234}: {{Number: 1234, Result: "SUCCESS"}, {Number: 1233, Result: "FAILURE"}}}
	full := m.colWidths()
	if full[colNote] == 0 || full[colHistory] == 0 {
		t.Fatalf("wide terminal should show note and history: %v", full)
	}
	var seenHistoryHidden, seenPipelineMin bool
	for w := 200; w >= 30; w-- {
		m.w = w
		cw := m.colWidths()
		if n := cw[colNote]; n != 0 && n < 8 {
			t.Fatalf("width %d: note shrunk to %d, want hidden below 8: %v", w, n, cw)
		}
		if cw[colHistory] == 0 {
			seenHistoryHidden = true
			if cw[colNote] != 0 {
				t.Fatalf("width %d: history hidden before the note: %v", w, cw)
			}
		}
		if cw[colPipeline] < full[colPipeline] && (cw[colHistory] != 0 || cw[colNote] != 0) {
			t.Fatalf("width %d: pipeline shrank before history and note went: %v", w, cw)
		}
		if cw[colPipeline] == 12 {
			seenPipelineMin = true
		}
		if cw[colPipeline] < 12 {
			t.Fatalf("width %d: pipeline below 12: %v", w, cw)
		}
	}
	if !seenHistoryHidden || !seenPipelineMin {
		t.Errorf("history hidden %v, pipeline reached 12 %v", seenHistoryHidden, seenPipelineMin)
	}
}
