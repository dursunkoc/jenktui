// Package trigger implements the Trigger flow: load parameter definitions,
// collect Common and per-job parameters, confirm, then start the builds.
package trigger

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/charmbracelet/bubbles/key"
	"github.com/charmbracelet/bubbles/spinner"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/dursunkoc/jenktui/internal/jenkins"
	"github.com/dursunkoc/jenktui/internal/paramsmerge"
	"github.com/dursunkoc/jenktui/internal/presetview"
	"github.com/dursunkoc/jenktui/internal/ui/core"
	"github.com/dursunkoc/jenktui/internal/ui/params"
)

// Started is the outcome of triggering one job.
type Started struct {
	Job string
	Ref jenkins.QueueRef
	Err error
}

// Client is the Jenkins API the flow needs.
type Client interface {
	JobParameters(ctx context.Context, fullName string) ([]jenkins.ParamDef, error)
	Trigger(ctx context.Context, fullName string, params map[string]string) (jenkins.QueueRef, error)
}

// Deps are the screen's dependencies.
type Deps struct {
	Client Client
	// Names says how jobs are shown ("project › branch" for a Multibranch
	// branch). A job not in Names is shown relative to Parent.
	Names  map[string]core.JobName
	Parent string
	// Prefill sets the starting value of a parameter of a single job, by name
	// (a rerun). A name the job no longer defines is ignored and a parameter
	// not in it keeps its default. Several jobs ignore it.
	Prefill map[string]string
	// Presets stores named parameter values. nil turns the feature off: no
	// preset step and no save key.
	Presets PresetStore
	// Preset starts the flow with the preset of that name already chosen
	// (letter case ignored): the preset step is skipped and the summary opens
	// with its values, applied to every job that has it (the others keep
	// their defaults). Esc on the summary goes back through the forms, and
	// Esc on the first form leaves the screen. A preset none of the jobs has
	// is noted and the flow starts from the defaults. Ignored with Prefill.
	Preset string
	// Next builds the screen shown after triggering (Replace). When nil a
	// simple result list is shown.
	Next func(started []Started) core.Screen
}

type stage int

const (
	stLoading stage = iota
	stFailed
	stConfirm // one job, no parameters
	stForm    // one job, parameter form
	stCommon  // many jobs, Common Parameters
	stJob     // many jobs, per-job form
	stSummary
	stEdit // editing one job's form from the summary
	stTriggering
	stResult
	stPreset // choose a Preset before any form
)

const timeout = 30 * time.Second

type loadRes struct {
	job  string
	defs []jenkins.ParamDef
	err  error
}
type loadedMsg struct {
	res       []loadRes
	presets   map[string]map[string]map[string]string
	presetErr error
	lastUsed  map[string]map[string]time.Time // job -> name -> last use; nil when unreadable
}
type doneMsg []Started

type screen struct {
	deps  Deps
	th    core.Theme
	keys  []string // requested jobs
	jobs  []string // jobs whose parameters loaded
	defs  map[string][]jenkins.ParamDef
	notes []string // excluded-job notices

	st   stage
	spin spinner.Model

	plan       paramsmerge.Plan
	form       *params.Form // single-job form
	commonForm *params.Form
	commonVals map[string]string
	jobSeq     []string // jobs with parameters of their own (they get a per-job step)
	pos        int
	jobForms   map[string]*params.Form
	baseline   map[string]map[string]string // job -> common name -> prefilled value
	overrides  map[string]map[string]string

	final    map[string]map[string]string
	summary  []string
	jobStart []int // summary line where each job's block starts
	cursor   int   // job highlighted on the summary
	scroll   int
	editJob  string
	editForm *params.Form

	// Presets (see presets.go).
	presets     map[string]map[string]map[string]string // job -> name -> values
	presetErr   error
	prow        int  // cursor on the preset step
	pdel        bool // delete confirm open
	pmsg        string
	pok         bool // pmsg is a result, not an error
	renaming    bool
	renRow      string // the preset being renamed
	renIn       textinput.Model
	applied     string // display name of the applied preset
	saveName    string // prefill of the save prompt
	presetNotes []string
	pwNote      bool
	naming      bool
	nameIn      textinput.Model
	flash       string
	flashErr    bool
	sawStep     bool

	started []Started
	w, h    int
}

