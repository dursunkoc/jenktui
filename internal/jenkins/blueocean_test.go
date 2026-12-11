package jenkins

import (
	"context"
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/dursunkoc/jenktui/internal/jenkins/jenkinstest"
)

func blueFixture() []jenkinstest.BlueNode {
	start := time.UnixMilli(1_700_000_000_000)
	return []jenkinstest.BlueNode{
		{ID: "6", Name: "Build", State: "FINISHED", Result: "SUCCESS", Duration: 2 * time.Second, Start: start},
		{ID: "9", Name: "Test", State: "RUNNING", Result: "UNKNOWN", Start: start, Edges: []string{"20"}},
		{ID: "10", Name: "unit", Type: "PARALLEL", FirstParent: "9", State: "FINISHED", Result: "FAILURE", Duration: time.Second},
		{ID: "11", Name: "integration", Type: "PARALLEL", FirstParent: "9", State: "RUNNING", Result: "UNKNOWN", Edges: []string{"12"}},
		{ID: "12", Name: "setup", Type: "PARALLEL", FirstParent: "9", State: "FINISHED", Result: "SUCCESS", Duration: time.Second, Edges: []string{"13"}},
		{ID: "13", Name: "run", Type: "PARALLEL", FirstParent: "9", State: "RUNNING", Result: "UNKNOWN"},
		{ID: "20", Name: "Approve", State: "PAUSED", Result: "UNKNOWN", Edges: []string{"21"}},
		{ID: "21", Name: "Deploy", State: "QUEUED", Result: "UNKNOWN"},
	}
}

func blueServer(t *testing.T, job string) *jenkinstest.Server {
	s := jenkinstest.New(t).Plugins(jenkinstest.BlueOcean)
	s.Job(job).LastBuild(jenkinstest.Build{Number: 4, Building: true}).
		Pipeline(jenkinstest.Stage{Name: "flat", Status: jenkinstest.StageInProgress}).
		BlueNodes(blueFixture()...)
	return s
}

