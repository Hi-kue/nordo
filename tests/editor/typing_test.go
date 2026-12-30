package editor_test

import (
	"strings"
	"testing"

	"github.com/Hi-kue/nordo/internal/buffer"
)

func TestNewlineKeepsIndent(t *testing.T) {
	for _, c := range []struct {
		text string
		at   buffer.Pos
		want string
	}{
		{"\tif x {", pos(0, 7), "\tif x {\n\t"},
		{"    ab", pos(0, 5), "    a\n    b"},
		{"    ab", pos(0, 2), "\n    ab"}, // inside the indent, no spaces are left behind
		{"ab", pos(0, 2), "ab\n"},
		{"\tx\n\t\t", pos(1, 2), "\tx\n\n\t\t"}, // a line of only indent is left empty
	} {
		e := newEd(c.text)
		e.Cursor = c.at
		run(t, e, "newline")
		eq(t, e.Buf.String(), c.want)
		run(t, e, "undo")
		eq(t, e.Buf.String(), c.text)
	}
	e := newEd("\tab")
	e.Options.AutoIndent = false
	run(t, e, "line_end", "newline")
	eq(t, e.Buf.String(), "\tab\n")
	e = newEd("\tab\ncd")
	e.SelectRange(pos(0, 2), pos(1, 1))
	run(t, e, "newline")
	eq(t, e.Buf.String(), "\ta\n\td")
}

func TestPasteIsNotReindented(t *testing.T) {
	e := newEd("\t")
	run(t, e, "line_end")
	e.Paste("a\nb")
	eq(t, e.Buf.String(), "\ta\nb")
}

func TestTabInsertsWhatTheFileUses(t *testing.T) {
	for _, c := range []struct {
		text   string
		spaces bool
		want   string
	}{
		{"", false, "\t"},
		{"", true, "    "},
		{"ab", true, "ab  "}, // up to the next stop
		{"😀", true, "😀  "},
		{"def f():\n    pass\nx", false, "def f():\n    pass\nx   "},
		{"func f() {\n\tx\n}", true, "func f() {\n\tx\n}\t"},
		{"/*\n * comment\n */", false, "/*\n * comment\n */\t"}, // one space isn't an indent
	} {
		e := newEd(c.text)
		e.Options.TabsToSpaces = c.spaces
		run(t, e, "file_end", "tab")
		eq(t, e.Buf.String(), c.want)
	}
}

func TestIndentSelection(t *testing.T) {
	e := newEd("a\n\nbc\nd")
	e.SelectRange(pos(0, 0), pos(3, 0)) // line 3 is only touched at its start
	run(t, e, "tab")
	eq(t, e.Buf.String(), "\ta\n\n\tbc\nd")
	from, to, ok := e.Selection()
	eq(t, ok, true)
	eq(t, from, pos(0, 0))
	eq(t, to, pos(3, 0))
	run(t, e, "tab", "unindent")
	eq(t, e.Buf.String(), "\ta\n\n\tbc\nd")
	run(t, e, "undo", "undo", "undo")
	eq(t, e.Buf.String(), "a\n\nbc\nd")

	e = newEd("abc")
	e.SelectRange(pos(0, 1), pos(0, 2))
	run(t, e, "tab")
	eq(t, e.Buf.String(), "\tabc")
	from, to, _ = e.Selection()
	eq(t, from, pos(0, 2))
	eq(t, to, pos(0, 3))
}

func TestUnindentLine(t *testing.T) {
	e := newEd("\t\tx")
	run(t, e, "line_end", "unindent")
	eq(t, e.Buf.String(), "\tx")
	eq(t, e.Cursor, pos(0, 2))
	e = newEd("      x")
	run(t, e, "unindent")
	eq(t, e.Buf.String(), "  x")
	run(t, e, "unindent", "unindent")
	eq(t, e.Buf.String(), "x")
}

func TestWordMoves(t *testing.T) {
	text := "foo.bar_1  (héy)\n  next"
	e := newEd(text)
	for _, want := range []buffer.Pos{pos(0, 3), pos(0, 4), pos(0, 9), pos(0, 12), pos(0, 15), pos(0, 16), pos(1, 0), pos(1, 6), pos(1, 6)} {
		run(t, e, "word_right")
		eq(t, e.Cursor, want)
	}
	for _, want := range []buffer.Pos{pos(1, 2), pos(1, 0), pos(0, 16), pos(0, 15), pos(0, 12), pos(0, 11), pos(0, 4), pos(0, 3), pos(0, 0), pos(0, 0)} {
		run(t, e, "word_left")
		eq(t, e.Cursor, want)
	}
	run(t, e, "select_word_right", "select_word_right")
	_, to, _ := e.Selection()
	eq(t, to, pos(0, 4))
	run(t, e, "delete_word_right") // takes the selection
	eq(t, e.Buf.Line(0), "bar_1  (héy)")
	run(t, e, "delete_word_right")
	eq(t, e.Buf.Line(0), "  (héy)")
	run(t, e, "line_end", "delete_word_left", "delete_word_left")
	eq(t, e.Buf.Line(0), "  (")
}

func TestDeleteWordStopsAtSymbols(t *testing.T) {
	e := newEd("a\nuser.first_name aaaaaaaaaaaaaaaa")
	run(t, e, "file_end")
	for _, want := range []string{"a\nuser.first_name ", "a\nuser.", "a\nuser", "a\n", "a", ""} {
		run(t, e, "delete_word_left")
		eq(t, e.Buf.String(), want)
	}
	run(t, e, "delete_word_left", "undo")
	eq(t, e.Buf.String(), "a")
}

func TestGoTo(t *testing.T) {
	e := newEd("one\ntwo\nthree")
	for in, want := range map[string]buffer.Pos{
		"2": pos(1, 0), " 3:2 ": pos(2, 1), "99": pos(2, 5), "1:99": pos(0, 3),
	} {
		eq(t, e.GoTo(in), nil)
		eq(t, e.Cursor, want)
	}
	for _, bad := range []string{"", "x", "0", "-1", "2:x", "2:0", strings.Repeat("9", 30)} {
		if e.GoTo(bad) == nil {
			t.Fatalf("%q was accepted", bad)
		}
	}
}
