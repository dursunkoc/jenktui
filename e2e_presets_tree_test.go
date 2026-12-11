package main

import (
	"strings"
	"testing"
)

// The closed Presets tree is dev (0), legacy (1), nightly (2), prod (3);
// screenPresets and presetsScreenHarness are in e2e_presets_screen_test.go.

func TestPresetsScreenIsATreeOfPresetNamesWithFilterAndPreview(t *testing.T) {
	h, _ := presetsScreenHarness(t)
	h.expect("▸ [ ] dev", "▸ [ ] legacy", "▸ [ ] nightly", "2 jobs", "▸ [ ] prod")
	h.expectNot("team/api/deploy", "MISSING")
	text := h.screenText()
	if !(strings.Index(text, "dev") < strings.Index(text, "legacy") &&
		strings.Index(text, "legacy") < strings.Index(text, "nightly") &&
		strings.Index(text, "nightly") < strings.Index(text, "prod")) {
		t.Fatalf("presets not by name:\n%s", text)
	}
	h.key("right", "down") // dev > team/api/deploy
	h.expect("team/api/deploy ▸ dev", "(same as defaults)")
	h.key("left", "left", "down", "right") // legacy, opened
	h.expect("old/job", "MISSING")
	h.key("down")
	h.expect("(job no longer exists)")
	h.key("left", "left", "down", "right", "down") // nightly > api/deploy
	h.expect("team/api/deploy", "team/web/build")
	h.key("left", "left", "down", "right", "down") // prod > api/deploy
	h.expect("team/api/deploy ▸ prod", "ENV     = prod", "REGION  = us", "DRY_RUN = true",
		"OLD     = x (no longer a parameter)", "API_KEY = (asked when triggering)")
	h.expectNot("leak")

	h.key("/")
	h.typeText("web")
	h.expect("▾ [ ] nightly", "team/web/build")
	h.expectNot("prod", "legacy", "team/api/deploy")
	h.key("esc")
	h.key("/")
	h.typeText("old")
	h.expect("▾ [ ] legacy", "old/job")
	h.expectNot("nightly")
}

func TestPresetsScreenTriggerOnAJobRowGoesToTheSelectionMonitor(t *testing.T) {
	h, f := presetsScreenHarness(t)
	h.key("down", "down", "down", "right", "down", "t") // prod > api/deploy
	h.expect("Ready to trigger 1 job(s)", "  ENV     = prod")
	h.key("y")
	h.expectTitle("Run Monitor: Selection")
	tr := triggerFor(t, f, "team/api/deploy")
	if tr.Params.Get("ENV") != "prod" || tr.Params.Get("REGION") != "us" {
		t.Fatalf("trigger %+v", tr)
	}
	h.key("esc")
	h.expectTitle("Presets")
}

func TestPresetsScreenTriggerOnAPresetRowStartsEveryJobTogether(t *testing.T) {
	h, f := presetsScreenHarness(t)
	h.key("down", "down", "t") // nightly: two jobs
	h.expect("Ready to trigger 2 job(s)", "ENV     = nightly", "TARGET = all")
	h.key("y")
	h.expectTitle("Run Monitor: Selection")
	if tr := triggerFor(t, f, "team/api/deploy"); tr.Params.Get("ENV") != "nightly" {
		t.Fatalf("trigger %+v", tr)
	}
	if tr := triggerFor(t, f, "team/web/build"); tr.Params.Get("TARGET") != "all" {
		t.Fatalf("trigger %+v", tr)
	}
}

func TestPresetsScreenEnterTogglesAndNeverTriggers(t *testing.T) {
	h, f := presetsScreenHarness(t)
	h.key("enter")
	h.expect("▾ [ ] dev", "team/api/deploy")
	h.key("down", "enter")
	h.expectTitle("Presets")
	if len(f.Triggers()) != 0 {
		t.Fatalf("triggered %+v", f.Triggers())
	}
	h.key("up", "enter")
	h.expectNot("team/api/deploy")
}

func TestPresetsScreenKeepsItsOpenSetForTheRun(t *testing.T) {
	h, _ := presetsScreenHarness(t)
	h.key("down", "down", "down", "enter") // open prod
	h.key("esc")
	h.expectTitle("jenktui")
	h.key("enter") // the Menu cursor is still on Presets
	h.expect("▾ [ ] prod", "team/api/deploy")
}

