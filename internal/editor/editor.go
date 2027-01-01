// Package editor is the part of Nordo that both frontends share: the cursor,
// the selection, commands, keys and macros. It draws nothing.
package editor

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/clipperhouse/displaywidth"

	"github.com/Hi-kue/nordo/internal/buffer"
	"github.com/Hi-kue/nordo/internal/syntax"
)

var (
	ErrUnknownCommand = errors.New("unknown command")
	ErrUnsaved        = errors.New("there are unsaved changes")
)

// Events are the names On accepts.
var Events = []string{"save", "change", "quit"}

// Options are the settings from the config's options section.
type Options struct {
	TabSize      int
	TabsToSpaces bool // for files with no indent of their own yet
	AutoIndent   bool
	LineNumbers  bool
	KeyViewer    bool                // show Ctrl and Alt shortcuts as they are pressed
	Theme        string              // "dark" or "light"
	ThemeColors  map[string]int32    // a custom theme's, over those of Theme
	Highlight    map[string][]string // groups to colour for each language, both named as in package syntax
	LogKeep      string
	Dashboard    bool             // show the start screen when there is no file
	SoftWrap     bool             // show long lines on several rows
	Colors       map[string]int32 // RGB, for names in ColorNames, instead of the theme's

	Recovery      bool // back up unsaved changes, and offer them after a crash
	RememberPlace bool // open files where the cursor was left

	ProjectConfig bool // let a project's own config win over the global one
}

// ColorNames are the colours a config can change.
var ColorNames = append([]string{"background", "text", "current_line", "selection", "match", "line_numbers", "status_bar", "accent"}, syntax.Groups...)

// Command does one thing to the editor. An error is shown to the user.
type Command func(*Editor) error

// Editor is one open file. It must only be used from one goroutine; see Do.
type Editor struct {
	Buf       *buffer.Buffer
	Cursor    buffer.Pos
	Options   Options
	Keys      *Keymap
	Message   string // shown in the status bar
	Query     string // what find looks for
	Clipboard string
	PageSize  int // lines that page_up and page_down move
	WantQuit  bool
	StateDir  string // where backups and cursor places are kept
	LogDir    string // where macros with trace = "logs" write

	// Do runs fn on the goroutine that owns the editor and waits for it. A
	// frontend that runs macros in the background sets it.
	Do func(fn func() error) error
	// SystemCopy and SystemPaste, if set, reach the computer's clipboard.
	// SystemPaste returns false if it can't.
	SystemCopy  func(text string)
	SystemPaste func() (text string, ok bool)
	// StartMacro, if set, runs a macro without waiting for it to finish.
	StartMacro func(name string) error
	// MoveRows, if set, moves p by rows as the screen shows them, aiming for
	// goal, or for its own column if goal is -1. It returns false to leave it
	// to the editor, which counts lines.
	MoveRows func(p buffer.Pos, goal, rows int) (to buffer.Pos, newGoal int, ok bool)
	// OnOpen, if set, runs after OpenPath has opened a file.
	OnOpen func()
	// OnSave, if set, runs after the file is saved and the save hooks have run.
	OnSave func()

	anchor   buffer.Pos
	selected bool
	goalCol  int // the column up and down aim for, or -1
	search   search
	syntax   syntax.Highlighter
	typing   bool // the last edit was typing, which undoes as one step

	commands map[string]Command
	macros   map[string]Macro
	hooks    map[string][]func()
	inHook   bool
	seenRev  int
}

// New returns an editor for buf with the default keys and options.
func New(buf *buffer.Buffer) *Editor {
	e := &Editor{
		PageSize: 20,
		StateDir: DefaultStateDir(),
		LogDir:   filepath.Join(DefaultStateDir(), "logs"),
		Do:       func(fn func() error) error { return fn() },
		commands: map[string]Command{},
	}
	e.ResetConfig()
	for name, c := range Builtins {
		e.commands[name] = c
	}
	e.setBuffer(buf)
	return e
}

// ResetConfig undoes all that a config has set, so that another can be applied.
func (e *Editor) ResetConfig() {
	e.Options = Options{TabSize: 4, AutoIndent: true, LineNumbers: true, KeyViewer: true, Dashboard: true, Recovery: true, RememberPlace: true, Theme: "dark", LogKeep: "1d"}
	e.Keys = DefaultKeymap()
	e.macros, e.hooks = map[string]Macro{}, map[string][]func(){}
	e.OnOpen = nil
}

func (e *Editor) setBuffer(buf *buffer.Buffer) {
	e.Buf, e.Cursor, e.seenRev = buf, buffer.Pos{}, buf.Rev()
	e.selected, e.typing, e.goalCol = false, false, -1
}

// OpenPath replaces the text with another file. Unless force is set, it
// returns ErrUnsaved rather than drop unsaved changes.
func (e *Editor) OpenPath(path string, force bool) error {
	if e.Buf.Modified() && !force {
		return ErrUnsaved
	}
	buf, err := buffer.Open(path)
	if err != nil {
		return err
	}
	e.setBuffer(buf)
	if e.OnOpen != nil {
		e.OnOpen()
	}
	return nil
}

