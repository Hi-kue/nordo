//go:build !windows

package editor

import (
	"context"
	"os/exec"
	"syscall"
)

// shellCommand runs in its own process group, so that cancelling stops
// everything the command started and not only the shell.
func shellCommand(ctx context.Context, command string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, "sh", "-c", command)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	return cmd
}
