//go:build unix

package tui_test

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/Hi-kue/nordo/internal/state"
)

func TestBackupWhenTheTerminalCloses(t *testing.T) {
	dir, path := t.TempDir(), filepath.Join(t.TempDir(), "a.txt")
	s := start(t, "", at(t, dir, path))
	s.keys("work")
	s.see(0, "work")
	syscall.Kill(os.Getpid(), syscall.SIGHUP)
	if err := <-s.done; err == nil {
		t.Error("want an error")
	}
	got := state.NewBackup(dir).Others(path)
	eq(t, len(got), 1)
	eq(t, got[0].Text, "work")
}
