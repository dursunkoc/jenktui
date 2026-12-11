// Package presets is the Presets screen: a tree of preset names, each opening
// onto the jobs that have a preset of that name, with a preview of the
// highlighted job's values. It triggers a preset (through openers it is
// given), edits one job's values, renames and deletes presets, and lists
// those of jobs that no longer exist so they can be removed.
package presets

import (
	"fmt"
	"regexp"
	"sort"
	"strings"

	"github.com/charmbracelet/bubbles/cursor"
	"github.com/charmbracelet/bubbles/key"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/dursunkoc/jenktui/internal/jenkins"
	"github.com/dursunkoc/jenktui/internal/presetview"
	"github.com/dursunkoc/jenktui/internal/ui/core"
	"github.com/dursunkoc/jenktui/internal/ui/params"
	"github.com/dursunkoc/jenktui/internal/ui/widgets"
)

// Store is the presets file as the screen uses it. Values are parameter name
// -> value.
type Store interface {
	// ListAll returns job -> preset name -> values for every job.
	ListAll() (map[string]map[string]map[string]string, error)
	// Save stores values (job -> values) under name, replacing the preset of
	// that name (letter case ignored) for each of those jobs and keeping when
	// it was last used.
	Save(name string, values map[string]map[string]string) error
	// Delete removes the preset of that name (letter case ignored) for each job.
	Delete(name string, jobs []string) error
	// Rename renames a preset for the given jobs, refusing a name one of them
	// already has and allowing a change of letter case alone.
	Rename(oldName, newName string, jobs []string) error
}

// Job is one job of the catalog: Key is its full name (what presets are kept
// under), Name how it is shown.
type Job struct {
	Key  string
	Name string
}

// Deps are the screen's dependencies.
type Deps struct {
	Store Store
	// Jobs reads the catalog, in catalog order. It runs off the UI goroutine.
	Jobs func() ([]Job, error)
	// Params reads a job's parameter definitions (for the preview and the
	// edit form). It runs off the UI goroutine, once per job while the screen
	// is open.
	Params func(job string) ([]jenkins.ParamDef, error)
	// Open builds the Trigger screen for a job with a preset chosen (t on a
	// job row). nil disables it.
	Open core.PresetOpener
	// OpenAll builds the Trigger screen for several jobs with a preset
	// applied to each (t on a preset row). nil disables it.
	OpenAll core.PresetGroupOpener
	// Expanded is the open set of the tree: lower-cased preset name -> open.
	// The caller keeps it so the tree comes back as it was left; nil gives
	// the screen its own.
	Expanded map[string]bool
}

type (
	loadMsg struct {
		gen      int
		data     map[string]map[string]map[string]string
		jobs     []Job
		err      error // the presets could not be read
		catalogE error // the catalog could not be read
	}
	defsMsg struct {
		job  string
		defs []jenkins.ParamDef
		err  error
	}
)

// entry is one job's preset.
type entry struct {
	job     string
	label   string // how the job is shown
	name    string // the preset's name as this job spells it
	values  map[string]string
	missing bool // the job is not in the catalog
}

func (e entry) key() string { return e.job + "\x00" + strings.ToLower(e.name) }

// group is a preset name and the jobs that have it.
type group struct {
	name    string // the first spelling
	entries []entry
}

// trow is one visible line of the tree: a preset or one of its jobs.
type trow struct {
	preset bool
	g      *group
	e      entry // a job row
	open   bool  // a preset row
}

func (r trow) key() string {
	if r.preset {
		return "p\x00" + strings.ToLower(r.g.name)
	}
	return "j\x00" + r.e.key()
}

type screen struct {
	deps Deps
	th   core.Theme
	gen  int

	busy    bool // the first load is running
	loaded  bool
	err     error // presets unreadable
	catErr  error // catalog unreadable
	jobs    []Job
	groups  []*group
	cursor  int // into rows()
	off     int // first list line shown
	checked map[string]bool
	open    map[string]bool

	filter    textinput.Model
	filtering bool

	renaming bool
	renIn    textinput.Model
	renName  string  // the preset's name
	renJobs  []entry // the jobs the rename applies to
	renPrst  bool    // a preset row is being renamed

	confirm []entry // what a pending delete would remove
	ask     string
	flash   string
	flashOK bool

	editing  bool
	form     *params.Form
	editRow  entry
	editWant string // a job whose parameters are being read for e

	defs     map[string][]jenkins.ParamDef
	defsErr  map[string]string
	defsBusy map[string]bool

	w, h int
}