// Register adds a command, or replaces one. Frontends use it for commands
// that need a screen, such as command_bar.
func (e *Editor) Register(name string, c Command) { e.commands[name] = c }

// Known reports whether name is a command or a macro.
func (e *Editor) Known(name string) bool {
	return e.commands[name] != nil || e.IsMacro(name)
}

// Run runs a command or a macro by name.
func (e *Editor) Run(name string) error {
	if e.IsMacro(name) {
		if e.StartMacro != nil {
			return e.StartMacro(name)
		}
		return e.RunMacro(context.Background(), name).Err
	}
	c := e.commands[name]
	if c == nil {
		return fmt.Errorf("%w: %s", ErrUnknownCommand, name)
	}
	e.typing = false
	err := c(e)
	e.checkChange()
	return err
}

// Press runs what a key is bound to, and reports whether it is bound.
func (e *Editor) Press(key string) (bool, error) {
	b, ok := e.Keys.Lookup(key)
	if !ok {
		return false, nil
	}
	if b.Fn != nil {
		return true, b.Fn()
	}
	return true, e.Run(b.Command)
}

// TypeText replaces the selection with text, or inserts it at the cursor.
func (e *Editor) TypeText(text string) {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	edit := func() {
		e.deleteSelection()
		e.Cursor = e.Buf.Insert(e.Cursor, text)
	}
	if e.typing && !e.selected {
		e.Buf.Extend(edit)
	} else {
		e.Buf.Group(edit)
	}
	e.typing = text != "\n"
	e.goalCol = -1
	e.checkChange()
}

func (e *Editor) copy(text string) {
	e.Clipboard = text
	if e.SystemCopy != nil {
		e.SystemCopy(text)
	}
}

// PasteText is what paste would insert: the computer's clipboard, or what was
// last copied here if that can't be read.
func (e *Editor) PasteText() string {
	if e.SystemPaste != nil {
		if text, ok := e.SystemPaste(); ok {
			return text
		}
	}
	return e.Clipboard
}

// Paste is TypeText as an undo step of its own.
func (e *Editor) Paste(text string) {
	e.typing = false
	e.TypeText(text)
	e.typing = false
}

// Recover replaces the whole text with a backup of it, as one undo step.
func (e *Editor) Recover(text string, cursor buffer.Pos) {
	e.Buf.Group(func() {
		e.Buf.Delete(buffer.Pos{}, e.Buf.End())
		e.Buf.Insert(buffer.Pos{}, text)
	})
	e.MoveTo(cursor, false)
	e.checkChange()
}

// Selection returns the selected range in order.
func (e *Editor) Selection() (from, to buffer.Pos, ok bool) {
	from, to = e.anchor, e.Cursor
	if to.Less(from) {
		from, to = to, from
	}
	return from, to, e.selected && from != to
}

// MoveTo puts the cursor at the nearest place to p that exists, never inside
// a character. With extend, everything passed over is selected.
func (e *Editor) MoveTo(p buffer.Pos, extend bool) {
	if extend && !e.selected {
		e.anchor = e.Cursor
	}
	e.selected = extend
	p = e.Buf.Clamp(p)
	p.Col = snap(e.Buf.Line(p.Line), p.Col)
	e.Cursor = p
	e.typing, e.goalCol = false, -1
}

func (e *Editor) SelectRange(from, to buffer.Pos) {
	e.MoveTo(from, false)
	e.MoveTo(to, true)
}

func (e *Editor) deleteSelection() bool {
	from, to, ok := e.Selection()
	e.selected = false
	if ok {
		e.Buf.Delete(from, to)
		e.Cursor = from
	}
	return ok
}

// On calls fn after an event: "save", "change" or "quit".
func (e *Editor) On(event string, fn func()) {
	if !slices.Contains(Events, event) {
		panic("editor: unknown event " + event)
	}
	e.hooks[event] = append(e.hooks[event], fn)
}

// emit runs the hooks for an event. What a hook does fires no more hooks, so
// a change hook that edits can't loop forever.
func (e *Editor) emit(event string) {
	if e.inHook {
		return
	}
	e.inHook = true
	defer func() { e.inHook = false }()
	for _, fn := range e.hooks[event] {
		fn()
	}
	e.seenRev = e.Buf.Rev()
}

func (e *Editor) checkChange() {
	if !e.inHook && e.seenRev != e.Buf.Rev() {
		e.seenRev = e.Buf.Rev()
		e.emit("change")
	}
}

// Characters on screen can be several runes, such as flags and many emoji.
// These find where they start and end, as rune columns.

// snap moves col back to the start of the character it is inside.
func snap(line string, col int) int {
	at := 0
	for g := displaywidth.StringGraphemes(line); g.Next(); {
		n := len([]rune(g.Value()))
		if at+n > col {
			return at
		}
		at += n
	}
	return at
}

func prevCol(line string, col int) int { return snap(line, col-1) }

func nextCol(line string, col int) int {
	at := 0
	for g := displaywidth.StringGraphemes(line); g.Next(); {
		if at += len([]rune(g.Value())); at > col {
			return at
		}
	}
	return at
}
