package monitor

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/dursunkoc/jenktui/internal/jenkins"
	"github.com/dursunkoc/jenktui/internal/ui/core"
)

func pressArrow(m *model, k tea.KeyType) tea.Cmd {
	_, cmd := m.Update(tea.KeyMsg{Type: k})
	return cmd
}

func body(m *model) string { return ansi.Strip(m.body()) }

func TestListIsCollapsedByDefaultWithSummaryAndMarkers(t *testing.T) {
	m := graphListModel(120, 40)
	m.cursor = 0
	v := body(m)
	for _, w := range []string{"Test · 2 of 3", "Verify · 3 of 5", "+ a", "+ long-pipeline-name"} {
		if !strings.Contains(v, w) {
			t.Errorf("missing %q:\n%s", w, v)
		}
	}
	if strings.Contains(v, "◉─") {
		t.Errorf("no graph while collapsed, even under the cursor:\n%s", v)
	}
}

func TestRightExpandsAndLeftCollapsesTheJobUnderTheCursor(t *testing.T) {
	m := graphListModel(120, 40)
	m.cursor = 0
	pressArrow(m, tea.KeyRight)
	v := body(m)
	if !strings.Contains(v, "◉─ Test") || !strings.Contains(v, "- a") {
		t.Fatalf("expanded:\n%s", v)
	}
	if strings.Contains(v, "Test · 2 of 3") {
		t.Errorf("an expanded job shows no summary:\n%s", v)
	}
	if !strings.Contains(v, "Verify · 3 of 5") || strings.Contains(v, "●─ Build") {
		t.Errorf("the other job stays collapsed:\n%s", v)
	}
	pressArrow(m, tea.KeyLeft)
	v = body(m)
	if strings.Contains(v, "◉─") || !strings.Contains(v, "Test · 2 of 3") || !strings.Contains(v, "+ a") {
		t.Fatalf("collapsed again:\n%s", v)
	}
}

func TestTwoJobsExpandedAtOnceWhereverTheCursorIs(t *testing.T) {
	m := graphListModel(120, 60)
	m.cursor = 0
	pressArrow(m, tea.KeyRight)
	m.cursor = 1
	pressArrow(m, tea.KeyRight)
	m.cursor = 3
	v := body(m)
	for _, w := range []string{"◉─ Test", "◉─ Verify"} {
		if !strings.Contains(v, w) {
			t.Errorf("missing %q:\n%s", w, v)
		}
	}
}

func TestSuccessfulFinishRemovesMarkerAndGraph(t *testing.T) {
	m := graphListModel(120, 40)
	m.cursor = 0
	pressArrow(m, tea.KeyRight)
	m.runs[0].phase, m.runs[0].result, m.runs[0].stages = phFinished, "SUCCESS", nil
	v := body(m)
	if strings.Contains(v, "◉─") || strings.Contains(v, "+ a") || strings.Contains(v, "- a") {
		t.Fatalf("a successful build keeps no marker or graph:\n%s", v)
	}
	if pressArrow(m, tea.KeyRight) != nil {
		t.Error("→ does nothing on a successful build")
	}
}

func TestFailureKeepsMarkerAndGraph(t *testing.T) {
	m := graphListModel(120, 40)
	m.cursor = 0
	pressArrow(m, tea.KeyRight)
	m.runs[0].phase, m.runs[0].result = phFinished, "FAILURE"
	m.runs[0].stages[1].Status = jenkins.StageFailed
	v := body(m)
	if !strings.Contains(v, "- a") || !strings.Contains(v, "✘─ Test") {
		t.Fatalf("a failed build stays expanded:\n%s", v)
	}
}

func TestNewBuildNumberResetsToCollapsed(t *testing.T) {
	m := graphListModel(120, 40)
	m.cursor = 0
	pressArrow(m, tea.KeyRight)
	m.runs[0].build.Number, m.runs[0].num = 8, 8
	v := body(m)
	if strings.Contains(v, "◉─ Test") || !strings.Contains(v, "+ a") {
		t.Fatalf("build 8 starts collapsed:\n%s", v)
	}
}