const nameLimit = 40

// New returns the Presets screen.
func New(deps Deps) core.Screen {
	th := core.NewTheme()
	fi := textinput.New()
	fi.Prompt = "/ "
	fi.PromptStyle, fi.TextStyle = th.Selected, th.Selected
	fi.Cursor.SetMode(cursor.CursorStatic)
	fi.CharLimit = 0
	fi.KeyMap.Paste.SetEnabled(false)
	open := deps.Expanded
	if open == nil {
		open = map[string]bool{}
	}
	return &screen{
		deps: deps, th: th, filter: fi, w: 80, h: 20, open: open,
		checked: map[string]bool{},
		defs:    map[string][]jenkins.ParamDef{}, defsErr: map[string]string{}, defsBusy: map[string]bool{},
	}
}

func (s *screen) Title() string { return "Presets" }

// Busy is true while the first load runs.
func (s *screen) Busy() bool { return s.busy }

func (s *screen) Subtitle() string {
	if !s.loaded || s.err != nil {
		return ""
	}
	out := fmt.Sprintf("%d presets", len(s.groups))
	if n := len(s.selected()); n > 0 {
		out += fmt.Sprintf(" · %d selected", n)
		if hidden := len(s.checked) - n; hidden > 0 {
			out += fmt.Sprintf(" (%d hidden)", hidden)
		}
	}
	if s.filter.Value() != "" {
		out += fmt.Sprintf(" · %d shown", len(s.rows()))
	}
	return out
}

var (
	keyTrigger  = key.NewBinding(key.WithKeys("t"), key.WithHelp("t", "trigger"))
	keyEdit     = key.NewBinding(key.WithKeys("e"), key.WithHelp("e", "edit values"))
	keyDelete   = key.NewBinding(key.WithKeys("d"), key.WithHelp("d", "remove / delete"))
	keyRename   = key.NewBinding(key.WithKeys("r"), key.WithHelp("r", "rename"))
	keyToggle   = key.NewBinding(key.WithKeys("enter"), key.WithHelp("enter", "open/close"))
	keyExpand   = key.NewBinding(key.WithKeys("right", "l"), key.WithHelp("→/l", "open"))
	keyCollapse = key.NewBinding(key.WithKeys("left", "h"), key.WithHelp("←/h", "close"))
	keyYes      = key.NewBinding(key.WithKeys("y"), key.WithHelp("y", "yes"))
	keyNo       = key.NewBinding(key.WithKeys("n", "esc"), key.WithHelp("n", "no"))
	keyClear    = key.NewBinding(key.WithKeys("c"), key.WithHelp("c", "clear selection"))
	keyEnter    = key.NewBinding(key.WithKeys("enter", "down"), key.WithHelp("enter/↓", "go to list"))
	keyEsc      = key.NewBinding(key.WithKeys("esc"), key.WithHelp("esc", "clear filter"))
	keySave     = key.NewBinding(key.WithKeys("enter"), key.WithHelp("enter", "next / save on the last"))
	keyCancel   = key.NewBinding(key.WithKeys("esc"), key.WithHelp("esc", "cancel"))
	keyOK       = key.NewBinding(key.WithKeys("enter"), key.WithHelp("enter", "rename"))
)

func (s *screen) Keys() []key.Binding {
	switch {
	case s.editing:
		return []key.Binding{keySave, keyCancel}
	case s.renaming:
		return []key.Binding{keyOK, core.KeyBack}
	case len(s.confirm) > 0:
		return []key.Binding{keyYes, keyNo}
	case s.filtering:
		return []key.Binding{keyEnter, keyEsc}
	}
	return []key.Binding{core.KeyUp, core.KeyDown, keyTrigger, keyEdit, keyRename, keyDelete, widgets.KeySelect, core.KeyFilter, core.KeyBack}
}

// FullHelp lists every key. While a text field has focus ? is typed text.
func (s *screen) FullHelp() []core.HelpGroup {
	if s.editing || s.renaming || s.filtering {
		return nil
	}
	return []core.HelpGroup{
		{Title: "Move", Keys: []key.Binding{core.KeyUp, core.KeyDown, keyExpand, keyCollapse, keyToggle, core.KeyFilter}},
		{Title: "Preset", Keys: []key.Binding{keyTrigger, keyEdit, keyRename, keyDelete}},
		{Title: "Select", Keys: []key.Binding{widgets.KeySelect, keyClear}},
		{Title: "Screen", Keys: []key.Binding{core.KeyBack, core.KeyQuit}},
	}
}

