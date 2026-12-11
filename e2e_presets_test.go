package main

import (
	"net/url"
	"reflect"
	"strings"
	"testing"

	"github.com/dursunkoc/jenktui/internal/jenkins/jenkinstest"
)

func TestPresetSavedAndAppliedOnNextTrigger(t *testing.T) {
	f := newFixture(t)
	paramJob(f)
	h := newApp(t, f, withCollections(collectionsTOML("Ops", "team/api/deploy")))
	h.loginOK()
	h.openCollections()
	h.openCollection("Ops")

	// No presets file yet: no step, straight to the form.
	h.key("t")
	h.expectTitle("Trigger")
	h.expectNot("No preset (start from the defaults)")
	fillDeployForm(h)
	h.expect("Ready to trigger 1 job(s)")
	h.key("s")
	h.expect("Preset name:")
	h.typeText("staging deploy")
	h.key("enter")
	h.expect("Saved preset staging deploy for team/api/deploy")

	saved := readFile(t, h.path("presets.toml"))
	if !strings.Contains(saved, `ENV = 'prod'`) && !strings.Contains(saved, `ENV = "prod"`) {
		t.Fatalf("presets.toml lacks ENV:\n%s", saved)
	}
	if strings.Contains(saved, "API_KEY") || strings.Contains(saved, secretValue) {
		t.Fatalf("presets.toml holds the password:\n%s", saved)
	}

	h.key("y")
	h.expectTitle("Run Monitor: Ops")
	h.key("esc")
	h.expectTitle("Collections")

	// Second trigger: the step lists the preset; choosing it goes to the summary.
	h.key("t")
	h.expect("Preset", "staging deploy")
	h.key("down", "enter")
	h.expect("Ready to trigger 1 job(s)", "  ENV     = prod", "Passwords are not saved in presets")
	h.expectNot(secretValue)
	h.key("y")

	var posts []url.Values
	for _, tr := range f.Triggers() {
		if tr.Job == "team/api/deploy" {
			posts = append(posts, tr.Params)
		}
	}
	if len(posts) != 2 {
		t.Fatalf("%d builds posted, want 2", len(posts))
	}
	want := vals("ENV", "prod", "DRY_RUN", "true", "REGION", "us", "API_KEY", "", "NOTES", "line-2")
	if !reflect.DeepEqual(posts[1], want) {
		t.Fatalf("params = %v, want %v", posts[1], want)
	}
	after := readFile(t, h.path("presets.toml"))
	if strings.Contains(after, "API_KEY") || strings.Contains(after, secretValue) {
		t.Fatalf("presets.toml holds the password:\n%s", after)
	}
}

func TestPresetOnOneOfSeveralJobsKeepsTheOthersDefaults(t *testing.T) {
	f := newFixture(t)
	f.Job("team/api/build").Params(jenkinstest.StringParam("A_ONLY", "", "a"))
	f.Job("team/web/build").Params(jenkinstest.StringParam("B_ONLY", "", "b"))
	h := newApp(t, f, withCollections(collectionsTOML("Mix", "team/api/build", "team/web/build")))
	writeFile(t, h.path("presets.toml"), "[[preset]]\njob = \"team/api/build\"\nname = \"nightly\"\n\n[preset.values]\nA_ONLY = \"from-preset\"\n")
	h.loginOK()
	h.openCollections()
	h.openCollection("Mix")
	h.key("left", "space", "t")
	h.expectTitle("Trigger")
	h.expect("Preset", "nightly", "1 of 2 jobs")
	h.key("down", "enter")
	h.expect("Ready to trigger 2 job(s)", "  A_ONLY = from-preset", "  B_ONLY = b")
	h.key("y")
	if a := triggerFor(t, f, "team/api/build"); a.Params.Get("A_ONLY") != "from-preset" {
		t.Fatalf("api trigger = %+v", a)
	}
	if w := triggerFor(t, f, "team/web/build"); w.Params.Get("B_ONLY") != "b" {
		t.Fatalf("web trigger = %+v", w)
	}
}

const twoPresets = `[[preset]]
job = "team/api/deploy"
name = "prod"
last_used = "2026-11-01T10:00:00Z"

[preset.values]
ENV = "prod"
REGION = "us"
DRY_RUN = "true"
API_KEY = "leak"
OLD = "x"

[[preset]]
job = "team/api/deploy"
name = "dev"

[preset.values]
ENV = "staging"
`

func presetsHarness(t *testing.T, f *jenkinstest.Server, toml string) *harness {
	t.Helper()
	h := newApp(t, f, withCollections(collectionsTOML("Ops", "team/api/deploy")))
	writeFile(t, h.path("presets.toml"), toml)
	h.loginOK()
	h.openCollections()
	h.openCollection("Ops")
	return h
}

func TestPresetStepPreviewLastUsedCursorAndNumbers(t *testing.T) {
	f := newFixture(t)
	paramJob(f)
	h := presetsHarness(t, f, twoPresets)
	h.key("t")
	h.expectTitle("Trigger")
	// Sorted by name, numbered, the cursor on the last used one (prod).
	h.expect("0  No preset (start from the defaults)", "1  dev", "2  prod")
	h.expect("› 2  prod")
	h.expect("ENV     = prod", "REGION  = us", "DRY_RUN = true",
		"OLD     = x (no longer a parameter)", "API_KEY = (asked when triggering)")
	h.expectNot("leak")
	h.expectNot("NOTES")
	h.key("up")
	h.expect("› 1  dev", "(same as defaults)")
	h.key("2")
	h.expect("Ready to trigger 1 job(s)", "  ENV     = prod")
	// Nothing was started: last_used is as it was.
	if got := readFile(t, h.path("presets.toml")); got != twoPresets {
		t.Fatalf("presets.toml changed:\n%s", got)
	}
}

