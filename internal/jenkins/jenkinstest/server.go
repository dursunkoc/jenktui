// Package jenkinstest provides an in-process fake Jenkins server that mimics
// the real JSON API shapes, for use in tests across the repository.
package jenkinstest

import (
	"encoding/json"
	"encoding/pem"
	"fmt"
	"html"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// Parameter definition types, as reported in "type" by Jenkins.
const (
	TypeString   = "StringParameterDefinition"
	TypeBoolean  = "BooleanParameterDefinition"
	TypeChoice   = "ChoiceParameterDefinition"
	TypePassword = "PasswordParameterDefinition"
	TypeText     = "TextParameterDefinition"
)

// Stage statuses as reported by the Pipeline REST API (wfapi).
const (
	StageSuccess     = "SUCCESS"
	StageFailed      = "FAILED"
	StageInProgress  = "IN_PROGRESS"
	StageNotExecuted = "NOT_EXECUTED"
	StagePausedInput = "PAUSED_PENDING_INPUT"
)

// Plugins that add stage structure, for Server.Plugins.
const (
	PipelineGraphView = "pipeline-graph-view"
	BlueOcean         = "blueocean"
)

// States of the Pipeline Graph View plugin's stages/tree JSON.
const (
	GraphQueued   = "queued"
	GraphRunning  = "running"
	GraphPaused   = "paused"
	GraphSkipped  = "skipped"
	GraphNotBuilt = "not_built"
	GraphFinished = "finished"
	GraphSuccess  = "success"
	GraphUnstable = "unstable"
	GraphFailure  = "failure"
	GraphAborted  = "aborted"
)

// CrumbHeaderName is the CSRF header the fake expects when the crumb issuer is on.
const (
	CrumbHeaderName   = "Jenkins-Crumb"
	defaultCrumbValue = "fake-crumb"
)

// Param is a parameter definition for a job.
type Param struct {
	Type        string
	Name        string
	Description string
	Default     string
	Choices     []string
}

// StringParam builds a StringParameterDefinition.
func StringParam(name, desc, def string) Param {
	return Param{Type: TypeString, Name: name, Description: desc, Default: def}
}

// BoolParam builds a BooleanParameterDefinition.
func BoolParam(name, desc string, def bool) Param {
	return Param{Type: TypeBoolean, Name: name, Description: desc, Default: strconv.FormatBool(def)}
}

// ChoiceParam builds a ChoiceParameterDefinition; the first choice is the default.
func ChoiceParam(name, desc string, choices ...string) Param {
	p := Param{Type: TypeChoice, Name: name, Description: desc, Choices: choices}
	if len(choices) > 0 {
		p.Default = choices[0]
	}
	return p
}

// PasswordParam builds a PasswordParameterDefinition.
func PasswordParam(name, desc string) Param {
	return Param{Type: TypePassword, Name: name, Description: desc}
}

// TextParam builds a TextParameterDefinition (multi-line string).
func TextParam(name, desc, def string) Param {
	return Param{Type: TypeText, Name: name, Description: desc, Default: def}
}

// Build describes one build of a job.
type Build struct {
	Number    int
	Result    string // SUCCESS, FAILURE, UNSTABLE, ABORTED; ignored while Building
	Building  bool
	Timestamp time.Time
	Duration  time.Duration

	// EstimatedDuration is Jenkins' estimate for a running build; zero is
	// served as -1, as Jenkins does when it has no estimate.
	EstimatedDuration time.Duration
	Causes            []Cause      // why the build started
	Changes           []Change     // commits in the build's change set
	Params            []BuildParam // parameter values the build ran with
}

// Cause is one reason a build started (a CauseAction entry).
type Cause struct {
	Description string // shortDescription, e.g. "Started by user Ada"
	User        string // userId; a cause with a user is a UserIdCause
	UserName    string // userName; only served together with User
	Class       string // _class of a cause with no user (CauseTimer, CauseUpstream, ...); empty = generic
}

// Cause classes for causes without a user.
const (
	CauseTimer    = "hudson.triggers.TimerTrigger$TimerTriggerCause"
	CauseUpstream = "hudson.model.Cause$UpstreamCause"
	CauseSCM      = "hudson.triggers.SCMTrigger$SCMTriggerCause"
)

// Change is one commit in a build's change set.
type Change struct {
	Commit, Author, Message string
}

// BuildParam is a parameter value a build ran with. Kind is a parameter
// definition type (TypeString when empty, TypeBoolean, TypePassword); Value is
// "true" or "false" for a boolean. Passwords are served without a value.
type BuildParam struct {
	Name, Value string
	Kind        string
}

// StringBuildParam is a string parameter value.
func StringBuildParam(name, value string) BuildParam {
	return BuildParam{Name: name, Value: value, Kind: TypeString}
}

// BoolBuildParam is a boolean parameter value.
func BoolBuildParam(name string, value bool) BuildParam {
	return BuildParam{Name: name, Value: strconv.FormatBool(value), Kind: TypeBoolean}
}

// PasswordBuildParam is a password parameter value; Jenkins never reveals it.
func PasswordBuildParam(name string) BuildParam {
	return BuildParam{Name: name, Kind: TypePassword}
}

// Test case statuses as reported by Jenkins' test result API.
const (
	CasePassed     = "PASSED"
	CaseSkipped    = "SKIPPED"
	CaseFailed     = "FAILED"
	CaseFixed      = "FIXED"
	CaseRegression = "REGRESSION"
)

// TestReport is a build's JUnit test report. When all three counts are zero
// they are derived from the cases (FAILED and REGRESSION count as failures,
// PASSED and FIXED as passes, SKIPPED as skips).
type TestReport struct {
	FailCount, PassCount, SkipCount int
	Suites                          []TestSuite
}

// TestSuite is a group of test cases.
type TestSuite struct {
	Name  string
	Cases []TestCase
}

// TestCase is one test result.
type TestCase struct {
	ClassName, Name, Status       string
	ErrorDetails, ErrorStackTrace string
}

// Stage is a pipeline stage; Children model parallel branches.
type Stage struct {
	Name     string
	Status   string
	Duration time.Duration
	Children []Stage
	Log      string // console output of this node, served by wfapi/log
}

// GraphStage is one node of the Pipeline Graph View stages/tree JSON, as the
// plugin sends it: Children are the nested nodes (the branches of a parallel
// stage, the stages inside a branch) and Next is the next stage of a
// sequential chain (its nextSibling).
type GraphStage struct {
	ID       string // "" = generated ("g1", "g2", ...)
	Name     string
	State    string // Graph* constants, or anything for an unknown one
	Parallel bool   // type PARALLEL (a branch) instead of STAGE
	Duration time.Duration
	Start    time.Time
	Children []GraphStage
	Next     *GraphStage
}

// BlueNode is one node of Blue Ocean's runs/<n>/nodes/ JSON, as the plugin
// sends it (a flat list): a branch has Type "PARALLEL" and FirstParent = the
// ID of its stage; Edges are the IDs of the next nodes.
type BlueNode struct {
	ID          string
	Name        string
	State       string // RUNNING, FINISHED, QUEUED, PAUSED, SKIPPED, NOT_BUILT
	Result      string // SUCCESS, FAILURE, UNSTABLE, ABORTED, NOT_BUILT, UNKNOWN
	Type        string // "STAGE" (default) or "PARALLEL"
	FirstParent string // "" = null
	Edges       []string
	Duration    time.Duration
	Start       time.Time
}

// QueueItem is an entry in the build queue.
type QueueItem struct {
	ID         int
	Job        string // full name, e.g. "team/build"
	Why        string
	Params     url.Values
	Executable int // build number once the item has left the queue; 0 = still queued

	// Optional queue-state flags reported in the item JSON.
	Blocked, Buildable, Cancelled bool
}

// Trigger records one POST to /build or /buildWithParameters.
type Trigger struct {
	Job      string
	Endpoint string // "build" or "buildWithParameters"
	Params   url.Values
	QueueID  int
}

// Stop records one POST to /job/x/<n>/stop.
type Stop struct {
	Job    string
	Number int
}

type node struct {
	name     string
	folder   bool
	multi    bool // multibranch project (also a folder)
	params   []Param
	last     *Build   // the newest build; serves lastBuild and the log, stages
	builds   []*Build // all builds, newest first
	disabled bool
	pipeline bool
	stages   []Stage
	graph    []GraphStage        // served by Pipeline Graph View's stages/tree
	blue     []BlueNode          // served by Blue Ocean's runs/<n>/nodes/
	log      string              // console output of the last build
	reports  map[int]*TestReport // by build number; 0 = whatever build is last
}

// Server is a fake Jenkins.
type Server struct {
	// URL is the base URL of the server.
	URL string

	t  *testing.T
	ts *httptest.Server

	mu        sync.Mutex
	user, tok string
	crumbOn   bool
	crumb     string
	// crumbSession ties the crumb to a web session as Jenkins >= 2.176 does:
	// the issuer sets a JSESSIONID cookie and POSTs must send it back.
	crumbSession   bool
	crumbForbidden bool             // the crumb issuer itself answers 403
	nodes          map[string]*node // key: full name; "" is root
	queue          []QueueItem
	nextQueue      int
	triggers       []Trigger
	stops          []Stop
	cancels        []int             // queue item ids passed to /queue/cancelItem
	rejects        map[string]reject // job full name -> forced answer to trigger POSTs
	plugins        map[string]bool   // installed plugins that add stage structure; none by default
	hits           []string          // every request path, in order
}

type reject struct {
	status int
	body   string
}

// New starts a fake Jenkins that is closed via t.Cleanup. Default credentials
// are "me"/"tok"; the crumb issuer is off.
func New(t *testing.T) *Server {
	t.Helper()
	return newServer(t, false)
}

// NewTLS is New served over HTTPS with httptest's self-signed certificate, for
// testing certificate errors. The URL starts with "https://"; CACertPEM
// returns the certificate that makes it trusted.
func NewTLS(t *testing.T) *Server {
	t.Helper()
	return newServer(t, true)
}

func newServer(t *testing.T, tlsOn bool) *Server {
	t.Helper()
	s := &Server{
		t: t, user: "me", tok: "tok", crumb: defaultCrumbValue, nextQueue: 100,
		nodes: map[string]*node{"": {folder: true}},
	}
	if tlsOn {
		// Untrusted-certificate clients abort handshakes; keep that out of test logs.
		ts := httptest.NewUnstartedServer(http.HandlerFunc(s.serve))
		ts.Config.ErrorLog = log.New(io.Discard, "", 0)
		ts.StartTLS()
		s.ts = ts
	} else {
		s.ts = httptest.NewServer(http.HandlerFunc(s.serve))
	}
	s.URL = s.ts.URL
	t.Cleanup(s.ts.Close)
	return s
}

// Client returns the underlying HTTP client usable for TLS-less requests.
func (s *Server) Client() *http.Client { return s.ts.Client() }

// CACertPEM returns the PEM-encoded certificate of a NewTLS server (nil for a
// plain HTTP server), suitable for a ca_cert file.
func (s *Server) CACertPEM() []byte {
	if s.ts.TLS == nil || len(s.ts.TLS.Certificates) == 0 {
		return nil
	}
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: s.ts.TLS.Certificates[0].Certificate[0]})
}

