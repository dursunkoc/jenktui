package entry

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/dursunkoc/jenktui/internal/config"
	"github.com/dursunkoc/jenktui/internal/jenkins"
	"github.com/dursunkoc/jenktui/internal/jenkins/jenkinstest"
	"github.com/dursunkoc/jenktui/internal/ui/core"
)

func runCmd(c tea.Cmd) tea.Msg {
	if c == nil {
		return nil
	}
	return c()
}

func typeText(s core.Screen, text string) core.Screen {
	for _, r := range text {
		s, _ = s.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
	}
	return s
}

func enter(s core.Screen) (core.Screen, tea.Cmd) { return s.Update(tea.KeyMsg{Type: tea.KeyEnter}) }

func writeCfg(t *testing.T, dir, body string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, "config.toml"), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestSplashStateMachine(t *testing.T) {
	srv := jenkinstest.New(t)
	dir := t.TempDir()
	writeCfg(t, dir, `jenkins_url = "`+srv.URL+`"`+"\nusername = \"me\"\n")
	sess := &core.Session{}
	s := NewSplash(sess, Deps{ConfigDir: dir, MinSplash: time.Second})

	res := s.check()
	// check finishes before animation: must wait.
	_, cmd := s.Update(res)
	if cmd != nil {
		t.Fatal("must not advance before animation is done")
	}
	// Any key skips animation, then advances to login.
	_, cmd = s.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'x'}})
	rep, ok := runCmd(cmd).(core.Replace)
	if !ok {
		t.Fatalf("want Replace, got %T", runCmd(cmd))
	}
	if _, ok := rep.Screen.(*Login); !ok {
		t.Fatalf("want Login, got %T", rep.Screen)
	}
	if sess.Config.JenkinsURL != srv.URL {
		t.Fatal("session config not set")
	}
}

func TestSplashSkipDoesNotSkipCheck(t *testing.T) {
	srv := jenkinstest.New(t)
	dir := t.TempDir()
	writeCfg(t, dir, `jenkins_url = "`+srv.URL+`"`)
	s := NewSplash(&core.Session{}, Deps{ConfigDir: dir})
	_, cmd := s.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if cmd != nil {
		t.Fatal("skip alone must not advance: check not done")
	}
	_, cmd = s.Update(s.check())
	if _, ok := runCmd(cmd).(core.Replace); !ok {
		t.Fatal("expected Replace after check done")
	}
}

func TestSplashTicksFinishAnimation(t *testing.T) {
	srv := jenkinstest.New(t)
	dir := t.TempDir()
	writeCfg(t, dir, `jenkins_url = "`+srv.URL+`"`)
	s := NewSplash(&core.Session{}, Deps{ConfigDir: dir, MinSplash: 3 * tickInterval})
	s.Update(s.check())
	var cmd tea.Cmd
	for i := 0; i < 3; i++ {
		_, cmd = s.Update(splashTick{})
	}
	if _, ok := runCmd(cmd).(core.Replace); !ok {
		t.Fatal("expected Replace once min duration elapsed")
	}
}

func TestSplashMissingConfigGoesToSetup(t *testing.T) {
	s := NewSplash(&core.Session{}, Deps{ConfigDir: t.TempDir(), MinSplash: tickInterval})
	s.Update(s.check())
	_, cmd := s.Update(splashTick{})
	rep, _ := runCmd(cmd).(core.Replace)
	if _, ok := rep.Screen.(*Setup); !ok {
		t.Fatalf("want Setup, got %T", rep.Screen)
	}
}

func TestSplashInvalidConfigShowsError(t *testing.T) {
	dir := t.TempDir()
	writeCfg(t, dir, `jenkins_url = "ftp://nope"`)
	s := NewSplash(&core.Session{}, Deps{ConfigDir: dir, MinSplash: tickInterval})
	s.Update(s.check())
	_, cmd := s.Update(splashTick{})
	if cmd != nil || s.phase != phaseConfigErr {
		t.Fatalf("want config error phase, got %v", s.phase)
	}
	s.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	if v := s.View(); !strings.Contains(v, "Invalid configuration") || !strings.Contains(v, "http(s)") {
		t.Fatalf("view:\n%s", v)
	}
}

