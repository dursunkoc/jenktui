package jenkins

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
	"time"

	"github.com/dursunkoc/jenktui/internal/jenkins/jenkinstest"
)

func graphFixture() []jenkinstest.GraphStage {
	start := time.UnixMilli(1_700_000_000_000)
	return []jenkinstest.GraphStage{
		{ID: "6", Name: "Build", State: jenkinstest.GraphSuccess, Duration: 2 * time.Second, Start: start},
		{ID: "9", Name: "Test", State: jenkinstest.GraphRunning, Start: start, Children: []jenkinstest.GraphStage{
			{ID: "10", Name: "unit", Parallel: true, State: jenkinstest.GraphFailure, Duration: time.Second},
			{ID: "11", Name: "integration", Parallel: true, State: jenkinstest.GraphRunning, Children: []jenkinstest.GraphStage{
				{ID: "12", Name: "setup", State: jenkinstest.GraphSuccess, Duration: time.Second,
					Next: &jenkinstest.GraphStage{ID: "13", Name: "run", State: jenkinstest.GraphRunning}},
			}},
		}},
		{ID: "20", Name: "Approve", State: jenkinstest.GraphPaused},
		{ID: "21", Name: "Deploy", State: jenkinstest.GraphQueued},
	}
}

func pgvServer(t *testing.T) *jenkinstest.Server {
	s := jenkinstest.New(t).Plugins(jenkinstest.PipelineGraphView)
	s.Job("pipe").LastBuild(jenkinstest.Build{Number: 4, Building: true}).
		Pipeline(jenkinstest.Stage{Name: "flat", Status: jenkinstest.StageInProgress}).
		GraphTree(graphFixture()...)
	return s
}

func TestStageGraphPGV(t *testing.T) {
	c := newTestClient(t, pgvServer(t))
	start := time.UnixMilli(1_700_000_000_000)
	want := []Stage{
		{ID: "6", Name: "Build", Status: StageSuccess, Duration: 2 * time.Second, StartTime: start},
		{ID: "9", Name: "Test", Status: StageRunning, StartTime: start, Children: []Stage{
			{ID: "10", Name: "unit", Parallel: true, Status: StageFailed, Duration: time.Second},
			{ID: "11", Name: "integration", Parallel: true, Status: StageRunning, Children: []Stage{
				{ID: "12", Name: "setup", Status: StageSuccess, Duration: time.Second},
				{ID: "13", Name: "run", Status: StageRunning},
			}},
		}},
		{ID: "20", Name: "Approve", Status: StagePaused},
		{ID: "21", Name: "Deploy", Status: StageNotExecuted},
	}
	for _, num := range []int{0, 4} {
		got, err := c.StageGraph(context.Background(), "pipe", num)
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("number %d:\ngot  %+v\nwant %+v", num, got, want)
		}
	}
}

func TestNormalisePGV(t *testing.T) {
	for in, want := range map[string]StageStatus{
		"success": StageSuccess, "finished": StageSuccess, "failure": StageFailed, "running": StageRunning,
		"queued": StageNotExecuted, "not_built": StageNotExecuted, "skipped": StageAborted,
		"paused": StagePaused, "unstable": StageUnstable, "aborted": StageAborted,
		"unknown": StageUnknown, "SOMETHING_NEW": StageUnknown, "": StageUnknown,
	} {
		if got := normalisePGV(in); got != want {
			t.Errorf("%q: got %s want %s", in, got, want)
		}
	}
}

func TestStageGraphNoPluginIsFlat(t *testing.T) {
	s := jenkinstest.New(t)
	s.Job("pipe").LastBuild(jenkinstest.Build{Number: 4, Building: true}).Pipeline(
		jenkinstest.Stage{Name: "Build", Status: jenkinstest.StageSuccess},
		jenkinstest.Stage{Name: "Test", Status: jenkinstest.StageInProgress},
	)
	c := newTestClient(t, s)
	for i := 0; i < 3; i++ {
		got, err := c.StageGraph(context.Background(), "pipe", 4)
		if err != nil || len(got) != 2 || got[1].Name != "Test" || len(got[1].Children) != 0 {
			t.Fatalf("got %+v, %v", got, err)
		}
	}
	// "none" is remembered: the plugin endpoint was probed once.
	if n := s.Hits("/stages/tree"); n != 1 {
		t.Fatalf("stages/tree requests: %d, want 1", n)
	}
}