// RejectTrigger makes POSTs to /build and /buildWithParameters of job (full
// name) answer with status and body instead of queueing a build; nothing is
// recorded in Triggers. Use it to model a job the user may not build (403).
func (s *Server) RejectTrigger(job string, status int, body string) *Server {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.rejects == nil {
		s.rejects = map[string]reject{}
	}
	s.rejects[job] = reject{status: status, body: body}
	return s
}

// SetAuth sets the accepted basic-auth credentials.
func (s *Server) SetAuth(user, token string) *Server {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.user, s.tok = user, token
	return s
}

// User and Token return the accepted credentials.
func (s *Server) User() string  { s.mu.Lock(); defer s.mu.Unlock(); return s.user }
func (s *Server) Token() string { s.mu.Lock(); defer s.mu.Unlock(); return s.tok }

// EnableCrumb toggles the CSRF crumb issuer. When on, POSTs must carry the
// crumb header (CrumbHeaderName) with value Crumb(), else 403.
func (s *Server) EnableCrumb(on bool) *Server {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.crumbOn = on
	return s
}

// SessionBoundCrumb makes the crumb valid only together with the session
// cookie handed out by the crumb issuer (real Jenkins behaviour since 2.176).
// Requires EnableCrumb(true).
func (s *Server) SessionBoundCrumb(on bool) *Server {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.crumbSession = on
	return s
}

// CrumbIssuerForbidden makes /crumbIssuer itself answer 403.
func (s *Server) CrumbIssuerForbidden(on bool) *Server {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.crumbForbidden = on
	return s
}

// Crumb returns the crumb value issued while the issuer is enabled.
func (s *Server) Crumb() string { s.mu.Lock(); defer s.mu.Unlock(); return s.crumb }

// RotateCrumb changes the crumb value, making any previously issued crumb stale.
func (s *Server) RotateCrumb(v string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.crumb = v
}

