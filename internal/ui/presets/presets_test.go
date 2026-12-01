package presets

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/dursunkoc/jenktui/internal/jenkins"
	"github.com/dursunkoc/jenktui/internal/ui/core"
)

type fakeStore struct {
	data      map[string]map[string]map[string]string
	listErr   error
	deleted   []string
	renamed   []string
	renameErr error
}

func (f *fakeStore) ListAll() (map[string]map[string]map[string]string, error) {
	if f.listErr != nil {
		return nil, f.listErr
	}
	out := map[string]map[string]map[string]string{}
	for j, ps := range f.data {
		out[j] = map[string]map[string]string{}
		for n, v := range ps {
			out[j][n] = v
		}
	}
	return out, nil
}

func (f *fakeStore) Delete(name string, jobs []string) error {
	for _, j := range jobs {
		for n := range f.data[j] {
			if strings.EqualFold(n, name) {
				delete(f.data[j], n)
				f.deleted = append(f.deleted, j+"/"+n)
			}
		}
		if len(f.data[j]) == 0 {
			delete(f.data, j)
		}
	}
	return nil
}

func (f *fakeStore) Rename(old, new string, jobs []string) error {
	if f.renameErr != nil {
		return f.renameErr
	}
	for _, j := range jobs {
		for n, v := range f.data[j] {
			if strings.EqualFold(n, old) {
				delete(f.data[j], n)
				f.data[j][new] = v
				f.renamed = append(f.renamed, j+": "+n+"->"+new)
			}
		}
	}
	return nil
}

type fixture struct {
	t      *testing.T
	s      *screen
	store  *fakeStore
	opened []string
	params map[string][]jenkins.ParamDef
	asked  []string
	jobs   []Job
	jobErr error
	nav    []tea.Msg
}

func newFixture(t *testing.T, data map[string]map[string]map[string]string, jobs ...string) *fixture {
	f := &fixture{t: t, store: &fakeStore{data: data}, params: map[string][]jenkins.ParamDef{}}
	for _, j := range jobs {
		f.jobs = append(f.jobs, Job{Key: j, Name: j})
	}
	f.s = New(Deps{
		Store: f.store,
		Jobs:  func() ([]Job, error) { return f.jobs, f.jobErr },
		Params: func(job string) ([]jenkins.ParamDef, error) {
			f.asked = append(f.asked, job)
			return f.params[job], nil
		},
		Open: func(job, preset string) core.Screen {
			f.opened = append(f.opened, job+"|"+preset)
			return nil
		},
	}).(*screen)
	f.s.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	return f
}

func (f *fixture) run(cmd tea.Cmd) {
	if cmd == nil {
		return
	}
	switch m := cmd().(type) {
	case nil:
	case tea.BatchMsg:
		for _, c := range m {
			f.run(c)
		}
	case core.Push, core.Pop, core.Quit:
		f.nav = append(f.nav, m)
	default:
		_, c := f.s.Update(m)
		f.run(c)
	}
}

func (f *fixture) init() *fixture { f.run(f.s.Init()); return f }

func (f *fixture) keys(names ...string) {
	for _, n := range names {
		var m tea.KeyMsg
		switch n {
		case "up":
			m = tea.KeyMsg{Type: tea.KeyUp}
		case "down":
			m = tea.KeyMsg{Type: tea.KeyDown}
		case "enter":
			m = tea.KeyMsg{Type: tea.KeyEnter}
		case "esc":
			m = tea.KeyMsg{Type: tea.KeyEsc}
		case "space":
			m = tea.KeyMsg{Type: tea.KeySpace, Runes: []rune{' '}}
		case "backspace":
			m = tea.KeyMsg{Type: tea.KeyBackspace}
		default:
			m = tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(n)}
		}
		_, c := f.s.Update(m)
		f.run(c)
	}
}

func (f *fixture) view() string { return ansi.Strip(f.s.View()) }

func (f *fixture) expect(subs ...string) {
	f.t.Helper()
	v := f.view()
	for _, s := range subs {
		if !strings.Contains(v, s) {
			f.t.Fatalf("view lacks %q:\n%s", s, v)
		}
	}
}

func (f *fixture) expectNot(subs ...string) {
	f.t.Helper()
	v := f.view()
	for _, s := range subs {
		if strings.Contains(v, s) {
			f.t.Fatalf("view has %q:\n%s", s, v)
		}
	}
}

