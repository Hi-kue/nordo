package buffer_test

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	. "github.com/Hi-kue/nordo/internal/buffer"
)

func write(t *testing.T, name, text string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(p, []byte(text), 0o640); err != nil {
		t.Fatal(err)
	}
	return p
}

func read(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func open(t *testing.T, p string) *Buffer {
	t.Helper()
	b, err := Open(p)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func save(t *testing.T, b *Buffer) {
	t.Helper()
	if err := b.Save(); err != nil {
		t.Fatal(err)
	}
}

func TestModifiedClearsOnSave(t *testing.T) {
	b := open(t, write(t, "f", "x"))
	eq(t, b.Modified(), false)
	b.Insert(Pos{}, "a")
	eq(t, b.Modified(), true)
	b.Undo()
	eq(t, b.Modified(), false)
	b.Redo()
	save(t, b)
	eq(t, b.Modified(), false)
	// Typing on after a save must not melt into the saved step.
	b.Extend(func() { b.Insert(Pos{}, "b") })
	eq(t, b.Modified(), true)
	b.Undo()
	eq(t, b.Modified(), false)
	b.Undo()
	eq(t, b.Modified(), true)
	b.Insert(Pos{}, "q") // the saved state is now unreachable
	b.Undo()
	eq(t, b.Modified(), true)
}

func TestOpenMissingFile(t *testing.T) {
	p := filepath.Join(t.TempDir(), "new.txt")
	b := open(t, p)
	eq(t, b.Path(), p)
	b.Insert(Pos{}, "hi")
	save(t, b)
	eq(t, read(t, p), "hi")
	save(t, b)
}

func TestOpenDirectoryFails(t *testing.T) {
	if _, err := Open(t.TempDir()); err == nil {
		t.Fatal("want an error")
	}
}

func TestRoundTrip(t *testing.T) {
	for _, text := range []string{"a\r\nb\r\n", "a\nb", "a\nb\n", "", "\n", "a\r\nb\n", "\xef\xbb\xbfa\n", "\xff\xfe\x00"} {
		p := write(t, "f", text)
		save(t, open(t, p))
		eq(t, read(t, p), text)
	}
}

func TestNewLinesFollowCRLF(t *testing.T) {
	p := write(t, "f", "a\r\nb\r\n")
	b := open(t, p)
	eq(t, b.Line(0), "a")
	b.Insert(pos(0, 1), "\nx\r\ny")
	save(t, b)
	eq(t, read(t, p), "a\r\nx\r\ny\r\nb\r\n")
}

func TestSaveKeepsModeAndSymlink(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip()
	}
	p := write(t, "real", "a")
	link := filepath.Join(filepath.Dir(p), "link")
	if err := os.Symlink(p, link); err != nil {
		t.Fatal(err)
	}
	b := open(t, link)
	b.Insert(Pos{}, "b")
	save(t, b)
	eq(t, read(t, p), "ba")
	st, _ := os.Lstat(link)
	eq(t, st.Mode()&os.ModeSymlink != 0, true)
	st, _ = os.Stat(p)
	eq(t, st.Mode().Perm(), 0o640)
}

func TestSaveFailureKeepsOriginal(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip()
	}
	p := write(t, "f", "original")
	dir := filepath.Dir(p)
	b := open(t, p)
	b.Insert(Pos{}, "x")

	os.Chmod(dir, 0o555)
	err := b.Save()
	os.Chmod(dir, 0o755)
	if err == nil {
		t.Fatal("read-only directory: want an error")
	}
	os.Chmod(p, 0o444)
	if err := b.Save(); err == nil {
		t.Fatal("read-only file: want an error")
	}
	eq(t, read(t, p), "original")
	eq(t, b.Modified(), true)
	left, _ := os.ReadDir(dir)
	eq(t, len(left), 1)
}

func TestSaveRefusesWhenFileChangedOnDisk(t *testing.T) {
	p := write(t, "f", "a")
	b := open(t, p)
	b.Insert(Pos{}, "mine")
	os.WriteFile(p, []byte("theirs"), 0o644)
	os.Chtimes(p, time.Time{}, time.Now().Add(time.Minute))
	eq(t, errors.Is(b.Save(), ErrChanged), true)
	eq(t, read(t, p), "theirs")
	if err := b.SaveAs(p, true); err != nil {
		t.Fatal(err)
	}
	eq(t, read(t, p), "minea")
}

func TestSaveAs(t *testing.T) {
	b := New("text")
	eq(t, errors.Is(b.Save(), ErrNoPath), true)
	taken := write(t, "taken", "keep me")
	eq(t, errors.Is(b.SaveAs(taken, false), ErrChanged), true)
	eq(t, b.Path(), "")
	eq(t, read(t, taken), "keep me")
	p := filepath.Join(t.TempDir(), "n")
	if err := b.SaveAs(p, false); err != nil {
		t.Fatal(err)
	}
	eq(t, b.Path(), p)
	eq(t, read(t, p), "text")
}

func TestSaveNeverShowsAPrivateFile(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip()
	}
	p := write(t, "f", "x")
	os.Chmod(p, 0o600)
	done := make(chan error)
	go func() { done <- WriteFile(p, strings.Repeat("secret", 4<<20)) }()
	for {
		select {
		case err := <-done:
			eq(t, err, nil)
			return
		default:
		}
		files, _ := os.ReadDir(filepath.Dir(p))
		for _, f := range files {
			if info, err := f.Info(); err == nil && info.Mode().Perm() != 0o600 {
				t.Fatalf("%s is %v during the save", f.Name(), info.Mode())
			}
		}
	}
}
