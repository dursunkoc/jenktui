package presets

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/dursunkoc/jenktui/internal/jenkins"
	"github.com/dursunkoc/jenktui/internal/ui/core"
)

// rows is the list lines of the view: the first block of lines after the
// first blank one, trimmed, without the cursor mark.
func (f *fixture) rows() []string {
	var out []string
	started := false
	for _, l := range strings.Split(f.view(), "\n") {
		t := strings.TrimSpace(l)
		if t == "" {
			if started {
				break
			}
			started = true
			continue
		}
		if started {
			out = append(out, strings.TrimSpace(strings.TrimPrefix(t, "›")))
		}
	}
	return out
}

func (f *fixture) wantRows(want ...string) {
	f.t.Helper()
	got := f.rows()
	if len(got) != len(want) {
		f.t.Fatalf("rows %q, want prefixes %q\n%s", got, want, f.view())
	}
	for i := range want {
		if !strings.HasPrefix(got[i], want[i]) {
			f.t.Fatalf("row %d is %q, want prefix %q\n%s", i, got[i], want[i], f.view())
		}
	}
}

// cursorLine is the list line the cursor is on.
func (f *fixture) cursorLine() string {
	for _, l := range strings.Split(f.view(), "\n") {
		if strings.HasPrefix(strings.TrimSpace(l), "›") {
			return l
		}
	}
	return ""
}

func TestTreeStartsClosedByNameWithJobCounts(t *testing.T) {
	f := newFixture(t, sample(), "b/build", "a/deploy").init()
	f.wantRows("▸ [ ] dev", "▸ [ ] nightly", "▸ [ ] old", "▸ [ ] prod")
	f.expect("1 job", "2 jobs")
	f.expectNot("a/deploy", "MISSING")
}

func TestPresetNamesMergeIgnoringCaseFirstSpellingWins(t *testing.T) {
	d := map[string]map[string]map[string]string{
		"b/build":  {"Prod": vals("T", "1")},
		"a/deploy": {"prod": vals("E", "1")},
	}
	f := newFixture(t, d, "b/build", "a/deploy").init()
	f.wantRows("▸ [ ] Prod")
	f.expect("2 jobs")
}

func TestRightOpensLeftClosesEnterToggles(t *testing.T) {
	f := newFixture(t, sample(), "b/build", "a/deploy").init()
	f.keys("down", "down", "down", "right") // prod
	f.wantRows("▸ [ ] dev", "▸ [ ] nightly", "▸ [ ] old", "▾ [ ] prod", "[ ] b/build", "[ ] a/deploy")
	f.keys("left")
	f.wantRows("▸ [ ] dev", "▸ [ ] nightly", "▸ [ ] old", "▸ [ ] prod")
	f.keys("enter")
	f.expect("b/build", "a/deploy")
	f.keys("enter")
	f.expectNot("a/deploy")
	if len(f.opened) != 0 {
		t.Fatalf("enter triggered: %v", f.opened)
	}
}

func TestLeftOnAJobGoesToItsPreset(t *testing.T) {
	f := newFixture(t, sample(), "b/build", "a/deploy").init()
	f.keys("down", "down", "down", "right", "down", "down", "left")
	if l := f.cursorLine(); !strings.Contains(l, "prod") || strings.Contains(l, "a/deploy") {
		t.Fatalf("cursor line %q", l)
	}
	f.expect("▾ [ ] prod") // going to the preset does not close it
	f.keys("left")
	f.wantRows("▸ [ ] dev", "▸ [ ] nightly", "▸ [ ] old", "▸ [ ] prod")
}

func TestMissingJobsComeAfterCatalogJobsMarked(t *testing.T) {
	d := sample()
	d["gone/job"]["prod"] = vals("X", "2")
	f := newFixture(t, d, "b/build", "a/deploy").init()
	f.keys("down", "down", "down", "right")
	v := f.view()
	ib, ia, ig := strings.Index(v, "b/build"), strings.Index(v, "a/deploy"), strings.Index(v, "gone/job")
	if !(ib >= 0 && ib < ia && ia < ig) {
		t.Fatalf("job order (b %d a %d gone %d):\n%s", ib, ia, ig, v)
	}
	f.expect("MISSING")
}

