// Package overview is the screen that lists every Collection with the number
// of failed, running and queued jobs in it. It polls on its own (the
// per-Collection Run Monitors stop when left) and opens a Collection's monitor
// on Enter.
package overview

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/key"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/dursunkoc/jenktui/internal/jenkins"
	"github.com/dursunkoc/jenktui/internal/ui/core"
	"github.com/dursunkoc/jenktui/internal/ui/widgets"
)

// Defaults for zero Deps values.
const (
	DefaultInterval = 30 * time.Second
	DefaultTimeout  = 10 * time.Second
)

// Client is the part of the Jenkins API the overview needs. If it also has
// QueuedJobs (as *jenkins.Client does), queued jobs are counted.
type Client interface {
	BuildStatus(ctx context.Context, fullName string, number int) (jenkins.Build, error)
}

// folderColorer reads one folder's job colours in a request (*jenkins.Client
// has it); without it every job's latest build is read instead.
type folderColorer interface {
	FolderColors(ctx context.Context, folder string) (map[string]string, error)
}

type queueLister interface {
	QueuedJobs(ctx context.Context) (map[string]int, error)
}

// Collection is one Collection to summarise.
type Collection struct {
	Name string
	Jobs []string
}

// Opened is the reply to Deps.Open. Screen is built on the UI goroutine; a
// Notice is shown on the screen (an unreadable Collection).
type Opened struct {
	Screen func() core.Screen
	Notice string
}

// Deps are the screen's dependencies.
type Deps struct {
	Client Client
	// Load returns the current Collections; it is called in each poll, so
	// edits show up. It runs off the UI goroutine.
	Load func() ([]Collection, error)
	// Open returns the command that opens a Collection's Run Monitor and
	// yields an Opened. nil disables Enter.
	Open     func(name string) tea.Cmd
	Interval time.Duration // between polls (default 30s)
	Timeout  time.Duration // per request (default 10s)
	// After schedules msg after d; tests replace it.
	After func(d time.Duration, msg tea.Msg) tea.Cmd
}

// counts is one Collection's tally.
type counts struct {
	name                                         string
	jobs                                         int
	failed, running, queued, unreadable, missing int
}

type (
	tickMsg   struct{ gen int }
	resultMsg struct {
		gen  int
		rows []counts
		err  error
	}
)

type screen struct {
	deps    Deps
	th      core.Theme
	gen     int
	rows    []counts
	loaded  bool
	err     error
	cursor  int
	notice  string
	opening bool // Enter was pressed; a key cancels
	busy    bool // a cycle for the current gen is in flight
	w, h    int
}

// New returns the overview screen.
func New(deps Deps) core.Screen {
	if deps.Interval <= 0 {
		deps.Interval = DefaultInterval
	}
	if deps.Timeout <= 0 {
		deps.Timeout = DefaultTimeout
	}
	if deps.After == nil {
		deps.After = func(d time.Duration, msg tea.Msg) tea.Cmd {
			return tea.Tick(d, func(time.Time) tea.Msg { return msg })
		}
	}
	return &screen{deps: deps, th: core.NewTheme(), w: 80, h: 20}
}

// Busy is true while Enter's Collection is being opened.
func (s *screen) Busy() bool { return s.opening }

func (s *screen) Title() string { return "Overview" }

var keyOpen = key.NewBinding(key.WithKeys("enter"), key.WithHelp("enter", "open monitor"))
var keyRefresh = key.NewBinding(key.WithKeys("R"), key.WithHelp("R", "refresh"))

func (s *screen) Keys() []key.Binding {
	return []key.Binding{core.KeyUp, core.KeyDown, keyOpen, keyRefresh, core.KeyBack}
}

func (s *screen) Init() tea.Cmd { return s.start() }

// Resume restarts polling when a screen pushed over this one is popped.
func (s *screen) Resume() tea.Cmd { return s.start() }

// start begins a poll cycle and drops anything from an earlier one.
func (s *screen) start() tea.Cmd {
	s.gen++
	s.busy = true
	return s.cycle(s.gen)
}

// Pause is called by the Router when a screen is pushed over this one.
func (s *screen) Pause() { s.pause() }

// pause drops in-flight and scheduled work (the screen is left or covered).
func (s *screen) pause() { s.gen++; s.busy = false }

func (s *screen) cycle(gen int) tea.Cmd {
	deps := s.deps
	return func() tea.Msg {
		cols, err := deps.Load()
		if err != nil {
			return resultMsg{gen: gen, err: err}
		}
		return resultMsg{gen: gen, rows: tally(deps, cols)}
	}
}

