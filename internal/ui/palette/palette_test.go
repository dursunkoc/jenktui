package palette

import (
	"errors"
	"strings"
	"testing"

	"github.com/charmbracelet/bubbles/key"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/dursunkoc/jenktui/internal/jenkins"
	"github.com/dursunkoc/jenktui/internal/ui/core"
)

type stub struct{ title string }

func (*stub) Init() tea.Cmd                           { return nil }
func (s *stub) Update(tea.Msg) (core.Screen, tea.Cmd) { return s, nil }
func (*stub) View() string                            { return "" }
func (s *stub) Title() string                         { return s.title }
func (*stub) Keys() []key.Binding                     { return nil }

type fixture struct {
	s       core.Screen
	opened  []string
	jobsFor []string
	presets []string // "job|preset" opened
}

func newFixture(t *testing.T, load func() (Data, error)) *fixture {
	data, derr := load()
	f := &fixture{}
	f.s = New(Deps{
		Parent: "team",
		Collections: func() ([]string, error) {
			if derr != nil {
				return nil, derr
			}
			return data.Collections, nil
		},
		Jobs: func() ([]jenkins.Job, error) { return data.Jobs, nil },
		OpenCollection: func(name string) tea.Cmd {
			f.opened = append(f.opened, name)
			return func() tea.Msg { return Opened{Screen: func() core.Screen { return &stub{"monitor " + name} }} }
		},
		OpenJob: func(j string) core.Screen { f.jobsFor = append(f.jobsFor, j); return &stub{"catalog " + j} },
		Presets: func() (map[string][]string, error) { return data.Presets, nil },
		OpenPreset: func(job, preset string) core.Screen {
			f.presets = append(f.presets, job+"|"+preset)
			return &stub{"trigger " + job + " " + preset}
		},
	})
	f.s.Update(tea.WindowSizeMsg{Width: 80, Height: 20})
	return f
}

func (f *fixture) run(cmd tea.Cmd) (nav []tea.Msg) {
	if cmd == nil {
		return
	}
	switch m := cmd().(type) {
	case nil:
	case tea.BatchMsg:
		for _, c := range m {
			nav = append(nav, f.run(c)...)
		}
	case core.Replace, core.Pop, core.Push:
		nav = append(nav, m)
	default:
		var c tea.Cmd
		f.s, c = f.s.Update(m)
		nav = append(nav, f.run(c)...)
	}
	return
}

func (f *fixture) press(k tea.KeyMsg) []tea.Msg {
	var c tea.Cmd
	f.s, c = f.s.Update(k)
	return f.run(c)
}

