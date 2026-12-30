package buffer

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"
)

var (
	ErrNoPath  = errors.New("the text has no file name yet")
	ErrChanged = errors.New("the file changed on disk")
)

// stamp is what a file looked like when we last read or wrote it.
type stamp struct {
	exists bool
	mod    time.Time
	size   int64
}

func stampOf(path string) (stamp, error) {
	st, err := os.Stat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return stamp{}, nil
	}
	if err != nil {
		return stamp{}, err
	}
	if !st.Mode().IsRegular() {
		return stamp{}, fmt.Errorf("not a file Nordo can edit: %s", path)
	}
	return stamp{true, st.ModTime(), st.Size()}, nil
}

// Open reads a file. A file that doesn't exist gives an empty buffer, and
// saving creates it.
func Open(path string) (*Buffer, error) {
	disk, err := stampOf(path)
	if err != nil {
		return nil, err
	}
	var text []byte
	if disk.exists {
		if text, err = os.ReadFile(path); err != nil {
			return nil, err
		}
	}
	b := New(string(text))
	b.path, b.disk = path, disk
	return b, nil
}

// Save writes the text to its file. It returns ErrChanged, and writes
// nothing, if something else changed the file since it was read.
func (b *Buffer) Save() error {
	if b.path == "" {
		return ErrNoPath
	}
	return b.save(b.path, b.disk, false)
}

// SaveAs writes the text to path, which becomes the buffer's file. Unless
// force is set, it returns ErrChanged if a file is already there.
func (b *Buffer) SaveAs(path string, force bool) error {
	return b.save(path, stamp{}, force)
}

func (b *Buffer) save(path string, want stamp, force bool) error {
	disk, err := stampOf(path)
	if err != nil {
		return err
	}
	if !force && disk != want {
		return fmt.Errorf("%s: %w", path, ErrChanged)
	}
	if err := WriteFile(path, b.String()); err != nil {
		return err
	}
	b.path = path
	b.saved = len(b.undo)
	b.disk, err = stampOf(path)
	return err
}

// WriteFile writes a new file beside path, then renames it over path, so that
// a full disk or a crash can't leave half a file.
// shortcut: the file gets a new inode, so hard links to it are split and its
// owner becomes the current user; write in place if someone needs those.
func WriteFile(path, text string) (err error) {
	if real, err := filepath.EvalSymlinks(path); err == nil {
		path = real
	}
	mode, exists := fs.FileMode(0o666), false
	if st, err := os.Stat(path); err == nil {
		mode, exists = st.Mode().Perm(), true
		// Renaming would get around a read-only file, so ask first.
		f, err := os.OpenFile(path, os.O_WRONLY, 0)
		if err != nil {
			return err
		}
		f.Close()
	}
	tmp := filepath.Join(filepath.Dir(path), fmt.Sprintf(".%s.nordo-%d", filepath.Base(path), os.Getpid()))
	// The mode is right from the start, so that nobody can read a private file
	// while it is written.
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, mode)
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			os.Remove(tmp)
		}
	}()
	_, err = f.WriteString(text)
	if err == nil && exists { // the umask may have taken some away
		err = f.Chmod(mode)
	}
	if err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
