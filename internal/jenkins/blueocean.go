package jenkins

import (
	"context"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// boNode is one node of Blue Ocean's runs/<n>/nodes/ list. The list is flat:
// a parallel branch has type PARALLEL and firstParent = the id of its stage,
// and the stages in a row inside a branch follow by edges.
type boNode struct {
	ID          string  `json:"id"`
	Name        string  `json:"displayName"`
	State       string  `json:"state"`
	Result      string  `json:"result"`
	Type        string  `json:"type"`
	FirstParent *string `json:"firstParent"`
	Edges       []struct {
		ID string `json:"id"`
	} `json:"edges"`
	Duration *int64 `json:"durationInMillis"`
	Start    string `json:"startTime"`
}

// blueOceanStages reads Blue Ocean's nodes API for a build.
func (c *Client) blueOceanStages(ctx context.Context, fullName string, number int) ([]Stage, error) {
	if number == 0 {
		// Blue Ocean has no lastBuild alias: ask Jenkins for the number.
		var r struct {
			Number int `json:"number"`
		}
		resp, err := c.do(ctx, http.MethodGet, jobPath(fullName)+"/lastBuild/api/json?tree=number", &r)
		if err != nil {
			if resp != nil && resp.StatusCode == http.StatusNotFound {
				return nil, errSourceAbsent
			}
			return nil, err
		}
		number = r.Number
	}
	var nodes []boNode
	resp, err := c.do(ctx, http.MethodGet, c.blueOceanPath(fullName)+"/runs/"+strconv.Itoa(number)+"/nodes/", &nodes)
	if err != nil {
		if resp != nil && resp.StatusCode == http.StatusNotFound {
			return nil, errSourceAbsent
		}
		if resp != nil && resp.StatusCode == http.StatusOK && strings.HasPrefix(err.Error(), "decode response") {
			return nil, errSourceAbsent // not JSON, such as a login page
		}
		return nil, err
	}
	return boTree(nodes), nil
}

// blueOceanPath is the Blue Ocean URL path of a job, without the trailing
// /runs/...:
//
//	plain or folder job a/b:      /blue/rest/organizations/jenkins/pipelines/a/pipelines/b
//	Multibranch branch app/feature%2Fx:
//	                              .../pipelines/app/branches/feature%252Fx
//
// A job is a Multibranch branch when its parent is a Multibranch Project that
// ListCatalog has seen, or, for a catalog not read yet, when its last segment
// holds a '%' (Jenkins forbids '%' in job names, so it is an encoded branch
// name, see escSeg). A branch such as "main" is therefore recognised only
// through the catalog. The branch name is encoded twice, because Blue Ocean
// decodes the path once and then once more as the branch name.
func (c *Client) blueOceanPath(fullName string) string {
	parts := strings.Split(strings.Trim(fullName, "/"), "/")
	last := len(parts) - 1
	branch := false
	if last >= 1 {
		c.mbMu.Lock()
		branch = c.mbProjects[strings.Join(parts[:last], "/")]
		c.mbMu.Unlock()
		branch = branch || strings.Contains(parts[last], "%")
	}
	var sb strings.Builder
	sb.WriteString("/blue/rest/organizations/jenkins")
	for i, p := range parts {
		if i == last && branch {
			dec, err := url.PathUnescape(p)
			if err != nil {
				dec = p
			}
			sb.WriteString("/branches/" + url.PathEscape(url.PathEscape(dec)))
			continue
		}
		sb.WriteString("/pipelines/" + url.PathEscape(p))
	}
	return sb.String()
}

// boTree builds the Stage trees: top-level nodes (no firstParent) in list
// order; under a stage, its PARALLEL nodes are branches, and the nodes that
// follow a branch's first node by edges (or name it as firstParent) are the
// chain of stages in that branch.
func boTree(nodes []boNode) []Stage {
	byParent := map[string][]boNode{}
	byID := map[string]boNode{}
	var top []boNode
	for _, n := range nodes {
		byID[n.ID] = n
		if n.FirstParent == nil || *n.FirstParent == "" {
			top = append(top, n)
		} else {
			byParent[*n.FirstParent] = append(byParent[*n.FirstParent], n)
		}
	}
	seen := map[string]bool{}
	var build func(n boNode, parallel bool) Stage
	build = func(n boNode, parallel bool) Stage {
		seen[n.ID] = true
		st := Stage{ID: n.ID, Name: n.Name, Parallel: parallel, Status: normaliseBO(n.State, n.Result)}
		if n.Duration != nil && *n.Duration > 0 {
			st.Duration = time.Duration(*n.Duration) * time.Millisecond
		}
		st.StartTime = parseBOTime(n.Start)
		group := byParent[n.ID]
		inGroup := map[string]bool{}
		targets := map[string]bool{}
		for _, g := range group {
			inGroup[g.ID] = true
		}
		for _, g := range append([]boNode{n}, group...) {
			for _, e := range g.Edges {
				if inGroup[e.ID] {
					targets[e.ID] = true
				}
			}
		}
		for _, g := range group {
			if targets[g.ID] || seen[g.ID] {
				continue
			}
			// A head of the group: a branch of this stage, or (inside a
			// branch) the first stage of its chain.
			st.Children = append(st.Children, build(g, g.Type == "PARALLEL" && !parallel))
			// Follow the chain of a branch by edges: the next nodes are
			// stages in a row inside the branch.
			if g.Type == "PARALLEL" && !parallel {
				br := &st.Children[len(st.Children)-1]
				for cur := g; ; {
					var next *boNode
					for _, e := range cur.Edges {
						if x, ok := byID[e.ID]; ok && inGroup[e.ID] && !seen[e.ID] {
							next = &x
							break
						}
					}
					if next == nil {
						break
					}
					br.Children = append(br.Children, build(*next, false))
					cur = *next
				}
			}
		}
		return st
	}
	out := make([]Stage, 0, len(top))
	for _, n := range top {
		out = append(out, build(n, false))
	}
	return out
}

func parseBOTime(s string) time.Time {
	if s == "" {
		return time.Time{}
	}
	for _, layout := range []string{"2006-01-02T15:04:05.000-0700", time.RFC3339Nano} {
		if t, err := time.Parse(layout, s); err == nil {
			return t.Local()
		}
	}
	return time.Time{}
}

func normaliseBO(state, result string) StageStatus {
	switch strings.ToUpper(state) {
	case "FINISHED":
		switch strings.ToUpper(result) {
		case "SUCCESS":
			return StageSuccess
		case "FAILURE":
			return StageFailed
		case "UNSTABLE":
			return StageUnstable
		case "ABORTED":
			return StageAborted
		case "NOT_BUILT":
			return StageNotExecuted
		}
		return StageUnknown
	case "RUNNING":
		return StageRunning
	case "QUEUED", "NOT_BUILT":
		return StageNotExecuted
	case "SKIPPED":
		return StageAborted
	case "PAUSED":
		return StagePaused
	}
	return StageUnknown
}