func TestStageGraphBlueOcean(t *testing.T) {
	c := newTestClient(t, blueServer(t, "pipe"))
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

func TestNormaliseBO(t *testing.T) {
	for _, tc := range []struct {
		state, result string
		want          StageStatus
	}{
		{"FINISHED", "SUCCESS", StageSuccess}, {"FINISHED", "FAILURE", StageFailed},
		{"FINISHED", "UNSTABLE", StageUnstable}, {"FINISHED", "ABORTED", StageAborted},
		{"FINISHED", "NOT_BUILT", StageNotExecuted}, {"FINISHED", "UNKNOWN", StageUnknown},
		{"RUNNING", "UNKNOWN", StageRunning}, {"QUEUED", "UNKNOWN", StageNotExecuted},
		{"NOT_BUILT", "NOT_BUILT", StageNotExecuted}, {"SKIPPED", "NOT_BUILT", StageAborted},
		{"PAUSED", "UNKNOWN", StagePaused}, {"NEW", "", StageUnknown},
	} {
		if got := normaliseBO(tc.state, tc.result); got != tc.want {
			t.Errorf("%s+%s: got %s want %s", tc.state, tc.result, got, tc.want)
		}
	}
}

func TestBlueOceanPath(t *testing.T) {
	c, err := New(Options{BaseURL: "http://x"})
	if err != nil {
		t.Fatal(err)
	}
	const p = "/blue/rest/organizations/jenkins"
	for name, want := range map[string]string{
		"pipe":                 p + "/pipelines/pipe",
		"team/api/build":       p + "/pipelines/team/pipelines/api/pipelines/build",
		"my job":               p + "/pipelines/my%20job",
		"app/feature%2Fx":      p + "/pipelines/app/branches/feature%252Fx",
		"team/app/fix%2Fa%2Fb": p + "/pipelines/team/pipelines/app/branches/fix%252Fa%252Fb",
	} {
		if got := c.blueOceanPath(name); got != want {
			t.Errorf("%s:\ngot  %s\nwant %s", name, got, want)
		}
	}
	// A branch with no '%' is known only through the catalog.
	if got := c.blueOceanPath("app/main"); got != p+"/pipelines/app/pipelines/main" {
		t.Errorf("before the catalog: %s", got)
	}
	c.mbProjects = map[string]bool{"app": true}
	if got := c.blueOceanPath("app/main"); got != p+"/pipelines/app/branches/main" {
		t.Errorf("after the catalog: %s", got)
	}
}

func TestStageGraphBlueOceanFolderAndMultibranch(t *testing.T) {
	s := jenkinstest.New(t).Plugins(jenkinstest.BlueOcean)
	s.Folder("team")
	s.Job("team/api").LastBuild(jenkinstest.Build{Number: 2, Building: true}).Pipeline(jenkinstest.Stage{Name: "flat"}).
		BlueNodes(jenkinstest.BlueNode{ID: "1", Name: "folder-job", State: "RUNNING"})
	mb := s.Multibranch("app")
	mb.Branch("feature/x").LastBuild(jenkinstest.Build{Number: 3, Building: true}).Pipeline(jenkinstest.Stage{Name: "flat"}).
		BlueNodes(jenkinstest.BlueNode{ID: "1", Name: "branch-job", State: "RUNNING"})
	mb.Branch("main").LastBuild(jenkinstest.Build{Number: 5, Building: true}).Pipeline(jenkinstest.Stage{Name: "flat"}).
		BlueNodes(jenkinstest.BlueNode{ID: "1", Name: "main-job", State: "RUNNING"})
	c := newTestClient(t, s)
	ctx := context.Background()
	for _, tc := range []struct {
		job, want string
		num       int
	}{{"team/api", "folder-job", 2}, {"app/feature%2Fx", "branch-job", 0}} {
		got, err := c.StageGraph(ctx, tc.job, tc.num)
		if err != nil || len(got) != 1 || got[0].Name != tc.want {
			t.Fatalf("%s: %+v, %v", tc.job, got, err)
		}
	}
	// "main" has no '%': only the catalog says it is a branch.
	if _, err := c.ListCatalog(ctx, ""); err != nil {
		t.Fatal(err)
	}
	got, err := c.StageGraph(ctx, "app/main", 5)
	if err != nil || len(got) != 1 || got[0].Name != "main-job" {
		t.Fatalf("app/main: %+v, %v", got, err)
	}
}

func TestStageGraphProbeOrderFallbacks(t *testing.T) {
	both := func(t *testing.T, plugins ...string) (*jenkinstest.Server, *Client) {
		s := jenkinstest.New(t).Plugins(plugins...)
		s.Job("pipe").LastBuild(jenkinstest.Build{Number: 4, Building: true}).
			Pipeline(jenkinstest.Stage{Name: "flat", Status: jenkinstest.StageInProgress}).
			GraphTree(jenkinstest.GraphStage{ID: "pgv", Name: "from-pgv", State: jenkinstest.GraphRunning}).
			BlueNodes(jenkinstest.BlueNode{ID: "bo", Name: "from-bo", State: "RUNNING"})
		return s, newTestClient(t, s)
	}
	first := func(c *Client) string {
		st, err := c.StageGraph(context.Background(), "pipe", 4)
		if err != nil || len(st) != 1 {
			t.Fatalf("%+v, %v", st, err)
		}
		return st[0].Name
	}
	// Both installed: Pipeline Graph View wins and Blue Ocean is never asked.
	s, c := both(t, jenkinstest.PipelineGraphView, jenkinstest.BlueOcean)
	if got := first(c); got != "from-pgv" || s.Hits("/blue/rest") != 0 {
		t.Fatalf("both: %s, blue hits %d", got, s.Hits("/blue/rest"))
	}
	// Only Blue Ocean: PGV is tried first (404), then Blue Ocean answers.
	s, c = both(t, jenkinstest.BlueOcean)
	if got := first(c); got != "from-bo" || s.Hits("/stages/tree") != 1 || s.Hits("/wfapi/describe") != 0 {
		t.Fatalf("blue only: %s, tree %d, wfapi %d", got, s.Hits("/stages/tree"), s.Hits("/wfapi/describe"))
	}
	// Neither: wfapi after both were tried.
	s, c = both(t)
	if got := first(c); got != "flat" || s.Hits("/stages/tree") != 1 || s.Hits("/blue/rest") != 1 {
		t.Fatalf("neither: %s, tree %d, blue %d", got, s.Hits("/stages/tree"), s.Hits("/blue/rest"))
	}
	first(c)
	if s.Hits("/stages/tree") != 1 || s.Hits("/blue/rest") != 1 {
		t.Fatal("none is remembered: no further probing")
	}
}

func TestStageGraphBlueOceanStaysChosen(t *testing.T) {
	s := blueServer(t, "pipe")
	c := newTestClient(t, s)
	ctx := context.Background()
	if got, _ := c.StageGraph(ctx, "pipe", 4); len(got) != 4 {
		t.Fatalf("first: %+v", got)
	}
	treeHits := s.Hits("/stages/tree")
	s.Plugins() // Blue Ocean 404s once
	if got, err := c.StageGraph(ctx, "pipe", 4); err != nil || len(got) != 1 || got[0].Name != "flat" {
		t.Fatalf("fallback to wfapi: %+v, %v", got, err)
	}
	s.Plugins(jenkinstest.BlueOcean)
	if got, _ := c.StageGraph(ctx, "pipe", 4); len(got) != 4 {
		t.Fatalf("stays chosen: %+v", got)
	}
	if s.Hits("/stages/tree") != treeHits {
		t.Fatal("Pipeline Graph View was probed again")
	}
}

// boNodes reads literal Blue Ocean nodes JSON.
func boNodes(t *testing.T, js string) []boNode {
	t.Helper()
	var nodes []boNode
	if err := json.Unmarshal([]byte(js), &nodes); err != nil {
		t.Fatal(err)
	}
	return nodes
}

func stageNames(ss []Stage) (out []string) {
	for _, s := range ss {
		out = append(out, s.Name)
		if len(s.Children) > 0 {
			out = append(out, "["+strings.Join(stageNames(s.Children), ",")+"]")
		}
	}
	return
}

func countAll(ss []Stage) int {
	n := 0
	for _, s := range ss {
		n += 1 + countAll(s.Children)
	}
	return n
}

// boTree never drops a node: an orphan (firstParent names no node), nodes in
// a firstParent cycle and stages in a row inside a stage all end up in the tree.
func TestBoTreeKeepsEveryNode(t *testing.T) {
	cases := map[string]struct {
		js   string
		want string
	}{
		"orphan becomes a top-level stage in list order": {
			`[{"id":"1","displayName":"Build"},{"id":"2","displayName":"Orphan","firstParent":"99"},{"id":"3","displayName":"Deploy"}]`,
			"Build Orphan Deploy"},
		"firstParent chain of stages": {
			`[{"id":"1","displayName":"Build","edges":[{"id":"2"}]},
			  {"id":"2","displayName":"Test","firstParent":"1","edges":[{"id":"3"}]},
			  {"id":"3","displayName":"Deploy","firstParent":"2"}]`,
			"Build [Test [Deploy]]"},
		"stages in a row inside a stage follow by edges": {
			`[{"id":"1","displayName":"Outer","edges":[{"id":"4"}]},
			  {"id":"2","displayName":"inner-a","firstParent":"1","edges":[{"id":"3"}]},
			  {"id":"3","displayName":"inner-b","firstParent":"1"},
			  {"id":"4","displayName":"After"}]`,
			"Outer [inner-a inner-b] After"},
		"a firstParent cycle is kept": {
			`[{"id":"1","displayName":"Build"},{"id":"2","displayName":"a","firstParent":"3"},{"id":"3","displayName":"b","firstParent":"2"}]`,
			"Build a [b]"},
	}
	for name, c := range cases {
		nodes := boNodes(t, c.js)
		tree := boTree(nodes)
		if countAll(tree) != len(nodes) {
			t.Errorf("%s: %d of %d nodes kept: %v", name, countAll(tree), len(nodes), stageNames(tree))
		}
		if got := strings.NewReplacer(",", " ").Replace(strings.Join(stageNames(tree), " ")); got != c.want {
			t.Errorf("%s: got %q want %q", name, got, c.want)
		}
	}
}