func TestPresetsScreenShowsAPresetSavedFromTheTriggerOnReturn(t *testing.T) {
	h, _ := presetsScreenHarness(t)
	h.key("down", "down", "down", "right", "down", "t") // prod > api/deploy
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

func TestPresetsScreenEditSavesOneJobsValuesKeepingLastUsed(t *testing.T) {
	h, _ := presetsScreenHarness(t)
	h.key("down", "down", "down", "right", "down", "e") // prod > api/deploy
	h.expect("ENV", "DRY_RUN", "REGION", "NOTES")
	h.expectNot("API_KEY", "leak")
	h.replaceField("qa")
	h.key("enter", "enter", "enter", "enter")
	h.expect("Saved preset prod for team/api/deploy", "ENV     = qa")
	got := readFile(t, h.path("presets.toml"))
	if !strings.Contains(got, "ENV = 'qa'") || strings.Contains(got, "leak") {
		t.Fatalf("presets.toml:\n%s", got)
	}
	if !strings.Contains(got, "2026-11-01T10:00:00Z") {
		t.Fatalf("last_used lost:\n%s", got)
	}
	if !strings.Contains(got, "nightly") || !strings.Contains(got, "legacy") {
		t.Fatalf("other presets lost:\n%s", got)
	}
}

func TestPresetsScreenEditEscLeavesThePresetsFileAlone(t *testing.T) {
	h, _ := presetsScreenHarness(t)
	h.key("down", "down", "down", "right", "down", "e")
	h.replaceField("qa")
	h.key("esc")
	h.expectNot("NOTES")
	if got := readFile(t, h.path("presets.toml")); got != screenPresets {
		t.Fatalf("changed on esc:\n%s", got)
	}
	h.key("left")
	h.key("e") // nothing on a preset row
	h.expectNot("NOTES")
}

func TestPresetsScreenRenameAPresetRowChangesEveryJobUnderIt(t *testing.T) {
	h, _ := presetsScreenHarness(t)
	h.key("down", "down", "r") // nightly
	h.expect("Rename preset: nightly")
	h.key("backspace", "backspace", "backspace", "backspace", "backspace", "backspace", "backspace")
	h.typeText("dev")
	h.key("enter")
	h.expect(`"dev" already exists for team/api/deploy`)
	h.key("r", "backspace", "backspace", "backspace", "backspace", "backspace", "backspace", "backspace")
	h.typeText("weekly")
	h.key("enter")
	h.expect("Renamed nightly to weekly for 2 jobs")
	got := readFile(t, h.path("presets.toml"))
	if strings.Count(got, "name = 'weekly'") != 2 || strings.Contains(got, "name = 'nightly'") {
		t.Fatalf("presets.toml:\n%s", got)
	}
}

func TestPresetsScreenRenameAJobRowChangesOnlyThatJob(t *testing.T) {
	h, _ := presetsScreenHarness(t)
	h.key("down", "down", "right", "down", "r") // nightly > api/deploy
	h.expect("Rename preset: nightly")
	h.key("backspace", "backspace", "backspace", "backspace", "backspace", "backspace", "backspace")
	h.typeText("early")
	h.key("enter")
	h.expect("Renamed nightly to early for team/api/deploy")
	got := readFile(t, h.path("presets.toml"))
	if !strings.Contains(got, "name = 'early'") || !strings.Contains(got, "name = 'nightly'") {
		t.Fatalf("presets.toml:\n%s", got)
	}
}

func TestPresetsScreenRemoveAJobFromAPresetAndDeleteAPreset(t *testing.T) {
	h, _ := presetsScreenHarness(t)
	h.key("down", "down", "right", "down", "d") // nightly > api/deploy
	h.expect("Remove team/api/deploy from preset nightly? y/n")
	h.key("n")
	if got := readFile(t, h.path("presets.toml")); got != screenPresets {
		t.Fatalf("changed on n:\n%s", got)
	}
	h.key("d", "y")
	h.expect("Removed team/api/deploy from preset nightly", "team/web/build")
	got := readFile(t, h.path("presets.toml"))
	if strings.Count(got, "nightly") != 1 || !strings.Contains(got, "TARGET") {
		t.Fatalf("wrong nightly removed:\n%s", got)
	}
	// Removing its last job removes the preset.
	h.key("d", "y")
	if got := readFile(t, h.path("presets.toml")); strings.Contains(got, "nightly") {
		t.Fatalf("nightly left:\n%s", got)
	}
	// A preset row deletes it for every job under it.
	h.key("up", "up", "up", "up", "up")
	h.key("d")
	h.expect("Delete preset dev for 1 job? y/n")
	h.key("y")
	h.expect("Deleted preset dev")
	if got := readFile(t, h.path("presets.toml")); strings.Contains(got, "'dev'") || strings.Contains(got, `"dev"`) {
		t.Fatalf("dev not deleted:\n%s", got)
	}
}

func TestPresetsScreenSpaceSelectsAPresetsJobsAndBulkDeletes(t *testing.T) {
	h, _ := presetsScreenHarness(t)
	h.key("down", "down", "space") // nightly: both jobs
	h.expect("[x] nightly", "2 selected")
	h.key("down", "right", "down", "space") // prod > api/deploy
	h.expect("3 selected")
	h.key("d")
	h.expect("Remove 3 jobs from their presets? y/n")
	h.key("y")
	got := readFile(t, h.path("presets.toml"))
	if strings.Contains(got, "nightly") || strings.Contains(got, "'prod'") || !strings.Contains(got, "legacy") {
		t.Fatalf("presets.toml:\n%s", got)
	}
}

func TestPresetsScreenMissingJobIsRemoveOnly(t *testing.T) {
	h, f := presetsScreenHarness(t)
	h.key("down", "right", "down") // legacy > old/job
	h.expect("old/job ▸ legacy", "(job no longer exists)")
	h.key("t", "e", "r")
	h.expectTitle("Presets")
	h.expectNot("Rename preset", "NOTES")
	if len(f.Triggers()) != 0 {
		t.Fatalf("triggered %+v", f.Triggers())
	}
	h.key("d")
	h.expect("Remove old/job from preset legacy? y/n")
	h.key("y")
	h.expectNot("MISSING")
	if got := readFile(t, h.path("presets.toml")); strings.Contains(got, "old/job") {
		t.Fatalf("legacy left:\n%s", got)
	}
}

func TestPresetsScreenHelp(t *testing.T) {
	h, _ := presetsScreenHarness(t)
	h.expect("space select", "d remove", "r rename", "t trigger", "e edit")
	h.key("?")
	h.expect("Preset", "rename", "remove", "edit values")
}