func (s *screen) Init() tea.Cmd {
	s.busy = true
	return s.load()
}

// Resume rereads the presets and the catalog when a screen above is popped,
// so a preset saved or updated there shows as it now is.
func (s *screen) Resume() tea.Cmd {
	s.defsErr = map[string]string{}
	return s.load()
}

func (s *screen) load() tea.Cmd {
	s.gen++
	gen, deps := s.gen, s.deps
	return func() tea.Msg {
		m := loadMsg{gen: gen}
		m.data, m.err = deps.Store.ListAll()
		if deps.Jobs != nil {
			m.jobs, m.catalogE = deps.Jobs()
		}
		return m
	}
}

func (s *screen) Update(msg tea.Msg) (core.Screen, tea.Cmd) {
	switch m := msg.(type) {
	case tea.WindowSizeMsg:
		s.w, s.h = m.Width, m.Height
		if s.form != nil {
			s.form.SetSize(s.w, max(s.h-4, 6))
		}
	case loadMsg:
		if m.gen != s.gen {
			return s, nil
		}
		s.busy, s.loaded = false, true
		s.err, s.catErr = m.err, m.catalogE
		if m.err == nil {
			s.jobs = nil
			if m.catalogE == nil {
				s.jobs = m.jobs
			}
			s.setRows(m.data, "")
		}
		return s, s.ensureDefs()
	case defsMsg:
		delete(s.defsBusy, m.job)
		if m.err != nil {
			s.defsErr[m.job] = m.err.Error()
		} else {
			s.defs[m.job] = m.defs
		}
		if s.editWant == m.job {
			s.editWant = ""
			if r, ok := s.cursorRow(); ok && !r.preset && r.e.job == m.job {
				return s, s.startEdit(r.e)
			}
		}
	case tea.KeyMsg:
		return s.key(m)
	default:
		if s.editing {
			return s, s.form.Update(msg)
		}
	}
	return s, nil
}

// setRows rebuilds the tree: presets by name, each with its jobs in catalog
// order then the jobs the catalog no longer has. The cursor stays on keep (or
// the row it is on) when still listed, else keeps its place in the list.
func (s *screen) setRows(data map[string]map[string]map[string]string, keep string) {
	if keep == "" {
		if r, ok := s.cursorRow(); ok {
			keep = r.key()
		}
	}
	by := map[string]*group{}
	var order []string
	add := func(job, label string, missing bool) {
		names := make([]string, 0, len(data[job]))
		for n := range data[job] {
			names = append(names, n)
		}
		sort.Strings(names)
		for _, n := range names {
			k := strings.ToLower(n)
			g := by[k]
			if g == nil {
				g = &group{name: n}
				by[k] = g
				order = append(order, k)
			}
			g.entries = append(g.entries, entry{job: job, label: label, name: n, values: data[job][n], missing: missing})
		}
	}
	seen := map[string]bool{}
	for _, j := range s.jobs {
		if !seen[j.Key] {
			seen[j.Key] = true
			add(j.Key, j.Name, false)
		}
	}
	var gone []string
	for j := range data {
		if !seen[j] {
			gone = append(gone, j)
		}
	}
	sort.Strings(gone)
	for _, j := range gone {
		add(j, j, s.catErr == nil)
	}
	sort.Strings(order)
	s.groups = nil
	valid := map[string]bool{}
	for _, k := range order {
		g := by[k]
		s.groups = append(s.groups, g)
		for _, e := range g.entries {
			if s.checked[e.key()] {
				valid[e.key()] = true
			}
		}
	}
	s.checked = valid
	for i, r := range s.rows() {
		if keep != "" && r.key() == keep {
			s.cursor = i
			break
		}
	}
	s.clamp()
}

// match says whether the filter lets e through.
func match(e entry, name string, re *regexp.Regexp) bool {
	return re == nil || re.MatchString(e.label) || re.MatchString(e.job) || re.MatchString(e.name) ||
		re.MatchString(name) || re.MatchString(e.label+" "+e.name)
}

