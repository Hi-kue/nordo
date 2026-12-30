package tui_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Hi-kue/nordo/internal/buffer"
	"github.com/Hi-kue/nordo/internal/config"
	"github.com/Hi-kue/nordo/internal/editor"
	"github.com/Hi-kue/nordo/internal/state"
	. "github.com/Hi-kue/nordo/internal/tui"
)

// noFile starts Nordo as "nordo" alone does, with recent files if there are any.
func noFile(t *testing.T, recent ...string) *session {
	t.Helper()
	dir := t.TempDir()
	for _, path := range recent {
		if err := state.SetPlace(dir, path, buffer.Pos{}); err != nil {
			t.Fatal(err)
		}
	}
	return start(t, "", func(ed *editor.Editor) {
		*ed = *editor.New(buffer.New(""))
		ed.StateDir = dir
	})
}

func file(t *testing.T, name, text string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestHomeFitsTheScreen(t *testing.T) {
	recent := []string{"/a", "/b", "/c"}
	for _, c := range []struct {
		w, h, logo, recent int
	}{
		{120, 50, 18, 3}, {80, 23, 14, 0}, {80, 26, 14, 3}, {80, 12, 0, 3}, {30, 50, 14, 3}, {20, 50, 0, 3}, {80, 7, 0, 0}, {80, 3, 0, 0}, {1, 1, 0, 0},
	} {
		rows := HomeRows(c.w, c.h, recent)
		logo, files := 0, 0
		for _, r := range rows {
			if strings.ContainsAny(r.Text, "█▓▒░") {
				logo++
			}
			if r.Item >= len(HomeItems) {
				files++
			}
		}
		if logo != c.logo || files != c.recent || len(rows) > max(c.h, len(HomeItems)) {
			t.Errorf("%dx%d: %d rows of logo, %d files, %d rows in all", c.w, c.h, logo, files, len(rows))
		}
	}
}

func TestHomeNewFile(t *testing.T) {
	s := noFile(t)
	s.wait("the menu", func() bool { return strings.Contains(s.screen(), "New file") && strings.Contains(s.screen(), "Quit") })
	eq(t, strings.Contains(s.screen(), "Ln 1"), false)
	s.keys("x", "\x7f", "\t", " ") // not in the menu
	s.keys("n")
	s.see(9, "untitled ")
	s.see(0, "  1  ")
	s.keys("text")
	s.see(0, "1 text")
	s.keys(ctrlZ) // doesn't bring the start screen back
	s.see(9, "untitled ")
	s.keys(ctrlQ)
	s.exits()
}

func TestHomeMovesAndQuits(t *testing.T) {
	s := noFile(t)
	s.wait("the menu", func() bool { return strings.Contains(s.screen(), "Quit") })
	s.keys("\x1b[A", enter) // up from the first is the last
	s.exits()

	s = noFile(t)
	s.keys(ctrlE)
	s.see(9, ">")
	s.keys(esc, "\x1b[B", enter) // Open a file
	s.see(9, "Open:")
	s.keys(esc, "q")
	s.exits()

	s = noFile(t)
	s.keys("\x1b[200~pasted\x1b[201~") // straight into a new file
	s.see(0, "1 pasted")
	s.keys(ctrlQ, "n")
	s.exits()
}

func TestHomeRecentFiles(t *testing.T) {
	a, b := file(t, "a.txt", "first"), file(t, "b.txt", "second")
	s := noFile(t, a, b)
	s.wait("the files", func() bool { return strings.Contains(s.screen(), "b.txt") && strings.Contains(s.screen(), "a.txt") })
	s.keys("2") // the newest is 1
	s.see(0, "1 first")
	s.keys(ctrlQ)
	s.exits()

	s = noFile(t, a)
	y := -1
	s.wait("the file", func() bool {
		for i := range 10 {
			if strings.Contains(s.row(i), "a.txt") {
				y = i
			}
		}
		return y >= 0
	})
	s.keys("\x1b[<0;50;" + string(rune('1'+y)) + "M") // a click
	s.see(0, "1 first")
	s.keys(ctrlQ)
	s.exits()
}

func TestHomeOpensAProject(t *testing.T) {
	t.Chdir(t.TempDir())
	dir := filepath.Dir(file(t, "in.txt", "inside"))
	s := noFile(t)
	s.keys("p", "/no/such/folder", enter)
	s.see(9, "not a folder")
	s.keys("p", dir, enter)
	s.see(9, "project")
	s.keys("o", "in.txt", enter)
	s.see(0, "1 inside")

	s.keys("x", ctrlE, "open_project", enter, dir, enter) // unsaved changes are safe
	s.see(9, "Discard unsaved changes?")
	s.keys("n")
	s.see(0, "xinside")
	s.keys(ctrlQ, "n")
	s.exits()
}

func TestHomeEditsTheConfig(t *testing.T) {
	os.Remove(config.DefaultPath())
	s := noFile(t)
	s.keys("c")
	s.see(0, "-- The default config")
	s.see(9, "next time")
	s.keys(ctrlQ)
	s.exits()
	if _, err := os.Stat(config.DefaultPath()); err != nil {
		t.Error(err)
	}
	os.Remove(config.DefaultPath())
}

func TestHomeCanBeTurnedOff(t *testing.T) {
	s := start(t, "", func(ed *editor.Editor) {
		*ed = *editor.New(buffer.New(""))
		ed.Options.Dashboard = false
	})
	s.keys("n")
	s.see(0, "1 n")
	s.keys(ctrlQ, "n")
	s.exits()
}
