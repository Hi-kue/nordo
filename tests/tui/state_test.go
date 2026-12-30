package tui_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Hi-kue/nordo/internal/buffer"
	"github.com/Hi-kue/nordo/internal/editor"
	"github.com/Hi-kue/nordo/internal/state"
	. "github.com/Hi-kue/nordo/internal/tui"
)

// at opens path, with what Nordo remembers kept in dir.
func at(t *testing.T, dir, path string) func(*editor.Editor) {
	return func(ed *editor.Editor) {
		ed.StateDir = dir
		if err := ed.OpenPath(path, true); err != nil {
			t.Fatal(err)
		}
	}
}

// crashed leaves the backup of an editor that didn't get to quit.
func crashed(t *testing.T, dir, path, text string) {
	t.Helper()
	if err := state.NewBackup(dir).Write(path, buffer.Pos{Col: 2}, text); err != nil {
		t.Fatal(err)
	}
	files, _ := filepath.Glob(filepath.Join(dir, "recovery", "*"))
	for _, f := range files { // from a program that isn't running
		b, _ := os.ReadFile(f)
		_, rest, _ := strings.Cut(string(b), "\n")
		header := `{"pid":99999999,"time":"2026-01-02T03:04:05Z","line":0,"col":2}`
		os.WriteFile(f, []byte(header+"\n"+rest), 0o600)
	}
}

func backups(dir string) int {
	files, _ := filepath.Glob(filepath.Join(dir, "recovery", "*"))
	return len(files)
}

func TestRecoverAfterACrash(t *testing.T) {
	dir, path := t.TempDir(), filepath.Join(t.TempDir(), "a.txt")
	os.WriteFile(path, []byte("saved"), 0o644)
	crashed(t, dir, path, "unsaved\nwork")

	s := start(t, "", at(t, dir, path)) // decide later
	s.see(9, "Unsaved changes from")
	s.keys(esc)
	s.see(0, "saved")
	s.keys(ctrlQ)
	s.exits()
	eq(t, backups(dir), 1)

	s = start(t, "", at(t, dir, path))
	s.see(9, "Unsaved changes from")
	s.keys("y")
	s.see(1, "work")
	s.see(9, "a.txt [+]")
	eq(t, backups(dir), 1) // its own now
	s.keys("X", ctrlS)
	s.wait("the file", func() bool { b, _ := os.ReadFile(path); return string(b) == "unXsaved\nwork" })
	s.wait("no backup", func() bool { return backups(dir) == 0 })
	s.keys(ctrlZ, ctrlZ) // all of it can be undone
	s.see(0, "1 saved")
	s.keys(ctrlQ, "n")
	s.exits()
	eq(t, backups(dir), 0)

	crashed(t, dir, path, "unwanted")
	s = start(t, "", at(t, dir, path))
	s.see(9, "Unsaved changes from")
	s.keys("n")
	s.wait("no backup", func() bool { return backups(dir) == 0 })
	s.keys(ctrlQ)
	s.exits()

	crashed(t, dir, path, "unXsaved\nwork") // the same as the file
	s = start(t, "", at(t, dir, path))
	s.see(0, "unXsaved")
	s.wait("no backup", func() bool { return backups(dir) == 0 })
	eq(t, strings.Contains(s.row(9), "Unsaved"), false)
	s.keys(ctrlQ)
	s.exits()
}

func TestBackupWhileTyping(t *testing.T) {
	old := BackupWait
	BackupWait = 50 * time.Millisecond
	defer func() { BackupWait = old }()
	dir, path := t.TempDir(), filepath.Join(t.TempDir(), "a.txt")
	has := func(want string) func() bool {
		return func() bool {
			got := state.NewBackup(dir).Others(path)
			return len(got) == 1 && got[0].Text == want
		}
	}
	s := start(t, "", at(t, dir, path))
	s.keys("one")
	s.wait("a backup", has("one"))
	s.keys(" two")
	s.wait("a newer one", has("one two"))

	// A second window sees it, and can't delete it from under the first.
	s2 := start(t, "", at(t, dir, path))
	s2.see(9, "Another Nordo")
	s2.keys("n", ctrlQ)
	s2.exits()
	eq(t, has("one two")(), true)

	s.keys(ctrlZ)
	s.wait("none without changes", func() bool { return backups(dir) == 0 })
	s.keys("x")
	s.wait("a backup", has("x"))
	s.keys(ctrlQ, "n") // chose not to save
	s.exits()
	eq(t, backups(dir), 0)

	s = start(t, "", at(t, dir, path), func(ed *editor.Editor) { ed.Options.Recovery = false })
	s.keys("x")
	time.Sleep(200 * time.Millisecond)
	eq(t, backups(dir), 0)
	s.keys(ctrlQ, "n")
	s.exits()
}

func TestRemembersThePlace(t *testing.T) {
	dir, tmp := t.TempDir(), t.TempDir()
	path, other := filepath.Join(tmp, "a.txt"), filepath.Join(tmp, "b.txt")
	os.WriteFile(path, []byte(strings.Repeat("line\n", 100)), 0o644)
	os.WriteFile(other, []byte("other"), 0o644)
	s := start(t, "", at(t, dir, path))
	s.keys("\x0c", "50:3", enter)
	s.see(9, "Ln 50, Col 3")
	s.keys("\x0f", other, enter) // Ctrl-O
	s.see(0, "other")
	s.see(9, "Ln 1, Col 1")
	s.keys("\x0f", path, enter)
	s.see(9, "Ln 50, Col 3")
	s.keys("\x1b[B", ctrlQ)
	s.exits()

	s = start(t, "", at(t, dir, path))
	s.see(9, "Ln 51, Col 3")
	s.see(4, "51 line") // in the middle
	s.keys(ctrlQ)
	s.exits()

	s = start(t, "", at(t, dir, path), func(ed *editor.Editor) { ed.Options.RememberPlace = false })
	s.see(9, "Ln 1, Col 1")
	s.keys("\x1b[B", ctrlQ)
	s.exits()
	p, _ := state.Place(dir, path)
	eq(t, p.Line, 50) // and it isn't changed either
}
