package jenkins

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"sync"
	"time"
)

// errSourceAbsent means a stage source is not installed on the server (a 404,
// or an answer that is not the plugin's JSON, such as a login page).
var errSourceAbsent = errors.New("stage source absent")

// errSourceFailed means a source answered with an HTTP error status (401, 403,
// 500, ...). It says nothing about whether the source is installed, so the
// client tries the next source for this call and remembers nothing.
var errSourceFailed = errors.New("stage source failed")

// sourceError turns the result of a source's request into what stageSource.fetch
// returns: errSourceAbsent for a 404 or a 200 that is not JSON (a login page),
// errSourceFailed (wrapping err) for any other HTTP error status, and err
// itself for a transport error (timeout, refused), which has no response.
func sourceError(resp *http.Response, err error) error {
	switch {
	case err == nil, resp == nil:
		return err
	case resp.StatusCode == http.StatusNotFound:
		return errSourceAbsent
	case resp.StatusCode == http.StatusOK && errors.Is(err, errDecode):
		return errSourceAbsent
	case resp.StatusCode >= 400:
		return fmt.Errorf("%w: %w", errSourceFailed, err)
	}
	return err
}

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
// 404 from the chosen source falls back to wfapi for that call only. An HTTP
// error status (401, 403, 500, ...) from a source makes the call try the next
// source and teaches nothing; a transport error is returned. Like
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
			if errors.Is(err, errSourceAbsent) || errors.Is(err, errSourceFailed) {
				return c.Stages(ctx, fullName, number) // this call only
			}
			return st, err
		}
		return c.Stages(ctx, fullName, number)
	}
	failed := false // a source failed with an HTTP error: learn nothing
	for _, src := range stageSources {
		st, err := src.fetch(c, ctx, fullName, number)
		if errors.Is(err, errSourceAbsent) {
			continue
		}
		if errors.Is(err, errSourceFailed) {
			failed = true
			continue
		}
		if err != nil {
			return nil, err
		}
		if !failed { // an earlier source failed: it may be the better one, ask again next time
			ch.mu.Lock()
			ch.probed, ch.name = true, src.name
			ch.mu.Unlock()
		}
		return st, nil
	}
	st, err := c.Stages(ctx, fullName, number)
	if err == nil && !failed {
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
		return nil, sourceError(resp, err)
	}
	if r.Status != "ok" || r.Data == nil {
		return nil, errSourceAbsent
	}
	return pgvStageList(r.Data.Stages), nil
}

// pgvStageList converts the top-level nodes in order; a node's nextSibling
// chain follows it as further top-level stages, so no node is left out.
func pgvStageList(nodes []pgvNode) []Stage {
	out := make([]Stage, 0, len(nodes))
	for _, n := range nodes {
		for c := &n; c != nil; c = c.NextSibling {
			out = append(out, c.convert())
		}
	}
	return out
}

// convert reads a node and the nodes nested in it. Stages in a row are linked
// by nextSibling. A branch's chain is read in both shapes seen or expected:
// hanging off the branch node itself (its nextSibling) or listed under its
// children; a stage's children each carry their own nextSibling chain.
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
			conv := c.convert()
			if c == &ch && c.Type == "PARALLEL" {
				// chain hanging off the branch node
				for x := c.NextSibling; x != nil; x = x.NextSibling {
					conv.Children = append(conv.Children, x.convert())
				}
				st.Children = append(st.Children, conv)
				break
			}
			st.Children = append(st.Children, conv)
		}
	}
	return st
}
