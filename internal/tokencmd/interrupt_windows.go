//go:build windows

package tokencmd

import "os/exec"

// statusControlCExit is STATUS_CONTROL_C_EXIT, the exit status of a process
// ended by Ctrl+C.
const statusControlCExit = 0xC000013A

func interrupted(e *exec.ExitError) bool {
	return uint32(e.ExitCode()) == statusControlCExit
}
