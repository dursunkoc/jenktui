// Package presets is the Presets screen: every Parameter Preset of every Job,
// grouped under its Job, with a preview of the highlighted one. It triggers a
// preset (through an opener it is given), renames and deletes presets, and
// lists those of Jobs that no longer exist so they can be removed.
package presets

import (
	"fmt"
	"sort"
	"strings"

	"github.com/charmbracelet/bubbles/cursor"
	"github.com/charmbracelet/bubbles/key"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/dursunkoc/jenktui/internal/jenkins"
	"github.com/dursunkoc/jenktui/internal/presetview"
	"github.com/dursunkoc/jenktui/internal/ui/core"
	"github.com/dursunkoc/jenktui/internal/ui/widgets"
)

// Store is the presets file as the screen uses it. Values are parameter name
// -> value.
type Store interface {
	// ListAll returns job -> preset name -> values for every job.
	ListAll() (map[string]map[string]map[string]string, error)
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
	// Params reads a job's parameter definitions (for the preview). It runs
	// off the UI goroutine, once per job while the screen is open.
	Params func(job string) ([]jenkins.ParamDef, error)
	// Open builds the Trigger screen for a job with a preset chosen. nil
	// disables Enter.
	Open core.PresetOpener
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

// row is one preset.
type row struct {
	job     string
	label   string // how the job is shown
	name    string
	values  map[string]string
	missing bool // the job is not in the catalog
}

func (r row) key() string { return r.job + "\x00" + strings.ToLower(r.name) }

type screen struct {
	deps Deps
	th   core.Theme
	gen  int

	busy    bool // the first load is running
	loaded  bool
	err     error // presets unreadable
	catErr  error // catalog unreadable
	jobs    []Job
	rows    []row
	cursor  int // into visible()
	off     int // first list line shown
	checked map[string]bool

	filter    textinput.Model
	filtering bool

	renaming bool
	renIn    textinput.Model
	renRow   row

	confirm []row // rows a pending delete would remove
	flash   string
	flashOK bool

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
	return &screen{
		deps: deps, th: th, filter: fi, w: 80, h: 20,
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
	out := fmt.Sprintf("%d presets", len(s.rows))
	if n := len(s.selected()); n > 0 {
		out += fmt.Sprintf(" · %d selected", n)
		if hidden := len(s.checked) - n; hidden > 0 {
			out += fmt.Sprintf(" (%d hidden)", hidden)
		}
	}
	if s.filter.Value() != "" {
		out += fmt.Sprintf(" · %d shown", len(s.visible()))
	}
	return out
}

var (
	keyOpen   = key.NewBinding(key.WithKeys("enter"), key.WithHelp("enter", "trigger"))
	keyDelete = key.NewBinding(key.WithKeys("d"), key.WithHelp("d", "delete"))
	keyRename = key.NewBinding(key.WithKeys("r"), key.WithHelp("r", "rename"))
	keyYes    = key.NewBinding(key.WithKeys("y"), key.WithHelp("y", "yes"))
	keyNo     = key.NewBinding(key.WithKeys("n", "esc"), key.WithHelp("n", "no"))
	keyClear  = key.NewBinding(key.WithKeys("c"), key.WithHelp("c", "clear selection"))
	keyEnter  = key.NewBinding(key.WithKeys("enter", "down"), key.WithHelp("enter/↓", "go to list"))
	keyEsc    = key.NewBinding(key.WithKeys("esc"), key.WithHelp("esc", "clear filter"))
)

func (s *screen) Keys() []key.Binding {
	switch {
	case s.renaming:
		return []key.Binding{keyOpen, core.KeyBack}
	case len(s.confirm) > 0:
		return []key.Binding{keyYes, keyNo}
	case s.filtering:
		return []key.Binding{keyEnter, keyEsc}
	}
	return []key.Binding{core.KeyUp, core.KeyDown, keyOpen, widgets.KeySelect, keyDelete, keyRename, core.KeyFilter, core.KeyBack}
}

// FullHelp lists every key. While a text field has focus ? is typed text.
func (s *screen) FullHelp() []core.HelpGroup {
	if s.renaming || s.filtering {
		return nil
	}
	return []core.HelpGroup{
		{Title: "Move", Keys: []key.Binding{core.KeyUp, core.KeyDown, core.KeyFilter}},
		{Title: "Preset", Keys: []key.Binding{keyOpen, keyRename, keyDelete}},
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
	case tea.KeyMsg:
		return s.key(m)
	}
	return s, nil
}

// setRows rebuilds the rows: jobs in catalog order, then the jobs the catalog
// no longer has; presets by name. The cursor stays on keep when it is still
// listed.
func (s *screen) setRows(data map[string]map[string]map[string]string, keep string) {
	if keep == "" {
		if r, ok := s.cursorRow(); ok {
			keep = r.key()
		}
	}
	var rows []row
	seen := map[string]bool{}
	add := func(job, label string, missing bool) {
		ps := data[job]
		names := make([]string, 0, len(ps))
		for n := range ps {
			names = append(names, n)
		}
		sort.Slice(names, func(i, j int) bool { return strings.ToLower(names[i]) < strings.ToLower(names[j]) })
		for _, n := range names {
			rows = append(rows, row{job: job, label: label, name: n, values: ps[n], missing: missing})
		}
	}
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
	s.rows = rows
	valid := map[string]bool{}
	for _, r := range rows {
		if s.checked[r.key()] {
			valid[r.key()] = true
		}
	}
	s.checked = valid
	s.cursor = 0
	for i, r := range s.visible() {
		if keep != "" && r.key() == keep {
			s.cursor = i
		}
	}
	s.clamp()
}

// visible is the rows matching the filter.
func (s *screen) visible() []row {
	re := widgets.Glob(strings.TrimSpace(s.filter.Value()))
	if re == nil {
		return s.rows
	}
	var out []row
	for _, r := range s.rows {
		if re.MatchString(r.label) || re.MatchString(r.job) || re.MatchString(r.name) || re.MatchString(r.label+" "+r.name) {
			out = append(out, r)
		}
	}
	return out
}

func (s *screen) cursorRow() (row, bool) {
	v := s.visible()
	if s.cursor < 0 || s.cursor >= len(v) {
		return row{}, false
	}
	return v[s.cursor], true
}

func (s *screen) clamp() {
	s.cursor = max(min(s.cursor, len(s.visible())-1), 0)
}

// ensureDefs starts reading the parameter definitions of the highlighted
// preset's job, unless they are cached, being read, failed, or the job is gone.
func (s *screen) ensureDefs() tea.Cmd {
	r, ok := s.cursorRow()
	if !ok || r.missing || s.catErr != nil || s.deps.Params == nil {
		return nil
	}
	if _, have := s.defs[r.job]; have || s.defsBusy[r.job] {
		return nil
	}
	if _, failed := s.defsErr[r.job]; failed {
		return nil
	}
	s.defsBusy[r.job] = true
	job, params := r.job, s.deps.Params
	return func() tea.Msg {
		d, err := params(job)
		return defsMsg{job: job, defs: d, err: err}
	}
}

func (s *screen) key(k tea.KeyMsg) (core.Screen, tea.Cmd) {
	switch {
	case s.renaming:
		return s, s.renameKey(k)
	case len(s.confirm) > 0:
		s.confirmKey(k)
		return s, nil
	case s.filtering:
		return s, s.filterKey(k)
	}
	s.flash = ""
	v := s.visible()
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
	case key.Matches(k, widgets.KeySelect):
		if r, ok := s.cursorRow(); ok {
			if s.checked[r.key()] {
				delete(s.checked, r.key())
			} else {
				s.checked[r.key()] = true
			}
		}
	case key.Matches(k, keyClear):
		s.checked = map[string]bool{}
	case key.Matches(k, keyDelete):
		s.askDelete()
	case key.Matches(k, keyRename):
		if r, ok := s.cursorRow(); ok && !r.missing && s.catErr == nil {
			return s, s.startRename(r)
		}
	case key.Matches(k, keyOpen):
		if r, ok := s.cursorRow(); ok && !r.missing && s.catErr == nil && s.deps.Open != nil {
			if scr := s.deps.Open(r.job, r.name); scr != nil {
				return s, core.Cmd(core.Push{Screen: scr})
			}
		}
	}
	return s, s.ensureDefs()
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

// selected is the selected rows that are visible under the filter, in list
// order. Rows the filter hides are never acted on.
func (s *screen) selected() []row {
	var out []row
	for _, r := range s.visible() {
		if s.checked[r.key()] {
			out = append(out, r)
		}
	}
	return out
}

// askDelete starts the y/n question for the selected presets, or the one under
// the cursor when none is selected.
func (s *screen) askDelete() {
	targets := s.selected()
	if len(targets) == 0 {
		if r, ok := s.cursorRow(); ok {
			targets = []row{r}
		}
	}
	s.confirm = targets
}

func (s *screen) confirmKey(k tea.KeyMsg) {
	switch {
	case key.Matches(k, keyYes):
		targets := s.confirm
		s.confirm = nil
		for _, r := range targets {
			if err := s.deps.Store.Delete(r.name, []string{r.job}); err != nil {
				s.fail(err.Error())
				s.reread("")
				return
			}
		}
		s.checked = map[string]bool{}
		s.reread("")
		if len(targets) == 1 {
			s.flash, s.flashOK = fmt.Sprintf("Deleted preset %s for %s", targets[0].name, targets[0].label), true
		} else {
			s.flash, s.flashOK = fmt.Sprintf("Deleted %d presets", len(targets)), true
		}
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

func (s *screen) startRename(r row) tea.Cmd {
	in := textinput.New()
	in.Prompt, in.CharLimit, in.Width = "", nameLimit, 30
	in.PlaceholderStyle, in.CompletionStyle = s.th.Placeholder, s.th.Placeholder
	in.Cursor.SetMode(cursor.CursorStatic)
	in.SetValue(r.name)
	in.CursorEnd()
	s.renIn, s.renaming, s.renRow = in, true, r
	return s.renIn.Focus()
}

func (s *screen) renameKey(k tea.KeyMsg) tea.Cmd {
	switch k.String() {
	case "esc":
		s.renaming = false
		return nil
	case "enter":
		s.renaming = false
		s.rename(s.renRow, strings.TrimSpace(s.renIn.Value()))
		return s.ensureDefs()
	}
	var c tea.Cmd
	s.renIn, c = s.renIn.Update(k)
	return c
}

// rename renames the preset for its own job only.
func (s *screen) rename(r row, name string) {
	var existing []presetview.Existing
	for _, o := range s.rows {
		if o.job == r.job {
			existing = append(existing, presetview.Existing{Name: o.name, Job: r.label})
		}
	}
	if msg := presetview.RenameRefusal(r.name, name, existing); msg != "" {
		s.fail(msg)
		return
	}
	if name == r.name {
		return
	}
	if err := s.deps.Store.Rename(r.name, name, []string{r.job}); err != nil {
		s.fail(err.Error())
		return
	}
	delete(s.checked, r.key())
	moved := r
	moved.name = name
	s.reread(moved.key())
	if s.flash == "" {
		s.flash, s.flashOK = fmt.Sprintf("Renamed %s to %s for %s", r.name, name, r.label), true
	}
}

func (s *screen) View() string {
	switch {
	case !s.loaded:
		return s.th.MutedTxt.Render("Loading…")
	case s.err != nil:
		return s.th.ErrTitle.Render("Could not read the presets: " + ansi.Truncate(s.err.Error(), max(s.w-30, 10), "…"))
	case len(s.rows) == 0:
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
	if len(s.visible()) > 0 {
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
	case len(s.confirm) == 1:
		return fmt.Sprintf("Delete preset %s for %s? y/n", s.confirm[0].name, s.confirm[0].label)
	case len(s.confirm) > 1:
		return fmt.Sprintf("Delete %d presets? y/n", len(s.confirm))
	case s.flash != "" && s.flashOK:
		return s.th.MutedTxt.Render(ansi.Truncate(s.flash, s.w, "…"))
	case s.flash != "":
		return s.th.FailTxt.Render(ansi.Truncate(s.flash, s.w, "…"))
	}
	return ""
}

// list draws the visible rows under their job headers in at most n lines,
// scrolled so the cursor row (and its job header when it is the first row of
// the job) is shown.
func (s *screen) list(n int) []string {
	v := s.visible()
	if len(v) == 0 {
		return []string{s.th.MutedTxt.Render("no matches")}
	}
	var lines []string
	cur, hdr, last := 0, -1, ""
	for i, r := range v {
		if r.job != last {
			last, hdr = r.job, len(lines)
			h := s.th.Title.Render(r.label)
			if r.missing {
				h += "  " + s.th.Badge(core.StatusMissing)
			}
			lines = append(lines, h)
		}
		box := "[ ]"
		if s.checked[r.key()] {
			box = "[x]"
		}
		text := box + " " + r.name
		switch {
		case i == s.cursor:
			cur = len(lines)
			lines = append(lines, s.th.Selected.Render("› "+text))
		case s.checked[r.key()]:
			lines = append(lines, "  "+s.th.Selected.Render(text))
		default:
			lines = append(lines, "  "+text)
		}
	}
	top := cur
	if hdr == cur-1 { // the first row of its job: keep the header with it
		top = cur - 1 // its job header
	}
	if top < s.off {
		s.off = top
	}
	if cur >= s.off+n {
		s.off = cur - n + 1
	}
	s.off = max(min(s.off, max(len(lines)-n, 0)), 0)
	end := min(s.off+n, len(lines))
	out := lines[s.off:end]
	for i := range out {
		out[i] = ansi.Truncate(out[i], s.w, "…")
	}
	return out
}

// preview is the highlighted preset's values.
func (s *screen) preview() []string {
	r, ok := s.cursorRow()
	if !ok {
		return nil
	}
	out := []string{s.th.Title.Render(r.label + " ▸ " + r.name)}
	note := func(t string) { out = append(out, s.th.MutedTxt.Render("  "+t)) }
	switch {
	case r.missing:
		note("(job no longer exists)")
	case s.defsErr[r.job] != "":
		note("(cannot read the job's parameters: " + s.defsErr[r.job] + ")")
	default:
		defs, have := s.defs[r.job]
		if !have {
			note("loading parameters…")
			break
		}
		for _, l := range presetview.Lines(defs, r.values, max(s.w-4, 20)) {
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
