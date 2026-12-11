package jenkins

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"sync"
	"time"
)

// errSourceAbsent means a stage source is not installed on the server (a 404,
// or an answer that is not the plugin's JSON, such as a login page).
var errSourceAbsent = errors.New("stage source absent")

// stageSource is one place a build's stage structure can come from. fetch
// returns errSourceAbsent when the source is not there; any other error is a
// failure of this request and says nothing about the source.
type stageSource struct {
	name  string
	fetch func(c *Client, ctx context.Context, fullName string, number int) ([]Stage, error)
}

// stageSources are the structure sources in the order they are probed; wfapi
// (Client.Stages) is the fallback after them and is not in the list. To add a
// source, append it here.
var stageSources = []stageSource{
	{name: "pipeline-graph-view", fetch: (*Client).pgvStages},
	{name: "blue-ocean", fetch: (*Client).blueOceanStages},
}

// stageChoice is what the client has learned about a server.
type stageChoice struct {
	mu     sync.Mutex
	probed bool   // the sources have been tried
	name   string // the source that answered; "" = none answered, use wfapi
}

// StageGraph returns the stages of a build (number 0 = last build) with their
// structure: Parallel Branches and chains of stages inside a branch. It asks
// the stage sources in order (Pipeline Graph View, then Blue Ocean) and then wfapi (Stages).
// The first source that answers is remembered for the server, so later calls
// make one request; when none answers, wfapi is used from then on. A later
// 404 from the chosen source falls back to wfapi for that call only. Like
// Stages it returns ErrNoStages for a build without stages.
func (c *Client) StageGraph(ctx context.Context, fullName string, number int) ([]Stage, error) {
	ch := &c.stageChoice
	ch.mu.Lock()
	probed, name := ch.probed, ch.name
	ch.mu.Unlock()

	if probed {
		for _, src := range stageSources {
			if src.name != name {
				continue
			}
			st, err := src.fetch(c, ctx, fullName, number)
			if errors.Is(err, errSourceAbsent) {
				return c.Stages(ctx, fullName, number) // this run only
			}
			return st, err
		}
		return c.Stages(ctx, fullName, number)
	}
	for _, src := range stageSources {
		st, err := src.fetch(c, ctx, fullName, number)
		if errors.Is(err, errSourceAbsent) {
			continue
		}
		if err != nil {
			return nil, err
		}
		ch.mu.Lock()
		ch.probed, ch.name = true, src.name
		ch.mu.Unlock()
		return st, nil
	}
	st, err := c.Stages(ctx, fullName, number)
	if err == nil {
		// wfapi answered, so the job is a pipeline and the plugins are really
		// absent. A 404 here may only mean a freestyle job: probe again later.
		ch.mu.Lock()
		ch.probed, ch.name = true, ""
		ch.mu.Unlock()
	}
	return st, err
}

// pgvNode is one node of Pipeline Graph View's stages/tree.
type pgvNode struct {
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	State       string    `json:"state"`
	Type        string    `json:"type"`
	Start       int64     `json:"startTimeMillis"`
	Duration    *int64    `json:"totalDurationMillis"`
	Children    []pgvNode `json:"children"`
	NextSibling *pgvNode  `json:"nextSibling"`
}

// pgvStages reads <run>/stages/tree.
func (c *Client) pgvStages(ctx context.Context, fullName string, number int) ([]Stage, error) {
	var r struct {
		Status string `json:"status"`
		Data   *struct {
			Stages []pgvNode `json:"stages"`
		} `json:"data"`
	}
	resp, err := c.do(ctx, http.MethodGet, jobPath(fullName)+"/"+buildRef(number)+"/stages/tree", &r)
	if err != nil {
		if resp != nil && resp.StatusCode == http.StatusNotFound {
			return nil, errSourceAbsent
		}
		if resp != nil && resp.StatusCode == http.StatusOK && strings.HasPrefix(err.Error(), "decode response") {
			return nil, errSourceAbsent // not JSON, such as a login page
		}
		return nil, err
	}
	if r.Status != "ok" || r.Data == nil {
		return nil, errSourceAbsent
	}
	out := make([]Stage, 0, len(r.Data.Stages))
	for _, n := range r.Data.Stages {
		out = append(out, n.convert())
	}
	return out, nil
}

// convert reads a node and the nodes nested in it. Inside a node, each child
// is followed by its nextSibling chain, as stages in a row.
func (n pgvNode) convert() Stage {
	st := Stage{ID: n.ID, Name: n.Name, Parallel: n.Type == "PARALLEL", Status: normalisePGV(n.State)}
	if n.Duration != nil {
		st.Duration = time.Duration(*n.Duration) * time.Millisecond
	}
	if n.Start > 0 {
		st.StartTime = time.UnixMilli(n.Start)
	}
	for _, ch := range n.Children {
		for c := &ch; c != nil; c = c.NextSibling {
			st.Children = append(st.Children, c.convert())
		}
	}
	return st
}

func normalisePGV(s string) StageStatus {
	switch strings.ToLower(s) {
	case "success", "finished":
		return StageSuccess
	case "failure":
		return StageFailed
	case "running":
		return StageRunning
	case "queued", "not_built":
		return StageNotExecuted
	case "skipped", "aborted":
		return StageAborted
	case "paused":
		return StagePaused
	case "unstable":
		return StageUnstable
	}
	return StageUnknown
}
