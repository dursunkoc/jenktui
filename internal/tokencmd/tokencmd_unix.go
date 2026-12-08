//go:build !windows

package tokencmd

import (
	"context"
	"os/exec"
)

// build runs the string form through /bin/sh -c and the array form directly.
// No process group is set up: the command must stay in the terminal's
// foreground group so it can prompt.
func (c Cmd) build(ctx context.Context) *exec.Cmd {
	if c.argv != nil {
		return exec.CommandContext(ctx, c.argv[0], c.argv[1:]...)
	}
	return exec.CommandContext(ctx, "/bin/sh", "-c", c.line)
}
