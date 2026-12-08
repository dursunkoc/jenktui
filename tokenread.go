package main

import (
	"context"
	"errors"
	"os/exec"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/dursunkoc/jenktui/internal/config"
	"github.com/dursunkoc/jenktui/internal/tokencmd"
	"github.com/dursunkoc/jenktui/internal/ui/entry"
)

// execProcess hands the terminal to a command. Tests replace it with a
// function that just runs the command, since there is no Program to run it.
var execProcess = tea.ExecProcess

// readToken is entry.Deps.ReadToken: it runs token_command with the terminal
// handed over, within tokencmd.Timeout, and yields the cleaned token or the
// reason it failed. No error text here contains the command's output.
func readToken(cfg config.Config) tea.Cmd { return readTokenWithin(cfg, tokencmd.Timeout) }

// readTokenWithin is readToken with the time limit as a parameter.
func readTokenWithin(cfg config.Config, limit time.Duration) tea.Cmd {
	spec, ok := cfg.TokenCmd()
	if !ok {
		return func() tea.Msg { return entry.TokenResult("", errors.New("token_command is not set")) }
	}
	ctx, cancel := context.WithTimeout(context.Background(), limit)
	cmd, out := spec.Exec(ctx)
	return execProcess(cmd, func(runErr error) tea.Msg {
		defer cancel()
		// Only a failed run is a timeout: a command that exited on its own
		// right at the deadline succeeded.
		if runErr != nil && errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return entry.TokenResult("", errors.New("token_command timed out after "+limit.String()))
		}
		if tokencmd.Interrupted(runErr) {
			return entry.TokenInterrupted() // Ctrl+C reached the command: quit
		}
		if runErr != nil {
			return entry.TokenResult("", errors.New("token_command failed: "+describeRunError(runErr)))
		}
		tok, err := tokencmd.Clean(out.Bytes())
		return entry.TokenResult(tok, err)
	})
}

// describeRunError names the exit status, or why the program did not start.
func describeRunError(err error) string {
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		return exit.ProcessState.String()
	}
	return err.Error()
}
