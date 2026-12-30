package editor_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Hi-kue/nordo/internal/buffer"
	. "github.com/Hi-kue/nordo/internal/editor"
)

func pos(line, col int) buffer.Pos { return buffer.Pos{Line: line, Col: col} }

func eq[T comparable](t *testing.T, got, want T) {
	t.Helper()
	if got != want {
		t.Fatalf("got %#v, want %#v", got, want)
	}
}

func newEd(text string) *Editor { return New(buffer.New(text)) }

func run(t *testing.T, e *Editor, names ...string) {
	t.Helper()
	for _, n := range names {
		if err := e.Run(n); err != nil {
			t.Fatalf("%s: %v", n, err)
		}
	}
}

func fileEd(t *testing.T, text string) *Editor {
	t.Helper()
	p := filepath.Join(t.TempDir(), "f.txt")
	os.WriteFile(p, []byte(text), 0o644)
	b, err := buffer.Open(p)
	if err != nil {
		t.Fatal(err)
	}
	return New(b)
}

func TestTypeTextMovesCursor(t *testing.T) {
	e := newEd("")
	e.TypeText("hi\nyo")
	eq(t, e.Cursor, pos(1, 2))
	eq(t, e.Buf.String(), "hi\nyo")
}

func TestTypingUndoesAsARun(t *testing.T) {
	e := newEd("")
	for _, s := range []string{"a", "b", "\n", "c", "d"} {
		e.TypeText(s)
	}
	run(t, e, "undo")
	eq(t, e.Buf.String(), "ab\n")
	e.TypeText("x")
	run(t, e, "cursor_left")
	e.TypeText("y")
	run(t, e, "undo")
	eq(t, e.Buf.String(), "ab\nx")
	eq(t, e.Cursor, pos(1, 0))
}

func TestCursorWrapsBetweenLines(t *testing.T) {
	e := newEd("ab\ncd")
	run(t, e, "line_end", "cursor_right")
	eq(t, e.Cursor, pos(1, 0))
	run(t, e, "cursor_left")
	eq(t, e.Cursor, pos(0, 2))
	run(t, e, "file_end", "cursor_right")
	eq(t, e.Cursor, pos(1, 2))
	run(t, e, "file_start", "cursor_left")
	eq(t, e.Cursor, pos(0, 0))
}

func TestCursorMovesOverWholeCharacters(t *testing.T) {
	e := newEd("😀❤️🇨🇦x")
	for _, col := range []int{1, 3, 5, 6} {
		run(t, e, "cursor_right")
		eq(t, e.Cursor.Col, col)
	}
	for _, col := range []int{5, 3, 1, 0} {
		run(t, e, "cursor_left")
		eq(t, e.Cursor.Col, col)
	}
	run(t, e, "cursor_right", "delete")
	eq(t, e.Buf.String(), "😀🇨🇦x")
	run(t, e, "cursor_right", "backspace")
	eq(t, e.Buf.String(), "😀x")
}

func TestUpDownKeepsColumn(t *testing.T) {
	e := newEd("long line\nab\nanother")
	e.Cursor = pos(0, 7)
	run(t, e, "cursor_down")
	eq(t, e.Cursor, pos(1, 2))
	run(t, e, "cursor_down")
	eq(t, e.Cursor, pos(2, 7))
	run(t, e, "cursor_down")
	eq(t, e.Cursor, pos(2, 7))
	run(t, e, "cursor_up", "cursor_up", "cursor_up")
	eq(t, e.Cursor, pos(0, 7))
}

func TestVerticalMoveNeverSplitsACharacter(t *testing.T) {
	e := newEd("ab\n🇨🇦")
	e.Cursor = pos(0, 1)
	run(t, e, "cursor_down")
	eq(t, e.Cursor, pos(1, 0))
}

func TestSelection(t *testing.T) {
	e := newEd("hello world")
	run(t, e, "select_right", "select_right")
	from, to, ok := e.Selection()
	eq(t, ok, true)
	eq(t, from, pos(0, 0))
	eq(t, to, pos(0, 2))
	run(t, e, "copy", "line_end")
	_, _, ok = e.Selection()
	eq(t, ok, false)
	run(t, e, "paste")
	eq(t, e.Buf.String(), "hello worldhe")
	run(t, e, "select_all")
	e.TypeText("x")
	eq(t, e.Buf.String(), "x")
	run(t, e, "undo")
	eq(t, e.Buf.String(), "hello worldhe")
	run(t, e, "select_all", "cut")
	eq(t, e.Buf.String(), "")
	eq(t, e.Clipboard, "hello worldhe")
	run(t, e, "paste", "select_all", "backspace")
	eq(t, e.Buf.String(), "")
}

func TestSystemClipboard(t *testing.T) {
	e := newEd("ab\ncd")
	var system []string
	e.SystemCopy = func(s string) { system = append(system, s) }
	e.SystemPaste = func() (string, bool) { return "from\r\nanother app", true }
	run(t, e, "copy", "copy", "cut_line") // the same text twice is still copied twice
	eq(t, strings.Join(system, "|"), "ab\n|ab\n|ab\n")
	run(t, e, "paste")
	eq(t, e.Buf.String(), "from\nanother appcd")

	e.SystemPaste = func() (string, bool) { return "", false } // no clipboard to read
	run(t, e, "select_all", "paste")
	eq(t, e.Buf.String(), "ab\n")

	e.SystemPaste = func() (string, bool) { return "", true } // it holds a picture, say
	run(t, e, "select_all")
	if e.Run("paste") == nil {
		t.Fatal("want an error")
	}
	eq(t, e.Buf.String(), "ab\n")
}