func TestPresetLastUsedWrittenOnlyAfterATriggerStarts(t *testing.T) {
	f := newFixture(t)
	paramJob(f)
	h := presetsHarness(t, f, twoPresets)
	h.key("t")
	h.key("1") // dev
	h.expect("Ready to trigger 1 job(s)")
	h.key("n", "esc") // back out: form, then the step
	h.key("esc")
	if got := readFile(t, h.path("presets.toml")); strings.Count(got, "last_used") != 1 {
		t.Fatalf("last_used written without a trigger:\n%s", got)
	}
	h.key("t")
	h.key("1")
	h.key("y")
	h.expectTitle("Run Monitor: Ops")
	got := readFile(t, h.path("presets.toml"))
	if strings.Count(got, "last_used") != 2 {
		t.Fatalf("last_used not written for dev:\n%s", got)
	}
	// The next trigger starts on dev, the preset just used.
	h.key("esc")
	h.key("t")
	h.expect("› 1  dev")
}

func TestPresetRenameFromTheStep(t *testing.T) {
	f := newFixture(t)
	paramJob(f)
	h := presetsHarness(t, f, twoPresets)
	h.key("t")
	h.expect("› 2  prod")
	h.key("r")
	h.expect("Rename preset: prod")
	h.key("backspace", "backspace", "backspace", "backspace")
	h.typeText("dev")
	h.key("enter")
	h.expect(`"dev" already exists for team/api/deploy`)
	h.key("r")
	h.key("backspace", "backspace", "backspace", "backspace")
	h.typeText("live")
	h.key("enter")
	h.expect("Renamed prod to live for team/api/deploy", "1  dev", "2  live")
	got := readFile(t, h.path("presets.toml"))
	if !strings.Contains(got, `name = 'live'`) && !strings.Contains(got, `name = "live"`) {
		t.Fatalf("not renamed:\n%s", got)
	}
	if !strings.Contains(got, "last_used") {
		t.Fatalf("rename lost last_used:\n%s", got)
	}
}

func TestPresetSavePromptPrefilledAndWarnsOnReplace(t *testing.T) {
	f := newFixture(t)
	paramJob(f)
	h := presetsHarness(t, f, twoPresets)
	h.key("t")
	h.key("2") // prod
	h.key("s")
	h.expect("Preset name: prod", `replaces "prod" for team/api/deploy`)
	h.key("backspace")
	h.expectNot("replaces")
	h.typeText("x")
	h.key("enter")
	h.expect("Saved preset prox for team/api/deploy")
	h.key("s")
	h.expect("Preset name: prox", `replaces "prox"`)
	h.key("esc")
	// Applying no preset starts the prompt empty.
	h.key("n", "esc")
	h.key("0")
	fillDeployForm(h)
	h.expect("Ready to trigger 1 job(s)")
	h.key("s")
	h.expect("Preset name:")
	h.expectNot("replaces")
}

// Story 31: Esc from the summary goes to the job's form, Esc again returns to
// the screen the Jump was opened over.
func TestJumpPresetRowEscWalksBackFormThenTheScreenItWasOpenedOver(t *testing.T) {
	f := newFixture(t)
	paramJob(f)
	h := presetsHarness(t, f, twoPresets)
	h.expectTitle("Collections")
	h.key("ctrl+p")
	h.typeText("deploy ▸ prod")
	h.key("enter")
	h.expect("Ready to trigger 1 job(s)", "  ENV     = prod", "  REGION  = us")
	h.expectNot("No preset")
	h.key("esc")
	h.expectNot("Ready to trigger")
	h.expect("prod") // the job's form, filled from the preset
	h.expectNot("Collections")
	h.key("esc")
	h.expectTitle("Collections")

	h.key("ctrl+p")
	h.typeText("deploy ▸ prod")
	h.key("enter")
	h.expect("Ready to trigger 1 job(s)")
	h.key("y")
	h.expectTitle("Run Monitor: Selection")
	tr := triggerFor(t, f, "team/api/deploy")
	if tr.Params.Get("ENV") != "prod" || tr.Params.Get("REGION") != "us" {
		t.Fatalf("trigger %+v", tr)
	}
	if got := readFile(t, h.path("presets.toml")); strings.Contains(got, "2026-11-01") || strings.Count(got, "last_used") != 1 {
		t.Fatalf("last_used not written for prod:\n%s", got)
	}
}

func TestJumpListsPresetsAndOpensTheTriggerInTheSelectionMonitor(t *testing.T) {
	f := newFixture(t)
	paramJob(f)
	h := presetsHarness(t, f, twoPresets+"\n[[preset]]\njob = \"team/gone/job\"\nname = \"orphan\"\n")
	h.key("ctrl+p")
	h.expectTitle("Jump to")
	h.expect("◆ Ops", "api › deploy ▸ dev", "api › deploy ▸ prod")
	h.expectNot("orphan")
	h.typeText("prod")
	h.expectNot("▸ dev")
	h.key("enter")
	h.expect("Ready to trigger 1 job(s)", "  ENV     = prod")
	// Esc: summary -> form -> the screen below the palette (it was replaced).
	h.key("esc", "esc")
	h.expectTitle("Collections")

	h.key("ctrl+p")
	h.typeText("deploy ▸ prod")
	h.key("enter")
	h.key("y")
	h.expectTitle("Run Monitor: Selection")
	if tr := triggerFor(t, f, "team/api/deploy"); tr.Params.Get("ENV") != "prod" {
		t.Fatalf("trigger %+v", tr)
	}
}