func TestOpenSetLivesInTheSharedMapAcrossScreens(t *testing.T) {
	f := newFixture(t, sample(), "b/build", "a/deploy").init()
	f.keys("down", "down", "down", "right")
	g := New(Deps{Store: f.store, Jobs: func() ([]Job, error) { return f.jobs, nil }, Expanded: f.exp}).(*screen)
	g.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	g.Update(g.Init()())
	if !strings.Contains(ansi.Strip(g.View()), "a/deploy") {
		t.Fatalf("open set not shared:\n%s", ansi.Strip(g.View()))
	}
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
	f.expect("catalog unavailable: no catalog", "prod")
}

func TestFilterKeepsMatchesWithTheirPresetsShownOpen(t *testing.T) {
	f := newFixture(t, sample(), "b/build", "a/deploy").init()
	f.keys("/", "b", "/", "b")
	f.wantRows("▾ [ ] nightly", "[ ] b/build", "▾ [ ] prod", "[ ] b/build")
	f.expectNot("a/deploy", "dev")
	f.keys("esc")
	f.wantRows("▸ [ ] dev", "▸ [ ] nightly", "▸ [ ] old", "▸ [ ] prod")
	f.keys("/", "o", "l", "d")
	f.wantRows("▾ [ ] old", "[ ] gone/job")
	f.keys("esc", "/", "d", "e", "v")
	f.wantRows("▾ [ ] dev", "[ ] a/deploy")
}

func TestFilterMatchesPresetNameToo(t *testing.T) {
	f := newFixture(t, sample(), "b/build", "a/deploy").init()
	f.keys("/", "n", "i", "g")
	f.wantRows("▾ [ ] nightly", "[ ] b/build")
}

func TestPreviewOfAPresetRowReadsNoParametersAndAJobRowReadsThemOnce(t *testing.T) {
	f := newFixture(t, sample(), "a/deploy", "b/build")
	f.params["a/deploy"] = []jenkins.ParamDef{{Name: "ENV", Type: "string", Default: "dev"}}
	f.init()
	f.expect("1 job")
	if len(f.asked) != 0 {
		t.Fatalf("parameters read for a preset row: %v", f.asked)
	}
	f.keys("right", "down")
	f.expect("a/deploy ▸ dev", "(same as defaults)")
	f.keys("up", "down")
	if n := len(f.asked); n != 1 {
		t.Fatalf("params read %d times, want 1 (%v)", n, f.asked)
	}
	f.keys("left", "left", "down", "down", "right", "down") // old > gone/job
	f.expect("(job no longer exists)")
	for _, j := range f.asked {
		if j == "gone/job" {
			t.Fatal("params read for a missing job")
		}
	}
}

func TestPreviewShowsValuesAndFlags(t *testing.T) {
	f := newFixture(t, sample(), "a/deploy", "b/build")
	f.params["a/deploy"] = []jenkins.ParamDef{{Name: "ENV", Type: "string", Default: "dev"}}
	f.init()
	f.keys("down", "down", "down", "right", "down") // prod > a/deploy
	f.expect("a/deploy ▸ prod", "ENV = prod")
}

func TestTriggerOnAJobRowOpensThatJobsPreset(t *testing.T) {
	f := newFixture(t, sample(), "a/deploy", "b/build").init()
	f.keys("right", "down", "t")
	if len(f.opened) != 1 || f.opened[0] != "a/deploy|dev" {
		t.Fatalf("opened %v", f.opened)
	}
}

func TestTriggerOnAPresetRowOpensItsExistingJobsTogether(t *testing.T) {
	d := sample()
	d["gone/job"]["prod"] = vals("X", "2")
	f := newFixture(t, d, "a/deploy", "b/build").init()
	f.keys("down", "down", "down", "t")
	if len(f.opened) != 1 || f.opened[0] != "a/deploy,b/build|prod" {
		t.Fatalf("opened %v", f.opened)
	}
}

func TestTriggerDoesNothingOnMissingJobsOrAPresetWithNoExistingJob(t *testing.T) {
	f := newFixture(t, sample(), "a/deploy", "b/build").init()
	f.keys("down", "down", "right", "down", "t") // old's only job is missing
	f.keys("left", "t")
	if len(f.opened) != 0 {
		t.Fatalf("opened %v", f.opened)
	}
}

