//go:build !windows

package tokencmd

import (
	"os"
	"os/signal"
	"syscall"
)

// interruptSelf ends the helper process the way Ctrl+C does: killed by SIGINT.
func interruptSelf() {
	signal.Reset(syscall.SIGINT)
	_ = syscall.Kill(os.Getpid(), syscall.SIGINT)
	select {}
}
