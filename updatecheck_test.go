package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/dursunkoc/jenktui/internal/ui/core"
	"github.com/dursunkoc/jenktui/internal/update"
)

// newerRelease serves v0.6.0 as the latest release and counts requests.
func newerRelease(t *testing.T) (update.Checker, *int) {
	t.Helper()
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.Write([]byte(`{"tag_name":"v0.6.0"}`))
	}))
	t.Cleanup(srv.Close)
	dir := t.TempDir()
	return update.Checker{URL: srv.URL, StatePath: filepath.Join(dir, update.StateFile), Now: time.Now}, &calls
}

func hint() string { return "brew upgrade jenktui" }

func TestUpdateCheckTellsOncePerDay(t *testing.T) {
	c, calls := newerRelease(t)
	cfg := filepath.Join(t.TempDir(), "config.toml") // absent: the check is on
	msg := updateCheck(c, cfg, "v0.5.0", hint)()
	if u, ok := msg.(core.UpdateAvailable); !ok || u.Latest != "v0.6.0" || u.Hint != "brew upgrade jenktui" {
		t.Fatalf("first start: %#v", msg)
	}
	if msg := updateCheck(c, cfg, "v0.5.0", hint)(); msg != nil || *calls != 1 {
		t.Fatalf("second start the same day: %#v (calls %d)", msg, *calls)
	}
}

func TestUpdateCheckOff(t *testing.T) {
	c, calls := newerRelease(t)
	cfg := filepath.Join(t.TempDir(), "config.toml")
	if err := os.WriteFile(cfg, []byte("jenkins_url = \"https://j.example\"\nupdate_check = false\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if msg := updateCheck(c, cfg, "v0.5.0", hint)(); msg != nil || *calls != 0 {
		t.Fatalf("update_check = false: %#v (calls %d)", msg, *calls)
	}
}

func TestUpdateCheckSkipsDevAndLatest(t *testing.T) {
	c, calls := newerRelease(t)
	cfg := filepath.Join(t.TempDir(), "config.toml")
	if cmd := updateCheck(c, cfg, "dev", hint); cmd != nil {
		t.Fatal("dev build checks for updates")
	}
	if msg := updateCheck(c, cfg, "v0.6.0", hint)(); msg != nil || *calls != 1 {
		t.Fatalf("already latest: %#v (calls %d)", msg, *calls)
	}
}