func TestEnterNeverTriggers(t *testing.T) {
	f := newFixture(t, sample(), "a/deploy").init()
	f.keys("enter", "down", "enter")
	if len(f.opened) != 0 {
		t.Fatalf("opened %v", f.opened)
	}
}

// ---- e: edit one job's values ----

func editFixture(t *testing.T) *fixture {
	f := newFixture(t, sample(), "a/deploy", "b/build")
	f.params["a/deploy"] = []jenkins.ParamDef{
		{Name: "ENV", Type: "string", Default: "dev"},
		{Name: "REGION", Type: "choice", Default: "us", Choices: []string{"us", "eu"}},
		{Name: "TOKEN", Type: "password"},
	}
	f.store.data["a/deploy"]["prod"] = vals("ENV", "prod", "TOKEN", "leak")
	return f.init()
}

func (f *fixture) toProdOnADeploy() { f.keys("down", "down", "down", "right", "down") }

func TestEditOpensTheFormWithTheValuesAndNoPassword(t *testing.T) {
	f := editFixture(t)
	f.toProdOnADeploy()
	f.keys("e")
	f.expect("ENV", "REGION", "prod")
	f.expectNot("TOKEN", "leak")
	if f.s.FullHelp() != nil {
		t.Fatal("help while a form field has focus")
	}
}

func TestEditSaveKeepsThePresetNameAndLeavesPasswordsOut(t *testing.T) {
	f := editFixture(t)
	f.toProdOnADeploy()
	f.keys("e", "2", "enter", "enter") // ENV text, then the last field (REGION)
	if len(f.store.saved) != 1 || f.store.saved[0] != "a/deploy/prod" {
		t.Fatalf("saved %v", f.store.saved)
	}
	got := f.store.savedVals["a/deploy"]
	if got["ENV"] != "prod2" || got["REGION"] != "us" || len(got) != 2 {
		t.Fatalf("saved values %v", got)
	}
	f.expect("Saved preset prod for a/deploy")
	f.expectNot("REGION")
}

func TestEditEscCancelsWithoutSaving(t *testing.T) {
	f := editFixture(t)
	f.toProdOnADeploy()
	f.keys("e", "x", "esc")
	if len(f.store.saved) != 0 {
		t.Fatalf("saved %v", f.store.saved)
	}
	f.expect("▾ [ ] prod")
	f.expectNot("REGION")
}

func TestEditDoesNothingOnAPresetRowOrAMissingJob(t *testing.T) {
	f := editFixture(t)
	f.keys("e")
	if f.s.editing {
		t.Fatal("edit on a preset row")
	}
	f.keys("down", "down", "right", "down", "e") // old > gone/job
	if f.s.editing {
		t.Fatal("edit on a missing job")
	}
}

func TestEditShowsAFailedParameterReadInTheFooter(t *testing.T) {
	f := newFixture(t, sample(), "a/deploy")
	f.s.deps.Params = func(string) ([]jenkins.ParamDef, error) { return nil, errors.New("nope") }
	f.init()
	f.keys("right", "down", "e")
	if f.s.editing {
		t.Fatal("editing after a failed read")
	}
	f.expect("cannot read the job's parameters: nope")
}

func TestEditSaveErrorIsShown(t *testing.T) {
	f := editFixture(t)
	f.store.saveErr = errors.New("disk full")
	f.toProdOnADeploy()
	f.keys("e", "enter", "enter")
	f.expect("disk full")
}

// ---- d: remove a job from a preset, or the preset ----

func TestRemoveOneJobFromAPreset(t *testing.T) {
	f := newFixture(t, sample(), "a/deploy", "b/build").init()
	f.keys("down", "down", "down", "right", "down", "d") // prod > a/deploy
	f.expect("Remove a/deploy from preset prod? y/n")
	f.keys("n")
	if len(f.store.deleted) != 0 {
		t.Fatal("deleted on n")
	}
	f.keys("d", "y")
	if len(f.store.deleted) != 1 || f.store.deleted[0] != "a/deploy/prod" {
		t.Fatalf("deleted %v", f.store.deleted)
	}
	f.expect("b/build", "Removed a/deploy from preset prod")
	f.expectNot("[ ] a/deploy")
}

func TestRemovingTheLastJobRemovesThePreset(t *testing.T) {
	f := newFixture(t, sample(), "a/deploy", "b/build").init()
	f.keys("right", "down", "d", "y") // dev > a/deploy
	f.wantRows("▸ [ ] nightly", "▸ [ ] old", "▸ [ ] prod")
}