func vals(kv ...string) map[string]string {
	m := map[string]string{}
	for i := 0; i < len(kv); i += 2 {
		m[kv[i]] = kv[i+1]
	}
	return m
}

func sample() map[string]map[string]map[string]string {
	return map[string]map[string]map[string]string{
		"a/deploy": {"prod": vals("ENV", "prod"), "dev": vals("ENV", "dev")},
		"b/build":  {"nightly": vals("TARGET", "all")},
		"gone/job": {"old": vals("X", "1")},
	}
}

func TestGroupsByJobInCatalogOrderPresetsByName(t *testing.T) {
	f := newFixture(t, sample(), "b/build", "a/deploy").init()
	v := f.view()
	ib, ia, ig := strings.Index(v, "b/build"), strings.Index(v, "a/deploy"), strings.Index(v, "gone/job")
	if !(ib >= 0 && ib < ia && ia < ig) {
		t.Fatalf("job order wrong (b %d, a %d, gone %d):\n%s", ib, ia, ig, v)
	}
	if strings.Index(v, "dev") > strings.Index(v, "prod") {
		t.Fatalf("presets not by name:\n%s", v)
	}
	f.expect("MISSING")
}

func TestBusyUntilFirstLoadThenLoaded(t *testing.T) {
	f := newFixture(t, sample(), "a/deploy")
	cmd := f.s.Init()
	if !f.s.Busy() {
		t.Fatal("not busy during the first load")
	}
	f.run(cmd)
	if f.s.Busy() {
		t.Fatal("still busy after load")
	}
}

func TestEmptyAndErrorStates(t *testing.T) {
	f := newFixture(t, nil, "a/deploy").init()
	f.expect("No presets")
	f = newFixture(t, sample(), "a/deploy")
	f.store.listErr = errors.New("boom")
	f.init()
	f.expect("Could not read the presets", "boom")
	f = newFixture(t, sample(), "a/deploy")
	f.jobErr = errors.New("no catalog")
	f.init()
	f.expect("Could not read the catalog", "no catalog")
}

func TestFilterMatchesJobAndPresetName(t *testing.T) {
	f := newFixture(t, sample(), "b/build", "a/deploy").init()
	f.keys("/", "n", "i", "g")
	f.expect("nightly")
	f.expectNot("prod", "a/deploy")
	f.keys("esc")
	f.expect("prod", "nightly")
	f.keys("/", "d", "e", "p", "l")
	f.expect("prod", "dev")
	f.expectNot("nightly")
}

func TestPreviewLoadsParamsOncePerJobAndFlagsValues(t *testing.T) {
	f := newFixture(t, sample(), "a/deploy", "b/build")
	f.params["a/deploy"] = []jenkins.ParamDef{{Name: "ENV", Type: "string", Default: "dev"}}
	f.init()
	// The cursor starts on the first preset: a/deploy dev, equal to the default.
	f.expect("(same as defaults)")
	f.keys("down")
	f.expect("ENV = prod")
	f.keys("up", "down")
	n := 0
	for _, j := range f.asked {
		if j == "a/deploy" {
			n++
		}
	}
	if n != 1 {
		t.Fatalf("params of a/deploy read %d times, want 1 (%v)", n, f.asked)
	}
	f.keys("down", "down", "down")
	for _, j := range f.asked {
		if j == "gone/job" {
			t.Fatal("params read for a missing job")
		}
	}
}

func TestEnterOpensThePresetOfThatJobButNotForMissing(t *testing.T) {
	f := newFixture(t, sample(), "a/deploy").init()
	f.keys("down", "enter")
	if len(f.opened) != 1 || f.opened[0] != "a/deploy|prod" {
		t.Fatalf("opened %v", f.opened)
	}
	f.keys("down", "enter", "r")
	if len(f.opened) != 1 {
		t.Fatalf("Enter on a missing job's preset opened %v", f.opened)
	}
	f.expectNot("Rename preset")
}

func TestRenameOneJobOnly(t *testing.T) {
	d := sample()
	d["b/build"]["prod"] = vals("TARGET", "x")
	f := newFixture(t, d, "a/deploy", "b/build").init()
	f.keys("down", "r")
	f.expect("Rename preset: prod")
	f.keys("backspace", "backspace", "backspace", "backspace", "l", "i", "v", "e", "enter")
	f.expect("Renamed prod to live for a/deploy")
	if len(f.store.renamed) != 1 || f.store.renamed[0] != "a/deploy: prod->live" {
		t.Fatalf("renamed %v", f.store.renamed)
	}
	f.expect("live")
}

