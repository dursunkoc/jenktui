package trigger

import (
	"fmt"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/key"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
	"github.com/dursunkoc/jenktui/internal/jenkins"
	"github.com/dursunkoc/jenktui/internal/paramsmerge"
	"github.com/dursunkoc/jenktui/internal/presetview"
	"github.com/dursunkoc/jenktui/internal/ui/core"
	"github.com/dursunkoc/jenktui/internal/ui/params"
	"github.com/dursunkoc/jenktui/internal/ui/widgets"
)

// PresetStore reads and writes Presets. Values are parameter name -> value.
type PresetStore interface {
	// Load returns job -> preset name -> values for the given jobs. A job
	// without presets is absent from the result.
	Load(jobs []string) (map[string]map[string]map[string]string, error)
	// Save stores values (job -> values) under name, replacing a preset of
	// the same name (letter case ignored) for each of those jobs.
	Save(name string, values map[string]map[string]string) error
	// Delete removes the preset of that name (letter case ignored) for each job.
	Delete(name string, jobs []string) error
	// LastUsed returns job -> preset name -> last use for the given jobs.
	// Presets never used are absent.
	LastUsed(jobs []string) (map[string]map[string]time.Time, error)
	// ListAll returns job -> preset name -> values for every job.
	ListAll() (map[string]map[string]map[string]string, error)
	// MarkUsed records at as the last use of the preset of that name (letter
	// case ignored) for each job that has it.
	MarkUsed(name string, jobs []string, at time.Time) error
	// Rename renames a preset for the given jobs. It refuses a new name that
	// a listed job already has (letter case ignored) and allows a change of
	// letter case alone.
	Rename(oldName, newName string, jobs []string) error
}

var saveKey = key.NewBinding(key.WithKeys("s"), key.WithHelp("s", "save preset"))

const nameLimit = 40

// maxNumbered is how many preset rows get a number key (1-9).
const maxNumbered = 9

// presetRow is one preset name on the step.
type presetRow struct {
	name string   // display spelling: the first job's
	jobs []string // loaded jobs that have it, in trigger order
}