func TestSplashUnreachable(t *testing.T) {
	dir := t.TempDir()
	writeCfg(t, dir, `jenkins_url = "http://127.0.0.1:1"`)
	s := NewSplash(&core.Session{}, Deps{ConfigDir: dir, MinSplash: tickInterval})
	s.Update(s.check())
	s.Update(splashTick{})
	if s.phase != phaseUnreachable || !errors.Is(s.err, jenkins.ErrNetwork) {
		t.Fatalf("phase=%v err=%v", s.phase, s.err)
	}
	_, cmd := s.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'r'}})
	if cmd == nil || s.phase != phaseChecking {
		t.Fatal("r should retry")
	}
}

func TestFirstRunSetupWritesConfig(t *testing.T) {
	srv := jenkinstest.New(t)
	dir := t.TempDir()
	t.Setenv("JENKTUI_CONFIG_DIR", dir)
	d, err := config.Dir()
	if err != nil || d != dir {
		t.Fatalf("config dir %q %v", d, err)
	}
	sess := &core.Session{}
	var s core.Screen = NewSetup(sess, Deps{ConfigDir: d})

	// invalid URL: error, nothing written
	s = typeText(s, "ftp://bad")
	s, _ = enter(s)
	s, cmd := enter(s)
	if cmd != nil || !strings.Contains(s.(*Setup).errMsg, "http(s)") {
		t.Fatalf("expected validation error, got %q", s.(*Setup).errMsg)
	}
	if _, err := os.Stat(filepath.Join(d, "config.toml")); err == nil {
		t.Fatal("config must not be written when invalid")
	}

	// fix URL, add parent
	st := s.(*Setup)
	st.url.SetValue(srv.URL + "/")
	s = typeText(s, "/team/app/")
	s, cmd = enter(s)
	if cmd == nil {
		t.Fatal("expected reachability cmd")
	}
	cfg, err := config.Load(filepath.Join(d, "config.toml"))
	if err != nil || cfg.JenkinsURL != srv.URL || cfg.ParentJob != "team/app" {
		t.Fatalf("saved cfg %+v %v", cfg, err)
	}
	_, cmd = s.Update(runCmd(cmd))
	rep, ok := runCmd(cmd).(core.Replace)
	if !ok {
		t.Fatal("expected Replace to Login")
	}
	if _, ok := rep.Screen.(*Login); !ok {
		t.Fatalf("want Login got %T", rep.Screen)
	}
	if sess.Config.ParentJob != "team/app" {
		t.Fatal("session config not updated")
	}
}

func newLogin(t *testing.T, cfg config.Config) (*Login, *core.Session) {
	sess := &core.Session{Config: cfg}
	return NewLogin(sess, Deps{ConfigDir: t.TempDir()}), sess
}

func TestLoginValidationAndPrefill(t *testing.T) {
	l, _ := newLogin(t, config.Config{JenkinsURL: "http://x", Username: "me"})
	if l.user.Value() != "me" || l.focus != 1 {
		t.Fatal("username should be prefilled and token focused")
	}
	_, cmd := enter(l)
	if cmd != nil || l.msg != "password or API token is required" {
		t.Fatalf("msg=%q", l.msg)
	}
	l.user.SetValue("")
	l.token.SetValue("x")
	if _, cmd = l.submit(); cmd != nil || l.msg != "username is required" {
		t.Fatalf("msg=%q", l.msg)
	}
	if l.token.EchoMode != textinput.EchoPassword {
		t.Fatal("token must be masked")
	}
	// a password works as well as an API token, and the label must say so;
	// where the secret goes is told in a note at the bottom of the box.
	l.Update(tea.WindowSizeMsg{Width: 100, Height: 40})
	rows := strings.Split(ansi.Strip(l.View()), "\n")
	text := strings.Join(rows, "\n")
	if !strings.Contains(text, "│ Password or API token ") || strings.Contains(text, "(kept in memory") {
		t.Fatalf("label:\n%s", text)
	}
	// the note is the last thing in the box, under a rule, after the fields.
	label, rule, note := -1, -1, -1
	for i, r := range rows {
		switch {
		case strings.Contains(r, "Password or API token"):
			label = i
		case strings.Contains(r, "│ ───"):
			rule = i
		case strings.Contains(r, "Your password"):
			note = i
		}
	}
	if !(label >= 0 && label < rule && rule+1 == note) {
		t.Fatalf("note should come right under a rule, after the fields:\n%s", text)
	}
	var words []string
	for _, r := range rows[note:] {
		if strings.Contains(r, "╰") {
			break // the box ends right after the note
		}
		words = append(words, strings.Fields(strings.Trim(r, " │"))...)
	}
	if got := strings.Join(words, " "); got != memoryNote {
		t.Fatalf("note text = %q", got)
	}
}

