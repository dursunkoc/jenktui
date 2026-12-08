package main

// token_command end to end: the real wiring (readToken, tokencmd) runs the
// test binary as the command (the helper-process pattern), so no shell tool is
// needed. execProcess is replaced by a plain Run, since there is no Program
// to hand the terminal over.

import (
	"fmt"
	"os"
	"os/exec"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

// TestTokenHelperProcess is not a test: it is the token_command. TOKEN_HELPER_OUT
// is what it prints; TOKEN_HELPER_EXIT=1 makes it exit with status 1.
func TestTokenHelperProcess(t *testing.T) {
	if os.Getenv("TOKEN_HELPER") != "1" {
		return
	}
	if os.Getenv("TOKEN_HELPER_INTERRUPT") == "1" {
		interruptSelf()
	}
	fmt.Print(os.Getenv("TOKEN_HELPER_OUT"))
	if os.Getenv("TOKEN_HELPER_EXIT") == "1" {
		os.Exit(1)
	}
	os.Exit(0)
}

// useTokenCommand makes token_command run the helper, which prints out and
// exits with status 1 when failExit, else 0. It returns the token_command
// TOML line and a count of the runs.
func useTokenCommand(t *testing.T, out string, failExit bool) (line string, runs *int) {
	t.Helper()
	t.Setenv("TOKEN_HELPER", "1")
	t.Setenv("TOKEN_HELPER_OUT", out)
	if failExit {
		t.Setenv("TOKEN_HELPER_EXIT", "1")
	}
	runs = new(int)
	old := execProcess
	execProcess = func(c *exec.Cmd, fn tea.ExecCallback) tea.Cmd {
		return func() tea.Msg {
			*runs++
			return fn(c.Run())
		}
	}
	t.Cleanup(func() { execProcess = old })
	return fmt.Sprintf("token_command = [%s, \"-test.run=^TestTokenHelperProcess$\"]", quote(os.Args[0])), runs
}

const tokenUser = "username = \"me\""

func TestTokenCommandLogsInWithoutTheLoginScreen(t *testing.T) {
	f := newFixture(t)
	line, runs := useTokenCommand(t, testToken+"\n", false)
	h := newApp(t, f, withConfigExtra(tokenUser), withConfigExtra(line))
	h.start()
	h.skipSplash()
	h.expectTitle("jenktui")
	h.expect("Collections", "Job Catalog", "Quit")
	if *runs != 1 {
		t.Fatalf("command ran %d times", *runs)
	}
	h.expectNot(testToken)
}

func TestTokenCommandWithACollectionOnTheCommandLine(t *testing.T) {
	f := mixFixture(t)
	line, _ := useTokenCommand(t, testToken, false)
	h := newApp(t, f, withConfigExtra(tokenUser), withConfigExtra(line), withStart("Mix"),
		withCollections(collectionsTOML("Mix", mixJobs...)))
	h.boot()
	h.expectTitle("Run Monitor: Mix")
}

func TestTokenCommandFailureShowsTheLoginScreenWithTheReason(t *testing.T) {
	f := newFixture(t)
	line, _ := useTokenCommand(t, "PRINTED-BEFORE-FAILING", true)
	h := newApp(t, f, withConfigExtra(tokenUser), withConfigExtra(line))
	h.boot()
	h.expectTitle("Login")
	h.expect("token_command failed: exit status 1", "leave empty to use token_command", "me")
	h.expectNot("PRINTED-BEFORE-FAILING")
}

// Ctrl+C while the command runs reaches the command, not jenktui; the command
// ends on an interrupt, and that quits jenktui instead of showing the login
// screen with a failure.
func TestTokenCommandInterruptedOnTheSplashQuits(t *testing.T) {
	f := newFixture(t)
	line, _ := useTokenCommand(t, "", false)
	t.Setenv("TOKEN_HELPER_INTERRUPT", "1")
	h := newApp(t, f, withConfigExtra(tokenUser), withConfigExtra(line))
	h.boot()
	if !h.quit {
		t.Fatalf("jenktui should have quit; screen:\n%s", h.screen())
	}
}

func TestTokenCommandInterruptedOnTheLoginScreenQuits(t *testing.T) {
	f := newFixture(t)
	line, _ := useTokenCommand(t, "", false)
	t.Setenv("TOKEN_HELPER_INTERRUPT", "1")
	h := newApp(t, f, withConfigExtra(line))
	h.boot()
	h.expectTitle("Login")
	h.typeText("me")
	h.key("enter")
	h.key("enter")
	if !h.quit {
		t.Fatalf("jenktui should have quit; screen:\n%s", h.screen())
	}
}

func TestTokenCommandRejectedTokenShowsTheHint(t *testing.T) {
	f := newFixture(t)
	line, _ := useTokenCommand(t, "not-the-token", false)
	h := newApp(t, f, withConfigExtra(tokenUser), withConfigExtra(line))
	h.boot()
	h.expectTitle("Login")
	h.expect("Authentication failed", "The token from token_command was rejected.")
	h.expectNot("not-the-token")
}

func TestTokenCommandRunsFromTheLoginScreenOnEmptyToken(t *testing.T) {
	f := newFixture(t)
	line, runs := useTokenCommand(t, testToken, false)
	// no username in the config: the login screen asks for it, then the
	// empty token field runs the command
	h := newApp(t, f, withConfigExtra(line))
	h.boot()
	h.expectTitle("Login")
	if *runs != 0 {
		t.Fatal("the command must not run without a username")
	}
	h.typeText("me")
	h.key("enter")
	h.key("enter")
	h.expectTitle("jenktui")
	if *runs != 1 {
		t.Fatalf("command ran %d times", *runs)
	}
}
