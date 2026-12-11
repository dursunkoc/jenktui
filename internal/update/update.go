// Package update finds out whether a newer jenktui release exists, at most
// once a day. It asks GitHub for the latest release, compares its tag with
// the running version, and suggests the upgrade command for the way jenktui
// was installed. No UI code: main.go turns the result into a message.
package update

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// LatestURL is GitHub's API for the latest (non-pre-release) release.
const LatestURL = "https://api.github.com/repos/dursunkoc/jenktui/releases/latest"

// ReleasesURL is the page a user without another upgrade command is sent to.
const ReleasesURL = "https://github.com/dursunkoc/jenktui/releases/latest"

// Timeout bounds the whole request: the check runs in the background and is
// dropped when GitHub does not answer quickly.
const Timeout = 5 * time.Second

// StateFile is the file in the config directory that remembers the day of
// the last successful check.
const StateFile = "update-check"

// Result is what a check found.
type Result struct {
	Latest string // the latest release, such as "v0.6.0"
	Newer  bool   // Latest is newer than the running version
}

// Checker runs the check. Its zero value is not usable: build it with New.
type Checker struct {
	URL       string       // the latest-release API; LatestURL in production
	Client    *http.Client // nil means http.DefaultClient (which honours proxy variables)
	StatePath string       // where the day of the last check is kept
	Now       func() time.Time
}

// New returns a Checker for production that keeps its state in dir.
func New(dir string) Checker {
	return Checker{URL: LatestURL, StatePath: filepath.Join(dir, StateFile), Now: time.Now}
}

// Due reports whether no check has succeeded yet today (local time).
func (c Checker) Due() bool {
	b, err := os.ReadFile(c.StatePath)
	if err != nil {
		return true
	}
	return strings.TrimSpace(string(b)) != c.today()
}

func (c Checker) today() string { return c.Now().Format(time.DateOnly) }

// Check asks for the latest release and compares it with current, then
// records today as checked. A failed request records nothing, so the next
// start tries again.
func (c Checker) Check(ctx context.Context, current string) (Result, error) {
	latest, err := c.latest(ctx)
	if err != nil {
		return Result{}, err
	}
	if err := writeFile(c.StatePath, []byte(c.today()+"\n")); err != nil {
		return Result{}, err
	}
	return Result{Latest: latest, Newer: Newer(latest, current)}, nil
}

func (c Checker) latest(ctx context.Context) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, Timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.URL, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	hc := c.Client
	if hc == nil {
		hc = http.DefaultClient
	}
	resp, err := hc.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("latest release: %s", resp.Status)
	}
	var body struct {
		TagName string `json:"tag_name"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(nil, resp.Body, 1<<20)).Decode(&body); err != nil {
		return "", fmt.Errorf("latest release: %w", err)
	}
	if _, ok := parse(body.TagName); !ok {
		return "", fmt.Errorf("latest release: unexpected tag %q", body.TagName)
	}
	return body.TagName, nil
}

// Released reports whether v is a release version (such as v0.5.0), the only
// kind a check compares: "dev" and pre-releases are never told to upgrade.
func Released(v string) bool {
	_, ok := parse(v)
	return ok && !strings.Contains(v, "-")
}

// Newer reports whether latest is a higher release than current. Either
// side that is not a version (such as "dev") makes it false.
func Newer(latest, current string) bool {
	l, ok1 := parse(latest)
	c, ok2 := parse(current)
	if !ok1 || !ok2 {
		return false
	}
	for i := range l {
		if l[i] != c[i] {
			return l[i] > c[i]
		}
	}
	return false
}

// parse reads vMAJOR.MINOR.PATCH, ignoring a -suffix or +suffix.
func parse(v string) ([3]int, bool) {
	var out [3]int
	v, ok := strings.CutPrefix(strings.TrimSpace(v), "v")
	if !ok {
		return out, false
	}
	if i := strings.IndexAny(v, "-+"); i >= 0 {
		v = v[:i]
	}
	parts := strings.Split(v, ".")
	if len(parts) != 3 {
		return out, false
	}
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 {
			return out, false
		}
		out[i] = n
	}
	return out, true
}

// Hint returns the command that upgrades the binary at exe, guessed from
// where it lives: Homebrew, go install, the install script, or the releases
// page on Windows and anywhere else.
func Hint(exe, goos string) string {
	p := filepath.ToSlash(exe)
	switch {
	case strings.Contains(p, "/Cellar/") || strings.Contains(p, "/homebrew/") || strings.Contains(p, "/linuxbrew/"):
		return "brew update && brew upgrade jenktui"
	case strings.Contains(p, "/go/bin/"):
		return "go install github.com/dursunkoc/jenktui@latest"
	case goos == "windows":
		return ReleasesURL
	case strings.HasSuffix(p, "/usr/local/bin/jenktui") || strings.HasSuffix(p, "/.local/bin/jenktui"):
		return "curl -fsSL https://raw.githubusercontent.com/dursunkoc/jenktui/main/install.sh | sh"
	}
	return ReleasesURL
}

// HintForThisBinary is Hint for the running executable.
func HintForThisBinary() string {
	exe, err := os.Executable()
	if err != nil {
		return ReleasesURL
	}
	if r, err := filepath.EvalSymlinks(exe); err == nil {
		exe = r
	}
	return Hint(exe, runtime.GOOS)
}

func writeFile(path string, b []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
