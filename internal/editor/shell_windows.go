package editor

import (
	"context"
	"os/exec"
)

// shortcut: cancelling stops cmd but not programs it started; use a job
// object if that matters on Windows.
func shellCommand(ctx context.Context, command string) *exec.Cmd {
	return exec.CommandContext(ctx, "cmd", "/C", command)
}