// New returns the Trigger screen for the given job full names.
func New(deps Deps, jobKeys []string) core.Screen {
	sp := spinner.New()
	sp.Spinner = spinner.Dot
	return &screen{deps: deps, th: core.NewTheme(), keys: append([]string(nil), jobKeys...), spin: sp,
		defs: map[string][]jenkins.ParamDef{}, jobForms: map[string]*params.Form{}, w: 80, h: 20}
}

func (s *screen) Title() string { return "Trigger" }

// Busy is true while parameters load or the builds are posted: the replies
// would be lost if the jump palette covered the screen.
func (s *screen) Busy() bool { return s.st == stLoading || s.st == stTriggering }

// name is how job is shown: from Deps.Names, otherwise relative to the
// Parent Job. Plain text, so it can sit inside a styled title.
func (s *screen) name(job string) string {
	if n, ok := s.deps.Names[job]; ok {
		return n.String()
	}
	return core.RelName(job, s.deps.Parent)
}

func (s *screen) Init() tea.Cmd {
	keys, c := s.keys, s.deps.Client
	store, rerun := s.deps.Presets, s.deps.Prefill != nil
	load := func() tea.Msg {
		res := make([]loadRes, len(keys))
		var wg sync.WaitGroup
		for i, k := range keys {
			wg.Add(1)
			go func() {
				defer wg.Done()
				ctx, cancel := context.WithTimeout(context.Background(), timeout)
				defer cancel()
				d, err := c.JobParameters(ctx, k)
				res[i] = loadRes{k, d, err}
			}()
		}
		wg.Wait()
		msg := loadedMsg{res: res}
		if store != nil && !rerun {
			var ok []string
			for _, r := range res {
				if r.err == nil && len(r.defs) > 0 {
					ok = append(ok, r.job)
				}
			}
			if len(ok) > 0 {
				msg.presets, msg.presetErr = store.Load(ok)
				if msg.presetErr == nil {
					msg.lastUsed, _ = store.LastUsed(ok)
				}
			}
		}
		return msg
	}
	return tea.Batch(s.spin.Tick, load)
}

func (s *screen) Keys() []key.Binding {
	confirm := key.NewBinding(key.WithKeys("y"), key.WithHelp("y", "trigger"))
	no := key.NewBinding(key.WithKeys("n"), key.WithHelp("n", "cancel"))
	next := key.NewBinding(key.WithKeys("tab"), key.WithHelp("tab/shift+tab", "move"))
	if s.naming && s.st == stSummary {
		return []key.Binding{key.NewBinding(key.WithKeys("enter"), key.WithHelp("enter", "save")),
			key.NewBinding(key.WithKeys("esc"), key.WithHelp("esc", "cancel"))}
	}
	switch s.st {
	case stPreset:
		return s.presetKeys()
	case stConfirm:
		return []key.Binding{confirm, no}
	case stForm, stCommon, stJob, stEdit:
		return []key.Binding{next, key.NewBinding(key.WithKeys("enter"), key.WithHelp("enter", "next/submit")), core.KeyBack}
	case stSummary:
		if len(s.jobs) > 1 {
			paging := key.NewBinding(key.WithKeys("pgup", "pgdown"), key.WithHelp("pgup/pgdn", "scroll"))
			ks := []key.Binding{confirm, no}
			if s.canEdit() {
				ks = append(ks, key.NewBinding(key.WithKeys("e"), key.WithHelp("e", "edit job")))
			}
			if s.canSave() {
				ks = append(ks, saveKey)
			}
			return append(ks, core.KeyUp, core.KeyDown, paging, core.KeyBack)
		}
		ks := []key.Binding{confirm, no}
		if s.canSave() {
			ks = append(ks, saveKey)
		}
		return append(ks, core.KeyUp, core.KeyDown, core.KeyBack)
	case stTriggering, stLoading:
		return nil
	}
	return []key.Binding{core.KeyBack}
}

func (s *screen) Update(msg tea.Msg) (core.Screen, tea.Cmd) {
	switch m := msg.(type) {
	case tea.WindowSizeMsg:
		s.w, s.h = m.Width, m.Height
		s.resizeForms()
		if len(s.summary) > 0 && s.final != nil {
			s.buildSummary()
		}
		return s, nil
	case spinner.TickMsg:
		var c tea.Cmd
		s.spin, c = s.spin.Update(m)
		return s, c
	case loadedMsg:
		return s.loaded(m)
	case doneMsg:
		s.started = m
		if s.deps.Next != nil {
			return s, core.Cmd(core.Replace{Screen: s.deps.Next(s.started)})
		}
		s.st = stResult
		return s, nil
	case tea.KeyMsg:
		return s.key(m)
	}
	return s, s.forward(msg)
}