// RemoveQueueItem drops an item from the queue; its API then answers 404, as
// real Jenkins does once an item has left the queue.
func (s *Server) RemoveQueueItem(id int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.queue {
		if s.queue[i].ID == id {
			s.queue = append(s.queue[:i], s.queue[i+1:]...)
			return
		}
	}
}

// Folder defines a folder (and any missing parent folders) and returns a builder for it.
func (s *Server) Folder(path string) *Folder {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ensure(path, true)
	return &Folder{s: s, path: strings.Trim(path, "/")}
}

// Job defines a job at a full path (missing parent folders are created) and returns its builder.
func (s *Server) Job(path string) *Job {
	s.mu.Lock()
	defer s.mu.Unlock()
	n := s.ensure(path, false)
	return &Job{s: s, n: n, path: strings.Trim(path, "/")}
}

func (s *Server) ensure(path string, folder bool) *node {
	parts := strings.Split(strings.Trim(path, "/"), "/")
	for i := range parts {
		key := strings.Join(parts[:i+1], "/")
		last := i == len(parts)-1
		if n, ok := s.nodes[key]; ok {
			if last {
				return n
			}
			continue
		}
		s.nodes[key] = &node{name: parts[i], folder: !last || folder}
	}
	return s.nodes[strings.Join(parts, "/")]
}

// Folder is a builder for a folder.
type Folder struct {
	s    *Server
	path string
}

// Job defines a job inside the folder.
func (f *Folder) Job(name string) *Job { return f.s.Job(f.path + "/" + name) }

// Folder defines a sub-folder.
func (f *Folder) Folder(name string) *Folder { return f.s.Folder(f.path + "/" + name) }

// Job is a builder for a job.
type Job struct {
	s    *Server
	n    *node
	path string
}

// Params appends parameter definitions.
func (j *Job) Params(p ...Param) *Job {
	j.s.mu.Lock()
	defer j.s.mu.Unlock()
	j.n.params = append(j.n.params, p...)
	return j
}

// LastBuild sets the job's last build.
func (j *Job) LastBuild(b Build) *Job {
	j.s.mu.Lock()
	defer j.s.mu.Unlock()
	j.n.builds = []*Build{&b}
	j.n.last = &b
	return j
}

// Builds sets the job's build history, replacing earlier builds. Order does
// not matter: the build with the highest number is the last build, and the
// job lists them newest first. /job/x/<n>/api/json serves any of them.
func (j *Job) Builds(bs ...Build) *Job {
	j.s.mu.Lock()
	defer j.s.mu.Unlock()
	j.n.builds = nil
	for i := range bs {
		b := bs[i]
		j.n.builds = append(j.n.builds, &b)
	}
	sort.SliceStable(j.n.builds, func(a, b int) bool { return j.n.builds[a].Number > j.n.builds[b].Number })
	j.n.last = nil
	if len(j.n.builds) > 0 {
		j.n.last = j.n.builds[0]
	}
	return j
}

// find returns the build a path segment names: "lastBuild" or a number.
func (n *node) find(ref string) *Build {
	if ref == "lastBuild" {
		return n.last
	}
	for _, b := range n.builds {
		if strconv.Itoa(b.Number) == ref {
			return b
		}
	}
	return nil
}

// TestReport attaches a test report to the job's last build (resolved when
// the report is requested, so it follows a later LastBuild or Builds call).
func (j *Job) TestReport(r TestReport) *Job { return j.TestReportFor(0, r) }

// TestReportFor attaches a test report to build number n.
func (j *Job) TestReportFor(n int, r TestReport) *Job {
	j.s.mu.Lock()
	defer j.s.mu.Unlock()
	if j.n.reports == nil {
		j.n.reports = map[int]*TestReport{}
	}
	j.n.reports[n] = &r
	return j
}

// report returns the test report of build b, if it has one.
func (n *node) report(b *Build) *TestReport {
	if r, ok := n.reports[b.Number]; ok {
		return r
	}
	if b == n.last {
		return n.reports[0]
	}
	return nil
}

// Disabled marks the job disabled (color "disabled").
func (j *Job) Disabled() *Job {
	j.s.mu.Lock()
	defer j.s.mu.Unlock()
	j.n.disabled = true
	return j
}

// Log sets the console output of the job's last build (the fake serves it
// through logText/progressiveText; X-More-Data is true while it is building).
func (j *Job) Log(text string) *Job {
	j.s.mu.Lock()
	defer j.s.mu.Unlock()
	j.n.log = text
	return j
}

// AppendLog adds to the console output of the job's last build.
func (j *Job) AppendLog(text string) *Job {
	j.s.mu.Lock()
	defer j.s.mu.Unlock()
	j.n.log += text
	return j
}

// Pipeline marks the job as a pipeline with the given stages for its last
// build; wfapi endpoints then answer instead of 404.
func (j *Job) Pipeline(stages ...Stage) *Job {
	j.s.mu.Lock()
	defer j.s.mu.Unlock()
	j.n.pipeline = true
	j.n.stages = stages
	return j
}

// GraphTree sets what Pipeline Graph View's stages/tree answers for the job's
// last build. It is served only while the plugin is installed (Server.Plugins).
func (j *Job) GraphTree(stages ...GraphStage) *Job {
	j.s.mu.Lock()
	defer j.s.mu.Unlock()
	j.n.graph = stages
	return j
}

// BlueNodes sets what Blue Ocean's runs/<n>/nodes/ answers for the job's last
// build. It is served only while the plugin is installed (Server.Plugins).
func (j *Job) BlueNodes(nodes ...BlueNode) *Job {
	j.s.mu.Lock()
	defer j.s.mu.Unlock()
	j.n.blue = nodes
	return j
}

// Plugins sets which stage-structure plugins are installed (PipelineGraphView,
// BlueOcean);
// the default is none. A plugin's endpoints answer 404 while it is not
// installed, so it can be switched off mid-test.
func (s *Server) Plugins(names ...string) *Server {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.plugins = map[string]bool{}
	for _, n := range names {
		s.plugins[n] = true
	}
	return s
}

// Hits counts the requests so far whose path contains substr.
func (s *Server) Hits(substr string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	n := 0
	for _, p := range s.hits {
		if strings.Contains(p, substr) {
			n++
		}
	}
	return n
}

// AddQueueItem adds an item to the queue. ID 0 allocates one; the final ID is returned.
func (s *Server) AddQueueItem(q QueueItem) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.addQueue(q)
}

func (s *Server) addQueue(q QueueItem) int {
	if q.ID == 0 {
		s.nextQueue++
		q.ID = s.nextQueue
	}
	s.queue = append(s.queue, q)
	return q.ID
}

