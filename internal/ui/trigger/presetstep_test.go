package trigger

import (
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/dursunkoc/jenktui/internal/ui/core"
)

func (h *harness) cursorLine() string {
	for _, l := range strings.Split(h.view(), "\n") {
		if strings.Contains(l, "›") {
			return l
		}
	}
	return ""
}

func TestPreviewShowsOnlyDifferencesOfTheHighlightedPreset(t *testing.T) {
	h := startWith(t, oneApp(oneJobStore()), "app")
	// Highlight staging (row 2: other, staging).
	h.keys("down", "down")
	h.wantView("ENV = prod")
	h.wantView("REGION = eu")
	h.wantView("DRY = true")
	h.wantView("GONE = x (no longer a parameter)")
	h.wantView("PW = (asked when triggering)")
	h.wantNoView("leak")
}

func TestPreviewFollowsCursorAndNoPresetRowHasNone(t *testing.T) {
	h := startWith(t, oneApp(oneJobStore()), "app")
	h.wantNoView("ENV = o")
	h.keys("down")
	h.wantView("ENV = o")
	h.wantNoView("ENV = prod")
}

func TestPreviewFlagsStaleChoiceAndSameAsDefaults(t *testing.T) {
	st := &fakeStore{data: pm{"app": {"a": {"REGION": "mars"}, "b": {"ENV": "dev"}}}}
	h := startWith(t, oneApp(st), "app")
	h.keys("down")
	h.wantView("REGION = mars (no longer a choice)")
	h.keys("down")
	h.wantView("(same as defaults)")
}

func TestPreviewLongValueCut(t *testing.T) {
	st := &fakeStore{data: pm{"app": {"a": {"ENV": strings.Repeat("z", 300)}}}}
	h := startWith(t, oneApp(st), "app")
	h.keys("down")
	h.wantView("…")
	h.wantNoView(strings.Repeat("z", 150))
}

func TestPreviewGroupedByJobWhenSeveral(t *testing.T) {
	h := startWith(t, threeJobs(threeStore()), "team/a", "team/b", "team/c")
	h.keys("down") // Deploy
	v := h.view()
	for _, want := range []string{"a\n", "ENV = prod", "ONLYA = zz", "ENV = prod2", "ONLYB = true", "ENV = prod3"} {
		if !strings.Contains(squash(v), want) {
			t.Fatalf("view missing %q:\n%s", want, v)
		}
	}
	// A single job is not given a header: its name only shows in the list line count.
	h = startWith(t, oneApp(oneJobStore()), "app")
	h.keys("down")
	if strings.Count(h.view(), "app") != 0 {
		t.Fatalf("single job preview has a job header:\n%s", h.view())
	}
}

func used(job, name string, at time.Time) map[string]map[string]time.Time {
	return map[string]map[string]time.Time{job: {name: at}}
}

func TestCursorStartsOnLastUsedPreset(t *testing.T) {
	st := oneJobStore()
	st.used = used("app", "staging", time.Now())
	h := startWith(t, oneApp(st), "app")
	if l := h.cursorLine(); !strings.Contains(l, "staging") {
		t.Fatalf("cursor on %q", l)
	}
	// Order stays by name.
	v := h.view()
	if strings.Index(v, "other") > strings.Index(v, "staging") {
		t.Fatalf("not sorted by name:\n%s", v)
	}
	h.keys("enter")
	h.wantView("Ready to trigger 1 job")
	h.wantView("ENV = prod")
}

func TestCursorStartsOnMostRecentlyUsedAmongSeveralJobs(t *testing.T) {
	st := threeStore()
	now := time.Now()
	st.used = map[string]map[string]time.Time{
		"team/a": {"Deploy": now.Add(-time.Hour)},
		"team/c": {"solo": now, "DEPLOY": now.Add(-2 * time.Hour)},
	}
	h := startWith(t, threeJobs(st), "team/a", "team/b", "team/c")
	if l := h.cursorLine(); !strings.Contains(l, "solo") {
		t.Fatalf("cursor on %q", l)
	}
}