func (s *screen) forward(msg tea.Msg) tea.Cmd {
	if s.st == stPreset && s.renaming {
		var c tea.Cmd
		s.renIn, c = s.renIn.Update(msg)
		return c
	}
	if s.st == stSummary && s.naming {
		var c tea.Cmd
		s.nameIn, c = s.nameIn.Update(msg)
		return c
	}
	if f := s.activeForm(); f != nil {
		return f.Update(msg)
	}
	return nil
}

func (s *screen) activeForm() *params.Form {
	switch s.st {
	case stForm:
		return s.form
	case stCommon:
		return s.commonForm
	case stJob:
		return s.jobForms[s.jobSeq[s.pos]]
	case stEdit:
		return s.editForm
	}
	return nil
}

func (s *screen) resizeForms() {
	hh := max(s.h-len(s.notes)-2, 5) // notes, blank top row, slack
	for _, f := range s.allForms() {
		f.SetSize(s.w, hh)
	}
}

func (s *screen) allForms() []*params.Form {
	var fs []*params.Form
	if s.form != nil {
		fs = append(fs, s.form)
	}
	if s.commonForm != nil {
		fs = append(fs, s.commonForm)
	}
	for _, f := range s.jobForms {
		fs = append(fs, f)
	}
	if s.editForm != nil {
		fs = append(fs, s.editForm)
	}
	return fs
}

func (s *screen) loaded(m loadedMsg) (core.Screen, tea.Cmd) {
	for _, r := range m.res {
		if r.err != nil {
			s.notes = append(s.notes, fmt.Sprintf("%s excluded: %v", s.name(r.job), r.err))
			continue
		}
		s.jobs = append(s.jobs, r.job)
		s.defs[r.job] = r.defs
	}
	if len(s.jobs) == 0 {
		s.st = stFailed
		return s, nil
	}
	s.presets = map[string]map[string]map[string]string{}
	for j, byName := range m.presets {
		if len(byName) > 0 && len(s.defs[j]) > 0 && slicesIndex(s.jobs, j) >= 0 {
			s.presets[j] = byName
		}
	}
	if m.presetErr != nil {
		s.presetErr = m.presetErr
		s.notes = append(s.notes, "Presets are unavailable: "+m.presetErr.Error())
	}
	if len(s.jobs) > 1 {
		s.plan = paramsmerge.Build(s.jobs, s.defs)
		for _, j := range s.jobs {
			if len(s.plan.PerJob[j]) > 0 {
				s.jobSeq = append(s.jobSeq, j)
			}
		}
	}
	if s.deps.Preset != "" && s.deps.Prefill == nil {
		for _, r := range s.presetRows() {
			if strings.EqualFold(r.name, s.deps.Preset) {
				return s, s.apply(r)
			}
		}
		s.notes = append(s.notes, fmt.Sprintf("preset %q no longer exists, starting from the defaults", s.deps.Preset))
		return s, s.startFlow()
	}
	if rows := s.presetRows(); len(rows) > 0 {
		s.st = stPreset
		s.sawStep = true
		s.prow = lastUsedRow(rows, m.lastUsed)
		return s, nil
	}
	return s, s.startFlow()
}

// startFlow begins the flow from the job defaults (no preset).
func (s *screen) startFlow() tea.Cmd {
	if len(s.jobs) == 1 {
		d := s.defs[s.jobs[0]]
		if len(d) == 0 {
			s.st = stConfirm
			return nil
		}
		s.form = params.NewForm(s.name(s.jobs[0]), d, params.Options{Prefill: s.deps.Prefill})
		s.st = stForm
		s.resizeForms()
		return s.form.Init()
	}
	if len(s.plan.Common) > 0 {
		return s.enterCommon()
	}
	s.commonVals = map[string]string{}
	return s.afterCommon()
}