// ResolveQueueItem marks a queue item as started as build number n.
func (s *Server) ResolveQueueItem(id, n int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.queue {
		if s.queue[i].ID == id {
			s.queue[i].Executable = n
		}
	}
}

// Triggers returns all recorded build triggers in order.
func (s *Server) Triggers() []Trigger {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]Trigger(nil), s.triggers...)
}

// Stops returns all recorded build stops in order.
func (s *Server) Stops() []Stop {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]Stop(nil), s.stops...)
}

// Cancels returns the queue item ids cancelled through /queue/cancelItem, in order.
func (s *Server) Cancels() []int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]int(nil), s.cancels...)
}

// LastTrigger returns the most recent trigger, if any.
func (s *Server) LastTrigger() (Trigger, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.triggers) == 0 {
		return Trigger{}, false
	}
	return s.triggers[len(s.triggers)-1], true
}

// ---- HTTP ----

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json;charset=utf-8")
	_ = json.NewEncoder(w).Encode(v)
}

// htmlPage answers with a small HTML page, standing in for the Jenkins pages
// that stop and cancelItem redirect to.
func htmlPage(w http.ResponseWriter, title string) {
	w.Header().Set("Content-Type", "text/html;charset=utf-8")
	_, _ = io.WriteString(w, "<html><head><title>"+html.EscapeString(title)+"</title></head><body>"+html.EscapeString(title)+"</body></html>\n")
}

// writeTree answers like Jenkins' remote API: when the request carries a
// tree= query only the named fields are returned (see filterTree). The
// Pipeline REST API (wfapi) ignores tree= on a real Jenkins and so does the
// fake: those handlers call writeJSON.
func writeTree(w http.ResponseWriter, r *http.Request, v any) {
	spec := r.URL.Query().Get("tree")
	if spec == "" {
		writeJSON(w, v)
		return
	}
	tree, err := parseTree(spec)
	if err != nil {
		http.Error(w, "bad tree: "+err.Error(), http.StatusBadRequest)
		return
	}
	raw, err := json.Marshal(v)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	dec.UseNumber() // keep timestamps exact
	var generic any
	if err := dec.Decode(&generic); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, filterTree(generic, tree))
}

// treeProp is one property of a tree= expression: a name, an optional nested
// tree in [...] and an optional {M,N} range for list values.
type treeProp struct {
	name     string
	sub      []treeProp
	hasRange bool
	from, to int // M inclusive, N exclusive; to < 0 means no upper bound
}

// parseTree parses a Jenkins tree= expression such as
// "name,builds[number,result]{0,5},jobs[name,jobs[name]]". "*" names every field.
func parseTree(spec string) ([]treeProp, error) {
	p := &treeParser{s: spec}
	props, err := p.props(false)
	if err != nil {
		return nil, err
	}
	if p.i < len(p.s) {
		return nil, fmt.Errorf("unexpected %q at %d", p.s[p.i], p.i)
	}
	return props, nil
}

type treeParser struct {
	s string
	i int
}

func (p *treeParser) props(nested bool) ([]treeProp, error) {
	var out []treeProp
	for {
		start := p.i
		for p.i < len(p.s) && !strings.ContainsRune(",[]{}", rune(p.s[p.i])) {
			p.i++
		}
		prop := treeProp{name: p.s[start:p.i]}
		if prop.name == "" {
			return nil, fmt.Errorf("empty property name at %d", start)
		}
		if p.i < len(p.s) && p.s[p.i] == '[' {
			p.i++
			sub, err := p.props(true)
			if err != nil {
				return nil, err
			}
			prop.sub = sub
		}
		if p.i < len(p.s) && p.s[p.i] == '{' {
			end := strings.IndexByte(p.s[p.i:], '}')
			if end < 0 {
				return nil, fmt.Errorf("unterminated range at %d", p.i)
			}
			if err := prop.setRange(p.s[p.i+1 : p.i+end]); err != nil {
				return nil, err
			}
			p.i += end + 1
		}
		out = append(out, prop)
		switch {
		case p.i < len(p.s) && p.s[p.i] == ',':
			p.i++
		case nested && p.i < len(p.s) && p.s[p.i] == ']':
			p.i++
			return out, nil
		case !nested && p.i >= len(p.s):
			return out, nil
		default:
			return nil, fmt.Errorf("unexpected end or character at %d", p.i)
		}
	}
}

// setRange parses "M,N", "M,", ",N" or "M" (just the M-th item).
func (t *treeProp) setRange(r string) error {
	lo, hi, two := strings.Cut(r, ",")
	t.hasRange, t.from, t.to = true, 0, -1
	var err error
	if lo = strings.TrimSpace(lo); lo != "" {
		if t.from, err = strconv.Atoi(lo); err != nil {
			return fmt.Errorf("bad range %q", r)
		}
	}
	switch hi = strings.TrimSpace(hi); {
	case !two:
		t.to = t.from + 1
	case hi != "":
		if t.to, err = strconv.Atoi(hi); err != nil {
			return fmt.Errorf("bad range %q", r)
		}
	}
	return nil
}

// filterTree keeps only what the tree names, like Jenkins: unnamed fields are
// dropped, "_class" always stays, lists are filtered element by element and a
// {M,N} range slices the list it follows. A property whose value is not an
// object or list is returned whole even if the tree names sub-fields.
func filterTree(v any, tree []treeProp) any {
	switch x := v.(type) {
	case map[string]any:
		out := map[string]any{}
		if c, ok := x["_class"]; ok {
			out["_class"] = c
		}
		for _, prop := range tree {
			if prop.name == "*" {
				for k, val := range x {
					out[k] = applyProp(val, prop)
				}
				continue
			}
			if val, ok := x[prop.name]; ok {
				out[prop.name] = applyProp(val, prop)
			}
		}
		return out
	case []any:
		out := make([]any, len(x))
		for i, e := range x {
			out[i] = filterTree(e, tree)
		}
		return out
	}
	return v
}

func applyProp(val any, prop treeProp) any {
	if list, ok := val.([]any); ok && prop.hasRange {
		lo := min(max(prop.from, 0), len(list))
		hi := len(list)
		if prop.to >= 0 {
			hi = min(prop.to, len(list))
		}
		val = list[lo:max(lo, hi)]
	}
	if prop.sub == nil {
		return stub(val)
	}
	return filterTree(val, prop.sub)
}