func TestCursorStartsOnNoPresetWhenNeverUsedOrUnreadable(t *testing.T) {
	h := startWith(t, oneApp(oneJobStore()), "app")
	if l := h.cursorLine(); !strings.Contains(l, "No preset") {
		t.Fatalf("cursor on %q", l)
	}
	st := oneJobStore()
	st.used = used("app", "staging", time.Now())
	st.usedErr = errors.New("nope")
	h = startWith(t, oneApp(st), "app")
	if l := h.cursorLine(); !strings.Contains(l, "No preset") {
		t.Fatalf("cursor on %q", l)
	}
}

func TestDigitsChooseAtOnce(t *testing.T) {
	h := startWith(t, oneApp(oneJobStore()), "app")
	h.wantView("0  No preset (start from the defaults)")
	h.wantView("1  other")
	h.wantView("2  staging")
	h.keys("2")
	h.wantView("Ready to trigger 1 job")
	h.wantView("ENV = prod")
	h = startWith(t, oneApp(oneJobStore()), "app")
	h.keys("0")
	h.wantView("dev") // the form with defaults
	h.wantNoView("Ready to trigger")
	// A digit past the list does nothing.
	h = startWith(t, oneApp(oneJobStore()), "app")
	h.keys("5")
	h.wantView("2  staging")
	h.wantNoView("Ready to trigger")
}

func manyPresets(n int) *fakeStore {
	m := map[string]map[string]string{}
	for i := 1; i <= n; i++ {
		m[fmt.Sprintf("p%02d", i)] = map[string]string{"ENV": fmt.Sprintf("v%02d", i)}
	}
	return &fakeStore{data: pm{"app": m}}
}

func TestMoreThanNinePresetsLaterOnesUnnumbered(t *testing.T) {
	h := startWith(t, oneApp(manyPresets(12)), "app")
	h.wantView("9  p09")
	h.wantNoView("10 p10")
	h.wantView("p10")
	h.wantView("p12")
	h.keys("9")
	h.wantView("ENV = v09")
	h.wantView("Ready to trigger")
}

func TestPresetStepHelpBar(t *testing.T) {
	h := startWith(t, oneApp(oneJobStore()), "app")
	if hasKey(h, "r rename") {
		t.Fatal("rename on No preset")
	}
	h.keys("down")
	if !hasKey(h, "r rename") || !hasKey(h, "0-9 choose") {
		t.Fatalf("keys %v", h.s.Keys())
	}
}

// ---- rename ----

func TestRenamePrefilledAndRenamesForTheJobsShown(t *testing.T) {
	st := threeStore()
	h := startWith(t, threeJobs(st), "team/a", "team/b", "team/c")
	h.keys("down", "r")
	h.wantView("Rename preset: Deploy")
	if hasKey(h, "enter choose") {
		t.Fatal("step keys while renaming")
	}
	h.backspaces(6)
	h.keys("Release")
	h.keys("enter")
	want := []renameCall{{"Deploy", "Release", []string{"team/a", "team/b", "team/c"}}}
	if !reflect.DeepEqual(st.renames, want) {
		t.Fatalf("renames %+v", st.renames)
	}
	h.wantView("Renamed Deploy to Release for 3 jobs")
	h.wantView("Release")
	h.wantNoView("Rename preset:")
	// The renamed row is still highlighted and chooses the same values.
	if l := h.cursorLine(); !strings.Contains(l, "Release") {
		t.Fatalf("cursor on %q", l)
	}
	h.keys("enter")
	if !reflect.DeepEqual(h.final(), threeWant) {
		t.Fatalf("final %v", h.final())
	}
}

func TestRenameOneJobNamesTheJob(t *testing.T) {
	st := oneJobStore()
	h := startWith(t, oneApp(st), "app")
	h.keys("down", "down", "r")
	h.backspaces(7)
	h.keys("live", "enter")
	h.wantView("Renamed staging to live for app")
}

func TestRenameToTakenNameRefused(t *testing.T) {
	st := threeStore()
	h := startWith(t, threeJobs(st), "team/a", "team/b", "team/c")
	// solo -> deploy: team/c already has DEPLOY.
	h.keys("down", "down", "r")
	h.backspaces(4)
	h.keys("DePloy", "enter")
	h.wantView(`"DePloy" already exists for c`)
	if len(st.renames) != 0 {
		t.Fatalf("renamed %+v", st.renames)
	}
	h.wantNoView("Rename preset:")
}