// matching is g's jobs the filter lets through.
func (s *screen) matching(g *group) []entry {
	re := widgets.Glob(strings.TrimSpace(s.filter.Value()))
	if re == nil {
		return g.entries
	}
	var out []entry
	for _, e := range g.entries {
		if match(e, g.name, re) {
			out = append(out, e)
		}
	}
	return out
}

// rows is the visible lines: presets, and under an open one its jobs. While
// the filter is on, only matching jobs and the presets leading to them are
// listed, all shown open.
func (s *screen) rows() []trow {
	filtering := strings.TrimSpace(s.filter.Value()) != ""
	var out []trow
	for _, g := range s.groups {
		es := g.entries
		if filtering {
			if es = s.matching(g); len(es) == 0 {
				continue
			}
		}
		open := s.open[strings.ToLower(g.name)] || filtering
		out = append(out, trow{preset: true, g: g, open: open})
		if open {
			for _, e := range es {
				out = append(out, trow{g: g, e: e})
			}
		}
	}
	return out
}

func (s *screen) cursorRow() (trow, bool) {
	v := s.rows()
	if s.cursor < 0 || s.cursor >= len(v) {
		return trow{}, false
	}
	return v[s.cursor], true
}

func (s *screen) clamp() {
	s.cursor = max(min(s.cursor, len(s.rows())-1), 0)
}

// ensureDefs starts reading the parameter definitions of the highlighted job
// row's job, unless they are cached, being read, failed, or the job is gone.
func (s *screen) ensureDefs() tea.Cmd {
	r, ok := s.cursorRow()
	if !ok || r.preset || r.e.missing || s.catErr != nil || s.deps.Params == nil {
		return nil
	}
	job := r.e.job
	if _, have := s.defs[job]; have || s.defsBusy[job] {
		return nil
	}
	if _, failed := s.defsErr[job]; failed {
		return nil
	}
	s.defsBusy[job] = true
	params := s.deps.Params
	return func() tea.Msg {
		d, err := params(job)
		return defsMsg{job: job, defs: d, err: err}
	}
}

func (s *screen) setOpen(g *group, v bool) { s.open[strings.ToLower(g.name)] = v }

func (s *screen) key(k tea.KeyMsg) (core.Screen, tea.Cmd) {
	switch {
	case s.editing:
		return s, s.editKey(k)
	case s.renaming:
		return s, s.renameKey(k)
	case len(s.confirm) > 0:
		s.confirmKey(k)
		return s, nil
	case s.filtering:
		return s, s.filterKey(k)
	}
	s.flash = ""
	v := s.rows()
	r, onRow := s.cursorRow()
	switch {
	case key.Matches(k, core.KeyBack):
		if s.filter.Value() != "" {
			s.filter.SetValue("")
			s.cursor, s.off = 0, 0
			return s, s.ensureDefs()
		}
		return s, core.Cmd(core.Pop{})
	case key.Matches(k, core.KeyQuit):
		return s, core.Cmd(core.Quit{})
	case key.Matches(k, core.KeyUp):
		s.cursor = max(s.cursor-1, 0)
	case key.Matches(k, core.KeyDown):
		s.cursor = max(min(s.cursor+1, len(v)-1), 0)
	case key.Matches(k, core.KeyFilter):
		s.filtering = true
		return s, s.filter.Focus()
	case key.Matches(k, keyExpand):
		if onRow && r.preset {
			s.setOpen(r.g, true)
		}
	case key.Matches(k, keyCollapse):
		switch {
		case !onRow:
		case r.preset:
			s.setOpen(r.g, false)
			s.clamp()
		default: // a job: go to its preset
			for i := s.cursor; i >= 0; i-- {
				if v[i].preset {
					s.cursor = i
					break
				}
			}
		}
	case key.Matches(k, keyToggle):
		if onRow && r.preset {
			s.setOpen(r.g, !r.open)
			s.clamp()
		}
	case key.Matches(k, widgets.KeySelect):
		if onRow {
			s.toggleSelect(r)
		}
	case key.Matches(k, keyClear):
		s.checked = map[string]bool{}
	case key.Matches(k, keyDelete):
		s.askDelete()
	case key.Matches(k, keyRename):
		if onRow && (r.preset || (!r.e.missing && s.catErr == nil)) {
			return s, s.startRename(r)
		}
	case key.Matches(k, keyTrigger):
		return s, s.trigger(r, onRow)
	case key.Matches(k, keyEdit):
		if onRow && !r.preset && !r.e.missing && s.catErr == nil && s.deps.Params != nil {
			return s, s.startEdit(r.e)
		}
	}
	return s, s.ensureDefs()
}

