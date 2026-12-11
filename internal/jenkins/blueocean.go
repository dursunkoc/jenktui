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
			return nil, sourceError(resp, err)
		}
		number = r.Number
	}
	var nodes []boNode
	resp, err := c.do(ctx, http.MethodGet, c.blueOceanPath(fullName)+"/runs/"+strconv.Itoa(number)+"/nodes/", &nodes)
	if err != nil {
		return nil, sourceError(resp, err)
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

// boTree builds the Stage trees and never drops a node. Top-level stages are
// the nodes with no firstParent, or whose firstParent names no node (an
// orphan), in list order. Under a stage, its PARALLEL nodes are branches and
// the nodes that follow a branch's first node by edges are the chain of stages
// in that branch; any other node naming the stage as firstParent is a stage
// nested in it, and the nodes that follow it by edges are the next stages in
// the same row. A node that is still unplaced (a firstParent cycle, an edge
// target whose source is not in the group) is kept: in its group, or as a
// top-level stage at the end.
func boTree(nodes []boNode) []Stage {
	byParent := map[string][]boNode{}
	byID := map[string]boNode{}
	for _, n := range nodes {
		byID[n.ID] = n
	}
	var top []boNode
	for _, n := range nodes {
		if _, ok := byID[deref(n.FirstParent)]; !ok {
			top = append(top, n)
		} else {
			byParent[*n.FirstParent] = append(byParent[*n.FirstParent], n)
		}
	}
	seen := map[string]bool{}
	var build func(n boNode, parallel bool) Stage
	// chainAfter follows edges inside the group: the next nodes are stages in
	// a row after head.
	chainAfter := func(head boNode, inGroup map[string]bool) []Stage {
		var chain []Stage
		for cur := head; ; {
			next, ok := nextInGroup(cur, byID, inGroup, seen)
			if !ok {
				return chain
			}
			chain = append(chain, build(next, false))
			cur = next
		}
	}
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
			// A head of the group: a branch of this stage (its chain hangs
			// below it), or a stage nested in it (its row continues beside it).
			isBranch := g.Type == "PARALLEL" && !parallel
			child := build(g, isBranch)
			chain := chainAfter(g, inGroup)
			if isBranch {
				child.Children = append(child.Children, chain...)
				st.Children = append(st.Children, child)
				continue
			}
			st.Children = append(append(st.Children, child), chain...)
		}
		for _, g := range group {
			if !seen[g.ID] {
				st.Children = append(st.Children, build(g, false))
			}
		}
		return st
	}
	out := make([]Stage, 0, len(top))
	for _, n := range top {
		out = append(out, build(n, false))
	}
	for _, n := range nodes {
		if !seen[n.ID] {
			out = append(out, build(n, false))
		}
	}
	return out
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// nextInGroup is the first node cur has an edge to that is in the group and
// not built yet.
func nextInGroup(cur boNode, byID map[string]boNode, inGroup, seen map[string]bool) (boNode, bool) {
	for _, e := range cur.Edges {
		if x, ok := byID[e.ID]; ok && inGroup[e.ID] && !seen[e.ID] {
			return x, true
		}
	}
	return boNode{}, false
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