func TestLoginSuccessSetsClient(t *testing.T) {
	srv := jenkinstest.New(t)
	l, sess := newLogin(t, config.Config{JenkinsURL: srv.URL, Username: "me"})
	var s core.Screen = typeText(l, srv.Token())
	s, cmd := enter(s)
	msg := runCmd(cmd)
	_, cmd = s.Update(msg)
	rep, ok := runCmd(cmd).(core.Replace)
	if !ok {
		t.Fatalf("want Replace, got %T", msg)
	}
	if _, ok := rep.Screen.(*Menu); !ok {
		t.Fatalf("want Menu got %T", rep.Screen)
	}
	if _, ok := sess.Client.(*jenkins.Client); !ok {
		t.Fatalf("Client = %T", sess.Client)
	}
}

func TestLoginErrorMapping(t *testing.T) {
	srv := jenkinstest.New(t)
	l, sess := newLogin(t, config.Config{JenkinsURL: srv.URL, Username: "me"})
	var s core.Screen = typeText(l, "wrong")
	s, cmd := enter(s)
	s.Update(runCmd(cmd))
	if !errors.Is(l.err, jenkins.ErrAuth) || sess.Client != nil {
		t.Fatalf("err=%v client=%v", l.err, sess.Client)
	}
	l.Update(tea.WindowSizeMsg{Width: 100, Height: 40})
	if v := l.View(); !strings.Contains(v, "Authentication failed") || !strings.Contains(v, "API token") {
		t.Fatalf("view:\n%s", v)
	}

	l2, _ := newLogin(t, config.Config{JenkinsURL: "http://127.0.0.1:1", Username: "me"})
	l2.token.SetValue("t")
	_, cmd = l2.submit()
	l2.Update(runCmd(cmd))
	if !errors.Is(l2.err, jenkins.ErrNetwork) {
		t.Fatalf("err=%v", l2.err)
	}
}

func TestErrHints(t *testing.T) {
	if h := errHint(jenkins.ErrTLS); !strings.Contains(h, "ca_cert") || !strings.Contains(h, "insecure_skip_verify") {
		t.Fatal(h)
	}
	if !strings.Contains(errHint(jenkins.ErrNetwork), "jenkins_url") {
		t.Fatal("network hint")
	}
	if !strings.Contains(errHint(jenkins.ErrAuth), "token") {
		t.Fatal("auth hint")
	}
}

func TestMenuNavigation(t *testing.T) {
	sess := &core.Session{}
	custom := &notice{title: "custom", th: core.NewTheme()}
	m := NewMenu(sess, Deps{
		Catalog: func(*core.Session) core.Screen { return custom },
	}, "Me")
	_, cmd := enter(m)
	p := runCmd(cmd).(core.Push)
	if p.Screen.Title() != "Collections" {
		t.Fatal("default placeholder expected")
	}
	if !strings.Contains(p.Screen.View(), "coming soon") {
		t.Fatal("notice text")
	}
	m.Update(tea.KeyMsg{Type: tea.KeyDown})
	_, cmd = enter(m)
	if runCmd(cmd).(core.Push).Screen != core.Screen(custom) {
		t.Fatal("injected factory not used")
	}
	if len(menuItems) != 5 || menuItems[2] != "Overview" || menuItems[3] != "Presets" || menuItems[4] != "Quit" {
		t.Fatalf("menu entries: %v", menuItems)
	}
	m.Update(tea.KeyMsg{Type: tea.KeyDown})
	_, cmd = enter(m)
	if p := runCmd(cmd).(core.Push); p.Screen.Title() != "Overview" {
		t.Fatal("Overview placeholder expected")
	}
	m.Update(tea.KeyMsg{Type: tea.KeyDown})
	_, cmd = enter(m)
	if p := runCmd(cmd).(core.Push); p.Screen.Title() != "Presets" {
		t.Fatal("Presets placeholder expected")
	}
	m.Update(tea.KeyMsg{Type: tea.KeyDown})
	_, cmd = enter(m)
	if _, ok := runCmd(cmd).(core.Quit); !ok {
		t.Fatal("Quit item")
	}
}

