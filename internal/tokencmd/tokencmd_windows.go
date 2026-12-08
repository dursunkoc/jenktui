//go:build windows

package tokencmd

import (
	"context"
	"os/exec"
	"strconv"
	"syscall"
)

// build runs the string form as cmd.exe /d /s /c "<line>", passing the
// command line whole because exec.Command's quoting is not what cmd.exe
// expects. The array form runs directly. On timeout the whole process tree
// is killed.
func (c Cmd) build(ctx context.Context) *exec.Cmd {
	var cmd *exec.Cmd
	if c.argv != nil {
		cmd = exec.CommandContext(ctx, c.argv[0], c.argv[1:]...)
	} else {
		cmd = exec.CommandContext(ctx, "cmd.exe")
		cmd.SysProcAttr = &syscall.SysProcAttr{
			CmdLine: `cmd.exe /d /s /c "` + c.line + `"`,
		}
	}
	cmd.Cancel = func() error {
		if cmd.Process != nil {
			_ = exec.Command("taskkill", "/T", "/F", "/PID", strconv.Itoa(cmd.Process.Pid)).Run()
			return cmd.Process.Kill()
		}
		return nil
	}
	return cmd
}