// presetRows merges the preset names of the loaded jobs, case-insensitively,
// sorted by lower-cased name.
func (s *screen) presetRows() []presetRow {
	by := map[string]*presetRow{}
	for _, j := range s.jobs {
		for n := range s.presets[j] {
			k := strings.ToLower(n)
			r := by[k]
			if r == nil {
				r = &presetRow{name: n}
				by[k] = r
			}
			if !slices.Contains(r.jobs, j) {
				r.jobs = append(r.jobs, j)
			}
		}
	}
	keys := make([]string, 0, len(by))
	for k := range by {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	rows := make([]presetRow, 0, len(keys))
	for _, k := range keys {
		rows = append(rows, *by[k])
	}
	return rows
}

// presetEntry finds job's values for name, letter case ignored.
func (s *screen) presetEntry(job, name string) (map[string]string, bool) {
	var vals map[string]string
	found := false
	for n, v := range s.presets[job] {
		if strings.EqualFold(n, name) {
			vals, found = v, true
		}
	}
	return vals, found
}

// presetValues is job's stored values for name, cleaned: values for removed
// parameters, passwords and values that are no longer valid are dropped (the
// last kind with a note), so the job's default applies.
func (s *screen) presetValues(job, name string) (map[string]string, []string) {
	stored, _ := s.presetEntry(job, name)
	defs := map[string]jenkins.ParamDef{}
	for _, d := range s.defs[job] {
		defs[d.Name] = d
	}
	var notes []string
	out := map[string]string{}
	stale := func(n, v string) {
		notes = append(notes, fmt.Sprintf("%s: %s = %s is no longer a choice, using the default", s.name(job), n, v))
	}
	names := make([]string, 0, len(stored))
	for n := range stored {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		v := stored[n]
		d, ok := defs[n]
		if !ok || d.Type == "password" {
			continue
		}
		switch d.Type {
		case "choice":
			if !slices.Contains(d.Choices, v) {
				stale(n, v)
				continue
			}
		case "bool":
			if !strings.EqualFold(v, "true") && !strings.EqualFold(v, "false") {
				stale(n, v)
				continue
			}
			v = strings.ToLower(v)
		}
		out[n] = v
	}
	return out, notes
}

// resetFlow clears everything a previous choice built.
func (s *screen) resetFlow() {
	s.form, s.commonForm, s.editForm = nil, nil, nil
	s.jobForms = map[string]*params.Form{}
	s.commonVals, s.overrides, s.baseline = nil, nil, nil
	s.presetNotes = nil
	s.applied, s.saveName = "", ""
	s.cursor, s.scroll = 0, 0
	s.pwNote = false
}

// toStep returns from the first form to the preset step.
func (s *screen) toStep() tea.Cmd {
	s.st = stPreset
	s.pdel, s.pmsg = false, ""
	return nil
}

// apply fills the jobs that have the preset and opens the summary.
func (s *screen) apply(row presetRow) tea.Cmd {
	s.resetFlow()
	s.applied, s.saveName = row.name, row.name
	vals := map[string]map[string]string{}
	for _, j := range s.jobs {
		v, notes := s.presetValues(j, row.name)
		vals[j] = v
		s.presetNotes = append(s.presetNotes, notes...)
	}
	if len(s.jobs) == 1 {
		j := s.jobs[0]
		s.form = params.NewForm(s.name(j), s.defs[j], params.Options{Prefill: vals[j]})
		s.resizeForms()
		s.enterSummary()
		return nil
	}
	// Target values per job: its defaults overlaid with the preset.
	target := paramsmerge.Resolve(s.plan, nil, nil)
	for _, j := range s.jobs {
		for n, v := range vals[j] {
			target[j][n] = v
		}
	}
	// The Common Parameters form shows a value only when every job gets it.
	// commonVals always comes from the form itself.
	if len(s.plan.Common) > 0 {
		pre := map[string]string{}
		for _, c := range s.plan.Common {
			v, same := "", true
			for i, j := range s.jobs {
				if i == 0 {
					v = target[j][c.Name]
				} else if target[j][c.Name] != v {
					same = false
				}
			}
			if same {
				pre[c.Name] = v
			}
		}
		s.buildCommonForm(pre)
		s.commonVals = s.commonForm.Values()
	} else {
		s.commonVals = map[string]string{}
	}
	for _, j := range s.jobs {
		if len(s.defs[j]) == 0 {
			continue
		}
		f := s.buildJobForm(j, target[j], "")
		if slicesIndex(s.jobSeq, j) >= 0 {
			s.jobForms[j] = f
		}
		s.collectOverrides(j, target[j])
	}
	s.cursor = 0
	s.enterSummary()
	return nil
}

// presetKey handles keys on the preset step. It always returns.
func (s *screen) presetKey(k tea.KeyMsg) (core.Screen, tea.Cmd) {
	rows := s.presetRows()
	s.prow = max(min(s.prow, len(rows)), 0)
	if s.pdel {
		switch k.String() {
		case "y", "Y":
			s.pdel = false
			return s.deletePreset(rows[s.prow-1])
		case "n", "N", "esc":
			s.pdel = false
		}
		return s, nil
	}
	if s.renaming {
		return s.renameKey(k, rows)
	}
	s.pmsg, s.pok = "", false
	switch k.String() {
	case "0", "1", "2", "3", "4", "5", "6", "7", "8", "9":
		n := int(k.String()[0] - '0')
		switch {
		case n == 0:
			s.resetFlow()
			return s, s.startFlow()
		case n <= min(len(rows), maxNumbered):
			s.prow = n
			return s, s.apply(rows[n-1])
		}
	case "r":
		if s.prow > 0 {
			return s, s.startRename(rows[s.prow-1])
		}
	case "up", "k":
		s.prow = max(s.prow-1, 0)
	case "down", "j":
		s.prow = min(s.prow+1, len(rows))
	case "enter":
		if s.prow == 0 {
			s.resetFlow()
			return s, s.startFlow()
		}
		return s, s.apply(rows[s.prow-1])
	case "esc":
		return s, core.Cmd(core.Pop{})
	case "d":
		if s.prow > 0 {
			s.pdel = true
		}
	}
	return s, nil
}

func (s *screen) deletePreset(row presetRow) (core.Screen, tea.Cmd) {
	if err := s.deps.Presets.Delete(row.name, row.jobs); err != nil {
		s.pmsg = "delete failed: " + err.Error()
		return s, nil
	}
	for _, j := range row.jobs {
		for n := range s.presets[j] {
			if strings.EqualFold(n, row.name) {
				delete(s.presets[j], n)
			}
		}
		if len(s.presets[j]) == 0 {
			delete(s.presets, j)
		}
	}
	n := len(s.presetRows())
	s.prow = max(min(s.prow, n), 0)
	if n == 0 {
		s.sawStep = false
		s.resetFlow()
		return s, s.startFlow()
	}
	return s, nil
}

func (s *screen) presetKeys() []key.Binding {
	if s.renaming {
		return []key.Binding{key.NewBinding(key.WithKeys("enter"), key.WithHelp("enter", "rename")),
			key.NewBinding(key.WithKeys("esc"), key.WithHelp("esc", "cancel"))}
	}
	if s.pdel {
		return []key.Binding{key.NewBinding(key.WithKeys("y"), key.WithHelp("y", "delete")),
			key.NewBinding(key.WithKeys("n"), key.WithHelp("n", "cancel"))}
	}
	ks := []key.Binding{key.NewBinding(key.WithKeys("enter"), key.WithHelp("enter", "choose")),
		key.NewBinding(key.WithKeys("0", "1", "2", "3", "4", "5", "6", "7", "8", "9"), key.WithHelp("0-9", "choose"))}
	if s.prow > 0 {
		ks = append(ks, key.NewBinding(key.WithKeys("r"), key.WithHelp("r", "rename")),
			key.NewBinding(key.WithKeys("d"), key.WithHelp("d", "delete")))
	}
	return append(ks, core.KeyUp, core.KeyDown, core.KeyBack)
}

func (s *screen) presetView() string {
	rows := s.presetRows()
	s.prow = max(min(s.prow, len(rows)), 0)
	// Rows 1..n are a table: number key, preset name, "i of n jobs". The
	// widths come from every preset, so scrolling never moves a column. Row
	// 0 is one free-text line.
	tbl := widgets.Table{Gap: "  ", Columns: []widgets.Column{
		{},
		{Min: 8, Shrink: 1},
		{Align: widgets.Right},
	}}
	cells := make([][]string, len(rows))
	for i, r := range rows {
		num, count := "", ""
		if i < maxNumbered {
			num = fmt.Sprintf("%d", i+1)
		}
		if len(s.jobs) > 1 {
			count = fmt.Sprintf("%d of %d jobs", len(r.jobs), len(s.jobs))
		}
		cells[i] = []string{num, r.name, count}
	}
	avail := 1 << 20
	if s.w > 0 {
		avail = max(s.w-2, 1)
	}
	widths := tbl.Widths(cells, avail)
	noPreset := ansi.Truncate("0  No preset (start from the defaults)", avail, "…")
	free := max(s.h-len(s.notes)-8, 6)
	body := min(len(rows)+1, max(free/2, 3))
	start := 0
	if s.prow >= body {
		start = s.prow - body + 1
	}
	end := min(start+body, len(rows)+1)
	var b strings.Builder
	b.WriteString(s.banner() + s.th.Title.Render("Preset") + "\n\n")
	for i := start; i < end; i++ {
		line := noPreset
		if i > 0 {
			line = tbl.Row(cells[i-1], widths)
		}
		if i == s.prow {
			b.WriteString(s.th.Selected.Render("› "+line) + "\n")
		} else if i > 0 && len(s.jobs) > 1 {
			b.WriteString("  " + s.mutedCount(line, cells[i-1][2]) + "\n")
		} else {
			b.WriteString("  " + line + "\n")
		}
	}
	if s.prow > 0 {
		pv := s.preview(rows[s.prow-1])
		if room := max(free-body, 2); len(pv) > room {
			pv = append(pv[:room-1], s.th.MutedTxt.Render("…"))
		}
		b.WriteString("\n" + strings.Join(pv, "\n") + "\n")
	}
	switch {
	case s.renaming:
		b.WriteString("\nRename preset: " + s.renIn.View())
	case s.pdel && s.prow > 0:
		r := rows[s.prow-1]
		target := fmt.Sprintf("%d jobs", len(r.jobs))
		if len(r.jobs) == 1 {
			target = s.name(r.jobs[0])
		}
		b.WriteString("\n" + fmt.Sprintf("Delete preset %s for %s? y/n", r.name, target))
	case s.pmsg != "" && s.pok:
		b.WriteString("\n" + s.th.MutedTxt.Render(s.pmsg))
	case s.pmsg != "":
		b.WriteString("\n" + s.th.FailTxt.Render(s.pmsg))
	}
	return b.String()
}

// mutedCount is a preset row with its trailing count (the last cell, right
// aligned) drawn muted.
func (s *screen) mutedCount(line, count string) string {
	if count == "" || !strings.HasSuffix(line, count) {
		return line
	}
	return strings.TrimSuffix(line, count) + s.th.MutedTxt.Render(count)
}

// preview is the shared preview of a preset row, grouped by job when several
// jobs are triggered.
func (s *screen) preview(r presetRow) []string {
	var out []string
	for _, j := range r.jobs {
		vals, _ := s.presetEntry(j, r.name)
		if len(s.jobs) > 1 {
			out = append(out, s.th.Title.Render(s.name(j)))
		}
		for _, l := range presetview.Lines(s.defs[j], vals, max(s.w-4, 20)) {
			out = append(out, s.th.MutedTxt.Render("  "+l))
		}
	}
	return out
}

// lastUsedRow is the row (1-based, 0 for none) of the preset used most
// recently by any of its jobs.
func lastUsedRow(rows []presetRow, used map[string]map[string]time.Time) int {
	best, at := 0, time.Time{}
	for i, r := range rows {
		for _, j := range r.jobs {
			for n, t := range used[j] {
				if strings.EqualFold(n, r.name) && t.After(at) {
					best, at = i+1, t
				}
			}
		}
	}
	return best
}

func (s *screen) startRename(row presetRow) tea.Cmd {
	in := textinput.New()
	in.Prompt, in.CharLimit, in.Width = "", nameLimit, 30
	in.PlaceholderStyle, in.CompletionStyle = s.th.Placeholder, s.th.Placeholder
	in.SetValue(row.name)
	in.CursorEnd()
	s.renIn, s.renaming, s.renRow = in, true, row.name
	return s.renIn.Focus()
}

// renameKey handles every key while the rename prompt is open.
func (s *screen) renameKey(k tea.KeyMsg, rows []presetRow) (core.Screen, tea.Cmd) {
	switch k.String() {
	case "esc":
		s.renaming = false
		return s, nil
	case "enter":
		s.renaming = false
		for _, r := range rows {
			if r.name == s.renRow {
				s.rename(r, strings.TrimSpace(s.renIn.Value()))
				break
			}
		}
		return s, nil
	}
	var c tea.Cmd
	s.renIn, c = s.renIn.Update(k)
	return s, c
}

func (s *screen) renameFail(msg string) { s.pmsg, s.pok = msg, false }

// rename renames the preset for the jobs on its row only.
func (s *screen) rename(row presetRow, name string) {
	var existing []presetview.Existing
	for _, j := range row.jobs {
		for n := range s.presets[j] {
			existing = append(existing, presetview.Existing{Name: n, Job: s.name(j)})
		}
	}
	if msg := presetview.RenameRefusal(row.name, name, existing); msg != "" {
		s.renameFail(msg)
		return
	}
	if name == row.name {
		return
	}
	if err := s.deps.Presets.Rename(row.name, name, row.jobs); err != nil {
		s.renameFail(err.Error())
		return
	}
	for _, j := range row.jobs {
		for n, v := range s.presets[j] {
			if strings.EqualFold(n, row.name) {
				delete(s.presets[j], n)
				s.presets[j][name] = v
			}
		}
	}
	for i, r := range s.presetRows() {
		if strings.EqualFold(r.name, name) {
			s.prow = i + 1
		}
	}
	target := fmt.Sprintf("%d jobs", len(row.jobs))
	if len(row.jobs) == 1 {
		target = s.name(row.jobs[0])
	}
	s.pmsg, s.pok = fmt.Sprintf("Renamed %s to %s for %s", row.name, name, target), true
}

// replacesNote tells which existing presets saving under the typed name
// would overwrite, or "".
func (s *screen) replacesNote() string {
	name := strings.TrimSpace(s.nameIn.Value())
	if name == "" {
		return ""
	}
	_, saved := s.saveValues()
	var hit []string
	for _, j := range saved {
		if _, ok := s.presetEntry(j, name); ok {
			hit = append(hit, j)
		}
	}
	switch len(hit) {
	case 0:
		return ""
	case 1:
		return fmt.Sprintf("  replaces %q for %s", name, s.name(hit[0]))
	}
	return fmt.Sprintf("  replaces %q for %d jobs", name, len(hit))
}

// summaryNotes are the lines between the summary's head and body, each
// ending in a newline.
func (s *screen) summaryNotes() string {
	var b strings.Builder
	for _, n := range s.presetNotes {
		b.WriteString(s.th.MutedTxt.Render("! "+n) + "\n")
	}
	if s.pwNote {
		msg := "Passwords are not saved in presets. Press e to enter them."
		if len(s.jobs) == 1 {
			msg = "Passwords are not saved in presets. Press n or Esc to go back and enter them."
		}
		b.WriteString(s.th.MutedTxt.Render("! "+msg) + "\n")
	}
	return b.String()
}

// canSave reports whether the summary can save a preset.
func (s *screen) canSave() bool {
	if s.deps.Presets == nil {
		return false
	}
	for _, j := range s.jobs {
		for _, d := range s.defs[j] {
			if d.Type != "password" {
				return true
			}
		}
	}
	return false
}

func (s *screen) startNaming() tea.Cmd {
	in := textinput.New()
	in.Prompt, in.CharLimit, in.Width = "", nameLimit, 30
	in.PlaceholderStyle, in.CompletionStyle = s.th.Placeholder, s.th.Placeholder
	in.SetValue(s.saveName)
	in.CursorEnd()
	s.nameIn, s.naming = in, true
	return s.nameIn.Focus()
}

// nameKey handles every key while the name prompt is open.
func (s *screen) nameKey(k tea.KeyMsg) (core.Screen, tea.Cmd) {
	switch k.String() {
	case "esc":
		s.naming = false
		return s, nil
	case "enter":
		return s, s.save(strings.TrimSpace(s.nameIn.Value()))
	}
	var c tea.Cmd
	s.nameIn, c = s.nameIn.Update(k)
	return s, c
}

func (s *screen) fail(msg string) {
	s.flash, s.flashErr = msg, true
}

// saveValues are the summary's values to store, passwords left out, and the
// jobs that have any.
func (s *screen) saveValues() (map[string]map[string]string, []string) {
	values := map[string]map[string]string{}
	var saved []string
	for _, j := range s.jobs {
		pw := map[string]bool{}
		for _, d := range s.defs[j] {
			if d.Type == "password" {
				pw[d.Name] = true
			}
		}
		v := map[string]string{}
		for n, x := range s.final[j] {
			if !pw[n] {
				v[n] = x
			}
		}
		if len(v) > 0 {
			values[j] = v
			saved = append(saved, j)
		}
	}
	return values, saved
}

// save stores the summary's values, passwords left out, under name.
func (s *screen) save(name string) tea.Cmd {
	if name == "" {
		s.fail("preset name is required")
		return nil
	}
	s.naming = false
	if s.presetErr != nil {
		s.fail("Presets are unavailable: " + s.presetErr.Error())
		return nil
	}
	values, saved := s.saveValues()
	if len(values) == 0 {
		s.fail("nothing to save")
		return nil
	}
	if err := s.deps.Presets.Save(name, values); err != nil {
		s.fail("save failed: " + err.Error())
		return nil
	}
	if s.presets == nil {
		s.presets = map[string]map[string]map[string]string{}
	}
	for _, j := range saved {
		if s.presets[j] == nil {
			s.presets[j] = map[string]map[string]string{}
		}
		for n := range s.presets[j] {
			if strings.EqualFold(n, name) {
				delete(s.presets[j], n)
			}
		}
		s.presets[j][name] = cloneVals(values[j])
	}
	s.saveName = name
	target := fmt.Sprintf("%d jobs", len(saved))
	if len(saved) == 1 {
		target = s.name(saved[0])
	}
	s.flash, s.flashErr = fmt.Sprintf("Saved preset %s for %s", name, target), false
	return nil
}

func cloneVals(m map[string]string) map[string]string {
	out := make(map[string]string, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}