func (f *fixture) typ(text string) {
	for _, r := range text {
		f.press(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
	}
}

func (f *fixture) view() string { return ansi.Strip(f.s.View()) }

// Data is the fixture's content: what both loaders return.
type Data struct {
	Collections []string
	Jobs        []jenkins.Job
	Warn        string
	Presets     map[string][]string
}

func sample() (Data, error) {
	return Data{Collections: []string{"Nightly", "Calm"}, Jobs: []jenkins.Job{{FullName: "team/api/build"}, {FullName: "team/web/test"}}}, nil
}

func TestListsCollectionsAndJobsAndIsAPalette(t *testing.T) {
	f := newFixture(t, sample)
	f.run(f.s.Init())
	if _, ok := f.s.(core.PaletteScreen); !ok {
		t.Fatal("not marked as a palette")
	}
	v := f.view()
	for _, sub := range []string{"◆ Nightly", "◆ Calm", "api › build", "web › test"} {
		if !strings.Contains(v, sub) {
			t.Errorf("missing %q:\n%s", sub, v)
		}
	}
}

func TestEnterOnACollectionReplacesWithItsMonitor(t *testing.T) {
	f := newFixture(t, sample)
	f.run(f.s.Init())
	f.typ("night")
	nav := f.press(tea.KeyMsg{Type: tea.KeyEnter})
	if len(f.opened) != 1 || f.opened[0] != "Nightly" || len(nav) != 1 {
		t.Fatalf("opened=%v nav=%v", f.opened, nav)
	}
	if r, ok := nav[0].(core.Replace); !ok || r.Screen.Title() != "monitor Nightly" {
		t.Fatalf("nav = %#v", nav[0])
	}
}

func TestEnterOnAJobOpensTheCatalogForIt(t *testing.T) {
	f := newFixture(t, sample)
	f.run(f.s.Init())
	f.typ("web/test")
	nav := f.press(tea.KeyMsg{Type: tea.KeyEnter})
	if len(f.jobsFor) != 1 || f.jobsFor[0] != "team/web/test" {
		t.Fatalf("jobs = %v", f.jobsFor)
	}
	if r, ok := nav[0].(core.Replace); !ok || r.Screen.Title() != "catalog team/web/test" {
		t.Fatalf("nav = %#v", nav)
	}
}

func TestEscClearsTheFilterFirstThenLeaves(t *testing.T) {
	f := newFixture(t, sample)
	f.run(f.s.Init())
	f.typ("zz")
	if nav := f.press(tea.KeyMsg{Type: tea.KeyEsc}); len(nav) != 0 {
		t.Fatalf("first esc left: %v", nav)
	}
	if nav := f.press(tea.KeyMsg{Type: tea.KeyEsc}); len(nav) != 1 {
		t.Fatalf("second esc did not pop: %v", nav)
	} else if _, ok := nav[0].(core.Pop); !ok {
		t.Fatalf("nav = %#v", nav[0])
	}
}

func TestAKeyAfterEnterCancelsTheLateOpen(t *testing.T) {
	f := newFixture(t, sample)
	f.run(f.s.Init())
	f.typ("calm")
	var c tea.Cmd
	f.s, c = f.s.Update(tea.KeyMsg{Type: tea.KeyEnter}) // reply not delivered yet
	reply := c()
	f.press(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'x'}})
	if _, c := f.s.Update(reply); c != nil {
		t.Fatal("a late reply replaced the palette after a key")
	}
}

func TestLoadErrorAndWarning(t *testing.T) {
	f := newFixture(t, func() (Data, error) { return Data{}, errors.New("bad toml") })
	f.run(f.s.Init())
	if !strings.Contains(f.view(), "bad toml") {
		t.Fatalf("view:\n%s", f.view())
	}
}

func TestCollectionsShowBeforeTheCatalogAndAJobsErrorIsAWarning(t *testing.T) {
	f := newFixture(t, sample)
	f.s.Update(collectionsMsg{names: []string{"A"}}) // the catalog has not answered
	if v := f.view(); !strings.Contains(v, "◆ A") || !strings.Contains(v, "loading jobs…") {
		t.Fatalf("view:\n%s", v)
	}
	f.s.Update(jobsMsg{err: errors.New("500")})
	if v := f.view(); !strings.Contains(v, "◆ A") || !strings.Contains(v, "jobs unavailable: 500") || strings.Contains(v, "loading jobs") {
		t.Fatalf("view:\n%s", v)
	}
}

func TestNoCheckboxesAndSpaceDoesNotSelect(t *testing.T) {
	f := newFixture(t, sample)
	f.run(f.s.Init())
	if strings.Contains(f.view(), "[ ]") {
		t.Fatalf("checkbox column shown:\n%s", f.view())
	}
	f.press(tea.KeyMsg{Type: tea.KeyDown}) // focus the list
	f.press(tea.KeyMsg{Type: tea.KeySpace, Runes: []rune{' '}})
	if strings.Contains(f.view(), "[x]") {
		t.Fatalf("space selected a row:\n%s", f.view())
	}
}

func withPresets() (Data, error) {
	d, _ := sample()
	d.Presets = map[string][]string{
		"team/web/test":  {"smoke", "full"},
		"team/api/build": {"PROD"},
		"team/gone/job":  {"orphan"},
	}
	return d, nil
}

