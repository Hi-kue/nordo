package tui

import (
	"github.com/Hi-kue/nordo/internal/buffer"
	"github.com/Hi-kue/nordo/internal/editor"
)

// row is one row of a line. Without wrapping, each line has only row 0.
type row struct{ line, n int }

func (r row) before(s row) bool { return r.line < s.line || r.line == s.line && r.n < s.n }

// WrapStarts returns the screen columns at which the rows of a line start,
// if they are w wide. It breaks after spaces where it can. A single space may
// take the column after the row, which the caller keeps free.
func WrapStarts(line string, tab, w int) []int {
	starts := []int{0}
	start, space := 0, 0
	EachCell(line, tab, func(c Cell) bool {
		for c.X > start && c.X+c.W-start > w && (c.S != " " || c.W > 1 || c.X-start > w) {
			if start = c.X; space > starts[len(starts)-1] {
				start = space
			}
			starts = append(starts, start)
		}
		if c.S == " " {
			space = c.X + c.W
		}
		return true
	})
	return starts
}

// starts returns the screen columns at which the rows of line n start.
func (v *View) starts(ed *editor.Editor, n int) []int {
	if !ed.Options.SoftWrap {
		return []int{v.Left}
	}
	return WrapStarts(ed.Buf.Line(n), ed.Options.TabSize, max(1, v.W-v.Gutter(ed)-1))
}

// rowAt is the row that screen column x is in.
func rowAt(starts []int, x int) int {
	n := len(starts) - 1
	for n > 0 && starts[n] > x {
		n--
	}
	return n
}

// step moves up or down by rows, and stops at the first and the last one.
func (v *View) step(ed *editor.Editor, at row, rows int) row {
	at.line = max(0, min(at.line, ed.Buf.LineCount()-1))
	last := len(v.starts(ed, at.line)) - 1
	at.n = min(at.n, last)
	for rows > last-at.n && at.line < ed.Buf.LineCount()-1 {
		rows -= last - at.n + 1
		at = row{at.line + 1, 0}
		last = len(v.starts(ed, at.line)) - 1
	}
	for -rows > at.n && at.line > 0 {
		rows += at.n + 1
		at.line--
		last = len(v.starts(ed, at.line)) - 1
		at.n = last
	}
	at.n = max(0, min(at.n+rows, last))
	return at
}

// posIn is the position x columns into a row.
func (v *View) posIn(ed *editor.Editor, at row, x int) buffer.Pos {
	starts := v.starts(ed, at.line)
	x += starts[at.n]
	if at.n+1 < len(starts) {
		x = min(x, starts[at.n+1]-1) // stay in this row
	}
	return buffer.Pos{Line: at.line, Col: ColAt(ed.Buf.Line(at.line), x, ed.Options.TabSize)}
}

// MoveRows is the editor's MoveRows. Without wrapping it does nothing.
func (v *View) MoveRows(ed *editor.Editor, p buffer.Pos, goal, rows int) (buffer.Pos, int, bool) {
	if !ed.Options.SoftWrap {
		return p, goal, false
	}
	starts := v.starts(ed, p.Line)
	x := DisplayCol(ed.Buf.Line(p.Line), p.Col, ed.Options.TabSize)
	at := row{p.Line, rowAt(starts, x)}
	if goal < 0 {
		goal = x - starts[at.n]
	}
	return v.posIn(ed, v.step(ed, at, rows), goal), goal, true
}
