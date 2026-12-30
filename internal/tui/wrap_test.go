package tui

import (
	"fmt"
	"strings"
	"testing"

	"github.com/Hi-kue/nordo/internal/buffer"
	"github.com/Hi-kue/nordo/internal/editor"
)

func TestWrapStarts(t *testing.T) {
	for _, c := range []struct {
		line string
		w    int
		want string
	}{
		{"", 5, "[0]"},
		{"abcde", 5, "[0]"},
		{"abcdef", 5, "[0 5]"},
		{"ab cd ef", 5, "[0 6]"}, // the space fits in the spare column
		{"ab cdefg hi", 5, "[0 3 9]"},
		{"ab cdefghijk", 5, "[0 3 8]"},
		{"日本語", 5, "[0 4]"},
		{"日本", 1, "[0 2]"}, // wider than the screen
		{"\tx\ty", 6, "[0 4]"},
	} {
		if got := fmt.Sprint(wrapStarts(c.line, 4, c.w)); got != c.want {
			t.Errorf("%q in %d: got %s, want %s", c.line, c.w, got, c.want)
		}
	}
}

func TestWrappedView(t *testing.T) {
	// 10 columns: 5 for the line numbers, 4 for text and 1 spare.
	ed := editor.New(buffer.New("abcdefghij\nx\nlmnopq"))
	ed.Options.SoftWrap = true
	v := view{w: 10, h: 4} // 3 rows of text
	down := func(from buffer.Pos, rows int) buffer.Pos {
		p, _, ok := v.moveRows(ed, from, -1, rows)
		eq(t, ok, true)
		return p
	}
	eq(t, down(buffer.Pos{Col: 1}, 1), buffer.Pos{Col: 5})
	eq(t, down(buffer.Pos{Col: 1}, 2), buffer.Pos{Col: 9})
	eq(t, down(buffer.Pos{Col: 3}, 2), buffer.Pos{Col: 10}) // the row is short
	eq(t, down(buffer.Pos{Col: 3}, 3), buffer.Pos{Line: 1, Col: 1})
	eq(t, down(buffer.Pos{Line: 2, Col: 5}, -2), buffer.Pos{Line: 1, Col: 1})
	eq(t, down(buffer.Pos{Col: 5}, -9), buffer.Pos{Col: 1})
	eq(t, down(buffer.Pos{Col: 5}, 99), buffer.Pos{Line: 2, Col: 5})

	ed.MoveTo(buffer.Pos{Line: 1}, false) // the fourth row
	v.follow(ed)
	eq(t, v.top, 0)
	eq(t, v.topRow, 1)
	eq(t, v.posAt(ed, 6, 0), buffer.Pos{Col: 5})
	eq(t, v.posAt(ed, 9, 0), buffer.Pos{Col: 7}) // past the row's end, but on it
	eq(t, v.posAt(ed, 5, 2), buffer.Pos{Line: 1})
	v.scroll(ed, 1)
	eq(t, v.topRow, 2)
	v.scroll(ed, 99)
	eq(t, v.top, 2)
	eq(t, v.posAt(ed, 9, 2), ed.Buf.End())
	v.scroll(ed, -99)
	eq(t, v.top+v.topRow, 0)
	ed.Options.SoftWrap = false
	v.scroll(ed, 1)
	eq(t, v.top, 1)
	v = view{w: 1, h: 1} // must not panic
	ed.Options.SoftWrap = true
	v.follow(ed)
}

func TestWrapOnScreen(t *testing.T) {
	s := start(t, strings.Repeat("word ", 30)+"\nnext")
	s.see(1, "2 next")
	s.keys("\x1bz")
	s.see(2, "2 next")
	eq(t, strings.HasPrefix(s.row(1), "     word word"), true)
	s.keys("\x1b[B", "X") // down goes to the second half of the line
	s.see(1, "     Xword")
	s.keys("\x1b[F", "Y")
	s.see(1, "word Y")
	s.keys("\x1b[B", "\x1b[B", "Z")
	s.see(2, "2 nextZ")
	s.keys("\x1bz")
	s.see(1, "2 nextZ")
	s.keys(ctrlQ, "n")
	s.exits()
}