// tally reads each distinct folder's job colours in one request, then the
// queue, and counts per Collection. A folder that cannot be read falls back
// to the latest build of each of its members. Everything runs one request at
// a time inside the command.
func tally(deps Deps, cols []Collection) []counts {
	folders := map[string][]string{} // folder -> distinct member job names
	var order []string
	seen := map[string]bool{}
	for _, c := range cols {
		for _, j := range c.Jobs {
			if seen[j] {
				continue
			}
			seen[j] = true
			f := folderOf(j)
			if _, ok := folders[f]; !ok {
				order = append(order, f)
			}
			folders[f] = append(folders[f], j)
		}
	}
	state := map[string]jobState{}
	fc, hasColors := deps.Client.(folderColorer)
	for _, f := range order {
		var colors map[string]string
		if hasColors {
			ctx, cancel := context.WithTimeout(context.Background(), deps.Timeout)
			var err error
			colors, err = fc.FolderColors(ctx, f)
			cancel()
			if errors.Is(err, jenkins.ErrJobNotFound) {
				// the folder is gone: its members are missing, nothing to fall back to
				for _, j := range folders[f] {
					state[j] = stMissing
				}
				continue
			}
			if err != nil {
				colors = nil
			}
		}
		for _, j := range folders[f] {
			if colors != nil {
				if col, ok := colors[leafOf(j)]; ok {
					state[j] = stateOfColor(col)
				} else {
					state[j] = stMissing
				}
				continue
			}
			ctx, cancel := context.WithTimeout(context.Background(), deps.Timeout)
			b, err := deps.Client.BuildStatus(ctx, j, 0)
			cancel()
			switch {
			case err == nil:
				state[j] = stateOfBuild(b)
			case errors.Is(err, jenkins.ErrBuildNotFound):
				state[j] = stNone // never built
			default:
				state[j] = stUnreadable
			}
		}
	}
	var queued map[string]int
	if q, ok := deps.Client.(queueLister); ok {
		ctx, cancel := context.WithTimeout(context.Background(), deps.Timeout)
		queued, _ = q.QueuedJobs(ctx) // a failed read leaves queued uncounted
		cancel()
	}
	out := make([]counts, len(cols))
	for i, c := range cols {
		n := counts{name: c.Name, jobs: len(c.Jobs)}
		for _, j := range c.Jobs {
			switch state[j] {
			case stFailed:
				n.failed++
			case stRunning:
				n.running++
			case stMissing:
				n.missing++
			case stUnreadable:
				n.unreadable++
			}
			if queued[j] > 0 {
				n.queued++
			}
		}
		out[i] = n
	}
	return out
}

type jobState int

const (
	stNone jobState = iota
	stFailed
	stRunning
	stMissing
	stUnreadable
)

// stateOfColor maps Jenkins' colour hint: red and yellow (unstable) are
// failed, anything animated is running; blue, aborted, notbuilt and disabled
// count nowhere.
func stateOfColor(color string) jobState {
	switch jenkins.StatusFromColor(color) {
	case jenkins.JobRunning:
		return stRunning
	case jenkins.JobFailed, jenkins.JobUnstable:
		return stFailed
	}
	return stNone
}

func stateOfBuild(b jenkins.Build) jobState {
	switch {
	case b.Building:
		return stRunning
	case b.Result == "FAILURE" || b.Result == "UNSTABLE":
		return stFailed
	}
	return stNone
}

// folderOf is the job's parent folder path ("" for a top-level job).
func folderOf(job string) string {
	if i := strings.LastIndex(job, "/"); i >= 0 {
		return job[:i]
	}
	return ""
}

func leafOf(job string) string { return job[strings.LastIndex(job, "/")+1:] }

func (s *screen) Update(msg tea.Msg) (core.Screen, tea.Cmd) {
	switch m := msg.(type) {
	case tea.WindowSizeMsg:
		s.w, s.h = m.Width, m.Height
	case tickMsg:
		if m.gen != s.gen {
			return s, nil
		}
		return s, s.start()
	case resultMsg:
		if m.gen != s.gen {
			return s, nil
		}
		s.loaded, s.err, s.busy = true, m.err, false
		if m.err == nil {
			s.rows = m.rows
			s.cursor = max(min(s.cursor, len(s.rows)-1), 0)
		}
		return s, s.deps.After(s.deps.Interval, tickMsg{gen: s.gen})
	case Opened:
		wait := s.opening
		s.opening, s.notice = false, m.Notice
		if m.Screen != nil && wait {
			s.pause()
			return s, core.Cmd(core.Push{Screen: m.Screen()})
		}
	case tea.KeyMsg:
		return s.key(m)
	}
	return s, nil
}