func TestRouterIntegration(t *testing.T) {
	sess := &core.Session{}
	r := core.NewRouter(sess, NewSplash(sess, Deps{ConfigDir: t.TempDir()}))
	r.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	if v := r.View(); !strings.Contains(v, "checking") || !strings.Contains(v, "Jenkins Terminal User Interface") {
		t.Fatalf("splash view:\n%s", v)
	}
}

// The logo lines and the tagline must share one centre: every logo line
// starts in the same column and the tagline is centred under the logo.
func TestSplashLogoAndTaglineAligned(t *testing.T) {
	w := lipgloss.Width(logo[0])
	for i, line := range logo {
		if lipgloss.Width(line) != w {
			t.Fatalf("logo line %d is %d wide, line 0 is %d", i, lipgloss.Width(line), w)
		}
	}
	for _, termW := range []int{60, 61, 80, 121} {
		s := NewSplash(&core.Session{}, Deps{ConfigDir: t.TempDir()})
		s.Update(tea.WindowSizeMsg{Width: termW, Height: 24})
		rows := strings.Split(ansi.Strip(s.View()), "\n")
		start := -1
		for i, l := range logo {
			col := -1
			for _, r := range rows {
				if c := strings.Index(r, l); c >= 0 {
					col = c
					break
				}
			}
			if col < 0 {
				t.Fatalf("width %d: logo line %d not found:\n%s", termW, i, strings.Join(rows, "\n"))
			}
			if start < 0 {
				start = col
			} else if col != start {
				t.Fatalf("width %d: logo line %d starts at %d, line 0 at %d", termW, i, col, start)
			}
		}
		col := -1
		for _, r := range rows {
			if c := strings.Index(r, tagline); c >= 0 {
				col = c
			}
		}
		if want := start + (w-lipgloss.Width(tagline)+1)/2; col != want {
			t.Fatalf("width %d: tagline starts at %d, want %d (centred under the logo)", termW, col, want)
		}
	}
}

func startMenu(name string) (*Menu, *core.Session) {
	sess := &core.Session{StartCollection: name}
	m := NewMenu(sess, Deps{OpenCollection: func(*core.Session, string) tea.Cmd { return nil }}, "Me")
	m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	return m, sess
}

func TestMenuShowsOpeningNoticeAndClearsStartCollection(t *testing.T) {
	m, sess := startMenu("Nightly")
	m.Init()
	if sess.StartCollection != "" {
		t.Fatal("StartCollection not cleared")
	}
	if !strings.Contains(ansi.Strip(m.View()), "opening Nightly…") {
		t.Fatalf("no opening notice:\n%s", m.View())
	}
}

func TestStartReplyPushesItsScreenWhenNoKeyWasPressed(t *testing.T) {
	m, _ := startMenu("N")
	m.Init()
	target := &notice{title: "target", th: core.NewTheme()}
	_, cmd := m.Update(Start{Screen: func() core.Screen { return target }})
	if p, ok := runCmd(cmd).(core.Push); !ok || p.Screen != core.Screen(target) {
		t.Fatalf("cmd = %v", runCmd(cmd))
	}
}

func TestStartReplyAfterAKeyPressIsNotPushed(t *testing.T) {
	m, _ := startMenu("N")
	m.Init()
	m.Update(tea.KeyMsg{Type: tea.KeyDown})
	called := false
	_, cmd := m.Update(Start{Screen: func() core.Screen { called = true; return nil }})
	if called || cmd != nil {
		t.Fatalf("a late Start pushed a screen (called=%v)", called)
	}
	if strings.Contains(ansi.Strip(m.View()), "opening") {
		t.Fatal("the opening notice stays after a key")
	}
	// An error notice is still shown.
	m.Update(Start{Notice: "no Collection named \"N\""})
	if !strings.Contains(ansi.Strip(m.View()), "no Collection named") {
		t.Fatal("notice not shown")
	}
}

