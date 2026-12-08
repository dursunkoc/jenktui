//go:build !windows

package tokencmd

import (
	"os/exec"
	"syscall"
)

func interrupted(e *exec.ExitError) bool {
	ws, ok := e.Sys().(syscall.WaitStatus)
	if !ok {
		return false
	}
	return ws.Signaled() && ws.Signal() == syscall.SIGINT || ws.Exited() && ws.ExitStatus() == 130
}