// commonDefs converts common parameters into form definitions. Common
// parameters whose defaults differ start unset: bool and choice get an empty
// choice shown as "(differs)".
func (s *screen) commonDefs() ([]jenkins.ParamDef, map[string]string) {
	ph := map[string]string{}
	var defs []jenkins.ParamDef
	for _, c := range s.plan.Common {
		d := jenkins.ParamDef{Name: c.Name, Type: c.Type, Description: c.Description, Default: c.Default, Choices: c.Choices}
		if c.DefaultsDiffer {
			ph[c.Name] = "(differs)"
			switch c.Type {
			case "bool":
				d.Type, d.Choices = "choice", []string{"", "true", "false"}
			case "choice":
				d.Choices = append([]string{""}, c.Choices...)
			}
		}
		defs = append(defs, d)
	}
	return defs, ph
}

// enterCommon shows the Common Parameters form; the command starts its cursor.
func (s *screen) buildCommonForm(prefill map[string]string) {
	defs, ph := s.commonDefs()
	s.commonForm = params.NewForm(fmt.Sprintf("Common Parameters (applied to all %d jobs)", len(s.jobs)), defs,
		params.Options{Prefill: prefill, Placeholder: ph, Hint: "Entered once. Parameters marked (differs) keep each job's own default when left unset."})
	s.resizeForms()
}

func (s *screen) enterCommon() tea.Cmd {
	if s.commonForm == nil {
		s.buildCommonForm(nil)
	}
	s.commonForm.Reopen()
	s.st = stCommon
	return s.commonForm.Init()
}

// effectiveCommon is the common value a job would receive without overrides.
func (s *screen) effectiveCommon(job string) map[string]string {
	r := paramsmerge.Resolve(s.plan, s.commonVals, nil)[job]
	out := map[string]string{}
	for _, c := range s.plan.Common {
		out[c.Name] = r[c.Name]
	}
	return out
}

// buildJobForm builds job's per-job form. A non-nil cur prefills every field
// with that job's current final values (used when editing from the summary).
func (s *screen) buildJobForm(job string, cur map[string]string, hint string) *params.Form {
	var defs []jenkins.ParamDef
	per := map[string]bool{}
	for _, p := range s.plan.PerJob[job] {
		per[p.Name] = true
	}
	eff := s.effectiveCommon(job)
	if s.baseline == nil {
		s.baseline = map[string]map[string]string{}
	}
	s.baseline[job] = eff
	pre := map[string]string{}
	for _, d := range s.defs[job] { // per-job first, then common (overridable)
		if per[d.Name] {
			defs = append(defs, d)
		}
	}
	for _, d := range s.defs[job] {
		if !per[d.Name] {
			if _, ok := eff[d.Name]; !ok {
				continue
			}
			if d.Description != "" {
				d.Description += " "
			}
			d.Description += "[common: change to override for this job]"
			defs = append(defs, d)
			pre[d.Name] = eff[d.Name]
		}
	}
	opts := params.Options{Prefill: pre}
	title := s.name(job)
	if idx := slicesIndex(s.jobSeq, job); idx >= 0 {
		title = fmt.Sprintf("%s (%d/%d)", title, idx+1, len(s.jobSeq))
	}
	if cur != nil {
		opts.Prefill = cur
		opts.Hint = hint
	}
	f := params.NewForm(title, defs, opts)
	f.SetSize(s.w, max(s.h-len(s.notes)-2, 5))
	return f
}

func slicesIndex(a []string, v string) int {
	for i, x := range a {
		if x == v {
			return i
		}
	}
	return -1
}

func (s *screen) afterCommon() tea.Cmd {
	if len(s.jobSeq) == 0 {
		s.cursor = 0
		s.enterSummary()
		return nil
	}
	return s.enterJob(0)
}

func (s *screen) enterJob(i int) tea.Cmd {
	s.pos = i
	j := s.jobSeq[i]
	f := s.jobForms[j]
	if f == nil {
		f = s.buildJobForm(j, nil, "")
		s.jobForms[j] = f
	}
	f.Reopen()
	s.st = stJob
	return f.Init()
}

func (s *screen) collectOverrides(job string, vals map[string]string) {
	if s.overrides == nil {
		s.overrides = map[string]map[string]string{}
	}
	ov := map[string]string{}
	per := map[string]bool{}
	for _, p := range s.plan.PerJob[job] {
		per[p.Name] = true
	}
	for n, v := range vals {
		if per[n] || v != s.baseline[job][n] {
			ov[n] = v
		}
	}
	s.overrides[job] = ov
}