func TestArrowLeavesSelectionAtItsEdge(t *testing.T) {
	e := newEd("abcd")
	run(t, e, "cursor_right", "select_right", "select_right", "cursor_left")
	eq(t, e.Cursor, pos(0, 1))
	run(t, e, "select_right", "select_right", "cursor_right")
	eq(t, e.Cursor, pos(0, 3))
}

func TestCopyWithoutSelectionTakesTheLine(t *testing.T) {
	e := newEd("a\nb")
	run(t, e, "copy")
	eq(t, e.Clipboard, "a\n")
	run(t, e, "cut")
	eq(t, e.Buf.String(), "b")
}

func TestCutLineAndDuplicateLine(t *testing.T) {
	e := newEd("a\nb")
	run(t, e, "duplicate_line")
	eq(t, e.Buf.String(), "a\na\nb")
	eq(t, e.Cursor, pos(1, 0))
	run(t, e, "undo")
	eq(t, e.Buf.String(), "a\nb")
	run(t, e, "file_end", "cut_line")
	eq(t, e.Buf.String(), "a")
	eq(t, e.Clipboard, "b\n")
	run(t, e, "cut_line")
	eq(t, e.Buf.String(), "")
}

func TestFind(t *testing.T) {
	e := newEd("Foo bar\nfoo (x")
	e.Query = "foo"
	run(t, e, "find")
	from, to, _ := e.Selection()
	eq(t, from, pos(0, 0))
	eq(t, to, pos(0, 3))
	run(t, e, "find_next")
	from, _, _ = e.Selection()
	eq(t, from, pos(1, 0))
	run(t, e, "find_next") // wraps
	from, _, _ = e.Selection()
	eq(t, from, pos(0, 0))
	e.Query = "(x" // plain text, not a pattern
	run(t, e, "find")
	from, _, _ = e.Selection()
	eq(t, from, pos(1, 4))
	e.Query = "zzz"
	if e.Run("find") == nil {
		t.Fatal("want a not-found error")
	}
	e.Query = ""
	if e.Run("find_next") == nil {
		t.Fatal("want an error for an empty search")
	}
}

func TestFindWrapsWithinTheCursorLine(t *testing.T) {
	e := newEd("abc")
	e.Cursor = pos(0, 2)
	e.Query = "ab"
	run(t, e, "find")
	from, _, _ := e.Selection()
	eq(t, from, pos(0, 0))
}

func TestQuit(t *testing.T) {
	e := newEd("a")
	run(t, e, "quit")
	eq(t, e.WantQuit, true)

	e = newEd("a")
	e.TypeText("b")
	eq(t, errors.Is(e.Run("quit"), ErrUnsaved), true)
	eq(t, e.WantQuit, false)
	run(t, e, "quit_force")
	eq(t, e.WantQuit, true)
}

func TestEventsFire(t *testing.T) {
	e := fileEd(t, "a")
	n := map[string]int{}
	for _, ev := range Events {
		e.On(ev, func() { n[ev]++ })
	}
	run(t, e, "cursor_right")
	eq(t, n["change"], 0)
	e.TypeText("b")
	run(t, e, "duplicate_line")
	eq(t, n["change"], 2)
	run(t, e, "save")
	eq(t, n["save"], 1)
	eq(t, n["quit"], 0)
	run(t, e, "quit")
	eq(t, n["quit"], 1)
}

func TestChangeHookThatEditsDoesNotLoop(t *testing.T) {
	e := newEd("")
	n := 0
	e.On("change", func() { n++; e.TypeText("!") })
	e.TypeText("a")
	eq(t, n, 1)
	eq(t, e.Buf.String(), "a!")
}

func TestSaveFailureFiresNoEvent(t *testing.T) {
	e := newEd("a")
	fired := false
	e.On("save", func() { fired = true })
	if e.Run("save") == nil {
		t.Fatal("want an error")
	}
	eq(t, fired, false)
}

func TestUnknownCommand(t *testing.T) {
	eq(t, errors.Is(newEd("").Run("nope"), ErrUnknownCommand), true)
}

func TestOpenPath(t *testing.T) {
	e := newEd("a")
	e.TypeText("x")
	p := filepath.Join(t.TempDir(), "o")
	os.WriteFile(p, []byte("other"), 0o644)
	eq(t, errors.Is(e.OpenPath(p, false), ErrUnsaved), true)
	eq(t, e.Buf.String(), "xa")
	if err := e.OpenPath(p, true); err != nil {
		t.Fatal(err)
	}
	eq(t, e.Buf.String(), "other")
	eq(t, e.Cursor, pos(0, 0))
}

func TestRecoverKeepsLineEndings(t *testing.T) {
	for _, text := range []string{"a\r\nb\nc\r\n", "a\r\nb\r\n", "a\nb\n"} {
		e := newEd(text)
		e.TypeText("x")
		e.Recover("new\n"+text, pos(0, 0))
		want := "new\n" + text
		if text == "a\r\nb\r\n" { // a file with one kind of ending keeps it
			want = "new\r\n" + text
		}
		eq(t, e.Buf.String(), want)
		run(t, e, "undo")
		eq(t, e.Buf.String(), "x"+text)
	}
}

func TestTypedTextNeverAddsWindowsEndings(t *testing.T) {
	e := newEd("a\n")
	e.TypeText("x\r\ny")
	eq(t, e.Buf.String(), "x\nya\n")
}
