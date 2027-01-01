// Package tui is the terminal editor. It turns keys and mouse clicks into
// editor commands, and draws the result.
package tui

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/gdamore/tcell/v3"

	"github.com/Hi-kue/nordo/internal/buffer"
	"github.com/Hi-kue/nordo/internal/editor"
	"github.com/Hi-kue/nordo/internal/state"
)

type app struct {
	ed     *editor.Editor
	scr    tcell.Screen
	view   View
	prompt *prompt

	dragging bool
	pasting  bool
	pasted   strings.Builder

	showKeys bool
	keysTop  int // first hint shown

	backup backup
	home   home

	output    *output // nil if there is none
	lastShell string

	pressed []press          // what the key viewer shows
	fade    <-chan time.Time // fires when the viewer should go away

	// Macros run on their own goroutine. Anything of theirs that touches the
	// editor comes back to the event loop through calls.
	calls   chan func()
	closed  chan struct{}
	macros  sync.WaitGroup
	running string
	stop    context.CancelFunc
}

// Run opens the terminal editor and returns when the user quits.
func Run(ed *editor.Editor) error {
	scr, err := newScreen()
	if err != nil {
		return err
	}
	if err := scr.Init(); err != nil {
		return err
	}
	defer scr.Fini() // also after a panic, so the terminal stays usable
	return RunOn(scr, ed, systemClipboard())
}

func RunOn(scr tcell.Screen, ed *editor.Editor, clip Clipboard) error {
	a := &app{ed: ed, scr: scr, calls: make(chan func()), closed: make(chan struct{})}
	a.backup.Backup = state.NewBackup(ed.StateDir)
	ed.Do, ed.StartMacro = a.do, a.startMacro
	ed.MoveRows = func(p buffer.Pos, goal, rows int) (buffer.Pos, int, bool) { return a.view.MoveRows(ed, p, goal, rows) }
	ed.SystemPaste = clip.Read
	ed.SystemCopy = func(text string) {
		if !clip.Write(text) {
			scr.SetClipboard([]byte(text)) // many terminals can do it for us
		}
	}
	ed.Register("command_bar", func(*editor.Editor) error { a.askCommand(); return nil })
	ed.Register("open", func(*editor.Editor) error { a.askOpen(); return nil })
	ed.Register("find", func(*editor.Editor) error { a.askFind(); return nil })
	ed.Register("replace", func(*editor.Editor) error { a.askReplace(); return nil })
	ed.Register("new_file", func(*editor.Editor) error { a.newFile(); return nil })
	ed.Register("open_project", func(*editor.Editor) error { a.askProject(); return nil })
	ed.Register("open_config", func(*editor.Editor) error { a.openConfig(); return nil })
	ed.Register("pick_theme", func(*editor.Editor) error { a.pickTheme(); return nil })
	ed.Register("goto_line", func(*editor.Editor) error { a.askGoTo(); return nil })
	ed.Register("show_keys", func(*editor.Editor) error { a.showKeys = true; return nil })
	// The system sends these when the terminal closes or the computer shuts
	// down.
	stopped := make(chan os.Signal, 1)
	signal.Notify(stopped, syscall.SIGHUP, syscall.SIGTERM)
	defer signal.Stop(stopped)
	defer func() {
		a.leave()
		close(a.closed)
		if a.stop != nil {
			a.stop()
		}
		a.macros.Wait()
	}()

	scr.EnableMouse(tcell.MouseButtonEvents | tcell.MouseDragEvents)
	scr.EnablePaste()
	a.resize()
	a.showHome()
	a.opened()
	for !ed.WantQuit {
		a.watchChanges()
		a.watchClock()
		if !a.pasting { // each pasted character comes as a key of its own
			a.draw()
		}
		select {
		case ev, ok := <-scr.EventQ():
			if !ok {
				return errors.New("the terminal closed")
			}
			if ev, ok := ev.(*tcell.EventError); ok {
				return ev
			}
			a.handle(ev)
		case sig := <-stopped:
			return fmt.Errorf("stopped by the system (%s)", sig)
		case <-a.backup.due:
			a.backUp()
		case <-a.home.clock:
			a.home.clock = nil
		case <-a.fade:
			a.pressed, a.fade = nil, nil
		case fn := <-a.calls:
			fn()
			a.view.Follow(ed)
		}
	}
	return nil
}

func (a *app) resize() {
	a.view.W, a.view.H = a.scr.Size()
	a.layout()
	a.ed.PageSize = max(1, a.view.rows()-1)
	a.view.Follow(a.ed)
}

