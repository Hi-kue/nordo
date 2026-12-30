package tui

import (
	"fmt"
	"os"
	"time"

	"github.com/Hi-kue/nordo/internal/buffer"
	"github.com/Hi-kue/nordo/internal/state"
)

// backupWait is how long after a change it is backed up, at least.
var backupWait = 2 * time.Second

// backup keeps a copy of unsaved changes, in case Nordo can't quit normally.
type backup struct {
	*state.Backup
	buf    *buffer.Buffer // what was backed up last
	rev    int
	due    <-chan time.Time // fires when it is time for the next one
	wait   time.Duration
	failed bool // the user has been told
}

func (a *app) keepsBackups() bool { return a.ed.Options.Recovery && a.ed.StateDir != "" }

// watchChanges plans a backup if there is something new to back up.
func (a *app) watchChanges() {
	b, buf := &a.backup, a.ed.Buf
	switch {
	case !buf.Modified() || !a.keepsBackups():
		b.Drop()
		b.buf, b.due = nil, nil
	case b.due == nil && (b.buf != buf || b.rev != buf.Rev()):
		b.due = time.After(max(backupWait, b.wait))
	}
}

// backUp writes the changes now, if there are any.
func (a *app) backUp() bool {
	b, ed := &a.backup, a.ed
	b.due = nil
	if !ed.Buf.Modified() || !a.keepsBackups() {
		return false
	}
	start := time.Now()
	err := b.Write(ed.Buf.Path(), ed.Cursor, ed.Buf.String())
	b.buf, b.rev = ed.Buf, ed.Buf.Rev()
	b.wait = 20 * time.Since(start) // a huge file must not make typing slow
	if err != nil && !b.failed {
		b.failed = true
		ed.Message = "can't back up unsaved changes: " + describe(err)
	}
	return err == nil
}

// opened goes to where the cursor was in a file that was just opened, and
// offers what a crash left behind.
func (a *app) opened() {
	ed := a.ed
	if ed.StateDir == "" {
		return
	}
	if ed.Options.RememberPlace && ed.Buf.Path() != "" {
		if at, ok := state.Place(ed.StateDir, ed.Buf.Path()); ok {
			ed.MoveTo(at, false)
			if !ed.Options.SoftWrap { // show it in the middle
				a.view.top = max(0, ed.Cursor.Line-a.view.rows()/2)
			}
			a.view.follow(ed)
		}
	}
	if ed.Options.Recovery {
		a.offer(a.backup.Others(ed.Buf.Path()))
	}
}

// offer asks about each backup until one is used.
func (a *app) offer(found []state.Found) {
	if len(found) == 0 {
		return
	}
	f := found[0]
	if f.Text == a.ed.Buf.String() {
		f.Remove()
		a.offer(found[1:])
		return
	}
	label := "Unsaved changes from " + f.Time.Local().Format("Jan 2, 15:04") + " were found. Recover them?"
	if st, err := os.Stat(a.ed.Buf.Path()); err == nil && st.ModTime().After(f.Time) {
		label = fmt.Sprintf("Unsaved changes from %s were found, but the file is newer. Recover them?", f.Time.Local().Format("Jan 2, 15:04"))
	}
	if f.Alive() {
		label = "Another Nordo may be editing this, with unsaved changes. Use them here?"
	}
	// Escape leaves the backup where it is, so this is asked again next time.
	a.confirm(label, func(yes bool) {
		if !yes {
			f.Remove()
			a.offer(found[1:])
			return
		}
		a.ed.Recover(f.Text, f.Cursor)
		a.ed.Message = "recovered, but not saved yet"
		if a.backUp() { // never without a copy on disk
			f.Remove()
		}
	})
}

// remember notes where the cursor is, for the next time the file is opened.
func (a *app) remember(path string, at buffer.Pos) {
	if path != "" && a.ed.StateDir != "" && a.ed.Options.RememberPlace {
		state.SetPlace(a.ed.StateDir, path, at) // not worth a message if it fails
	}
}

// openPath opens a file, and keeps what there is to remember of the last one.
func (a *app) openPath(path string, force bool) error {
	last, at := a.ed.Buf.Path(), a.ed.Cursor
	if err := a.ed.OpenPath(path, force); err != nil {
		return err
	}
	a.backup.Drop()
	a.remember(last, at)
	a.opened()
	return nil
}

// leave runs however Nordo ends, even if that is a crash.
func (a *app) leave() {
	if a.ed.WantQuit {
		a.backup.Drop()
	} else {
		a.backUp()
	}
	a.remember(a.ed.Buf.Path(), a.ed.Cursor)
}
