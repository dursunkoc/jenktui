package entry

import (
	"errors"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
	"github.com/dursunkoc/jenktui/internal/jenkins/jenkinstest"
	"github.com/dursunkoc/jenktui/internal/ui/core"
)

// The token never shows: not in any View, not in any error text.

const distinctToken = "Zq9-DISTINCT-token-7Xw"

// view returns what a screen shows, ANSI removed.
func view(s core.Screen) string { return ansi.Strip(s.View()) }

// driveSeeing runs cmd like drive and returns every View and every error text
// seen on the way, the final Replace's screen included.
func driveSeeing(t *testing.T, s core.Screen, cmd tea.Cmd) string {
	t.Helper()
	var seen strings.Builder
	for i := 0; i < 6 && cmd != nil; i++ {
		msg := runCmd(cmd)
		switch m := msg.(type) {
		case core.Replace:
			seen.WriteString(view(m.Screen))
			return seen.String()
		case loginResult:
			if m.err != nil {
				seen.WriteString(m.err.Error() + "\n")
			}
		case tokenResult:
			if m.err != nil {
				seen.WriteString(m.err.Error() + "\n")
			}
		}
		_, cmd = s.Update(msg)
		seen.WriteString(view(s))
	}
	return seen.String()
}

func TestSplashNeverShowsTheTokenOnSuccessRejectionOrUnreachable(t *testing.T) {
	for name, tc := range map[string]struct {
		accept bool
		url    string
	}{
		"accepted":    {accept: true},
		"rejected":    {},
		"unreachable": {url: "http://127.0.0.1:1"},
	} {
		srv := jenkinstest.New(t)
		if tc.accept {
			srv.SetAuth("me", distinctToken)
		}
		calls := 0
		s, sess, cmd := splashWithCommand(t, srv, Deps{ReadToken: fakeReadToken(tokenResult{token: distinctToken}, &calls)})
		if tc.url != "" {
			sess.Config.JenkinsURL = tc.url
		}
		s.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
		seen := view(s) + driveSeeing(t, s, cmd)
		if strings.Contains(seen, distinctToken) {
			t.Errorf("%s: the token is shown:\n%s", name, seen)
		}
	}
}

func TestLoginNeverShowsTheTokenFromTheCommand(t *testing.T) {
	for name, accept := range map[string]bool{"accepted": true, "rejected": false} {
		srv := jenkinstest.New(t)
		if accept {
			srv.SetAuth("me", distinctToken)
		}
		calls := 0
		l := commandLogin(t, srv, tokenResult{token: distinctToken}, &calls)
		_, cmd := enter(l)
		seen := view(l) + driveSeeing(t, l, cmd) + view(l)
		if strings.Contains(seen, distinctToken) {
			t.Errorf("%s: the token is shown:\n%s", name, seen)
		}
	}
}

func TestLoginNeverShowsATypedTokenInViewOrErrors(t *testing.T) {
	srv := jenkinstest.New(t)
	calls := 0
	l := commandLogin(t, srv, tokenResult{}, &calls)
	s := typeText(l, distinctToken)
	_, cmd := enter(s)
	seen := driveSeeing(t, l, cmd) + view(l)
	if strings.Contains(seen, distinctToken) {
		t.Fatalf("the typed token is shown:\n%s", seen)
	}
}

// ---- Ctrl+C while the command runs ----

func TestSplashQuitsWhenTheCommandIsInterrupted(t *testing.T) {
	srv := jenkinstest.New(t)
	calls := 0
	s, _, _ := splashWithCommand(t, srv, Deps{ReadToken: fakeReadToken(tokenResult{}, &calls)})
	_, cmd := s.Update(TokenInterrupted())
	if _, ok := runCmd(cmd).(core.Quit); !ok {
		t.Fatal("an interrupted command must quit the app from the splash")
	}
}

func TestLoginQuitsWhenTheCommandIsInterrupted(t *testing.T) {
	srv := jenkinstest.New(t)
	calls := 0
	l := commandLogin(t, srv, tokenResult{}, &calls)
	enter(l)
	_, cmd := l.Update(TokenInterrupted())
	if _, ok := runCmd(cmd).(core.Quit); !ok {
		t.Fatal("an interrupted command must quit the app from the login screen")
	}
}

func TestLoginCommandFailureNeverShowsTheToken(t *testing.T) {
	srv := jenkinstest.New(t)
	calls := 0
	l := commandLogin(t, srv, tokenResult{err: errors.New("token_command failed: exit status 1")}, &calls)
	_, cmd := enter(l)
	seen := driveSeeing(t, l, cmd) + view(l)
	if strings.Contains(seen, distinctToken) || !strings.Contains(seen, "exit status 1") {
		t.Fatalf("seen:\n%s", seen)
	}
}