// trigger opens the Trigger for the job row, or for every existing job of
// the preset row, with the preset applied.
func (s *screen) trigger(r trow, onRow bool) tea.Cmd {
	if !onRow || s.catErr != nil {
		return nil
	}
	if !r.preset {
		if r.e.missing || s.deps.Open == nil {
			return nil
		}
		if scr := s.deps.Open(r.e.job, r.e.name); scr != nil {
			return core.Cmd(core.Push{Screen: scr})
		}
		return nil
	}
	var jobs []string
	for _, e := range r.g.entries {
		if !e.missing {
			jobs = append(jobs, e.job)
		}
	}
	if len(jobs) == 0 || s.deps.OpenAll == nil {
		return nil
	}
	if scr := s.deps.OpenAll(jobs, r.g.name); scr != nil {
		return core.Cmd(core.Push{Screen: scr})
	}
	return nil
}

func (s *screen) toggleSelect(r trow) {
	if !r.preset {
		k := r.e.key()
		if s.checked[k] {
			delete(s.checked, k)
		} else {
			s.checked[k] = true
		}
		return
	}
	es := s.matching(r.g)
	all := len(es) > 0
	for _, e := range es {
		all = all && s.checked[e.key()]
	}
	for _, e := range es {
		if all {
			delete(s.checked, e.key())
		} else {
			s.checked[e.key()] = true
		}
	}
}

func (s *screen) filterKey(k tea.KeyMsg) tea.Cmd {
	switch k.String() {
	case "enter", "down":
		s.filtering = false
		s.filter.Blur()
		return s.ensureDefs()
	case "esc":
		s.filtering = false
		s.filter.Blur()
		s.filter.SetValue("")
		s.cursor, s.off = 0, 0
		return s.ensureDefs()
	case "up":
		return nil
	}
	before := s.filter.Value()
	var c tea.Cmd
	s.filter, c = s.filter.Update(k)
	if s.filter.Value() != before {
		s.cursor, s.off = 0, 0
	}
	s.clamp()
	return tea.Batch(c, s.ensureDefs())
}

// selected is the selected jobs the filter shows, in list order. Rows the
// filter hides are never acted on.
func (s *screen) selected() []entry {
	var out []entry
	for _, g := range s.groups {
		for _, e := range s.matching(g) {
			if s.checked[e.key()] {
				out = append(out, e)
			}
		}
	}
	return out
}

func plural(n int, one string) string {
	if n == 1 {
		return fmt.Sprintf("1 %s", one)
	}
	return fmt.Sprintf("%d %ss", n, one)
}

// askDelete starts the y/n question for the selected jobs, or the row under
// the cursor when none is selected.
func (s *screen) askDelete() {
	if sel := s.selected(); len(sel) > 0 {
		s.confirm = sel
		if len(sel) == 1 {
			s.ask = fmt.Sprintf("Remove %s from preset %s? y/n", sel[0].label, sel[0].name)
		} else {
			s.ask = fmt.Sprintf("Remove %d jobs from their presets? y/n", len(sel))
		}
		return
	}
	r, ok := s.cursorRow()
	if !ok {
		return
	}
	if r.preset {
		s.confirm = append([]entry(nil), r.g.entries...)
		s.ask = fmt.Sprintf("Delete preset %s for %s? y/n", r.g.name, plural(len(r.g.entries), "job"))
		return
	}
	s.confirm = []entry{r.e}
	s.ask = fmt.Sprintf("Remove %s from preset %s? y/n", r.e.label, r.e.name)
}

func (s *screen) confirmKey(k tea.KeyMsg) {
	switch {
	case key.Matches(k, keyYes):
		targets, ask := s.confirm, s.ask
		s.confirm = nil
		for _, e := range targets {
			if err := s.deps.Store.Delete(e.name, []string{e.job}); err != nil {
				s.fail(err.Error())
				s.reread("")
				return
			}
		}
		s.checked = map[string]bool{}
		s.reread("")
		switch {
		case strings.HasPrefix(ask, "Delete preset"):
			s.flash = fmt.Sprintf("Deleted preset %s for %s", targets[0].name, plural(len(targets), "job"))
		case len(targets) == 1:
			s.flash = fmt.Sprintf("Removed %s from preset %s", targets[0].label, targets[0].name)
		default:
			s.flash = fmt.Sprintf("Removed %d jobs from their presets", len(targets))
		}
		s.flashOK = true
	case key.Matches(k, keyNo):
		s.confirm = nil
	}
}