func TestMenuNoticeIsCutToTheBox(t *testing.T) {
	m, _ := startMenu("N")
	m.Init()
	m.Update(Start{Notice: "cannot read Collections: " + strings.Repeat("x", 200)})
	for _, l := range strings.Split(ansi.Strip(m.View()), "\n") {
		if lipgloss.Width(l) > 80 {
			t.Fatalf("line wider than the terminal: %q", l)
		}
	}
	if strings.Contains(ansi.Strip(m.View()), strings.Repeat("x", 100)) {
		t.Fatal("notice not truncated")
	}
}

func TestMenuIsBusyWhileACollectionIsOpening(t *testing.T) {
	m, _ := startMenu("N")
	if m.Busy() {
		t.Fatal("busy before Init")
	}
	m.Init()
	if !m.Busy() {
		t.Fatal("not busy while opening")
	}
	m.Update(tea.KeyMsg{Type: tea.KeyDown}) // a key cancels the push
	if m.Busy() {
		t.Fatal("still busy after a key")
	}
}

func press(s core.Screen, k tea.KeyType) core.Screen {
	s, _ = s.Update(tea.KeyMsg{Type: k})
	return s
}

// loginWith logs in against a fake Jenkins with the given deps and returns
// the menu it lands on.
func loginWith(t *testing.T, cfg config.Config, deps Deps, tick bool, username string) (*Login, *Menu) {
	t.Helper()
	srv := jenkinstest.New(t)
	cfg.JenkinsURL = srv.URL
	sess := &core.Session{Config: cfg}
	l := NewLogin(sess, deps)
	l.user.SetValue(srv.User())
	l.token.SetValue(srv.Token())
	l.setFocus(1)
	if tick {
		l.remember = true
	}
	_, cmd := l.submit()
	_, cmd = l.Update(runCmd(cmd))
	rep, ok := runCmd(cmd).(core.Replace)
	if !ok {
		t.Fatal("login did not succeed")
	}
	return l, rep.Screen.(*Menu)
}

func TestRememberMeBoxStartsUntickedAndToggles(t *testing.T) {
	l, _ := newLogin(t, config.Config{JenkinsURL: "http://x"})
	if l.locked || l.remember {
		t.Fatal("no username: the box must start unticked and unlocked")
	}
	var s core.Screen = l
	s = press(s, tea.KeyTab)
	s = press(s, tea.KeyTab)
	if l.focus != 2 {
		t.Fatalf("focus = %d, want the checkbox", l.focus)
	}
	s = press(s, tea.KeySpace)
	if !l.remember || !strings.Contains(ansi.Strip(l.View()), "[x] Remember me") {
		t.Fatal("space should tick the box")
	}
	press(s, tea.KeySpace)
	if l.remember {
		t.Fatal("space should untick it")
	}
	press(s, tea.KeyTab)
	if l.focus != 0 {
		t.Fatal("tab wraps to the username")
	}
}

func TestRememberMeLockedWhenConfigHasUsername(t *testing.T) {
	l, _ := newLogin(t, config.Config{JenkinsURL: "http://x", Username: "me"})
	if !l.locked || !l.remember {
		t.Fatal("a saved username locks the box ticked")
	}
	var s core.Screen = l
	for i := 0; i < 4; i++ {
		s = press(s, tea.KeyTab)
		if l.focus == 2 {
			t.Fatal("tab must skip a locked box")
		}
	}
	l.setFocus(1)
	s, _ = s.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{' '}}) // typed in the password field
	if !l.remember || l.token.Value() != " " {
		t.Fatalf("space in the password field must type, token=%q", l.token.Value())
	}
	text := ansi.Strip(l.View())
	if !strings.Contains(text, "[x] Remember me") || !strings.Contains(text, "Edit the file to forget it") {
		t.Fatalf("locked view:\n%s", text)
	}
	for _, k := range l.Keys() {
		if k.Help().Desc == "remember me" {
			t.Fatal("the space hint must be hidden while locked")
		}
	}
}

