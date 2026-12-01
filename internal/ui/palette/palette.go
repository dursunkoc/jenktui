// Package palette is the jump screen `ctrl+p` opens from anywhere: Collections
// and catalog jobs in one filterable list. Enter on a Collection opens its Run
// Monitor, on a `<job> ▸ <preset>` row opens the Trigger with that preset, on a
// job opens the Job Catalog filtered to it.
package palette

import (
	"cmp"
	"slices"
	"strings"

	"github.com/charmbracelet/bubbles/key"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/dursunkoc/jenktui/internal/jenkins"
	"github.com/dursunkoc/jenktui/internal/ui/catalog"
	"github.com/dursunkoc/jenktui/internal/ui/core"
	"github.com/dursunkoc/jenktui/internal/ui/widgets"
)

// Opened is the reply to Deps.OpenCollection. Screen is built on the UI
// goroutine; a Notice (unknown Collection) is shown instead.
type Opened struct {
	Screen func() core.Screen
	Notice string
}

// Deps are the palette's dependencies.
type Deps struct {
	Parent string
	// Collections reads the Collections' names; Jobs reads the catalog. Each
	// runs in its own command, so the Collections show without waiting for
	// the (slower) catalog.
	Collections func() ([]string, error)
	Jobs        func() ([]jenkins.Job, error)
	// OpenCollection returns the command that opens the named Collection's
	// Run Monitor and yields an Opened. nil hides Collections' Enter.
	OpenCollection func(name string) tea.Cmd
	// OpenJob builds the screen for a job (the catalog filtered to it).
	OpenJob func(fullName string) core.Screen
	// Presets reads the saved Parameter Presets, job full name -> preset
	// names, in its own command each time the palette opens. nil: none.
	// Presets of a job outside the loaded catalog are hidden.
	Presets func() (map[string][]string, error)
	// OpenPreset builds the Trigger for a job with a preset chosen.
	OpenPreset core.PresetOpener
}

type (
	collectionsMsg struct {
		names []string
		err   error
	}
	jobsMsg struct {
		jobs []jenkins.Job
		err  error
	}
	presetsMsg struct {
		byJob map[string][]string
		err   error
	}
)

const (
	collectionMark = "◆ "
	presetMark     = "▸ "
	presetSep      = " ▸ "
)

type screen struct {
	deps    Deps
	th      core.Theme
	list    *widgets.List
	colls   []string
	jobs    []jenkins.Job
	presets map[string][]string
	presErr error
	collsOK bool  // the Collections arrived
	jobsOK  bool  // the catalog answered (with jobs or an error)
	err     error // the Collections could not be read
	warn    string
	notice  string
	opening bool
	w, h    int
}

// New returns the palette.
func New(deps Deps) core.Screen {
	th := core.NewTheme()
	return &screen{deps: deps, th: th, list: widgets.NewList(th, widgets.Options{NoSelect: true}), w: 80, h: 20}
}

func (s *screen) IsPalette() {}

func (s *screen) Title() string { return "Jump to" }

func (s *screen) Init() tea.Cmd {
	colls, jobs, pres := s.deps.Collections, s.deps.Jobs, s.deps.Presets
	cmds := []tea.Cmd{s.list.StartFiltering(),
		func() tea.Msg {
			n, err := colls()
			return collectionsMsg{names: n, err: err}
		},
		func() tea.Msg {
			j, err := jobs()
			return jobsMsg{jobs: j, err: err}
		}}
	if pres != nil {
		cmds = append(cmds, func() tea.Msg {
			p, err := pres()
			return presetsMsg{byJob: p, err: err}
		})
	}
	return tea.Batch(cmds...)
}

var keyGo = key.NewBinding(key.WithKeys("enter"), key.WithHelp("enter", "jump"))

func (s *screen) Keys() []key.Binding {
	return []key.Binding{keyGo, core.KeyUp, core.KeyDown, core.KeyBack}
}