func (s *screen) fail(msg string) { s.flash, s.flashOK = msg, false }

// reread reloads the presets from the store after a write.
func (s *screen) reread(keep string) {
	data, err := s.deps.Store.ListAll()
	if err != nil {
		s.fail(err.Error())
		return
	}
	s.setRows(data, keep)
}

// ---- rename ----

func (s *screen) startRename(r trow) tea.Cmd {
	in := textinput.New()
	in.Prompt, in.CharLimit, in.Width = "", nameLimit, 30
	in.PlaceholderStyle, in.CompletionStyle = s.th.Placeholder, s.th.Placeholder
	in.Cursor.SetMode(cursor.CursorStatic)
	if r.preset {
		s.renName, s.renJobs, s.renPrst = r.g.name, r.g.entries, true
	} else {
		s.renName, s.renJobs, s.renPrst = r.e.name, []entry{r.e}, false
	}
	in.SetValue(s.renName)
	in.CursorEnd()
	s.renIn, s.renaming = in, true
	return s.renIn.Focus()
}

func (s *screen) renameKey(k tea.KeyMsg) tea.Cmd {
	switch k.String() {
	case "esc":
		s.renaming = false
		return nil
	case "enter":
		s.renaming = false
		s.rename(strings.TrimSpace(s.renIn.Value()))
		return s.ensureDefs()
	}
	var c tea.Cmd
	s.renIn, c = s.renIn.Update(k)
	return c
}

// rename renames the preset for the jobs being renamed only: every job under
// a preset row, or the one job of a job row.
func (s *screen) rename(name string) {
	jobs := make([]string, 0, len(s.renJobs))
	inRename := map[string]bool{}
	for _, e := range s.renJobs {
		jobs = append(jobs, e.job)
		inRename[e.job] = true
	}
	var existing []presetview.Existing
	for _, g := range s.groups {
		for _, e := range g.entries {
			if inRename[e.job] {
				existing = append(existing, presetview.Existing{Name: e.name, Job: e.label})
			}
		}
	}
	if msg := presetview.RenameRefusal(s.renName, name, existing); msg != "" {
		s.fail(msg)
		return
	}
	if name == s.renName {
		return
	}
	if err := s.deps.Store.Rename(s.renName, name, jobs); err != nil {
		s.fail(err.Error())
		return
	}
	for _, e := range s.renJobs {
		delete(s.checked, e.key())
	}
	keep := "j\x00" + s.renJobs[0].job + "\x00" + strings.ToLower(name)
	if s.renPrst {
		keep = "p\x00" + strings.ToLower(name)
		if o, ok := s.open[strings.ToLower(s.renName)]; ok { // the open state follows the name
			s.open[strings.ToLower(name)] = o
		}
	} else if o, ok := s.open[strings.ToLower(name)]; !ok || !o {
		s.open[strings.ToLower(name)] = true // show the renamed job
	}
	s.reread(keep)
	if s.flash == "" {
		target := s.renJobs[0].label
		if len(s.renJobs) > 1 {
			target = fmt.Sprintf("%d jobs", len(s.renJobs))
		}
		s.flash, s.flashOK = fmt.Sprintf("Renamed %s to %s for %s", s.renName, name, target), true
	}
}

// ---- edit ----

// startEdit opens the job's parameter form filled with the preset's values.
// The parameters are read on the first highlight; when that read is still
// running the form opens as soon as it is done.
func (s *screen) startEdit(e entry) tea.Cmd {
	if msg := s.defsErr[e.job]; msg != "" {
		s.fail("cannot read the job's parameters: " + msg)
		return nil
	}
	defs, have := s.defs[e.job]
	if !have {
		s.editWant = e.job
		s.flash, s.flashOK = "loading parameters…", true
		return s.ensureDefs()
	}
	var shown []jenkins.ParamDef
	for _, d := range defs {
		if d.Type != "password" { // passwords are never shown or saved
			shown = append(shown, d)
		}
	}
	if len(shown) == 0 {
		s.fail("nothing to edit: the job has no parameters besides passwords")
		return nil
	}
	s.flash = ""
	s.form = params.NewForm(e.label+" ▸ "+e.name, shown, params.Options{
		Prefill: e.values,
		Hint:    "enter on the last field saves into this preset, esc cancels. Passwords are not kept in presets.",
	})
	s.form.SetSize(s.w, max(s.h-4, 6))
	s.editRow, s.editing = e, true
	return s.form.Init()
}