func (a *app) handle(ev tcell.Event) {
	switch ev := ev.(type) {
	case *tcell.EventResize:
		a.scr.Sync()
		a.resize()
	case *tcell.EventMouse:
		a.mouse(ev)
	case *tcell.EventPaste:
		a.pasting = ev.Start()
		if ev.End() {
			a.endPaste()
		}
	case *tcell.EventKey:
		if !ev.Pressed() {
			return
		}
		key, text := TranslateKey(ev)
		if a.pasting {
			a.addPaste(key, text)
			return
		}
		a.key(key, text)
	}
}

func (a *app) key(key, text string) {
	if a.prompt == nil {
		a.viewKey(key)
	}
	if a.showKeys && a.keysKey(key) {
		return
	}
	a.hideKeys()
	a.ed.Message = ""
	if a.output != nil && a.prompt == nil && a.outputKey(key) {
		return
	}
	defer func() { a.view.Follow(a.ed) }()
	if a.prompt != nil {
		a.promptKey(key, text)
		return
	}
	if key == "escape" && a.stop != nil {
		a.stop()
		return
	}
	if a.atHome() && a.homeKey(key) {
		return
	}
	bound, err := a.ed.Press(key)
	a.report(err)
	switch {
	case bound:
	case key == "escape":
		a.ed.MoveTo(a.ed.Cursor, false) // drops the selection
		a.ed.ClearMatches()
	case text != "":
		a.ed.TypeText(text)
	}
}

// Terminals send pasted text as key presses between two markers.
func (a *app) addPaste(key, text string) {
	switch key {
	case "enter":
		text = "\r"
	case "ctrl-j":
		text = "\n"
	case "tab":
		text = "\t"
	}
	a.pasted.WriteString(text)
}

func (a *app) endPaste() {
	text := strings.NewReplacer("\r\n", "\n", "\r", "\n").Replace(a.pasted.String())
	a.pasted.Reset()
	a.hideKeys()
	if text == "" { // the clipboard may hold a picture
		return
	}
	if a.prompt != nil {
		a.promptText(text)
		return
	}
	a.ed.Paste(text)
	a.view.Follow(a.ed)
}

func (a *app) mouse(ev *tcell.EventMouse) {
	x, y := ev.Position()
	wheel := ev.Buttons() & (tcell.WheelUp | tcell.WheelDown)
	switch {
	case a.showKeys && wheel == tcell.WheelUp:
		a.scrollKeys(-3)
		return
	case a.showKeys && wheel == tcell.WheelDown:
		a.scrollKeys(3)
		return
	case ev.Buttons() != tcell.ButtonNone:
		a.hideKeys()
	}
	if a.output != nil && y >= a.view.rows() {
		switch wheel {
		case tcell.WheelUp:
			a.scrollOutput(-3)
			return
		case tcell.WheelDown:
			a.scrollOutput(3)
			return
		}
	}
	if a.atHome() {
		if ev.Buttons()&tcell.ButtonPrimary != 0 && a.prompt == nil && !a.dragging {
			a.homeClick(y)
			a.dragging = true // until the button is let go
			a.view.Follow(a.ed)
		} else if ev.Buttons()&tcell.ButtonPrimary == 0 {
			a.dragging = false
		}
		return
	}
	switch buttons := ev.Buttons(); {
	case buttons&tcell.WheelUp != 0:
		a.view.Scroll(a.ed, -3)
	case buttons&tcell.WheelDown != 0:
		a.view.Scroll(a.ed, 3)
	case buttons&tcell.ButtonPrimary == 0:
		a.dragging = false
	case a.prompt != nil, !a.dragging && y >= a.view.rows():
	default:
		a.ed.MoveTo(a.view.PosAt(a.ed, x, y), a.dragging || ev.Modifiers()&tcell.ModShift != 0)
		a.dragging = true
		a.view.Follow(a.ed)
	}
}

var errClosed = errors.New("Nordo is closing")

// do runs fn on the event loop and waits for it.
func (a *app) do(fn func() error) error {
	res := make(chan error, 1)
	select {
	case a.calls <- func() { res <- fn() }:
		return <-res
	case <-a.closed:
		return errClosed
	}
}

func (a *app) startMacro(name string) error {
	return a.background(name, func(ctx context.Context) func() {
		r := a.ed.RunMacro(ctx, name)
		return func() {
			said := a.ed.Message // what the macro's own steps had to say
			a.ed.Message = r.String()
			if r.Err == nil && said != "" {
				a.ed.Message += " | " + said
			}
		}
	})
}

// background runs work outside the event loop, one at a time, and what it
// returns back on the loop. Escape cancels ctx.
func (a *app) background(name string, work func(ctx context.Context) (done func())) error {
	if a.running != "" {
		return fmt.Errorf("already running %s", a.running)
	}
	ctx, cancel := context.WithCancel(context.Background())
	a.running, a.stop = name, cancel
	a.macros.Go(func() {
		defer cancel()
		done := work(ctx)
		a.do(func() error {
			a.running, a.stop = "", nil
			done()
			return nil
		})
	})
	return nil
}