func TestStageGraphFreestyleDoesNotSettle(t *testing.T) {
	s := jenkinstest.New(t)
	s.Job("free").LastBuild(jenkinstest.Build{Number: 1, Building: true})
	s.Job("pipe").LastBuild(jenkinstest.Build{Number: 1, Building: true}).Pipeline(jenkinstest.Stage{Name: "A", Status: jenkinstest.StageInProgress})
	c := newTestClient(t, s)
	if _, err := c.StageGraph(context.Background(), "free", 1); !errors.Is(err, ErrNoStages) {
		t.Fatalf("want ErrNoStages, got %v", err)
	}
	// Nothing was learned from a freestyle job: a pipeline job probes again.
	s.Plugins(jenkinstest.PipelineGraphView)
	s.Job("pipe").GraphTree(jenkinstest.GraphStage{ID: "1", Name: "A", State: jenkinstest.GraphRunning})
	got, err := c.StageGraph(context.Background(), "pipe", 1)
	if err != nil || len(got) != 1 || got[0].ID != "1" {
		t.Fatalf("got %+v, %v", got, err)
	}
}

func TestStageGraphProbeOrderAndOneRequestPerRefresh(t *testing.T) {
	s := pgvServer(t)
	c := newTestClient(t, s)
	for i := 0; i < 3; i++ {
		if _, err := c.StageGraph(context.Background(), "pipe", 4); err != nil {
			t.Fatal(err)
		}
	}
	if n := s.Hits("/stages/tree"); n != 3 {
		t.Fatalf("stages/tree requests: %d, want 3", n)
	}
	if n := s.Hits("/wfapi/describe"); n != 0 {
		t.Fatalf("wfapi requests: %d, want 0 (the plugin answers on its own)", n)
	}
}

func TestStageGraphStaysChosenAfterA404(t *testing.T) {
	s := pgvServer(t)
	c := newTestClient(t, s)
	ctx := context.Background()
	if got, _ := c.StageGraph(ctx, "pipe", 4); len(got) != 4 {
		t.Fatalf("first answer from the plugin: %+v", got)
	}
	s.Plugins() // the plugin 404s for this call
	got, err := c.StageGraph(ctx, "pipe", 4)
	if err != nil || len(got) != 1 || got[0].Name != "flat" {
		t.Fatalf("fallback to wfapi: %+v, %v", got, err)
	}
	s.Plugins(jenkinstest.PipelineGraphView)
	if got, _ := c.StageGraph(ctx, "pipe", 4); len(got) != 4 {
		t.Fatalf("the source stays chosen: %+v", got)
	}
}

func TestStageGraphNonJSONMeansAbsent(t *testing.T) {
	var treeHits int
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/job/pipe/4/stages/tree":
			treeHits++
			_, _ = w.Write([]byte("<html>login</html>"))
		case "/job/pipe/4/wfapi/describe":
			_, _ = w.Write([]byte(`{"stages":[{"id":"1","name":"A","status":"SUCCESS"}]}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer ts.Close()
	c, err := New(Options{BaseURL: ts.URL})
	if err != nil {
		t.Fatal(err)
	}
	got, err := c.StageGraph(context.Background(), "pipe", 4)
	if err != nil || len(got) != 1 || got[0].Name != "A" {
		t.Fatalf("got %+v, %v", got, err)
	}
	_, _ = c.StageGraph(context.Background(), "pipe", 4)
	if treeHits != 1 {
		t.Fatalf("plugin probed %d times, want 1", treeHits)
	}
}
