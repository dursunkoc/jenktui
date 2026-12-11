package update

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestNewer(t *testing.T) {
	for _, tc := range []struct {
		latest, current string
		want            bool
	}{
		{"v0.6.0", "v0.5.0", true},
		{"v0.5.1", "v0.5.0", true},
		{"v1.0.0", "v0.9.9", true},
		{"v1.0.0", "v0.6.1", true},  // the 1.0.0 upgrade
		{"v1.0.1", "v1.0.0", true},  // and the first patch after it
		{"v1.0.0", "v1.0.0", false}, // up to date
		{"v0.6.1", "v1.0.0", false}, // never "upgrade" backwards
		{"v0.10.0", "v0.9.0", true}, // numbers, not text
		{"v0.5.0", "v0.5.0", false},
		{"v0.4.0", "v0.5.0", false},
		{"v0.6.0", "dev", false},
		{"nonsense", "v0.5.0", false},
		{"v0.6.0", "v0.6.0-rc1", false},
	} {
		if got := Newer(tc.latest, tc.current); got != tc.want {
			t.Errorf("Newer(%q, %q) = %v, want %v", tc.latest, tc.current, got, tc.want)
		}
	}
}

func TestReleased(t *testing.T) {
	for v, want := range map[string]bool{"v0.5.0": true, "v1.0.0": true, "v1.0.0-rc1": false, "dev": false, "v0.5.0-rc1": false, "0.5.0": false, "": false} {
		if got := Released(v); got != want {
			t.Errorf("Released(%q) = %v", v, got)
		}
	}
}

func TestHint(t *testing.T) {
	for _, tc := range []struct{ exe, goos, want string }{
		{"/opt/homebrew/Cellar/jenktui/0.5.0/bin/jenktui", "darwin", "brew update && brew upgrade jenktui"},
		{"/usr/local/Cellar/jenktui/0.5.0/bin/jenktui", "darwin", "brew update && brew upgrade jenktui"},
		{"/home/linuxbrew/.linuxbrew/Cellar/jenktui/0.5.0/bin/jenktui", "linux", "brew update && brew upgrade jenktui"},
		{"/home/me/go/bin/jenktui", "linux", "go install github.com/dursunkoc/jenktui@latest"},
		{"/usr/local/bin/jenktui", "linux", "curl -fsSL https://raw.githubusercontent.com/dursunkoc/jenktui/main/install.sh | sh"},
		{"/home/me/.local/bin/jenktui", "linux", "curl -fsSL https://raw.githubusercontent.com/dursunkoc/jenktui/main/install.sh | sh"},
		{`C:\Users\me\AppData\Local\Programs\jenktui\jenktui.exe`, "windows", ReleasesURL},
		{"/opt/tools/jenktui", "linux", ReleasesURL},
	} {
		if got := Hint(tc.exe, tc.goos); got != tc.want {
			t.Errorf("Hint(%q) = %q, want %q", tc.exe, got, tc.want)
		}
	}
}

func checker(t *testing.T, h http.HandlerFunc, now time.Time) (Checker, *int) {
	t.Helper()
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		h(w, r)
	}))
	t.Cleanup(srv.Close)
	return Checker{URL: srv.URL, StatePath: filepath.Join(t.TempDir(), "sub", StateFile), Now: func() time.Time { return now }}, &calls
}

func latest(tag string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(`{"tag_name":"` + tag + `","name":"x"}`)) }
}

// The first check of the day asks GitHub and records the day; later starts
// that day are not due; the next day is.
func TestCheckOncePerDay(t *testing.T) {
	day := time.Date(2026, 12, 9, 9, 0, 0, 0, time.Local)
	c, calls := checker(t, latest("v0.6.0"), day)
	if !c.Due() {
		t.Fatal("first start not due")
	}
	r, err := c.Check(context.Background(), "v0.5.0")
	if err != nil || !r.Newer || r.Latest != "v0.6.0" || *calls != 1 {
		t.Fatalf("Check = %+v, %v (calls %d)", r, err, *calls)
	}
	if c.Due() {
		t.Fatal("still due after today's check")
	}
	c.Now = func() time.Time { return day.Add(24 * time.Hour) }
	if !c.Due() {
		t.Fatal("not due the next day")
	}
}

func TestCheckUpToDate(t *testing.T) {
	c, _ := checker(t, latest("v0.5.0"), time.Now())
	r, err := c.Check(context.Background(), "v0.5.0")
	if err != nil || r.Newer {
		t.Fatalf("Check = %+v, %v", r, err)
	}
}

// A failed request records nothing, so the next start tries again.
func TestCheckFailureStaysDue(t *testing.T) {
	for name, h := range map[string]http.HandlerFunc{
		"rate limited": func(w http.ResponseWriter, r *http.Request) { http.Error(w, "limit", http.StatusForbidden) },
		"bad body":     func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("<html>")) },
		"bad tag":      latest("latest"),
	} {
		c, _ := checker(t, h, time.Now())
		if _, err := c.Check(context.Background(), "v0.5.0"); err == nil {
			t.Errorf("%s: no error", name)
		}
		if _, err := os.Stat(c.StatePath); !os.IsNotExist(err) {
			t.Errorf("%s: state written after a failure", name)
		}
		if !c.Due() {
			t.Errorf("%s: not due after a failure", name)
		}
	}
}