func (s *screen) enterSummary() {
	s.scroll = 0
	if len(s.jobs) == 1 {
		s.final = map[string]map[string]string{s.jobs[0]: s.form.Values()}
	} else {
		s.final = paramsmerge.Resolve(s.plan, s.commonVals, s.overrides)
	}
	s.pwNote = false
	if s.applied != "" {
		for _, j := range s.jobs {
			for _, d := range s.defs[j] {
				if d.Type == "password" && s.final[j][d.Name] == "" {
					s.pwNote = true
				}
			}
		}
	}
	s.buildSummary()
	s.cursor = min(s.cursor, len(s.jobs)-1)
	s.st = stSummary
}

// buildSummary draws the summary lines from s.final at the current width.
func (s *screen) buildSummary() {
	s.summary, s.jobStart = nil, nil
	for _, j := range s.jobs {
		s.jobStart = append(s.jobStart, len(s.summary))
		s.summary = append(s.summary, "") // job title, drawn in view

		vals := s.final[j]
		if len(vals) == 0 {
			s.summary = append(s.summary, s.th.MutedTxt.Render("  (no parameters)"))
			continue
		}
		types := map[string]string{}
		for _, d := range s.defs[j] {
			types[d.Name] = d.Type
		}
		names := make([]string, 0, len(vals))
		for n := range vals {
			names = append(names, n)
		}
		sort.Strings(names)
		pairs := make([]presetview.Pair, 0, len(names))
		for _, n := range names {
			v := params.Masked(types[n], vals[n])
			if v == "" {
				v = s.th.MutedTxt.Render("(empty)")
			}
			pairs = append(pairs, presetview.Pair{Name: n, Value: strings.ReplaceAll(v, "\n", "⏎")})
		}
		// Names line up their "=" within the job's block; values are cut at
		// the screen edge (the two-space indent is outside the width).
		for _, l := range presetview.Format(pairs, max(s.w-2, 0)) {
			s.summary = append(s.summary, "  "+l)
		}
	}
}

// summaryLines is the summary with the highlighted job marked.
func (s *screen) summaryLines() []string {
	lines := append([]string(nil), s.summary...)
	for i, j := range s.jobs {
		if len(s.jobs) > 1 && i == s.cursor {
			lines[s.jobStart[i]] = s.th.Selected.Render("› " + s.name(j))
		} else if len(s.jobs) > 1 {
			lines[s.jobStart[i]] = "  " + s.th.Title.Render(s.name(j))
		} else {
			lines[s.jobStart[i]] = s.th.Title.Render(s.name(j))
		}
	}
	return lines
}

// moveCursor moves the highlighted job and scrolls so its block is visible.
func (s *screen) moveCursor(d int) {
	s.cursor = max(min(s.cursor+d, len(s.jobs)-1), 0)
	rows := s.summaryRows()
	start := s.jobStart[s.cursor]
	end := len(s.summary)
	if s.cursor+1 < len(s.jobs) {
		end = s.jobStart[s.cursor+1]
	}
	if start < s.scroll {
		s.scroll = start
	}
	if end > s.scroll+rows {
		s.scroll = min(end-rows, start)
	}
	s.scroll = max(min(s.scroll, max(len(s.summary)-rows, 0)), 0)
}

// canEdit reports whether the highlighted job has parameters to edit.
func (s *screen) canEdit() bool {
	return len(s.jobs) > 1 && len(s.final[s.jobs[s.cursor]]) > 0
}

// editFromSummary opens the highlighted job's form, prefilled with its
// current final values.
func (s *screen) editFromSummary() tea.Cmd {
	if !s.canEdit() {
		return nil
	}
	s.editJob = s.jobs[s.cursor]
	s.editForm = s.buildJobForm(s.editJob, s.final[s.editJob], "Editing from the summary: Enter on the last field applies, Esc cancels.")
	s.editForm.SetSize(s.w, max(s.h-len(s.notes)-2, 5))
	s.st = stEdit
	return s.editForm.Init()
}

func (s *screen) back() (core.Screen, tea.Cmd) {
	pop := core.Cmd(core.Pop{})
	switch s.st {
	case stJob:
		s.collectOverrides(s.jobSeq[s.pos], s.jobForms[s.jobSeq[s.pos]].Values())
		if s.pos > 0 {
			return s, s.enterJob(s.pos - 1)
		}
		if s.commonForm != nil {
			return s, s.enterCommon()
		}
		if s.sawStep {
			return s, s.toStep()
		}
	case stSummary:
		switch {
		case len(s.jobs) == 1:
			s.form.Reopen()
			s.st = stForm
			return s, s.form.Init()
		case len(s.jobSeq) > 0:
			return s, s.enterJob(len(s.jobSeq) - 1)
		case s.commonForm != nil:
			return s, s.enterCommon()
		case s.sawStep:
			return s, s.toStep()
		}
	}
	return s, pop
}

