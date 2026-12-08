// Package entry holds the app's entry flow: Splash, first-run Setup, Login
// and the main Menu.
package entry

import (
	"context"
	"errors"
	"path/filepath"
	"time"

	"github.com/charmbracelet/bubbles/key"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/dursunkoc/jenktui/internal/config"
	"github.com/dursunkoc/jenktui/internal/jenkins"
	"github.com/dursunkoc/jenktui/internal/ui/core"
)

// Factory builds a screen from the session. Later lanes inject real screens.
type Factory func(*core.Session) core.Screen

// Deps are the injected dependencies of the entry flow.
type Deps struct {
	ConfigDir   string        // directory holding config.toml
	Collections Factory       // nil -> "coming soon" placeholder
	Catalog     Factory       // nil -> "coming soon" placeholder
	Overview    Factory       // nil -> "coming soon" placeholder
	Presets     Factory       // nil -> "coming soon" placeholder
	Palette     Factory       // the ctrl+p jump palette; nil turns the key off
	MinSplash   time.Duration // 0 -> 1.5s
	// OpenCollection returns the command that opens the named Collection's Run
	// Monitor (the Session's StartCollection); it yields a Start. nil ignores
	// the name.
	OpenCollection func(s *core.Session, name string) tea.Cmd
	// SaveUsername stores the username after a login with "Remember me"
	// ticked. nil writes it to config.toml in ConfigDir.
	SaveUsername func(username string) error
	// ReadToken returns the command that runs the configured token_command
	// and yields a tokenResult. nil turns token_command off. The command
	// gets the terminal while it runs (tea.ExecProcess in main.go).
	ReadToken func(cfg config.Config) tea.Cmd
}

// tokenResult is what Deps.ReadToken yields: the cleaned token, or the reason
// the command failed. err never contains the command's output. The token goes
// straight into the login and is not kept on any screen.
type tokenResult struct {
	token string
	err   error
}

// tokenInterrupted is what Deps.ReadToken yields when the command ended on an
// interrupt: the user pressed Ctrl+C, which the terminal sent to the command.
// The screens quit the app.
type tokenInterrupted struct{}

// TokenInterrupted builds that message; main.go calls it when the command
// ended on an interrupt.
func TokenInterrupted() tea.Msg { return tokenInterrupted{} }

// TokenResult builds the message for Deps.ReadToken's command; main.go calls
// it with the cleaned token or the failure.
func TokenResult(token string, err error) tea.Msg { return tokenResult{token: token, err: err} }

// signInWithToken is what both screens do with a tokenResult: a failed
// command is returned as failure (the reason to show); otherwise signing is
// the command that signs in with the token and yields a loginResult.
func signInWithToken(m tokenResult, cfg config.Config, user string) (signing tea.Cmd, failure error) {
	if m.err != nil {
		return nil, m.err
	}
	tok := m.token
	return func() tea.Msg { return signIn(cfg, user, tok) }, nil
}

// usesTokenCommand reports whether the command can be run for cfg: it is
// the one place the rule "ReadToken == nil turns it off" lives. The screens
// call it once, where they decide.
func (d Deps) usesTokenCommand(cfg config.Config) bool {
	if d.ReadToken == nil {
		return false
	}
	_, ok := cfg.TokenCmd()
	return ok
}

// rejectedPrefix leads the hint when Jenkins refuses the token the command gave.
const rejectedPrefix = "The token from token_command was rejected."

// signIn builds the client and pings Jenkins: the login both the splash and
// the login screen use.
func signIn(cfg config.Config, user, tok string) loginResult {
	c, err := jenkins.New(jenkins.Options{
		BaseURL: cfg.JenkinsURL, Username: user, Token: tok,
		CACertPath: cfg.CACert, InsecureSkipVerify: cfg.InsecureSkipVerify,
	})
	if err != nil {
		return loginResult{err: err}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	name, err := c.Ping(ctx)
	if err != nil {
		return loginResult{err: err}
	}
	if name == "" {
		name = user
	}
	return loginResult{client: c, name: name}
}

// openMenu stores the client on the session, wires the palette and returns
// the Menu a good login lands on.
func openMenu(sess *core.Session, deps Deps, r loginResult) *Menu {
	sess.Client = r.client
	menu := NewMenu(sess, deps, r.name)
	if deps.Palette != nil {
		f := deps.Palette
		sess.Palette = func() core.Screen { return f(sess) }
	}
	return menu
}

// Start is the result of Deps.OpenCollection. The command does the slow work
// off the UI goroutine; Screen is called on it. A Notice is shown on the
// Menu (an unknown Collection); a nil Screen leaves the Menu on top.
type Start struct {
	Screen func() core.Screen
	Notice string
}

func (d Deps) configPath() string { return filepath.Join(d.ConfigDir, "config.toml") }

func (d Deps) minSplash() time.Duration {
	if d.MinSplash <= 0 {
		return 1500 * time.Millisecond
	}
	return d.MinSplash
}

// ComingSoon returns a placeholder screen with a neutral notice; esc goes back.
func ComingSoon(title string) core.Screen { return &notice{title: title, th: core.NewTheme()} }

type notice struct {
	title string
	th    core.Theme
}

func (n *notice) Init() tea.Cmd { return nil }
func (n *notice) Update(msg tea.Msg) (core.Screen, tea.Cmd) {
	if k, ok := msg.(tea.KeyMsg); ok {
		switch k.String() {
		case "esc", "q":
			return n, core.Cmd(core.Pop{})
		}
	}
	return n, nil
}
func (n *notice) View() string {
	return n.th.NoticeView(n.title, "coming soon - press esc to go back")
}
func (n *notice) Title() string       { return n.title }
func (n *notice) Keys() []key.Binding { return []key.Binding{core.KeyBack} }

// checkReachable does an unauthenticated request: any HTTP answer (even 401)
// means the server is reachable; only TLS/network failures are errors.
func checkReachable(cfg config.Config) error {
	c, err := jenkins.New(jenkins.Options{BaseURL: cfg.JenkinsURL, CACertPath: cfg.CACert, InsecureSkipVerify: cfg.InsecureSkipVerify})
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if _, err := c.Ping(ctx); err != nil && !errors.Is(err, jenkins.ErrAuth) {
		return err
	}
	return nil
}

// errHint maps a Jenkins error to a short, actionable hint.
func errHint(err error) string {
	switch {
	case errors.Is(err, jenkins.ErrAuth):
		return "Check your username and password or API token. An API token is recommended (Jenkins > your user > Configure > API Token)."
	case errors.Is(err, jenkins.ErrTLS):
		return "The certificate is not trusted. Set ca_cert to your CA bundle in config.toml, or insecure_skip_verify = true (not recommended)."
	case errors.Is(err, jenkins.ErrNetwork):
		return "Check jenkins_url in config.toml, your network/VPN and proxy settings."
	}
	return "Check config.toml and try again."
}

func errTitle(err error) string {
	switch {
	case errors.Is(err, jenkins.ErrAuth):
		return "Authentication failed"
	case errors.Is(err, jenkins.ErrTLS):
		return "TLS error"
	case errors.Is(err, jenkins.ErrNetwork):
		return "Cannot reach Jenkins"
	}
	return "Error"
}
