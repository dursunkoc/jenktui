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
		// the pipeline column starts after the widest badge (11) + gap + cursor
		if got := lipgloss.Width(r[:strings.Index(r, []string{"a", "long", "日本", "q"}[i])]); got != 2+11+2 {
			t.Errorf("row %d: pipeline starts at %d, want 15: %q", i, got, r)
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
}