func (s *screen) key(k tea.KeyMsg) (core.Screen, tea.Cmd) {
	switch s.st {
	case stLoading, stTriggering:
		return s, nil
	case stFailed, stResult:
		switch k.String() {
		case "esc", "q", "enter":
			return s, core.Cmd(core.Pop{})
		}
		return s, nil
	case stConfirm:
		switch k.String() {
		case "y", "Y":
			return s.fire()
		case "n", "N", "esc":
			return s, core.Cmd(core.Pop{})
		}
		return s, nil
	case stPreset:
		return s.presetKey(k)
	case stSummary:
		s.flash, s.flashErr = "", false
		if s.naming {
			return s.nameKey(k)
		}
		switch k.String() {
		case "s":
			if s.canSave() {
				return s, s.startNaming()
			}
		case "y", "Y", "enter":
			return s.fire()
		case "n", "N", "esc":
			return s.back()
		case "up", "k":
			s.moveCursor(-1)
		case "down", "j":
			s.moveCursor(1)
		case "pgup":
			s.scroll = max(s.scroll-s.summaryRows(), 0)
		case "pgdown":
			s.scroll = min(s.scroll+s.summaryRows(), max(len(s.summary)-s.summaryRows(), 0))
		case "e":
			return s, s.editFromSummary()
		}
		return s, nil
	}
	// form stages
	if k.String() == "esc" {
		if s.st == stEdit { // cancel: back to the summary, unchanged
			s.editForm = nil
			s.st = stSummary
			return s, nil
		}
		if s.st == stForm || (s.st == stCommon) {
			if s.sawStep {
				return s, s.toStep()
			}
			return s, core.Cmd(core.Pop{})
		}
		return s.back()
	}
	f := s.activeForm()
	cmd := f.Update(k)
	if !f.Done() {
		return s, cmd
	}
	switch s.st {
	case stForm:
		s.cursor = 0
		s.enterSummary()
	case stCommon:
		vals := f.Values()
		if !reflect.DeepEqual(vals, s.commonVals) {
			s.jobForms, s.overrides, s.baseline = map[string]*params.Form{}, nil, nil
		}
		s.commonVals = vals
		return s, s.afterCommon()
	case stEdit:
		s.collectOverrides(s.editJob, f.Values())
		if slicesIndex(s.jobSeq, s.editJob) >= 0 {
			// Keep "back" consistent with the edit, with the normal form.
			s.jobForms[s.editJob] = s.buildJobForm(s.editJob, f.Values(), "")
		}
		s.editForm = nil
		scroll := s.scroll
		s.enterSummary()
		s.scroll = min(scroll, max(len(s.summary)-s.summaryRows(), 0))
	case stJob:
		s.collectOverrides(s.jobSeq[s.pos], s.jobForms[s.jobSeq[s.pos]].Values())
		if s.pos+1 < len(s.jobSeq) {
			return s, s.enterJob(s.pos + 1)
		}
		s.cursor = 0
		s.enterSummary()
	}
	return s, nil
}

func (s *screen) summaryRows() int {
	n := len(s.notes) + len(s.presetNotes) + 5
	if s.pwNote {
		n++
	}
	return max(s.h-n, 3)
}

// fire triggers every job concurrently, collecting per-job errors.
func (s *screen) fire() (core.Screen, tea.Cmd) {
	s.st = stTriggering
	jobs, c := s.jobs, s.deps.Client
	final := s.final
	// The jobs that got the chosen preset count it as used once their build
	// starts.
	applied, store := s.applied, s.deps.Presets
	var withPreset []string
	if applied != "" && store != nil {
		for _, j := range jobs {
			if _, ok := s.presetEntry(j, applied); ok {
				withPreset = append(withPreset, j)
			}
		}
	}
	var secrets []string
	for _, j := range jobs {
		for _, d := range s.defs[j] {
			if d.Type == "password" && final[j][d.Name] != "" {
				secrets = append(secrets, final[j][d.Name])
			}
		}
	}
	run := func() tea.Msg {
		out := make([]Started, len(jobs))
		var wg sync.WaitGroup
		for i, j := range jobs {
			wg.Add(1)
			go func() {
				defer wg.Done()
				ctx, cancel := context.WithTimeout(context.Background(), timeout)
				defer cancel()
				ref, err := c.Trigger(ctx, j, final[j])
				out[i] = Started{Job: j, Ref: ref, Err: redact(err, secrets)}
			}()
		}
		wg.Wait()
		var usedJobs []string
		for i, j := range jobs {
			if out[i].Err == nil && slicesIndex(withPreset, j) >= 0 {
				usedJobs = append(usedJobs, j)
			}
		}
		if len(usedJobs) > 0 {
			_ = store.MarkUsed(applied, usedJobs, time.Now()) // the build has started: a failure here is not shown
		}
		return doneMsg(out)
	}
	return s, tea.Batch(s.spin.Tick, run)
}