// stub is what Jenkins returns for a field named without [...]: scalars and
// lists of scalars whole, an object as just its "_class", a list of objects
// as a list of such stubs.
func stub(v any) any {
	switch x := v.(type) {
	case map[string]any:
		out := map[string]any{}
		if c, ok := x["_class"]; ok {
			out["_class"] = c
		}
		return out
	case []any:
		out := make([]any, len(x))
		for i, e := range x {
			switch e.(type) {
			case map[string]any, []any:
				out[i] = stub(e)
			default:
				out[i] = e
			}
		}
		return out
	}
	return v
}

func (s *Server) serve(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if u, p, ok := r.BasicAuth(); !ok || u != s.user || p != s.tok {
		w.Header().Set("WWW-Authenticate", `Basic realm="Jenkins"`)
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	s.hits = append(s.hits, r.URL.Path)
	segs := splitPath(r.URL.EscapedPath())
	for i, sg := range segs {
		// Decode once, but keep an encoded '/' encoded: branch job names are
		// stored URL-encoded ("feature%2Fx") exactly as Jenkins names them.
		if d, err := url.PathUnescape(sg); err == nil {
			segs[i] = strings.ReplaceAll(d, "/", "%2F")
		}
	}

	if len(segs) == 3 && segs[0] == "crumbIssuer" {
		if s.crumbForbidden {
			http.Error(w, "Forbidden", http.StatusForbidden)
			return
		}
		if !s.crumbOn {
			http.NotFound(w, r)
			return
		}
		if s.crumbSession {
			http.SetCookie(w, &http.Cookie{Name: "JSESSIONID", Value: "fake-session", Path: "/"})
		}
		writeTree(w, r, map[string]any{
			"_class": "hudson.security.csrf.DefaultCrumbIssuer", "crumb": s.crumb, "crumbRequestField": CrumbHeaderName,
		})
		return
	}
	if r.Method == http.MethodPost && s.crumbOn {
		bad := r.Header.Get(CrumbHeaderName) != s.crumb
		if c, err := r.Cookie("JSESSIONID"); s.crumbSession && (err != nil || c.Value != "fake-session") {
			bad = true
		}
		if bad {
			http.Error(w, "No valid crumb was included in the request", http.StatusForbidden)
			return
		}
	}

	switch {
	case len(segs) == 3 && segs[0] == "me" && segs[1] == "api":
		writeTree(w, r, map[string]any{"_class": "hudson.model.User", "fullName": "Me Myself", "id": s.user})
		return
	case len(segs) == 1 && segs[0] == "queue" && r.Method == http.MethodGet:
		htmlPage(w, "Build Queue") // where cancelItem redirects to
		return
	case len(segs) >= 2 && segs[0] == "queue":
		s.serveQueue(w, r, segs)
		return
	}

	if len(segs) > 4 && segs[0] == "blue" && segs[1] == "rest" {
		s.serveBlueOcean(w, r, segs[4:])
		return
	}

	// /job/a/job/b/<rest...>
	var names []string
	i := 0
	for i+1 < len(segs) && segs[i] == "job" {
		names = append(names, segs[i+1])
		i += 2
	}
	rest := segs[i:]
	full := strings.Join(names, "/")
	n, ok := s.nodes[full]
	if !ok {
		// Tolerate equivalent encodings of a segment ("x y" vs "x%20y").
		for k, cand := range s.nodes {
			if canon(k) == canon(full) {
				n, full, ok = cand, k, true
				break
			}
		}
	}
	if !ok {
		http.NotFound(w, r)
		return
	}
	switch {
	case len(rest) == 2 && rest[0] == "api" && rest[1] == "json" && r.Method == http.MethodGet:
		writeTree(w, r, s.itemJSON(full, n))
	case r.Method == http.MethodPost && len(rest) == 1 && (rest[0] == "build" || rest[0] == "buildWithParameters") && !n.folder:
		if rj, ok := s.rejects[full]; ok {
			http.Error(w, rj.body, rj.status)
			return
		}
		_ = r.ParseForm()
		id := s.addQueue(QueueItem{Job: full, Why: "Waiting for next available executor", Params: r.Form})
		s.triggers = append(s.triggers, Trigger{Job: full, Endpoint: rest[0], Params: r.Form, QueueID: id})
		w.Header().Set("Location", fmt.Sprintf("%s/queue/item/%d/", s.URL, id))
		w.WriteHeader(http.StatusCreated)
	case len(rest) == 3 && rest[1] == "api" && rest[2] == "json" && r.Method == http.MethodGet:
		b := n.find(rest[0])
		if n.folder || b == nil {
			http.NotFound(w, r)
			return
		}
		writeTree(w, r, s.buildJSON(full, b))
	case len(rest) == 1 && r.Method == http.MethodGet && !n.folder && n.find(rest[0]) != nil:
		htmlPage(w, fmt.Sprintf("%s #%d", full, n.find(rest[0]).Number)) // where stop redirects to
	case len(rest) == 2 && rest[1] == "stop" && r.Method == http.MethodPost:
		b := n.find(rest[0])
		if n.folder || b == nil {
			http.NotFound(w, r)
			return
		}
		if b.Building {
			b.Result, b.Building = "ABORTED", false
		}
		s.stops = append(s.stops, Stop{Job: full, Number: b.Number})
		w.Header().Set("Location", fmt.Sprintf("%s%d/", s.itemURL(full), b.Number))
		w.WriteHeader(http.StatusFound)
	case len(rest) == 4 && rest[1] == "testReport" && rest[2] == "api" && rest[3] == "json" && r.Method == http.MethodGet:
		b := n.find(rest[0])
		if n.folder || b == nil || n.report(b) == nil {
			http.NotFound(w, r)
			return
		}
		writeTree(w, r, testReportJSON(n.report(b)))
	case len(rest) == 3 && rest[1] == "logText" && rest[2] == "progressiveText" && r.Method == http.MethodGet:
		if n.folder || n.last == nil || (rest[0] != "lastBuild" && rest[0] != strconv.Itoa(n.last.Number)) {
			http.NotFound(w, r)
			return
		}
		start, _ := strconv.Atoi(r.URL.Query().Get("start"))
		start = max(0, min(start, len(n.log)))
		w.Header().Set("Content-Type", "text/plain;charset=UTF-8")
		w.Header().Set("X-Text-Size", strconv.Itoa(len(n.log)))
		if n.last.Building {
			w.Header().Set("X-More-Data", "true")
		}
		_, _ = io.WriteString(w, n.log[start:])
	case len(rest) == 6 && rest[1] == "execution" && rest[2] == "node" && rest[4] == "wfapi" && rest[5] == "describe":
		if !n.pipeline || n.last == nil || (rest[0] != "lastBuild" && rest[0] != strconv.Itoa(n.last.Number)) {
			http.NotFound(w, r)
			return
		}
		st, ok := findStage(n.stages, rest[3])
		if !ok {
			http.NotFound(w, r)
			return
		}
		writeJSON(w, stageJSON(mustAtoi(rest[3]), st))
	case len(rest) == 6 && rest[1] == "execution" && rest[2] == "node" && rest[4] == "wfapi" && rest[5] == "log":
		if !n.pipeline || n.last == nil || (rest[0] != "lastBuild" && rest[0] != strconv.Itoa(n.last.Number)) {
			http.NotFound(w, r)
			return
		}
		st, ok := findStage(n.stages, rest[3])
		if !ok {
			http.NotFound(w, r)
			return
		}
		text := `<span class="pipeline-new-node">[Pipeline] ` + html.EscapeString(st.Name) + `</span>` + "\n" +
			`<span class="pipeline-node-` + rest[3] + `">` + html.EscapeString(st.Log) + `</span>`
		writeJSON(w, map[string]any{"nodeId": rest[3], "nodeStatus": st.Status, "length": len(text), "hasMore": false, "text": text})
	case len(rest) == 3 && rest[1] == "stages" && rest[2] == "tree":
		if !s.plugins[PipelineGraphView] || n.graph == nil || n.last == nil ||
			(rest[0] != "lastBuild" && rest[0] != strconv.Itoa(n.last.Number)) {
			http.NotFound(w, r)
			return
		}
		next := 0
		writeJSON(w, map[string]any{"status": "ok", "data": map[string]any{
			"complete": !n.last.Building, "stages": graphJSON(n.graph, &next),
		}})
	case len(rest) == 2 && rest[0] == "wfapi" && rest[1] == "runs":
		if !n.pipeline {
			http.NotFound(w, r)
			return
		}
		writeJSON(w, s.runsJSON(n))
	case len(rest) == 3 && rest[1] == "wfapi" && rest[2] == "describe":
		if !n.pipeline || n.last == nil {
			http.NotFound(w, r)
			return
		}
		if rest[0] != "lastBuild" && rest[0] != strconv.Itoa(n.last.Number) {
			http.NotFound(w, r)
			return
		}
		writeJSON(w, s.runJSON(n))
	default:
		http.NotFound(w, r)
	}
}

func splitPath(p string) []string {
	var out []string
	for _, s := range strings.Split(p, "/") {
		if s != "" {
			out = append(out, s)
		}
	}
	return out
}

func (s *Server) children(full string) []string {
	var out []string
	for k := range s.nodes {
		if k == "" || k == full {
			continue
		}
		parent := ""
		if i := strings.LastIndex(k, "/"); i >= 0 {
			parent = k[:i]
		}
		if parent == full {
			out = append(out, k)
		}
	}
	sort.Strings(out)
	return out
}

func (s *Server) itemURL(full string) string {
	var sb strings.Builder
	sb.WriteString(s.URL)
	if full != "" {
		for _, p := range strings.Split(full, "/") {
			sb.WriteString("/job/" + escSeg(p))
		}
	}
	sb.WriteString("/")
	return sb.String()
}

func color(n *node) string {
	if n.disabled {
		return "disabled"
	}
	if n.last == nil {
		return "notbuilt"
	}
	base := "notbuilt"
	switch n.last.Result {
	case "SUCCESS":
		base = "blue"
	case "FAILURE":
		base = "red"
	case "UNSTABLE":
		base = "yellow"
	case "ABORTED":
		base = "aborted"
	}
	if n.last.Building {
		return base + "_anime"
	}
	return base
}

func (s *Server) itemJSON(full string, n *node) map[string]any {
	m := map[string]any{"name": n.name, "fullName": full, "url": s.itemURL(full)}
	if full == "" {
		m["_class"] = "hudson.model.Hudson"
		m["name"] = ""
	}
	if n.folder {
		if full != "" {
			m["_class"] = folderClass(n)
		}
		jobs := []map[string]any{}
		for _, c := range s.children(full) {
			cn := s.nodes[c]
			jobs = append(jobs, s.childJSON(c, cn))
		}
		m["jobs"] = jobs
		return m
	}
	m["_class"] = "hudson.model.FreeStyleProject"
	if n.pipeline {
		m["_class"] = "org.jenkinsci.plugins.workflow.job.WorkflowJob"
	}
	m["color"] = color(n)
	m["buildable"] = !n.disabled
	m["inQueue"] = false
	for _, q := range s.queue {
		if q.Job == full && q.Executable == 0 && !q.Cancelled {
			m["inQueue"] = true
		}
	}
	props := []map[string]any{}
	if len(n.params) > 0 {
		defs := make([]map[string]any, 0, len(n.params))
		for _, p := range n.params {
			defs = append(defs, paramJSON(p))
		}
		props = append(props, map[string]any{
			"_class": "hudson.model.ParametersDefinitionProperty", "parameterDefinitions": defs,
		})
	}
	m["property"] = props
	if n.last != nil {
		m["lastBuild"] = s.buildJSON(full, n.last)
	} else {
		m["lastBuild"] = nil
	}
	list := []map[string]any{}
	for _, b := range n.builds {
		list = append(list, s.buildJSON(full, b))
	}
	m["builds"] = list
	return m
}

// childJSON is the shape of an item inside a parent's "jobs" array.
func (s *Server) childJSON(full string, n *node) map[string]any {
	m := map[string]any{"name": n.name, "url": s.itemURL(full)}
	if n.folder {
		m["_class"] = folderClass(n)
		kids := []map[string]any{}
		for _, c := range s.children(full) {
			kids = append(kids, map[string]any{"name": s.nodes[c].name})
		}
		m["jobs"] = kids
		return m
	}
	m["_class"] = "hudson.model.FreeStyleProject"
	if n.pipeline {
		m["_class"] = "org.jenkinsci.plugins.workflow.job.WorkflowJob"
	}
	m["color"] = color(n)
	return m
}

func paramJSON(p Param) map[string]any {
	class := "hudson.model." + p.Type
	m := map[string]any{"_class": class, "name": p.Name, "type": p.Type, "description": p.Description}
	var dv any = p.Default
	if p.Type == TypeBoolean {
		dv = p.Default == "true"
	}
	if p.Type == TypePassword {
		dv = "" // Jenkins never reveals password defaults
	}
	m["defaultParameterValue"] = map[string]any{"_class": class[:len(class)-len("Definition")] + "Value", "name": p.Name, "value": dv}
	if p.Type == TypeChoice {
		m["choices"] = append([]string{}, p.Choices...)
	}
	return m
}

func (s *Server) buildJSON(full string, b *Build) map[string]any {
	m := map[string]any{
		"_class": "hudson.model.FreeStyleBuild", "number": b.Number, "building": b.Building,
		"timestamp": b.Timestamp.UnixMilli(), "duration": b.Duration.Milliseconds(),
		"url": fmt.Sprintf("%s%d/", s.itemURL(full), b.Number),
	}
	if b.Building || b.Result == "" {
		m["result"] = nil
	} else {
		m["result"] = b.Result
	}
	est := b.EstimatedDuration.Milliseconds()
	if b.EstimatedDuration == 0 {
		est = -1
	}
	m["estimatedDuration"] = est

	// "actions" is a mixed list on real Jenkins: parameter and cause actions
	// next to unrelated ones, an empty object for actions with no JSON, and nulls.
	actions := []any{map[string]any{}}
	if len(b.Params) > 0 {
		ps := []map[string]any{}
		for _, p := range b.Params {
			pm := map[string]any{"name": p.Name}
			switch p.Kind {
			case TypeBoolean:
				pm["_class"], pm["value"] = "hudson.model.BooleanParameterValue", p.Value == "true"
			case TypePassword:
				pm["_class"] = "hudson.model.PasswordParameterValue" // no value
			default:
				pm["_class"], pm["value"] = "hudson.model.StringParameterValue", p.Value
			}
			ps = append(ps, pm)
		}
		actions = append(actions, map[string]any{"_class": "hudson.model.ParametersAction", "parameters": ps})
	}
	actions = append(actions, nil)
	if len(b.Causes) > 0 {
		cs := []map[string]any{}
		for _, c := range b.Causes {
			cm := map[string]any{"_class": "hudson.model.Cause", "shortDescription": c.Description}
			if c.Class != "" {
				cm["_class"] = c.Class
			}
			if c.User != "" {
				cm["_class"], cm["userId"] = "hudson.model.Cause$UserIdCause", c.User
				if c.UserName != "" {
					cm["userName"] = c.UserName
				}
			}
			cs = append(cs, cm)
		}
		actions = append(actions, map[string]any{"_class": "hudson.model.CauseAction", "causes": cs})
	}
	m["actions"] = actions

	items := []map[string]any{}
	for _, c := range b.Changes {
		items = append(items, map[string]any{
			"_class": "hudson.plugins.git.GitChangeSet", "commitId": c.Commit,
			"author": map[string]any{"_class": "hudson.model.User", "fullName": c.Author}, "msg": c.Message,
		})
	}
	changeSets := []map[string]any{}
	if len(items) > 0 {
		changeSets = append(changeSets, map[string]any{"_class": "hudson.plugins.git.GitChangeSetList", "items": items, "kind": "git"})
	}
	m["changeSets"] = changeSets
	return m
}

func (s *Server) serveQueue(w http.ResponseWriter, r *http.Request, segs []string) {
	toJSON := func(q QueueItem) map[string]any {
		m := map[string]any{
			"_class": "hudson.model.Queue$WaitingItem", "id": q.ID, "why": q.Why, "inQueueSince": time.Now().UnixMilli(),
			"task": map[string]any{"name": lastSeg(q.Job), "fullName": q.Job, "url": s.itemURL(q.Job)},
		}
		if q.Blocked {
			m["blocked"] = true
		}
		if q.Buildable {
			m["buildable"] = true
		}
		if q.Cancelled {
			m["cancelled"] = true
			m["_class"] = "hudson.model.Queue$LeftItem"
		}
		if q.Executable > 0 {
			m["executable"] = map[string]any{"number": q.Executable, "url": fmt.Sprintf("%s%d/", s.itemURL(q.Job), q.Executable)}
		}
		return m
	}
	switch {
	case len(segs) == 2 && segs[1] == "cancelItem" && r.Method == http.MethodPost:
		id, err := strconv.Atoi(r.URL.Query().Get("id"))
		if err != nil {
			http.Error(w, "id is required", http.StatusBadRequest)
			return
		}
		for i := range s.queue {
			if s.queue[i].ID == id && !s.queue[i].Cancelled && s.queue[i].Executable == 0 {
				// Like Jenkins, keep the item: it answers as a cancelled LeftItem.
				s.queue[i].Cancelled = true
				s.cancels = append(s.cancels, id)
				w.Header().Set("Location", s.URL+"/queue/")
				w.WriteHeader(http.StatusFound)
				return
			}
		}
		http.NotFound(w, r)
	case len(segs) == 3 && segs[1] == "api" && segs[2] == "json":
		items := []map[string]any{}
		for _, q := range s.queue {
			if q.Executable == 0 && !q.Cancelled {
				items = append(items, toJSON(q))
			}
		}
		writeTree(w, r, map[string]any{"_class": "hudson.model.Queue", "items": items})
	case len(segs) == 5 && segs[1] == "item" && segs[3] == "api" && segs[4] == "json":
		id, _ := strconv.Atoi(segs[2])
		for _, q := range s.queue {
			if q.ID == id {
				writeTree(w, r, toJSON(q))
				return
			}
		}
		http.NotFound(w, r)
	default:
		http.NotFound(w, r)
	}
}

// findStage looks up a stage or flow node by the ids stageJSON hands out.
func findStage(stages []Stage, id string) (Stage, bool) {
	for i, st := range stages {
		if strconv.Itoa(i+1) == id {
			return st, true
		}
		for j, c := range st.Children {
			if strconv.Itoa((i+1)*100+j+1) == id {
				return c, true
			}
		}
	}
	return Stage{}, false
}

// graphJSON renders stages as the plugin does, numbering nodes without an ID.
func graphJSON(stages []GraphStage, next *int) []map[string]any {
	out := []map[string]any{}
	for _, st := range stages {
		out = append(out, graphNodeJSON(st, next))
	}
	return out
}

func graphNodeJSON(st GraphStage, next *int) map[string]any {
	id := st.ID
	if id == "" {
		*next++
		id = "g" + strconv.Itoa(*next)
	}
	typ := "STAGE"
	if st.Parallel {
		typ = "PARALLEL"
	}
	m := map[string]any{
		"id": id, "name": st.Name, "state": st.State, "type": typ,
		"title": st.Name, "pauseDurationMillis": 0,
		"startTimeMillis": startMillis(st.Start), "totalDurationMillis": st.Duration.Milliseconds(),
		"children": graphJSON(st.Children, next), "nextSibling": nil,
	}
	if st.State == GraphRunning {
		m["totalDurationMillis"] = nil
	}
	if st.Next != nil {
		m["nextSibling"] = graphNodeJSON(*st.Next, next)
	}
	return m
}

func startMillis(t time.Time) int64 {
	if t.IsZero() {
		return 0
	}
	return t.UnixMilli()
}

func mustAtoi(s string) int { n, _ := strconv.Atoi(s); return n }

func lastSeg(p string) string {
	if i := strings.LastIndex(p, "/"); i >= 0 {
		return p[i+1:]
	}
	return p
}

func stageJSON(id int, st Stage) map[string]any {
	m := map[string]any{
		"id": strconv.Itoa(id), "name": st.Name, "status": st.Status,
		"startTimeMillis": 0, "durationMillis": st.Duration.Milliseconds(),
	}
	if len(st.Children) > 0 {
		var kids []map[string]any
		for i, c := range st.Children {
			kids = append(kids, stageJSON(id*100+i+1, c))
		}
		m["stageFlowNodes"] = kids
	}
	return m
}

func testReportJSON(r *TestReport) map[string]any {
	fail, pass, skip := r.FailCount, r.PassCount, r.SkipCount
	if fail == 0 && pass == 0 && skip == 0 {
		for _, su := range r.Suites {
			for _, c := range su.Cases {
				switch c.Status {
				case CaseFailed, CaseRegression:
					fail++
				case CaseSkipped:
					skip++
				default:
					pass++
				}
			}
		}
	}
	suites := []map[string]any{}
	for _, su := range r.Suites {
		cases := []map[string]any{}
		for _, c := range su.Cases {
			cm := map[string]any{
				"className": c.ClassName, "name": c.Name, "status": c.Status, "skipped": c.Status == CaseSkipped,
				"errorDetails": nil, "errorStackTrace": nil,
			}
			if c.ErrorDetails != "" {
				cm["errorDetails"] = c.ErrorDetails
			}
			if c.ErrorStackTrace != "" {
				cm["errorStackTrace"] = c.ErrorStackTrace
			}
			cases = append(cases, cm)
		}
		suites = append(suites, map[string]any{"name": su.Name, "cases": cases})
	}
	return map[string]any{
		"_class": "hudson.tasks.junit.TestResult", "failCount": fail, "passCount": pass, "skipCount": skip,
		"duration": 0.0, "empty": len(suites) == 0, "suites": suites,
	}
}

func (s *Server) runJSON(n *node) map[string]any {
	status := "SUCCESS"
	switch {
	case n.last.Building:
		status = StageInProgress
	case n.last.Result == "FAILURE":
		status = "FAILED"
	case n.last.Result == "ABORTED":
		status = "ABORTED"
	case n.last.Result == "UNSTABLE":
		status = "UNSTABLE"
	}
	stages := []map[string]any{}
	for i, st := range n.stages {
		stages = append(stages, stageJSON(i+1, st))
	}
	return map[string]any{
		"id": strconv.Itoa(n.last.Number), "name": "#" + strconv.Itoa(n.last.Number), "status": status,
		"startTimeMillis": n.last.Timestamp.UnixMilli(), "durationMillis": n.last.Duration.Milliseconds(),
		"stages": stages,
	}
}

func (s *Server) runsJSON(n *node) []map[string]any {
	if n.last == nil {
		return []map[string]any{}
	}
	return []map[string]any{s.runJSON(n)}
}

const multibranchClass = "org.jenkinsci.plugins.workflow.multibranch.WorkflowMultiBranchProject"

func folderClass(n *node) string {
	if n.multi {
		return multibranchClass
	}
	return "com.cloudbees.hudson.plugins.folder.Folder"
}

// escSeg mirrors Jenkins URLs: names holding '%' are already-encoded branch names.
func escSeg(p string) string {
	if strings.Contains(p, "%") {
		return p
	}
	return url.PathEscape(p)
}

// Multibranch defines a Multibranch Project (and any missing parent folders).
// It has no branches until Branch is called.
func (s *Server) Multibranch(path string) *Multibranch {
	s.mu.Lock()
	defer s.mu.Unlock()
	n := s.ensure(path, true)
	n.multi = true
	return &Multibranch{s: s, path: strings.Trim(path, "/")}
}

// Multibranch is a builder for a Multibranch Project.
type Multibranch struct {
	s    *Server
	path string
}

// Branch defines a branch job. The decoded name may contain '/' ("feature/x");
// like Jenkins, the job's name and URL segment are the URL-encoded form
// ("feature%2Fx"), so the returned Job's path uses the encoded name.
func (m *Multibranch) Branch(name string) *Job {
	return m.s.Job(m.path + "/" + url.PathEscape(name)).Pipeline()
}

// canon normalises every segment of a node key to one encoding for comparison.
func canon(key string) string {
	parts := strings.Split(key, "/")
	for i, p := range parts {
		if d, err := url.PathUnescape(p); err == nil {
			p = d
		}
		parts[i] = url.PathEscape(p)
	}
	return strings.Join(parts, "/")
}

// serveBlueOcean answers /blue/rest/organizations/jenkins/<segs>: only
// pipelines/<name>(/pipelines/<name> | /branches/<name>)*/runs/<n>/nodes/ and
// only while the plugin is installed. Segments are decoded once, so a branch
// name sent double-encoded ("feature%252Fx") matches the encoded job key
// ("feature%2Fx"). The caller holds s.mu.
func (s *Server) serveBlueOcean(w http.ResponseWriter, r *http.Request, segs []string) {
	var names []string
	i := 0
	for i+1 < len(segs) && (segs[i] == "pipelines" || segs[i] == "branches") {
		names = append(names, segs[i+1])
		i += 2
	}
	rest := segs[i:]
	n, ok := s.nodes[strings.Join(names, "/")]
	if !s.plugins[BlueOcean] || !ok || len(rest) != 3 || rest[0] != "runs" || rest[2] != "nodes" ||
		n.blue == nil || n.last == nil || rest[1] != strconv.Itoa(n.last.Number) {
		http.NotFound(w, r)
		return
	}
	out := []map[string]any{}
	for _, b := range n.blue {
		typ, edges := b.Type, []map[string]any{}
		if typ == "" {
			typ = "STAGE"
		}
		for _, e := range b.Edges {
			edges = append(edges, map[string]any{"id": e, "type": "STAGE"})
		}
		var parent any
		if b.FirstParent != "" {
			parent = b.FirstParent
		}
		var start any
		if !b.Start.IsZero() {
			start = b.Start.UTC().Format("2006-01-02T15:04:05.000-0700")
		}
		out = append(out, map[string]any{
			"_class": "io.jenkins.blueocean.rest.impl.pipeline.PipelineNodeImpl",
			"id":     b.ID, "displayName": b.Name, "state": b.State, "result": b.Result, "type": typ,
			"firstParent": parent, "edges": edges, "durationInMillis": b.Duration.Milliseconds(), "startTime": start,
		})
	}
	writeJSON(w, out)
}