func TestDeletePresetRowAsksWithTheJobCount(t *testing.T) {
	f := newFixture(t, sample(), "a/deploy", "b/build").init()
	f.keys("down", "down", "down", "d")
	f.expect("Delete preset prod for 2 jobs? y/n")
	f.keys("y")
	if len(f.store.deleted) != 2 {
		t.Fatalf("deleted %v", f.store.deleted)
	}
	f.wantRows("▸ [ ] dev", "▸ [ ] nightly", "▸ [ ] old")
	f.keys("up", "up", "up", "d")
	f.expect("Delete preset dev for 1 job? y/n")
}

func TestRemoveOnAMissingJobWorks(t *testing.T) {
	f := newFixture(t, sample(), "a/deploy", "b/build").init()
	f.keys("down", "down", "right", "down", "d", "y")
	if len(f.store.deleted) != 1 || f.store.deleted[0] != "gone/job/old" {
		t.Fatalf("deleted %v", f.store.deleted)
	}
}

// ---- Space and bulk d ----

func TestSpaceOnAPresetSelectsItsJobsAndBulkDeleteGivesTheCount(t *testing.T) {
	f := newFixture(t, sample(), "a/deploy", "b/build").init()
	f.keys("down", "down", "down", "space")
	f.expect("[x] prod")
	if sub := f.s.Subtitle(); !strings.Contains(sub, "2 selected") {
		t.Fatalf("subtitle %q", sub)
	}
	f.keys("d")
	f.expect("Remove 2 jobs from their presets? y/n")
	f.keys("y")
	if len(f.store.deleted) != 2 {
		t.Fatalf("deleted %v", f.store.deleted)
	}
}

func TestSpaceOnAJobRowSelectsOnlyItAndCClears(t *testing.T) {
	f := newFixture(t, sample(), "a/deploy", "b/build").init()
	f.keys("down", "down", "down", "right", "down", "space")
	if sub := f.s.Subtitle(); !strings.Contains(sub, "1 selected") {
		t.Fatalf("subtitle %q", sub)
	}
	f.keys("c")
	if sub := f.s.Subtitle(); strings.Contains(sub, "selected") {
		t.Fatalf("subtitle %q", sub)
	}
}

func TestBulkDeleteActsOnlyOnSelectedRowsThatAreVisible(t *testing.T) {
	f := newFixture(t, sample(), "a/deploy", "b/build").init()
	f.keys("space", "down", "down", "down", "space") // dev@a, then prod (a and b)
	f.keys("/", "a", "/", "d", "enter")
	if sub := f.s.Subtitle(); !strings.Contains(sub, "2 selected") || !strings.Contains(sub, "1 hidden") {
		t.Fatalf("subtitle %q", sub)
	}
	f.keys("d")
	f.expect("Remove 2 jobs from their presets? y/n")
	f.keys("y")
	if len(f.store.deleted) != 2 {
		t.Fatalf("deleted %v", f.store.deleted)
	}
	for _, d := range f.store.deleted {
		if !strings.HasPrefix(d, "a/deploy/") {
			t.Fatalf("deleted a hidden row: %v", f.store.deleted)
		}
	}
}

// ---- r ----

func TestRenameAPresetRowRenamesItForEveryJobUnderIt(t *testing.T) {
	f := newFixture(t, sample(), "a/deploy", "b/build").init()
	f.keys("down", "down", "down", "r")
	f.expect("Rename preset: prod")
	f.keys("backspace", "backspace", "backspace", "backspace", "l", "i", "v", "e", "enter")
	f.expect("Renamed prod to live for 2 jobs")
	if len(f.store.renamed) != 2 {
		t.Fatalf("renamed %v", f.store.renamed)
	}
	f.wantRows("▸ [ ] dev", "▸ [ ] live", "▸ [ ] nightly", "▸ [ ] old")
}

func TestRenameAPresetRowRefusedWhenAJobHasTheName(t *testing.T) {
	d := sample()
	d["b/build"]["dev"] = vals("TARGET", "d")
	f := newFixture(t, d, "a/deploy", "b/build").init()
	f.keys("down", "down", "down", "r", "backspace", "backspace", "backspace", "backspace", "d", "e", "v", "enter")
	f.expect(`"dev" already exists for`)
	if len(f.store.renamed) != 0 {
		t.Fatalf("renamed %v", f.store.renamed)
	}
}

