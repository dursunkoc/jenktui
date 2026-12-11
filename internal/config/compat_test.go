package config

// Compatibility guard for the 1.0 stability promise (docs/STABILITY.md).
// The fixtures in testdata/v0.6.1 are the file formats as v0.6.1 wrote and
// documented them. A file written by any 1.x release must stay readable by
// every later one, so these tests must keep passing unchanged.

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

const compatDir = "testdata/v0.6.1"

func fixture(t *testing.T, name string) string {
	t.Helper()
	return filepath.Join(compatDir, name)
}

func TestCompatConfigAllKeys(t *testing.T) {
	c, err := Load(fixture(t, "config.toml"))
	if err != nil {
		t.Fatal(err)
	}
	if c.JenkinsURL != "https://jenkins.example.com" || c.ParentJob != "team" ||
		c.Username != "me" || c.CACert != "/etc/ssl/internal-ca.pem" || !c.InsecureSkipVerify {
		t.Fatalf("scalar keys: %+v", c)
	}
	if !reflect.DeepEqual(c.BranchFilter, []string{"main", "release/*"}) {
		t.Fatalf("branch_filter: %v", c.BranchFilter)
	}
	if c.NotifyMode() != NotifyAll {
		t.Fatalf("notify: %q", c.NotifyMode())
	}
	if c.UpdateCheckOn() {
		t.Fatal("update_check = false must turn the check off")
	}
	cmd, ok := c.TokenCmd()
	if !ok || !reflect.DeepEqual(c.TokenCommand, []any{"secret-tool", "lookup", "service", "jenkins"}) {
		t.Fatalf("token_command: %#v ok=%v cmd=%+v", c.TokenCommand, ok, cmd)
	}
}

func TestCompatConfigDefaults(t *testing.T) {
	c, err := Load(fixture(t, "config-minimal.toml"))
	if err != nil {
		t.Fatal(err)
	}
	if c.JenkinsURL != "http://localhost:8080" || c.ParentJob != "" || c.Username != "" ||
		c.CACert != "" || c.InsecureSkipVerify || len(c.BranchFilter) != 0 || c.TokenCommand != nil {
		t.Fatalf("defaults: %+v", c)
	}
	if c.NotifyMode() != NotifyFailures || !c.UpdateCheckOn() {
		t.Fatalf("notify %q, update check on %v", c.NotifyMode(), c.UpdateCheckOn())
	}
	if _, ok := c.TokenCmd(); ok {
		t.Fatal("token_command unset must report ok=false")
	}
}

func TestCompatConfigTokenCommandString(t *testing.T) {
	c, err := Load(fixture(t, "config-token-string.toml"))
	if err != nil {
		t.Fatal(err)
	}
	if c.TokenCommand != "pass show jenkins/token" {
		t.Fatalf("token_command: %#v", c.TokenCommand)
	}
	if _, ok := c.TokenCmd(); !ok {
		t.Fatal("string token_command must parse")
	}
}

// Unknown keys and tables are ignored, so a file written by a later 1.x
// release (which may add keys) still loads here.
func TestCompatConfigIgnoresUnknownKeys(t *testing.T) {
	c, err := Load(fixture(t, "config-unknown-keys.toml"))
	if err != nil {
		t.Fatal(err)
	}
	if c.JenkinsURL != "https://jenkins.example.com" || c.NotifyMode() != NotifyOff {
		t.Fatalf("known keys: %+v", c)
	}
}

func TestCompatConfigRoundTrip(t *testing.T) {
	for _, f := range []string{"config.toml", "config-minimal.toml", "config-token-string.toml"} {
		t.Run(f, func(t *testing.T) {
			a, err := Load(fixture(t, f))
			if err != nil {
				t.Fatal(err)
			}
			out := filepath.Join(t.TempDir(), "config.toml")
			if err := Save(out, a); err != nil {
				t.Fatal(err)
			}
			b, err := Load(out)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(a, b) {
				t.Fatalf("round trip changed the config:\n%+v\n%+v", a, b)
			}
		})
	}
}

func wantCollections() *Collections {
	return &Collections{Items: []Collection{
		{Name: "nightly", Jobs: []string{"team/api/build", "team/web/build"}},
		{Name: "backend", Jobs: []string{"team/api/deploy"}, Folders: []Collection{
			{Name: "develop", Jobs: []string{"team/app/feature%2Fx", "team/app/release%2F1.0"}, Folders: []Collection{
				{Name: "hotfixes", Jobs: []string{"team/app/hotfix%2Fy"}},
			}},
		}},
	}}
}

func TestCompatCollections(t *testing.T) {
	cs, err := LoadCollections(fixture(t, "collections.toml"))
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(cs, wantCollections()) {
		t.Fatalf("collections:\n%+v", cs)
	}
	// Job keys keep the URL-encoded branch name.
	if got := cs.Get("backend/develop/hotfixes").Jobs; !reflect.DeepEqual(got, []string{"team/app/hotfix%2Fy"}) {
		t.Fatalf("encoded key: %v", got)
	}
}

func TestCompatCollectionsRoundTrip(t *testing.T) {
	cs, err := LoadCollections(fixture(t, "collections.toml"))
	if err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(t.TempDir(), "collections.toml")
	if err := SaveCollections(out, cs); err != nil {
		t.Fatal(err)
	}
	again, err := LoadCollections(out)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(again, wantCollections()) {
		t.Fatalf("round trip changed the collections:\n%+v", again)
	}
}

func TestCompatPresets(t *testing.T) {
	p := PresetFile{Path: fixture(t, "presets.toml")}
	all, err := p.ListAll()
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]map[string]map[string]string{
		"team/api/deploy":      {"staging deploy": {"ENV": "staging", "DRY_RUN": "false"}},
		"team/app/feature%2Fx": {"smoke": {"SUITE": "smoke"}},
	}
	if !reflect.DeepEqual(all, want) {
		t.Fatalf("presets: %v", all)
	}
	lu, err := p.LastUsed([]string{"team/api/deploy", "team/app/feature%2Fx"})
	if err != nil {
		t.Fatal(err)
	}
	at := time.Date(2026, 12, 1, 9, 30, 0, 0, time.UTC)
	if len(lu) != 1 || !lu["team/api/deploy"]["staging deploy"].Equal(at) {
		t.Fatalf("last_used: %v", lu)
	}
}

func TestCompatPresetsRoundTrip(t *testing.T) {
	b, err := os.ReadFile(fixture(t, "presets.toml"))
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "presets.toml")
	if err := os.WriteFile(path, b, 0o600); err != nil {
		t.Fatal(err)
	}
	p := PresetFile{Path: path}
	before, _ := p.ListAll()
	// Rewrite the file through the app's own writer (a no-change rename to
	// the same name rewrites nothing, so save an existing preset again).
	if err := p.Save("smoke", map[string]map[string]string{"team/app/feature%2Fx": {"SUITE": "smoke"}}); err != nil {
		t.Fatal(err)
	}
	after, err := p.ListAll()
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(before, after) {
		t.Fatalf("rewrite changed the presets:\n%v\n%v", before, after)
	}
	lu, _ := p.LastUsed([]string{"team/api/deploy"})
	if lu["team/api/deploy"]["staging deploy"].IsZero() {
		t.Fatal("last_used lost by the rewrite")
	}
}