func (s *screen) editKey(k tea.KeyMsg) tea.Cmd {
	if k.String() == "esc" {
		s.editing, s.form = false, nil
		return s.ensureDefs()
	}
	cmd := s.form.Update(k)
	if !s.form.Done() {
		return cmd
	}
	e := s.editRow
	if err := s.deps.Store.Save(e.name, map[string]map[string]string{e.job: s.form.Values()}); err != nil {
		s.form.Reopen()
		s.fail("save failed: " + err.Error())
		return cmd
	}
	s.editing, s.form = false, nil
	s.reread("j\x00" + e.key())
	s.flash, s.flashOK = fmt.Sprintf("Saved preset %s for %s", e.name, e.label), true
	return s.ensureDefs()
}

// ---- view ----

func (s *screen) View() string {
	if s.editing {
		return s.form.View() + "\n\n" + s.footer()
	}
	switch {
	case !s.loaded:
		return s.th.MutedTxt.Render("Loading…")
	case s.err != nil:
		return s.th.ErrTitle.Render("Could not read the presets: " + ansi.Truncate(s.err.Error(), max(s.w-30, 10), "…"))
	case len(s.groups) == 0:
		return s.th.MutedTxt.Render("No presets yet. Save one from a trigger: after filling the form, press s on the summary.")
	}
	// Budget: the filter row, a blank line, the list, the preview, then a
	// blank line and the footer.
	preview := s.preview()
	room := max(s.h-4, 6)
	warn := ""
	if s.catErr != nil { // job existence is unknown: list every preset, flag nothing
		warn = s.th.FailTxt.Render(ansi.Truncate("catalog unavailable: "+oneLine(s.catErr.Error()), s.w, "…")) + "\n"
		room--
	}
	pv := min(len(preview), max(room/3, 3))
	list := s.list(max(room-pv-1, 3))
	var b strings.Builder
	b.WriteString(warn + s.filterRow() + "\n\n")
	b.WriteString(strings.Join(list, "\n"))
	if len(s.rows()) > 0 {
		pvl := preview
		if len(pvl) > pv {
			pvl = append(append([]string(nil), pvl[:pv-1]...), s.th.MutedTxt.Render("  …"))
		}
		b.WriteString("\n\n" + strings.Join(pvl, "\n"))
	}
	b.WriteString("\n\n" + s.footer())
	return b.String()
}

func (s *screen) filterRow() string {
	switch {
	case s.filtering:
		return s.filter.View() + s.th.MutedTxt.Render("  ↓ to list")
	case s.filter.Value() != "":
		return s.th.Selected.Render("/ "+s.filter.Value()) + s.th.MutedTxt.Render("  esc to clear")
	}
	return s.th.MutedTxt.Render("press / to filter")
}

func (s *screen) footer() string {
	switch {
	case s.renaming:
		return "Rename preset: " + s.renIn.View()
	case len(s.confirm) > 0:
		return s.ask
	case s.flash != "" && s.flashOK:
		return s.th.MutedTxt.Render(ansi.Truncate(s.flash, s.w, "…"))
	case s.flash != "":
		return s.th.FailTxt.Render(ansi.Truncate(s.flash, s.w, "…"))
	}
	return ""
}

// list draws the visible rows in at most n lines, scrolled so the cursor row
// is shown.
func (s *screen) list(n int) []string {
	v := s.rows()
	if len(v) == 0 {
		return []string{s.th.MutedTxt.Render("no matches")}
	}
	lines := make([]string, len(v))
	w := s.widths()
	for i, r := range v {
		lines[i] = s.line(r, i == s.cursor, w)
	}
	if s.cursor < s.off {
		s.off = s.cursor
	}
	if s.cursor >= s.off+n {
		s.off = s.cursor - n + 1
	}
	s.off = max(min(s.off, max(len(lines)-n, 0)), 0)
	out := lines[s.off:min(s.off+n, len(lines))]
	for i := range out {
		out[i] = ansi.Truncate(out[i], s.w, "…")
	}
	return out
}

