package presets

import (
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
	saved     []string // "job/name"
	savedVals map[string]map[string]string
	saveErr   error
}

func (f *fakeStore) Save(name string, values map[string]map[string]string) error {
	if f.saveErr != nil {
		return f.saveErr
	}
	for j, v := range values {
		for n := range f.data[j] {
			if strings.EqualFold(n, name) {
				delete(f.data[j], n)
			}
		}
		if f.data[j] == nil {
			f.data[j] = map[string]map[string]string{}
		}
		f.data[j][name] = v
		f.saved = append(f.saved, j+"/"+name)
		if f.savedVals == nil {
			f.savedVals = map[string]map[string]string{}
		}
		f.savedVals[j] = v
	}
	return nil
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
	opened []string // Open: "job|preset"; OpenAll: "a,b|preset"
	exp    map[string]bool
	params map[string][]jenkins.ParamDef
	asked  []string
	jobs   []Job
	jobErr error
	nav    []tea.Msg
}

func newFixture(t *testing.T, data map[string]map[string]map[string]string, jobs ...string) *fixture {
	f := &fixture{t: t, store: &fakeStore{data: data}, params: map[string][]jenkins.ParamDef{}, exp: map[string]bool{}}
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
		OpenAll: func(jobs []string, preset string) core.Screen {
			f.opened = append(f.opened, strings.Join(jobs, ",")+"|"+preset)
			return nil
		},
		Expanded: f.exp,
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
		if strings.Contains(fmt.Sprintf("%T", m), "cursor.") { // blink timers never end
			return
		}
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
		case "right":
			m = tea.KeyMsg{Type: tea.KeyRight}
		case "left":
			m = tea.KeyMsg{Type: tea.KeyLeft}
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

// sample: with the catalog b/build, a/deploy the closed tree is dev, nightly,
// old, prod; prod holds b/build then a/deploy (a/deploy first in the tests'
// catalog order a/deploy, b/build).
func sample() map[string]map[string]map[string]string {
	return map[string]map[string]map[string]string{
		"a/deploy": {"prod": vals("ENV", "prod"), "dev": vals("ENV", "dev")},
		"b/build":  {"nightly": vals("TARGET", "all"), "prod": vals("TARGET", "x")},
		"gone/job": {"old": vals("X", "1")},
	}
}