func TestRememberMeSavesUsernameAfterGoodLogin(t *testing.T) {
	dir := t.TempDir()
	l, m := loginWith(t, config.Config{}, Deps{ConfigDir: dir}, true, "")
	if m.notice != "" {
		t.Fatalf("notice = %q", m.notice)
	}
	cfg, err := config.Load(filepath.Join(dir, "config.toml"))
	if err != nil || cfg.Username != l.user.Value() || cfg.Username == "" {
		t.Fatalf("saved = %+v, %v", cfg, err)
	}
	if l.sess.Config.Username != cfg.Username {
		t.Fatal("session config not updated")
	}
	b, _ := os.ReadFile(filepath.Join(dir, "config.toml"))
	if strings.Contains(string(b), l.token.Value()) {
		t.Fatal("the password must never be written")
	}
}

func TestRememberMeNotSavedWhenUntickedFailedOrLocked(t *testing.T) {
	calls := 0
	deps := Deps{ConfigDir: t.TempDir(), SaveUsername: func(string) error { calls++; return nil }}
	loginWith(t, config.Config{}, deps, false, "")
	loginWith(t, config.Config{Username: "me"}, deps, true, "")
	if calls != 0 {
		t.Fatalf("SaveUsername called %d times for an unticked or locked login", calls)
	}
	// a failed login writes nothing
	srv := jenkinstest.New(t)
	l := NewLogin(&core.Session{Config: config.Config{JenkinsURL: srv.URL}}, deps)
	l.user.SetValue(srv.User())
	l.token.SetValue("wrong")
	l.remember = true
	_, cmd := l.submit()
	l.Update(runCmd(cmd))
	if calls != 0 {
		t.Fatal("a failed login must not save")
	}
}

func TestRememberMeSaveFailureStillLogsIn(t *testing.T) {
	deps := Deps{ConfigDir: t.TempDir(), SaveUsername: func(string) error { return errors.New("disk full") }}
	_, m := loginWith(t, config.Config{}, deps, true, "")
	if !strings.Contains(m.notice, "Logged in, but the username could not be saved: disk full") {
		t.Fatalf("notice = %q", m.notice)
	}
}

// ---- token_command ----

const fakeSecret = "tkn-SECRET-from-command"

// fakeReadToken is a Deps.ReadToken that starts no process: it yields res
// and counts its calls.
func fakeReadToken(res tokenResult, calls *int) func(config.Config) tea.Cmd {
	return func(config.Config) tea.Cmd {
		*calls++
		return func() tea.Msg { return res }
	}
}

// splashWithCommand writes a config with username and token_command, runs
// the splash's check and animation, and returns the splash with the command
// it returned on advance.
func splashWithCommand(t *testing.T, srv *jenkinstest.Server, deps Deps) (*Splash, *core.Session, tea.Cmd) {
	t.Helper()
	dir := t.TempDir()
	writeCfg(t, dir, `jenkins_url = "`+srv.URL+`"`+"\nusername = \"me\"\ntoken_command = \"print-token\"\n")
	deps.ConfigDir, deps.MinSplash = dir, tickInterval
	sess := &core.Session{}
	s := NewSplash(sess, deps)
	s.Update(s.check())
	_, cmd := s.Update(splashTick{})
	return s, sess, cmd
}

// drive runs a command and feeds its message to the screen until a core
// message (Replace) comes back.
func drive(t *testing.T, s core.Screen, cmd tea.Cmd) tea.Msg {
	t.Helper()
	for i := 0; i < 5 && cmd != nil; i++ {
		msg := runCmd(cmd)
		if r, ok := msg.(core.Replace); ok {
			return r
		}
		_, cmd = s.Update(msg)
	}
	return nil
}

func TestSplashReadsTokenAndLogsInToMenu(t *testing.T) {
	srv := jenkinstest.New(t)
	calls := 0
	s, sess, cmd := splashWithCommand(t, srv, Deps{ReadToken: fakeReadToken(tokenResult{token: srv.Token()}, &calls)})
	if s.phase != phaseToken || calls != 1 {
		t.Fatalf("phase=%v calls=%d", s.phase, calls)
	}
	s.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	if v := ansi.Strip(s.View()); !strings.Contains(v, "reading the token...") {
		t.Fatalf("view:\n%s", v)
	}
	rep, ok := drive(t, s, cmd).(core.Replace)
	if !ok {
		t.Fatal("no Replace")
	}
	if _, ok := rep.Screen.(*Menu); !ok {
		t.Fatalf("want Menu, got %T", rep.Screen)
	}
	if sess.Client == nil {
		t.Fatal("no client")
	}
}