func TestRenameCaseOnlyAllowed(t *testing.T) {
	st := oneJobStore()
	h := startWith(t, oneApp(st), "app")
	h.keys("down", "down", "r")
	h.backspaces(7)
	h.keys("STAGING", "enter")
	if len(st.renames) != 1 || st.renames[0].new != "STAGING" {
		t.Fatalf("renames %+v", st.renames)
	}
	h.wantView("Renamed staging to STAGING for app")
}

func TestRenameEmptyAndEscAndWriteError(t *testing.T) {
	st := oneJobStore()
	h := startWith(t, oneApp(st), "app")
	h.keys("down", "r")
	h.backspaces(5)
	h.keys("  ", "enter")
	h.wantView("preset name is required")
	if len(st.renames) != 0 {
		t.Fatal("renamed")
	}
	h.keys("r", "esc")
	h.wantNoView("Rename preset:")
	st.renameErr = errors.New("disk full")
	h.keys("r", "x", "enter")
	h.wantView("disk full")
	h.wantView("other") // list unchanged
}

func TestRenameUnchangedNameIsANoOp(t *testing.T) {
	st := oneJobStore()
	h := startWith(t, oneApp(st), "app")
	h.keys("down", "r", "enter")
	if len(st.renames) != 0 {
		t.Fatalf("renames %+v", st.renames)
	}
}

// ---- save prompt ----

func TestSavePromptEmptyWithoutAppliedPreset(t *testing.T) {
	h := startWith(t, oneApp(oneJobStore()), "app")
	h.keys("0")
	h.toSummary()
	h.keys("s")
	h.wantView("Preset name: ")
	h.wantNoView("replaces")
}

func TestSavePromptWarnsWhenItReplaces(t *testing.T) {
	st := threeStore()
	h := startWith(t, threeJobs(st), "team/a", "team/b", "team/c")
	h.keys("down", "enter", "s")
	h.wantView("Preset name: Deploy")
	h.wantView(`replaces "Deploy" for 3 jobs`)
	h.backspaces(6)
	h.keys("deploy") // case ignored
	h.wantView(`replaces "deploy" for 3 jobs`)
	h.keys("2")
	h.wantNoView("replaces")
	h.backspaces(1)
	h.keys("enter")
	if len(st.saves) != 1 || st.saves[0].name != "deploy" {
		t.Fatalf("saves %+v", st.saves)
	}
}

func TestSavePromptReplacesOneJobNamesIt(t *testing.T) {
	st := oneJobStore()
	h := startWith(t, oneApp(st), "app")
	h.keys("down", "down", "enter", "s")
	h.wantView(`replaces "staging" for app`)
}

func TestSavePromptNoWarningForAJobNotSaved(t *testing.T) {
	// "solo" exists only for team/c; saving for all three jobs replaces one.
	st := threeStore()
	h := startWith(t, threeJobs(st), "team/a", "team/b", "team/c")
	h.keys("down", "enter", "s")
	h.backspaces(6)
	h.keys("solo")
	h.wantView(`replaces "solo" for c`)
}

// ---- last used ----

func TestMarkUsedAfterSuccessfulTriggerOnlyForJobsThatGotThePreset(t *testing.T) {
	st := threeStore()
	// team/c fails to start; team/b has no "solo".
	d := threeJobs(st)
	d.Client = fakeClient{defs: d.Client.(fakeClient).defs, trigErr: map[string]error{"team/c": errors.New("boom")}}
	h := startWith(t, d, "team/a", "team/b", "team/c")
	h.keys("down", "enter") // Deploy for all three
	h.keys("y")
	if len(st.marks) != 1 {
		t.Fatalf("marks %+v", st.marks)
	}
	m := st.marks[0]
	if m.name != "Deploy" || !reflect.DeepEqual(m.jobs, []string{"team/a", "team/b"}) || m.at.IsZero() {
		t.Fatalf("mark %+v", m)
	}
}