func TestFailedBuildExpandsOnDemand(t *testing.T) {
	m := graphListModel(120, 40)
	m.deps.Client.(*fakeClient).stages = []jenkins.Stage{
		{Name: "Build", Status: jenkins.StageSuccess}, {Name: "Test", Status: jenkins.StageFailed},
	}
	m.cursor = 2 // finished, FAILURE, no stages fetched yet
	if v := body(m); !strings.Contains(v, "+ 日本語ジョブ") {
		t.Fatalf("a failed build has a marker:\n%s", v)
	}
	cmd := pressArrow(m, tea.KeyRight)
	if cmd == nil {
		t.Fatal("→ fetches the stages of a failed build")
	}
	deliver(m, cmd)
	if v := body(m); !strings.Contains(v, "✘─ Test") || !strings.Contains(v, "- 日本語ジョブ") {
		t.Fatalf("graph after the fetch:\n%s", v)
	}
	if m.deps.Client.(*fakeClient).stageN["日本語ジョブ"] != 1 {
		t.Error("one fetch")
	}
}

func TestNoMarkerForQueuedSuccessfulOrStagelessBuilds(t *testing.T) {
	m := graphListModel(120, 40)
	m.runs[0].stages = nil // running, no stage information
	m.runs[3].phase = phQueued
	v := body(m)
	for _, bad := range []string{"+ a", "- a", "+ q", "- q"} {
		if strings.Contains(v, bad) {
			t.Errorf("unexpected marker %q:\n%s", bad, v)
		}
	}
	m.cursor = 0
	if pressArrow(m, tea.KeyRight) != nil {
		t.Error("nothing to expand")
	}
}

func TestMarkerKeepsPipelineNamesAligned(t *testing.T) {
	for _, w := range []int{120, core.MinWidth} {
		m := graphListModel(w, 40)
		m.cursor = 0
		pressArrow(m, tea.KeyRight)
		for i, name := range []string{"a", "long-p", "日本語", "q"} {
			r := ansi.Strip(m.block(i, i)[0])
			c := ansi.Cut(r, 15, 200)
			mark := ansi.Cut(c, 0, 2)
			if !strings.HasPrefix(ansi.Cut(c, 2, 200), name) || (mark != "+ " && mark != "- " && mark != "  ") {
				t.Errorf("w=%d row %d: name not 2 columns after the Pipeline column: %q", w, i, r)
			}
		}
	}
}

func TestExpandKeysInHelp(t *testing.T) {
	m := graphListModel(120, 40)
	var got []string
	for _, k := range m.Keys() {
		got = append(got, k.Help().Key)
	}
	if !strings.Contains(strings.Join(got, " "), "→") || !strings.Contains(strings.Join(got, " "), "←") {
		t.Errorf("help bar lacks the expand keys: %v", got)
	}
	found := false
	for _, g := range m.FullHelp() {
		for _, k := range g.Keys {
			found = found || k.Help().Key == "→"
		}
	}
	if !found {
		t.Error("? help lacks →")
	}
}

func TestWindowKeepsTheCursorRowWithSeveralGraphsOpen(t *testing.T) {
	m := graphListModel(120, 14)
	m.cursor = 0
	pressArrow(m, tea.KeyRight)
	m.cursor = 1
	pressArrow(m, tea.KeyRight)
	m.cursor = 3
	v := body(m)
	if !strings.Contains(v, "q") || len(strings.Split(v, "\n")) > 14 {
		t.Fatalf("cursor row on screen, within height:\n%s", v)
	}
}

func TestNoMarkerRoomWhenNothingCanExpand(t *testing.T) {
	m := graphListModel(120, 40)
	m.runs[0].stages, m.runs[1].stages = nil, nil
	m.runs[2].phase, m.runs[2].result = phFinished, "SUCCESS"
	r := ansi.Strip(m.block(0, 0)[0])
	if got := ansi.Cut(r, 15, 17); got != "a " {
		t.Errorf("names start at the Pipeline column when no job can expand: %q", r)
	}
}