func TestRenameAJobRowRenamesOnlyThatJob(t *testing.T) {
	f := newFixture(t, sample(), "a/deploy", "b/build").init()
	f.keys("down", "down", "down", "right", "down", "r")
	f.keys("backspace", "backspace", "backspace", "backspace", "l", "i", "v", "e", "enter")
	f.expect("Renamed prod to live for a/deploy")
	if len(f.store.renamed) != 1 || f.store.renamed[0] != "a/deploy: prod->live" {
		t.Fatalf("renamed %v", f.store.renamed)
	}
}

func TestRenameEmptyRefusedAndEscCancels(t *testing.T) {
	f := newFixture(t, sample(), "a/deploy").init()
	f.keys("right", "down", "r", "backspace", "backspace", "backspace", "enter")
	f.expect("preset name is required")
	f.keys("r", "esc")
	f.expectNot("Rename preset")
	if len(f.store.renamed) != 0 {
		t.Fatalf("renamed %v", f.store.renamed)
	}
}

func TestRenameCaseOnlyAllowed(t *testing.T) {
	f := newFixture(t, sample(), "a/deploy").init()
	f.keys("r", "backspace", "backspace", "backspace", "D", "e", "v", "enter")
	f.expect("Renamed dev to Dev for a/deploy")
}

func TestRenameDoesNothingOnMissingJobRows(t *testing.T) {
	f := newFixture(t, sample(), "a/deploy").init()
	f.keys("down", "down", "right", "down", "r")
	if f.s.renaming {
		t.Fatal("rename of a missing job's preset")
	}
}

// ---- unchanged behaviours ----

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

func TestCatalogErrorListsPresetsWithAWarningAndOnlyDSpaceFilterWork(t *testing.T) {
	f := newFixture(t, sample(), "a/deploy")
	f.jobErr = errors.New("no catalog")
	f.init()
	f.expect("catalog unavailable: no catalog", "dev", "nightly", "old", "prod")
	f.keys("down", "right") // nightly
	f.expect("b/build")
	f.expectNot("MISSING", "Could not read")
	f.keys("down", "t", "e", "r")
	if len(f.opened) != 0 || f.s.renaming || f.s.editing {
		t.Fatal("t, e or r acted on a job row without a catalog")
	}
	if len(f.asked) != 0 {
		t.Fatalf("parameters were loaded: %v", f.asked)
	}
	f.keys("/", "n", "i", "g", "enter")
	f.wantRows("▾ [ ] nightly", "[ ] b/build")
	f.keys("down", "space", "d")
	f.expect("Remove b/build from preset nightly? y/n")
	f.keys("y")
	if len(f.store.deleted) != 1 || f.store.deleted[0] != "b/build/nightly" {
		t.Fatalf("deleted %v", f.store.deleted)
	}
}

// tails is, for every list line that ends in "N jobs" or MISSING, the screen
// column where that text ends.
func (f *fixture) tails() (ends []int) {
	for _, l := range strings.Split(f.view(), "\n") {
		l = strings.TrimRight(l, " ")
		if strings.Contains(l, "[") && (strings.HasSuffix(l, " jobs") || strings.HasSuffix(l, " job") || strings.HasSuffix(l, "MISSING")) {
			ends = append(ends, lipgloss.Width(l))
		}
	}
	return
}

func TestCountsAndMissingShareOneColumnAtEveryCursorPosition(t *testing.T) {
	d := sample()
	d["gone/job"]["prod"] = vals("X", "2")
	d["a/deploy"]["日本語のプリセット名"] = vals("ENV", "x")
	f := newFixture(t, d, "b/build", "a/deploy").init()
	f.keys("down", "down", "down", "right") // open old, a preset with a missing job
	f.expect("MISSING")
	n := len(f.s.rows())
	for i := 0; i < n; i++ {
		ends := f.tails()
		if len(ends) < 4 {
			t.Fatalf("expected several tails:\n%s", f.view())
		}
		for _, e := range ends {
			if e != ends[0] {
				t.Fatalf("tails end at %v, want one column (cursor %d):\n%s", ends, i, f.view())
			}
		}
		f.keys("down")
	}
	f.expect("日本語のプリセット名")
}