// redact makes sure no password value can leak through an error message.
func redact(err error, secrets []string) error {
	if err == nil {
		return nil
	}
	msg := err.Error()
	changed := false
	for _, sec := range secrets {
		if strings.Contains(msg, sec) {
			msg, changed = strings.ReplaceAll(msg, sec, "••••"), true
		}
	}
	if changed {
		return errors.New(msg)
	}
	return err
}

func (s *screen) banner() string {
	var b strings.Builder
	for _, n := range s.notes {
		b.WriteString(s.th.MutedTxt.Render("! "+n) + "\n")
	}
	return b.String()
}

// View draws the current step one blank line under the title.
func (s *screen) View() string { return "\n" + s.view() }

func (s *screen) view() string {
	switch s.st {
	case stLoading:
		return s.spin.View() + fmt.Sprintf(" Loading parameters for %d job(s)...", len(s.keys))
	case stTriggering:
		return s.spin.View() + fmt.Sprintf(" Triggering %d job(s)...", len(s.jobs))
	case stFailed:
		return s.th.ErrorView("Cannot trigger", errors.New(strings.Join(s.notes, "\n")), "esc to go back")
	case stConfirm:
		return s.banner() + s.th.NoticeView("Trigger "+s.name(s.jobs[0])+"?", "y trigger, n cancel (no parameters)")
	case stForm, stCommon, stJob, stEdit:
		return s.banner() + s.activeForm().View()
	case stPreset:
		return s.presetView()
	case stSummary:
		rows := s.summaryRows()
		end := min(s.scroll+rows, len(s.summary))
		head := s.th.Title.Render(fmt.Sprintf("Ready to trigger %d job(s)", len(s.jobs)))
		foot := s.th.MutedTxt.Render("y/enter trigger, n/esc back")
		if len(s.jobs) > 1 {
			hint := "y/enter trigger, "
			if s.canEdit() {
				hint += "e edit job, "
			}
			if s.canSave() {
				hint += "s save preset, "
			}
			foot = s.th.MutedTxt.Render(hint + "up/down select job, n/esc back")
		} else if s.canSave() {
			foot = s.th.MutedTxt.Render("y/enter trigger, s save preset, n/esc back")
		}
		switch {
		case s.flash != "" && s.flashErr:
			foot = s.th.FailTxt.Render(s.flash)
		case s.flash != "":
			foot = s.th.MutedTxt.Render(s.flash)
		case s.naming:
			foot = "Preset name: " + s.nameIn.View() + s.th.MutedTxt.Render(s.replacesNote())
		}
		if len(s.summary) > rows {
			foot += s.th.MutedTxt.Render(fmt.Sprintf("  (%d-%d of %d lines, pgup/pgdn scroll)", s.scroll+1, end, len(s.summary)))
		}
		return s.banner() + head + "\n" + s.summaryNotes() + "\n" + strings.Join(s.summaryLines()[s.scroll:end], "\n") + "\n\n" + foot
	case stResult:
		var b strings.Builder
		b.WriteString(s.banner() + s.th.Title.Render("Trigger results") + "\n\n")
		for _, r := range s.started {
			if r.Err != nil {
				b.WriteString(fmt.Sprintf("  FAILED  %s: %v\n", s.name(r.Job), r.Err))
			} else {
				b.WriteString(fmt.Sprintf("  queued  %s (queue item %d)\n", s.name(r.Job), r.Ref.ID))
			}
		}
		b.WriteString("\n" + s.th.MutedTxt.Render("esc to go back"))
		return b.String()
	}
	return ""
}