func TestRenameRefusedAndEmpty(t *testing.T) {
	f := newFixture(t, sample(), "a/deploy").init()
	f.keys("down", "r", "backspace", "backspace", "backspace", "backspace", "d", "e", "v", "enter")
	f.expect(`"dev" already exists for a/deploy`)
	f.keys("r", "backspace", "backspace", "backspace", "backspace", "enter")
	f.expect("preset name is required")
	f.keys("r", "esc")
	f.expectNot("Rename preset")
	if len(f.store.renamed) != 0 {
		t.Fatalf("renamed %v", f.store.renamed)
	}
}

func TestRenameCaseOnlyAllowed(t *testing.T) {
	f := newFixture(t, sample(), "a/deploy").init()
	f.keys("down", "r", "backspace", "backspace", "backspace", "backspace", "P", "r", "o", "d", "enter")
	f.expect("Renamed prod to Prod for a/deploy")
}

func TestDeleteOneAsksThenDeletes(t *testing.T) {
	f := newFixture(t, sample(), "a/deploy", "b/build").init()
	f.keys("d")
	f.expect("Delete preset dev for a/deploy? y/n")
	f.keys("n")
	f.expectNot("Delete preset")
	if len(f.store.deleted) != 0 {
		t.Fatal("deleted on n")
	}
	f.keys("d", "y")
	if len(f.store.deleted) != 1 || f.store.deleted[0] != "a/deploy/dev" {
		t.Fatalf("deleted %v", f.store.deleted)
	}
	f.expectNot("[ ] dev")
}

func TestBulkDeleteGivesTheCountAndWorksOnMissing(t *testing.T) {
	f := newFixture(t, sample(), "a/deploy", "b/build").init()
	f.keys("space", "down", "space", "down", "down", "space") // dev, prod, the missing job's preset (past nightly)
	f.keys("d")
	f.expect("Delete 3 presets? y/n")
	f.keys("y")
	if len(f.store.deleted) != 3 {
		t.Fatalf("deleted %v", f.store.deleted)
	}
	f.expect("nightly")
	f.expectNot("prod", "MISSING")
}

func TestDeleteOnMissingPresetWorks(t *testing.T) {
	f := newFixture(t, sample(), "a/deploy", "b/build").init()
	f.keys("down", "down", "down") // dev, prod, nightly, then the missing job's preset
	f.keys("d", "y")
	if len(f.store.deleted) != 1 || f.store.deleted[0] != "gone/job/old" {
		t.Fatalf("deleted %v", f.store.deleted)
	}
}

func TestResumeRereadsTheStore(t *testing.T) {
	f := newFixture(t, sample(), "a/deploy").init()
	f.store.data["a/deploy"]["staging"] = vals("ENV", "s")
	f.run(f.s.Resume())
	f.expect("staging")
}

func TestKeysAndHelp(t *testing.T) {
	f := newFixture(t, sample(), "a/deploy").init()
	if len(f.s.Keys()) == 0 || len(f.s.FullHelp()) == 0 {
		t.Fatal("no keys")
	}
	f.keys("/")
	if f.s.FullHelp() != nil {
		t.Fatal("help while a text field has focus")
	}
	f.keys("esc", "r")
	if f.s.FullHelp() != nil {
		t.Fatal("help while renaming")
	}
}

func TestEscLeavesAndQuits(t *testing.T) {
	f := newFixture(t, sample(), "a/deploy").init()
	f.keys("esc")
	if _, ok := f.nav[len(f.nav)-1].(core.Pop); !ok {
		t.Fatalf("nav %v", f.nav)
	}
	f.keys("q")
	if _, ok := f.nav[len(f.nav)-1].(core.Quit); !ok {
		t.Fatalf("nav %v", f.nav)
	}
}

func TestManyPresetsScrollKeepsCursorVisible(t *testing.T) {
	d := map[string]map[string]map[string]string{"a/deploy": {}}
	for i := 0; i < 60; i++ {
		d["a/deploy"][fmt.Sprintf("p%02d", i)] = vals("K", "v")
	}
	f := newFixture(t, d, "a/deploy").init()
	for i := 0; i < 50; i++ {
		f.keys("down")
	}
	f.expect("p50")
	if n := strings.Count(f.view(), "\n") + 1; n > 30 {
		t.Fatalf("view has %d lines, terminal 30", n)
	}
}