func (s *screen) key(msg tea.KeyMsg) (core.Screen, tea.Cmd) {
	s.opening, s.notice = false, ""
	switch {
	case key.Matches(msg, core.KeyBack):
		s.pause()
		return s, core.Cmd(core.Pop{})
	case key.Matches(msg, core.KeyQuit):
		s.pause()
		return s, core.Cmd(core.Quit{})
	case key.Matches(msg, core.KeyUp):
		s.cursor = max(s.cursor-1, 0)
	case key.Matches(msg, core.KeyDown):
		s.cursor = max(min(s.cursor+1, len(s.rows)-1), 0)
	case key.Matches(msg, keyRefresh):
		if s.busy {
			return s, nil // a cycle is already running
		}
		return s, s.start()
	case key.Matches(msg, keyOpen):
		if s.deps.Open == nil || s.cursor >= len(s.rows) {
			return s, nil
		}
		s.opening, s.notice = true, "opening "+s.rows[s.cursor].name+"…"
		return s, s.deps.Open(s.rows[s.cursor].name)
	}
	return s, nil
}

func (s *screen) View() string {
	switch {
	case s.err != nil && len(s.rows) == 0:
		return s.th.ErrTitle.Render("Could not read the Collections: "+ansi.Truncate(s.err.Error(), max(s.w-34, 10), "…")) + "\n"
	case !s.loaded:
		return s.th.MutedTxt.Render("Loading…")
	case len(s.rows) == 0:
		return s.th.MutedTxt.Render("No Collections yet. Create one under Collections.")
	}
	tbl, rows := s.table()
	widths := tbl.Widths(rows, s.w-2)
	var lines []string
	for i := range s.rows {
		cells := s.styled(rows[i])
		if i == s.cursor {
			cells[0] = lipgloss.NewStyle().Reverse(true).Render(widgets.Cell(rows[i][0], widths[0], widgets.Left))
			lines = append(lines, ansi.Truncate(s.th.Selected.Render("> ")+tbl.Row(cells, widths), s.w, "…"))
		} else {
			lines = append(lines, ansi.Truncate("  "+tbl.Row(cells, widths), s.w, "…"))
		}
	}
	if s.busy {
		lines = append(lines, "", s.th.MutedTxt.Render("refreshing…"))
	}
	if s.notice != "" {
		lines = append(lines, "", s.th.WarnTxt.Render(ansi.Truncate(s.notice, s.w, "…")))
	}
	return strings.Join(lines, "\n")
}

// table is the layout (name, then a right-aligned column per status) and the
// plain cells of every row; a status that is zero everywhere has no cells, so
// Widths leaves its column out. Each cell carries its word, so colour is not
// the only cue.
func (s *screen) table() (widgets.Table, [][]string) {
	tbl := widgets.Table{Gap: "  ", Columns: []widgets.Column{
		{Max: max(s.w/3, 10), Min: 10, Shrink: 1},
		{Align: widgets.Right}, {Align: widgets.Right}, {Align: widgets.Right},
		{Align: widgets.Right}, {Align: widgets.Right}, {Align: widgets.Right},
	}}
	num := func(n int, word string, always bool) string {
		if n == 0 && !always {
			return ""
		}
		return fmt.Sprintf("%d %s", n, word)
	}
	rows := make([][]string, len(s.rows))
	for i, r := range s.rows {
		rows[i] = []string{r.name,
			num(r.jobs, "jobs", r.jobs == 0 && r.failed+r.running+r.queued+r.missing+r.unreadable == 0),
			num(r.failed, "failed", false), num(r.running, "running", false),
			num(r.queued, "queued", false), num(r.missing, "missing", false),
			num(r.unreadable, "unreadable", false)}
	}
	return tbl, rows
}

// styled colours the status cells of one row as before.
func (s *screen) styled(plain []string) []string {
	out := append([]string(nil), plain...)
	styles := []func(...string) string{nil, s.th.MutedTxt.Render, s.th.FailTxt.Render, nil,
		s.th.WarnTxt.Render, s.th.WarnTxt.Render, s.th.MutedTxt.Render}
	for c := 1; c < len(out); c++ {
		if out[c] != "" && styles[c] != nil {
			out[c] = styles[c](out[c])
		}
	}
	return out
}