func TestMarkUsedNotForNoPresetBackingOutOrBrowsing(t *testing.T) {
	st := oneJobStore()
	h := startWith(t, oneApp(st), "app")
	h.keys("down", "down", "esc") // browsing, leaving
	h.keys("0")
	h.toSummary()
	h.keys("y")
	if len(st.marks) != 0 {
		t.Fatalf("marks %+v", st.marks)
	}
}

func TestMarkUsedAlsoWhenValuesWereEdited(t *testing.T) {
	st := oneJobStore()
	h := startWith(t, oneApp(st), "app")
	h.keys("2", "n")      // back to the form
	h.keys("xx", "enter") // edit ENV a bit
	h.toSummary()
	h.keys("y")
	if len(st.marks) != 1 || st.marks[0].name != "staging" {
		t.Fatalf("marks %+v", st.marks)
	}
}

func TestMarkUsedFailureIsSilent(t *testing.T) {
	st := oneJobStore()
	st.markErr = errors.New("locked")
	var got []Started
	d := oneApp(st)
	d.Next = func(s []Started) core.Screen { got = s; return nil }
	h := startWith(t, d, "app")
	h.keys("2", "y")
	if len(got) != 1 || got[0].Err != nil {
		t.Fatalf("started %+v", got)
	}
}

// ---- start from a preset ----

func TestStartFromPresetOpensTheSummaryAndSkipsTheStep(t *testing.T) {
	st := oneJobStore()
	d := oneApp(st)
	d.Preset = "STAGING" // letter case ignored
	h := startWith(t, d, "app")
	h.wantView("Ready to trigger 1 job")
	h.wantView("ENV = prod")
	h.wantNoView("No preset")
	if !reflect.DeepEqual(h.final()["app"], map[string]string{"ENV": "prod", "REGION": "eu", "DRY": "true", "PW": ""}) {
		t.Fatalf("final %v", h.final())
	}
	// Esc: summary -> form -> leaves the screen.
	h.keys("esc")
	h.wantView("prod")
	h.wantNoView("Ready to trigger")
	h.keys("esc")
	if len(h.nav) != 1 {
		t.Fatalf("nav %v", h.nav)
	}
	if _, ok := h.nav[0].(core.Pop); !ok {
		t.Fatalf("nav %v", h.nav)
	}
}

func TestStartFromPresetTriggersAndMarksUsed(t *testing.T) {
	st := oneJobStore()
	d := oneApp(st)
	d.Preset = "staging"
	h := startWith(t, d, "app")
	h.keys("y")
	if len(st.marks) != 1 || st.marks[0].name != "staging" || !reflect.DeepEqual(st.marks[0].jobs, []string{"app"}) {
		t.Fatalf("marks %+v", st.marks)
	}
}

func TestStartFromMissingPresetFallsBackToTheForm(t *testing.T) {
	d := oneApp(oneJobStore())
	d.Preset = "gone"
	h := startWith(t, d, "app")
	h.wantView(`preset "gone" no longer exists`)
	h.wantNoView("Ready to trigger")
	h.wantNoView("No preset")
}

func TestStartFromPresetWithSeveralJobsOpensTheSummaryAndMarksUsed(t *testing.T) {
	st := threeStore()
	d := threeJobs(st)
	d.Preset = "deploy" // letter case ignored; each job has it in its own spelling
	h := startWith(t, d, "team/a", "team/b", "team/c")
	h.wantView("Ready to trigger 3 job")
	h.wantNoView("No preset")
	if !reflect.DeepEqual(h.final(), threeWant) {
		t.Fatalf("final %v", h.final())
	}
	h.keys("y")
	if len(st.marks) != 1 || len(st.marks[0].jobs) != 3 {
		t.Fatalf("marks %+v", st.marks)
	}
}

func TestStartFromPresetWithSeveralJobsFallsBackWhenNoJobHasIt(t *testing.T) {
	d := threeJobs(threeStore())
	d.Preset = "gone"
	h := startWith(t, d, "team/a", "team/b", "team/c")
	h.wantView(`preset "gone" no longer exists`)
	h.wantNoView("Ready to trigger")
}