// toLoginScreen drives the splash command chain and returns the Login it
// ends on.
func toLoginScreen(t *testing.T, s *Splash, cmd tea.Cmd) *Login {
	t.Helper()
	rep, ok := drive(t, s, cmd).(core.Replace)
	if !ok {
		t.Fatal("no Replace")
	}
	l, ok := rep.Screen.(*Login)
	if !ok {
		t.Fatalf("want Login, got %T", rep.Screen)
	}
	l.Update(tea.WindowSizeMsg{Width: 100, Height: 40})
	return l
}

func TestSplashCommandFailureOpensLoginWithTheReason(t *testing.T) {
	srv := jenkinstest.New(t)
	calls := 0
	failure := tokenResult{err: errors.New("token_command failed: exit status 1")}
	s, sess, cmd := splashWithCommand(t, srv, Deps{ReadToken: fakeReadToken(failure, &calls)})
	l := toLoginScreen(t, s, cmd)
	v := ansi.Strip(l.View())
	if l.user.Value() != "me" || l.token.Value() != "" || !strings.Contains(v, "token_command failed: exit status 1") {
		t.Fatalf("user=%q view:\n%s", l.user.Value(), v)
	}
	if sess.Client != nil {
		t.Fatal("must not be logged in")
	}
}

func TestSplashRejectedTokenOpensLoginWithTheHint(t *testing.T) {
	srv := jenkinstest.New(t)
	calls := 0
	s, _, cmd := splashWithCommand(t, srv, Deps{ReadToken: fakeReadToken(tokenResult{token: fakeSecret}, &calls)})
	l := toLoginScreen(t, s, cmd)
	v := ansi.Strip(l.View())
	if !strings.Contains(v, "Authentication failed") || !strings.Contains(v, rejectedPrefix) {
		t.Fatalf("view:\n%s", v)
	}
	if strings.Contains(v, fakeSecret) {
		t.Fatal("the token is on screen")
	}
}

func TestSplashUnreachableDuringLoginShowsThatError(t *testing.T) {
	srv := jenkinstest.New(t)
	calls := 0
	s, sess, cmd := splashWithCommand(t, srv, Deps{ReadToken: fakeReadToken(tokenResult{token: "t"}, &calls)})
	sess.Config.JenkinsURL = "http://127.0.0.1:1"
	l := toLoginScreen(t, s, cmd)
	v := ansi.Strip(l.View())
	if !strings.Contains(v, "Cannot reach Jenkins") || strings.Contains(v, rejectedPrefix) {
		t.Fatalf("view:\n%s", v)
	}
}

func TestSplashDoesNotRunTheCommandWithoutUsernameOrCommand(t *testing.T) {
	srv := jenkinstest.New(t)
	for name, body := range map[string]string{
		"no username": "token_command = \"x\"\n",
		"no command":  "username = \"me\"\n",
	} {
		dir := t.TempDir()
		writeCfg(t, dir, `jenkins_url = "`+srv.URL+"\"\n"+body)
		calls := 0
		s := NewSplash(&core.Session{}, Deps{ConfigDir: dir, MinSplash: tickInterval, ReadToken: fakeReadToken(tokenResult{}, &calls)})
		s.Update(s.check())
		_, cmd := s.Update(splashTick{})
		if rep, ok := runCmd(cmd).(core.Replace); !ok || calls != 0 {
			t.Fatalf("%s: calls=%d", name, calls)
		} else if _, ok := rep.Screen.(*Login); !ok {
			t.Fatalf("%s: got %T", name, rep.Screen)
		}
	}
}

func commandLogin(t *testing.T, srv *jenkinstest.Server, res tokenResult, calls *int) *Login {
	t.Helper()
	cfg := config.Config{JenkinsURL: srv.URL, Username: "me", TokenCommand: "print-token"}
	l := NewLogin(&core.Session{Config: cfg}, Deps{ConfigDir: t.TempDir(), ReadToken: fakeReadToken(res, calls)})
	l.Update(tea.WindowSizeMsg{Width: 100, Height: 40})
	return l
}