// cells is the two cells of a row: the lead (arrow, box and name, with the
// job rows' indent) and the tail ("N jobs", or the MISSING badge on a job).
func (s *screen) cells(r trow) (lead, tail string) {
	if r.preset {
		return "▸ [ ] " + r.g.name, plural(len(r.g.entries), "job")
	}
	if r.e.missing {
		return "  [ ] " + r.e.label, ansi.Strip(s.th.Badge(core.StatusMissing))
	}
	return "  [ ] " + r.e.label, ""
}

// widths sizes the lead and tail columns over every row of the tree, the job
// rows of collapsed presets and rows the filter hides included, so the columns
// stay put as the cursor, the open set and the filter change.
func (s *screen) widths() []int {
	var rows [][]string
	for _, g := range s.groups {
		l, t := s.cells(trow{preset: true, g: g})
		rows = append(rows, []string{l, t})
		for _, e := range g.entries {
			l, t := s.cells(trow{g: g, e: e})
			rows = append(rows, []string{l, t})
		}
	}
	return rowTable.Widths(rows, s.w-2) // 2 for the cursor mark
}

// rowTable lays out a row's name (drawn by the caller) and its tail: the job
// count of a preset, or the MISSING badge of a job.
var rowTable = widgets.Table{Columns: []widgets.Column{{Shrink: 1, Min: 8}, {Align: widgets.Right}}, Gap: "  "}

func (s *screen) line(r trow, cur bool, w []int) string {
	var text string
	checked := false
	indent := ""
	tail := ""
	if r.preset {
		es := s.matching(r.g)
		n := 0
		for _, e := range es {
			if s.checked[e.key()] {
				n++
			}
		}
		box, arrow := "[ ]", "▸"
		if n > 0 && n == len(es) {
			box, checked = "[x]", true
		} else if n > 0 {
			box = "[-]"
		}
		if r.open {
			arrow = "▾"
		}
		text = arrow + " " + box + " " + r.g.name
		_, tail = s.cells(r)
		tail = s.th.MutedTxt.Render(tail)
	} else {
		indent = "  "
		box := "[ ]"
		if s.checked[r.e.key()] {
			box, checked = "[x]", true
		}
		text = box + " " + r.e.label
		if r.e.missing {
			tail = s.th.Badge(core.StatusMissing)
		}
	}
	text = ansi.Truncate(text, max(w[0]-len(indent), 0), "…")
	out := s.mark(text, cur, checked, indent)
	if tail == "" {
		return out
	}
	// The table lays out the name and the tail; the name is already drawn
	// (and styled), so only what follows it is added.
	row := rowTable.Row([]string{text, tail}, []int{w[0] - len(indent), w[1]})
	return out + ansi.TruncateLeft(row, lipgloss.Width(text), "")
}

// mark prefixes text with the cursor mark (or blanks) and indent, styled by
// state.
func (s *screen) mark(text string, cur, checked bool, indent string) string {
	switch {
	case cur:
		return s.th.Selected.Render("› " + indent + text)
	case checked:
		return "  " + indent + s.th.Selected.Render(text)
	}
	return "  " + indent + text
}

// preview is the highlighted row: a preset's job count, or a job's values.
func (s *screen) preview() []string {
	r, ok := s.cursorRow()
	if !ok {
		return nil
	}
	if r.preset {
		return []string{s.th.Title.Render(r.g.name), s.th.MutedTxt.Render("  " + plural(len(r.g.entries), "job"))}
	}
	e := r.e
	out := []string{s.th.Title.Render(e.label + " ▸ " + e.name)}
	note := func(t string) { out = append(out, s.th.MutedTxt.Render("  "+t)) }
	switch {
	case e.missing:
		note("(job no longer exists)")
	case s.defsErr[e.job] != "":
		note("(cannot read the job's parameters: " + s.defsErr[e.job] + ")")
	default:
		defs, have := s.defs[e.job]
		if !have {
			note("loading parameters…")
			break
		}
		for _, l := range presetview.Lines(defs, e.values, max(s.w-4, 20)) {
			note(l)
		}
	}
	return out
}

// oneLine is msg cut at its first line break.
func oneLine(msg string) string {
	first, _, _ := strings.Cut(msg, "\n")
	return strings.TrimSpace(first)
}
