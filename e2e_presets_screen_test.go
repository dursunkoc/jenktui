package main

import (
	"testing"

	"github.com/dursunkoc/jenktui/internal/jenkins/jenkinstest"
)

// screenPresets holds three presets of team/api/deploy (prod, dev, nightly),
// one of team/web/build (nightly, so nightly spans two jobs) and one of a job
// the catalog does not have (legacy). The closed tree is dev, legacy,
// nightly, prod.
const screenPresets = twoPresets + `
[[preset]]
job = "team/api/deploy"
name = "nightly"

[preset.values]
ENV = "nightly"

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