func TestLoginEmptyTokenRunsTheCommand(t *testing.T) {
	srv := jenkinstest.New(t)
	calls := 0
	l := commandLogin(t, srv, tokenResult{token: srv.Token()}, &calls)
	v := ansi.Strip(l.View())
	flat := strings.Join(strings.Fields(strings.NewReplacer("│", " ").Replace(v)), " ")
	if !strings.Contains(v, "leave empty to use token_command") || !strings.Contains(flat, commandNote) {
		t.Fatalf("view:\n%s", v)
	}
	_, cmd := enter(l)
	if calls != 1 || !l.busy {
		t.Fatalf("calls=%d busy=%v", calls, l.busy)
	}
	rep, ok := drive(t, l, cmd).(core.Replace)
	if !ok {
		t.Fatal("no Replace")
	}
	if _, ok := rep.Screen.(*Menu); !ok {
		t.Fatalf("got %T", rep.Screen)
	}
}

func TestLoginTypedTokenDoesNotRunTheCommand(t *testing.T) {
	srv := jenkinstest.New(t)
	calls := 0
	l := commandLogin(t, srv, tokenResult{token: "unused"}, &calls)
	var s core.Screen = typeText(l, srv.Token())
	s, cmd := enter(s)
	if _, ok := drive(t, s, cmd).(core.Replace); !ok || calls != 0 {
		t.Fatalf("calls=%d", calls)
	}
}

func TestLoginCommandFailureAndRejection(t *testing.T) {
	srv := jenkinstest.New(t)
	calls := 0
	l := commandLogin(t, srv, tokenResult{err: errors.New("token_command printed nothing")}, &calls)
	_, cmd := enter(l)
	l.Update(runCmd(cmd))
	if l.busy || !strings.Contains(ansi.Strip(l.View()), "token_command printed nothing") {
		t.Fatalf("busy=%v view:\n%s", l.busy, ansi.Strip(l.View()))
	}
	// retry with a token Jenkins refuses
	l = commandLogin(t, srv, tokenResult{token: fakeSecret}, &calls)
	_, cmd = enter(l)
	drive(t, l, cmd)
	v := ansi.Strip(l.View())
	if !strings.Contains(v, rejectedPrefix) || strings.Contains(v, fakeSecret) {
		t.Fatalf("view:\n%s", v)
	}
}

func TestLoginWithoutCommandIsUnchanged(t *testing.T) {
	l, _ := newLogin(t, config.Config{JenkinsURL: "http://x", Username: "me", TokenCommand: "x"})
	if l.token.Placeholder != "" || strings.Contains(l.View(), "token_command") {
		t.Fatal("no ReadToken: token_command must be off")
	}
	_, cmd := enter(l)
	if cmd != nil || l.msg != "password or API token is required" {
		t.Fatalf("msg=%q", l.msg)
	}
}

// A newer release on the Session is shown under the menu with the command,
// wrapped at a space (never cut) when the terminal is narrower than it.
func TestMenuShowsUpdate(t *testing.T) {
	m, sess := startMenu("")
	if strings.Contains(ansi.Strip(m.View()), "available") {
		t.Fatal("update notice without an update")
	}
	cmd := "curl -fsSL https://raw.githubusercontent.com/dursunkoc/jenktui/main/install.sh | sh"
	sess.Update = &core.UpdateAvailable{Latest: "v0.6.0", Hint: cmd}
	v := ansi.Strip(m.View())
	if !strings.Contains(v, "jenktui v0.6.0 is available. To upgrade, run:") ||
		!strings.Contains(strings.Join(strings.Fields(v), " "), cmd) {
		t.Fatalf("update notice missing:\n%s", v)
	}
	if !strings.Contains(v, "install.sh |") || strings.Contains(v, "…") {
		t.Fatalf("command not wrapped after the pipe:\n%s", v)
	}
	for _, l := range strings.Split(v, "\n") {
		if lipgloss.Width(l) > 80 {
			t.Fatalf("line wider than the terminal: %q", l)
		}
	}
	sess.Update.Hint = "https://github.com/dursunkoc/jenktui/releases/latest"
	if v := ansi.Strip(m.View()); !strings.Contains(v, "Get it from:") {
		t.Fatalf("download wording missing:\n%s", v)
	}
}
