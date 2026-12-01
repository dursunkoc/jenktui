package main

import (
	"strings"
	"testing"

	"github.com/dursunkoc/jenktui/internal/jenkins/jenkinstest"
)

// screenPresets holds two presets of team/api/deploy, one of team/web/build
// and one of a job the catalog does not have.
const screenPresets = twoPresets + `
[[preset]]
job = "team/web/build"
name = "nightly"

[preset.values]
TARGET = "all"

[[preset]]
job = "old/job"
name = "legacy"

[preset.values]
X = "1"
`

func presetsScreenHarness(t *testing.T) (*harness, *jenkinstest.Server) {
	t.Helper()
	f := newFixture(t)
	paramJob(f)
	f.Job("team/web/build").Params(jenkinstest.StringParam("TARGET", "", "none"))
	h := newApp(t, f)
	writeFile(t, h.path("presets.toml"), screenPresets)
	h.loginOK()
	h.menuTo(3)
	h.expectTitle("Presets")
	return h, f
}

func TestPresetsScreenGroupsFiltersAndPreviews(t *testing.T) {
	h, _ := presetsScreenHarness(t)
	h.expect("Presets", "team/api/deploy", "team/web/build", "old/job", "MISSING")
	text := h.screenText()
	if !(strings.Index(text, "team/api/deploy") < strings.Index(text, "team/web/build") &&
		strings.Index(text, "team/web/build") < strings.Index(text, "old/job")) {
		t.Fatalf("job order:\n%s", text)
	}
	if strings.Index(text, "dev") > strings.Index(text, "prod") {
		t.Fatalf("presets not by name:\n%s", text)
	}
	// The cursor is on dev, which equals the defaults.
	h.expect("team/api/deploy ▸ dev", "(same as defaults)")
	h.key("down")
	h.expect("team/api/deploy ▸ prod", "ENV = prod", "REGION = us", "DRY_RUN = true",
		"OLD = x (no longer a parameter)", "API_KEY = (asked when triggering)")
	h.expectNot("leak")
	h.key("down")
	h.expect("TARGET = all")
	h.key("down")
	h.expect("(job no longer exists)")

	h.key("/")
	h.typeText("nightly")
	h.expect("nightly")
	h.expectNot("prod", "legacy")
	h.key("esc")
	h.key("/")
	h.typeText("old")
	h.expect("legacy")
	h.expectNot("nightly")
}

func TestPresetsScreenEnterTriggersIntoTheSelectionMonitor(t *testing.T) {
	h, f := presetsScreenHarness(t)
	h.key("down", "enter")
	h.expect("Ready to trigger 1 job(s)", "  ENV = prod")
	h.key("y")
	h.expectTitle("Run Monitor: Selection")
	tr := triggerFor(t, f, "team/api/deploy")
	if tr.Params.Get("ENV") != "prod" || tr.Params.Get("REGION") != "us" {
		t.Fatalf("trigger %+v", tr)
	}
	h.key("esc")
	h.expectTitle("Presets")
}

func TestPresetsScreenShowsAPresetSavedFromTheTriggerOnReturn(t *testing.T) {
	h, _ := presetsScreenHarness(t)
	h.key("down", "enter") // prod
	h.expect("Ready to trigger 1 job(s)")
	h.key("s")
	h.expect("Preset name: prod")
	h.key("backspace", "backspace", "backspace", "backspace")
	h.typeText("fresh")
	h.key("enter")
	h.expect("Saved preset fresh for team/api/deploy")
	h.key("esc", "esc") // summary -> form -> back to the Presets screen
	h.expectTitle("Presets")
	h.expect("fresh")
}

func TestPresetsScreenRenameChangesOnlyThatJob(t *testing.T) {
	h, _ := presetsScreenHarness(t)
	h.key("down", "r")
	h.expect("Rename preset: prod")
	h.key("backspace", "backspace", "backspace", "backspace")
	h.typeText("dev")
	h.key("enter")
	h.expect(`"dev" already exists for team/api/deploy`)
	h.key("r", "backspace", "backspace", "backspace", "backspace")
	h.typeText("live")
	h.key("enter")
	h.expect("Renamed prod to live for team/api/deploy", "live")
	got := readFile(t, h.path("presets.toml"))
	if !strings.Contains(got, "name = 'live'") || strings.Contains(got, "name = 'prod'") {
		t.Fatalf("presets.toml:\n%s", got)
	}
	if !strings.Contains(got, "nightly") || !strings.Contains(got, "legacy") {
		t.Fatalf("other presets lost:\n%s", got)
	}
}

func TestPresetsScreenDeleteOneAndMany(t *testing.T) {
	h, _ := presetsScreenHarness(t)
	h.key("d")
	h.expect("Delete preset dev for team/api/deploy? y/n")
	h.key("n")
	if got := readFile(t, h.path("presets.toml")); got != screenPresets {
		t.Fatalf("changed on n:\n%s", got)
	}
	h.key("d", "y")
	h.expect("Deleted preset dev")
	h.expectNot("[ ] dev")
	got := readFile(t, h.path("presets.toml"))
	if strings.Contains(got, "'dev'") || strings.Contains(got, `"dev"`) {
		t.Fatalf("dev not deleted:\n%s", got)
	}

	// prod, nightly and the missing job's legacy together.
	h.key("space", "down", "space", "down", "space")
	h.key("d")
	h.expect("Delete 3 presets? y/n")
	h.key("y")
	h.expect("No presets")
	if got := readFile(t, h.path("presets.toml")); strings.Contains(got, "[[preset]]") {
		t.Fatalf("presets left:\n%s", got)
	}
}

func TestPresetsScreenMissingJobIsDeleteOnly(t *testing.T) {
	h, _ := presetsScreenHarness(t)
	h.key("down", "down", "down")
	h.expect("old/job ▸ legacy")
	h.key("enter")
	h.expectTitle("Presets")
	h.key("r")
	h.expectNot("Rename preset")
	h.key("d")
	h.expect("Delete preset legacy for old/job? y/n")
	h.key("y")
	h.expectNot("MISSING")
	if got := readFile(t, h.path("presets.toml")); strings.Contains(got, "old/job") {
		t.Fatalf("legacy left:\n%s", got)
	}
}

func TestPresetsScreenHelp(t *testing.T) {
	h, _ := presetsScreenHarness(t)
	h.expect("space select", "d delete", "r rename", "enter trigger")
	h.key("?")
	h.expect("Preset", "rename", "delete")
}
