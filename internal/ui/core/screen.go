// Package core is the UI foundation of jenktui: the Screen contract, the
// navigation Router, the shared Theme, keymap and small view helpers.
package core

import (
	"context"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/charmbracelet/bubbles/key"
	"github.com/dursunkoc/jenktui/internal/config"
	"github.com/dursunkoc/jenktui/internal/jenkins"
)

// JenkinsClient is the Jenkins API seen by screens; *jenkins.Client satisfies it.
type JenkinsClient interface {
	Ping(ctx context.Context) (string, error)
	ListJobs(ctx context.Context, parent string) ([]jenkins.Job, error)
	JobParameters(ctx context.Context, fullName string) ([]jenkins.ParamDef, error)
}

// Session is shared, in-memory state passed to screens at construction.
// Credentials live only inside Client and are never persisted.
type Session struct {
	Config config.Config
	Client JenkinsClient // nil until login succeeds
	// StartCollection is the Collection named on the command line. The Menu
	// reads it in its first Init, opens that Collection's Run Monitor and
	// clears it.
	StartCollection string
	// Palette builds the jump palette `ctrl+p` opens (nil before login, which
	// turns the key off). The Router calls it, so core imports no screens.
	Palette func() Screen
	// Update is set by the Router when an UpdateAvailable message arrives:
	// a newer release exists. nil when there is none or nothing was checked.
	Update *UpdateAvailable
}

// UpdateAvailable says a newer jenktui release exists. The Router keeps it on
// the Session (the Menu shows it) and adds Latest to the footer rule; it is
// never passed to a screen.
type UpdateAvailable struct {
	Latest string // the newer release, such as "v0.6.0"
	Hint   string // the command or page that upgrades this install
}

// Screen is one page of the app. Update returns the (possibly new) Screen
// value, mirroring tea.Model but keeping the stack typed.
type Screen interface {
	Init() tea.Cmd
	Update(msg tea.Msg) (Screen, tea.Cmd)
	// View renders the body only; the Router adds the title bar and help bar.
	View() string
	// Title is shown in the header.
	Title() string
	// Keys lists the bindings shown in the help bar.
	Keys() []key.Binding
}

// Subtitler is optionally implemented by screens that show a short status
// (counts, filter state, notices) on the title row, after the title and in
// muted text. Return "" to show the title alone.
type Subtitler interface {
	Subtitle() string
}

// Pauser is optionally implemented by screens with background work (polling).
// The Router calls Pause on the screen a Push covers, so it can drop in-flight
// results and stop rescheduling; Resumer (below) restarts it on Pop. Screens
// that need neither keep working only while on top.
type Pauser interface {
	Pause()
}

// Busy is optionally implemented by screens with a one-shot request in flight
// (a trigger posting, a list loading) whose reply would be lost if another
// screen covered them. While Busy reports true the Router ignores ctrl+p.
type Busy interface {
	Busy() bool
}

// PaletteScreen marks the jump palette, so the Router does not open one over
// another.
type PaletteScreen interface {
	IsPalette()
}

// Resumer is optionally implemented by screens that must restart work when a
// Pop uncovers them again (a screen pushed over a polling screen swallows its
// messages). Resume returns the command that restarts it.
type Resumer interface {
	Resume() tea.Cmd
}

// Navigation messages. Screens return them from commands via Nav* helpers or
// directly as tea.Msg values.
type (
	// Push puts Screen on top of the stack.
	Push struct{ Screen Screen }
	// Pop removes the top screen; a no-op when only one remains.
	Pop struct{}
	// Replace swaps the top screen for Screen. When Screen is already lower in
	// the stack (the same pointer), the screens above it are dropped and it
	// becomes the top, so it is never on the stack twice.
	Replace struct{ Screen Screen }
	// Quit exits the program.
	Quit struct{}
)

// Cmd wraps msg in a tea.Cmd, for returning navigation from Update.
func Cmd(msg tea.Msg) tea.Cmd { return func() tea.Msg { return msg } }