func TestPresetRowsComeAfterCollectionsBeforeJobsAndHideMissingJobs(t *testing.T) {
	f := newFixture(t, withPresets)
	f.run(f.s.Init())
	v := f.view()
	order := []string{"◆ Calm", "api › build ▸ PROD", "web › test ▸ full", "web › test ▸ smoke"}
	last := -1
	for _, sub := range order {
		i := strings.Index(v, sub)
		if i <= last {
			t.Fatalf("%q out of order or missing:\n%s", sub, v)
		}
		last = i
	}
	if j := strings.Index(v, "api › build\n"); j >= 0 && j < last {
		t.Fatalf("a job row before the presets:\n%s", v)
	}
	if strings.Contains(v, "orphan") {
		t.Fatalf("preset of a job outside the catalog shown:\n%s", v)
	}
	if strings.Contains(v, "[ ]") {
		t.Fatalf("selection column:\n%s", v)
	}
}

func TestFilterMatchesJobAndPreset(t *testing.T) {
	f := newFixture(t, withPresets)
	f.run(f.s.Init())
	f.typ("smoke")
	if v := f.view(); !strings.Contains(v, "web › test ▸ smoke") || strings.Contains(v, "▸ full") || strings.Contains(v, "◆") {
		t.Fatalf("view:\n%s", v)
	}
}

func TestEnterOnAPresetReplacesWithItsTrigger(t *testing.T) {
	f := newFixture(t, withPresets)
	f.run(f.s.Init())
	f.typ("prod")
	nav := f.press(tea.KeyMsg{Type: tea.KeyEnter})
	if len(f.presets) != 1 || f.presets[0] != "team/api/build|PROD" || len(f.jobsFor) != 0 {
		t.Fatalf("presets=%v jobs=%v", f.presets, f.jobsFor)
	}
	if r, ok := nav[0].(core.Replace); !ok || r.Screen.Title() != "trigger team/api/build PROD" {
		t.Fatalf("nav = %#v", nav)
	}
}

func TestPresetsErrorIsAWarning(t *testing.T) {
	d, _ := sample()
	s := New(Deps{
		Collections: func() ([]string, error) { return nil, nil },
		Jobs:        func() ([]jenkins.Job, error) { return d.Jobs, nil },
		Presets:     func() (map[string][]string, error) { return nil, errors.New("bad presets") },
	})
	f := &fixture{s: s}
	f.s.Update(tea.WindowSizeMsg{Width: 80, Height: 20})
	f.run(s.Init())
	if v := f.view(); !strings.Contains(v, "presets unavailable: bad presets") || !strings.Contains(v, "web › test") {
		t.Fatalf("view:\n%s", v)
	}
}

// A preset row is "<job> ▸ <preset>" with the job's branch in the Branch
// column, in line with the branch of the job rows; a branch's own "/" stays.
func TestPresetRowsShowTheBranchInTheBranchColumn(t *testing.T) {
	f := newFixture(t, func() (Data, error) {
		return Data{
			Jobs: []jenkins.Job{
				{FullName: "team/app/feature%2Fx", Multibranch: "team/app", Branch: "feature/x"},
				{FullName: "team/日本語"},
				{FullName: "team/web/test"},
			},
			Presets: map[string][]string{"team/app/feature%2Fx": {"smoke"}, "team/web/test": {"full"}},
		}, nil
	})
	f.run(f.s.Init())
	lines := strings.Split(f.view(), "\n")
	var head string
	var rows []string
	for _, ln := range lines {
		if strings.Contains(ln, "Branch") {
			head = ln
		}
		if strings.Contains(ln, "feature/x") || strings.Contains(ln, "日本語") || strings.Contains(ln, "web › test") {
			rows = append(rows, ln)
		}
	}
	if head == "" || len(rows) != 5 {
		t.Fatalf("head %q, rows %q in:\n%s", head, rows, f.view())
	}
	if !strings.Contains(f.view(), "app ▸ smoke") || strings.Contains(f.view(), "app / feature") || strings.Contains(f.view(), "feature›x") || strings.Contains(f.view(), "feature › x") {
		t.Fatalf("name or branch wrong:\n%s", f.view())
	}
	col := func(s, sub string) int { return ansi.StringWidth(s[:strings.Index(s, sub)]) }
	want := col(head, "Branch")
	for _, r := range rows {
		if strings.Contains(r, "feature/x") && col(r, "feature/x") != want {
			t.Fatalf("branch not under Branch title:\n%s\n%s", head, r)
		}
	}
}
