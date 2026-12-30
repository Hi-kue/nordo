package editor_test

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/Hi-kue/nordo/internal/buffer"
	. "github.com/Hi-kue/nordo/internal/editor"
)

func edFile(t *testing.T, name, text string) *Editor {
	t.Helper()
	e := newEd(text)
	if err := e.Buf.SaveAs(filepath.Join(t.TempDir(), name), true); err != nil {
		t.Fatal(err)
	}
	return e
}

func TestToggleComment(t *testing.T) {
	for _, c := range []struct{ file, text, want string }{
		{"a.go", "\tif x {\n\n\t\ty()\n\t}", "\t// if x {\n\n\t// \ty()\n\t// }"},
		{"a.py", "a\n  b", "# a\n#   b"},
		{"a.lua", "a", "-- a"},
		{"a.sh", "a", "# a"},
		{"a.zig", "a", "// a"},
		{"a.c", "// a\nb", "// // a\n// b"}, // not all are comments yet, so none are undone
	} {
		e := edFile(t, c.file, c.text)
		run(t, e, "select_all", "toggle_comment")
		eq(t, e.Buf.String(), c.want)
		run(t, e, "toggle_comment")
		eq(t, e.Buf.String(), c.text)
		run(t, e, "undo", "undo")
		eq(t, e.Buf.String(), c.text)
	}

	e := edFile(t, "a.go", "\tabc\n\t//def")
	e.MoveTo(pos(0, 2), false)
	run(t, e, "toggle_comment")
	eq(t, e.Cursor, pos(0, 5)) // still before the b
	run(t, e, "toggle_comment")
	eq(t, e.Cursor, pos(0, 2))
	e.MoveTo(pos(0, 0), false)
	run(t, e, "toggle_comment")
	eq(t, e.Cursor, pos(0, 0)) // it was before the change
	e.MoveTo(pos(1, 2), false) // inside the marker
	run(t, e, "toggle_comment")
	eq(t, e.Buf.Line(1), "\tdef")
	eq(t, e.Cursor, pos(1, 1))

	for _, name := range []string{"a.txt", "a.html"} {
		if edFile(t, name, "a").Run("toggle_comment") == nil {
			t.Errorf("%s: want an error", name)
		}
	}
}

func TestBrackets(t *testing.T) {
	text := "f(é[1], \")\") {\n\t// }\n\tx := '{'\n}"
	e := edFile(t, "a.go", text)
	for from, want := range map[buffer.Pos]buffer.Pos{
		pos(0, 1):  pos(0, 11), // the one in the string doesn't count
		pos(0, 2):  pos(0, 11), // just after it works too
		pos(0, 11): pos(0, 1),
		pos(0, 3):  pos(0, 5),
		pos(0, 13): pos(3, 0),
		pos(3, 0):  pos(0, 13),
		pos(3, 1):  pos(0, 13),
	} {
		e.MoveTo(from, false)
		_, match, ok := e.Bracket(100)
		if !ok || match != want {
			t.Errorf("from %v: got %v %v, want %v", from, match, ok, want)
		}
	}
	for _, from := range []buffer.Pos{pos(0, 0), pos(0, 9), pos(1, 4), pos(2, 7)} {
		e.MoveTo(from, false)
		if _, _, ok := e.Bracket(100); ok {
			t.Errorf("%v has no bracket", from)
		}
	}
	e.MoveTo(pos(0, 13), false)
	if _, _, ok := e.Bracket(2); ok {
		t.Error("looked past the limit")
	}
	run(t, e, "goto_bracket")
	eq(t, e.Cursor, pos(3, 0))

	e = newEd("(a (b)") // plain text, and never closed
	if e.Run("goto_bracket") == nil {
		t.Error("want an error")
	}
	e = newEd("(" + strings.Repeat("\n", 200_000) + ")")
	run(t, e, "goto_bracket")
	eq(t, e.Cursor.Line, 200_000)
}