func (s *screen) Update(msg tea.Msg) (core.Screen, tea.Cmd) {
	switch m := msg.(type) {
	case tea.WindowSizeMsg:
		s.w, s.h = m.Width, m.Height
		s.list.SetSize(s.w, max(s.h-2, 1))
	case collectionsMsg:
		s.collsOK, s.err, s.colls = true, m.err, m.names
		s.refill()
	case jobsMsg:
		s.jobsOK, s.jobs = true, m.jobs
		s.warn = ""
		if m.err != nil {
			s.warn = "jobs unavailable: " + m.err.Error()
		}
		s.refill()
	case presetsMsg:
		s.presets, s.presErr = m.byJob, m.err
		s.refill()
	case Opened:
		wait := s.opening
		s.opening, s.notice = false, m.Notice
		if m.Screen != nil && wait {
			return s, core.Cmd(core.Replace{Screen: m.Screen()})
		}
	case tea.KeyMsg:
		return s.key(m)
	}
	return s, nil
}

// refill rebuilds the rows from what has arrived so far.
func (s *screen) refill() {
	var out []widgets.Item
	for _, c := range s.colls {
		out = append(out, widgets.Item{Key: collectionMark + c, Label: collectionMark + strings.ReplaceAll(c, "/", " › ")})
	}
	for _, j := range s.jobs { // presets of the catalog's jobs, in catalog order
		names := slices.SortedFunc(slices.Values(s.presets[j.FullName]), func(a, b string) int {
			return cmp.Compare(strings.ToLower(a), strings.ToLower(b))
		})
		jn := catalog.JobName(j, s.deps.Parent)
		label := jn.Name
		if jn.Branch != "" {
			label += " / " + jn.Branch
		}
		for _, p := range names {
			out = append(out, widgets.Item{Key: presetMark + j.FullName + presetSep + p, Label: label + presetSep + p})
		}
	}
	for _, j := range s.jobs {
		r := catalog.Row(j, s.deps.Parent, core.StatusUnknown)
		r.ShowBadge = false
		out = append(out, r)
	}
	s.list.SetItems(out)
}

func (s *screen) key(msg tea.KeyMsg) (core.Screen, tea.Cmd) {
	s.opening, s.notice = false, ""
	switch {
	case key.Matches(msg, keyGo):
		return s, s.jump()
	case key.Matches(msg, core.KeyBack) && (!s.list.Filtering() || s.list.Filter() == ""):
		return s, core.Cmd(core.Pop{})
	}
	return s, s.list.Update(msg)
}

// jump acts on the highlighted row.
func (s *screen) jump() tea.Cmd {
	it, ok := s.list.Cursor()
	if !ok {
		return nil
	}
	if name, isColl := strings.CutPrefix(it.Key, collectionMark); isColl {
		if s.deps.OpenCollection == nil {
			return nil
		}
		s.opening, s.notice = true, "opening "+name+"…"
		return s.deps.OpenCollection(name)
	}
	if rest, isPreset := strings.CutPrefix(it.Key, presetMark); isPreset {
		job, preset, _ := strings.Cut(rest, presetSep)
		if s.deps.OpenPreset == nil {
			return nil
		}
		return core.Cmd(core.Replace{Screen: s.deps.OpenPreset(job, preset)})
	}
	if s.deps.OpenJob == nil {
		return nil
	}
	return core.Cmd(core.Replace{Screen: s.deps.OpenJob(it.Key)})
}

func (s *screen) View() string {
	switch {
	case s.err != nil:
		return s.th.ErrTitle.Render("Could not load: " + ansi.Truncate(s.err.Error(), max(s.w-14, 10), "…"))
	case !s.collsOK:
		return s.list.View() + "\n" + s.th.MutedTxt.Render("Loading…")
	}
	out := s.list.View()
	if !s.jobsOK {
		out += "\n" + s.th.MutedTxt.Render("loading jobs…")
	}
	if s.presErr != nil {
		out += "\n" + s.th.WarnTxt.Render(ansi.Truncate("presets unavailable: "+s.presErr.Error(), s.w, "…"))
	}
	if s.warn != "" {
		out += "\n" + s.th.WarnTxt.Render(ansi.Truncate(s.warn, s.w, "…"))
	}
	if s.notice != "" {
		out += "\n" + s.th.WarnTxt.Render(ansi.Truncate(s.notice, s.w, "…"))
	}
	return out
}
