// Package state is what Nordo remembers between runs: backups of unsaved
// changes, and where the cursor was in each file.
package state

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/Hi-kue/nordo/internal/buffer"
)

// Backup keeps the unsaved changes of one running editor. Each has a file of
// its own, so that two of them never write over each other.
type Backup struct {
	dir, id string
	file    string // empty if there is none now
}

// NewBackup returns a backup that keeps its file somewhere in dir.
func NewBackup(dir string) *Backup {
	return &Backup{dir: filepath.Join(dir, "recovery"), id: rand.Text()}
}

// header is the first line of a backup. The text follows it as it is.
type header struct {
	Pid  int       `json:"pid"`
	Time time.Time `json:"time"`
	Line int       `json:"line"`
	Col  int       `json:"col"`
}

// Key names a file without saying which it is. An empty path is the text
// that has no file yet.
func Key(path string) string {
	return fmt.Sprintf("%x", sha256.Sum256([]byte(absolute(path))))[:16]
}

func absolute(path string) string {
	if path != "" {
		if abs, err := filepath.Abs(path); err == nil {
			return abs
		}
	}
	return path
}

// Write replaces the backup with this text, which belongs to path.
func (b *Backup) Write(path string, cursor buffer.Pos, text string) error {
	// The text may be private, so nobody else can look in this folder.
	if err := os.MkdirAll(b.dir, 0o700); err != nil {
		return err
	}
	head, err := json.Marshal(header{os.Getpid(), time.Now(), cursor.Line, cursor.Col})
	if err != nil {
		return err
	}
	file := filepath.Join(b.dir, Key(path)+"-"+b.id)
	if b.file != "" && b.file != file {
		b.Drop()
	}
	if err := buffer.WriteFile(file, string(head)+"\n"+text); err != nil {
		return err
	}
	b.file = file
	return nil
}

// Drop deletes the backup, if there is one.
func (b *Backup) Drop() {
	if b.file != "" {
		os.Remove(b.file)
		b.file = ""
	}
}

// Found is a backup that another editor left.
type Found struct {
	Text   string
	Cursor buffer.Pos
	Time   time.Time
	pid    int
	file   string
}

// Others returns the backups other editors have for path, the newest first.
func (b *Backup) Others(path string) []Found {
	entries, _ := os.ReadDir(b.dir)
	var found []Found
	for _, entry := range entries {
		file := filepath.Join(b.dir, entry.Name())
		if file == b.file || !strings.HasPrefix(entry.Name(), Key(path)+"-") {
			continue
		}
		data, err := os.ReadFile(file)
		if err != nil {
			continue
		}
		head, text, _ := bytes.Cut(data, []byte("\n"))
		var h header
		if json.Unmarshal(head, &h) == nil {
			found = append(found, Found{string(text), buffer.Pos{Line: h.Line, Col: h.Col}, h.Time, h.Pid, file})
		}
	}
	slices.SortFunc(found, func(a, b Found) int { return b.Time.Compare(a.Time) })
	return found
}

// Alive reports whether the editor that left it seems to be still running.
func (f Found) Alive() bool { return alive(f.pid) }

// Remove deletes the backup, unless its editor may still need it.
func (f Found) Remove() {
	if !f.Alive() {
		os.Remove(f.file)
	}
}

const MaxPlaces = 1000

type Remembered struct {
	Path string `json:"path"`
	Line int    `json:"line"`
	Col  int    `json:"col"`
}

// places are in the order they were last used. A missing or broken file
// gives none.
func places(dir string) (ps []Remembered) {
	data, err := os.ReadFile(filepath.Join(dir, "places.json"))
	if err != nil || json.Unmarshal(data, &ps) != nil {
		return nil
	}
	return ps
}

// Place returns where the cursor was when path was last closed.
func Place(dir, path string) (buffer.Pos, bool) {
	path = absolute(path)
	for _, p := range places(dir) {
		if p.Path == path {
			return buffer.Pos{Line: p.Line, Col: p.Col}, true
		}
	}
	return buffer.Pos{}, false
}

// Recent returns up to n files that were closed last and still exist, the
// newest first.
func Recent(dir string, n int) []string {
	var paths []string
	for _, p := range slices.Backward(places(dir)) {
		if len(paths) == n {
			break
		}
		if info, err := os.Stat(p.Path); err == nil && info.Mode().IsRegular() {
			paths = append(paths, p.Path)
		}
	}
	return paths
}

// SetPlace remembers where the cursor is in path.
func SetPlace(dir, path string, at buffer.Pos) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	data, err := json.Marshal(Put(places(dir), Remembered{absolute(path), at.Line, at.Col}))
	if err != nil {
		return err
	}
	return buffer.WriteFile(filepath.Join(dir, "places.json"), string(data))
}

func Put(ps []Remembered, p Remembered) []Remembered {
	ps = slices.DeleteFunc(ps, func(old Remembered) bool { return old.Path == p.Path })
	ps = append(ps, p)
	return ps[max(0, len(ps)-MaxPlaces):]
}
