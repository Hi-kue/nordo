package editor

import (
	"fmt"
	"strconv"
	"strings"
	"unicode"

	"github.com/clipperhouse/displaywidth"

	"github.com/Hi-kue/nordo/internal/buffer"
)

func indentOf(line string) string {
	return line[:len(line)-len(strings.TrimLeft(line, " \t"))]
}

// newline starts a line with the same indent as the one the cursor is on.
func newline(e *Editor) error {
	if !e.Options.AutoIndent {
		e.TypeText("\n")
		return nil
	}
	e.Buf.Group(func() {
		e.deleteSelection()
		line := e.Buf.Line(e.Cursor.Line)
		before := line[:buffer.ByteCol(line, e.Cursor.Col)]
		indent := indentOf(before)
		if indent == before { // don't leave a line of only spaces behind
			e.Buf.Delete(e.lineStart(), e.Cursor)
			e.Cursor.Col = 0
		}
		e.Cursor = e.Buf.Insert(e.Cursor, "\n"+indent)
	})
	e.MoveTo(e.Cursor, false)
	return nil
}

// usesSpaces reports whether Tab should insert spaces: whatever the file
// already does, or the option if it has no indented lines yet.
func (e *Editor) usesSpaces() bool {
	for n := range min(1000, e.Buf.LineCount()) {
		switch line := e.Buf.Line(n); {
		case strings.HasPrefix(line, "\t"):
			return false
		case strings.HasPrefix(line, "  "): // a single space is often a comment
			return true
		}
	}
	return e.Options.TabsToSpaces
}

func tab(e *Editor) error {
	if _, _, ok := e.Selection(); ok {
		unit := "\t"
		if e.usesSpaces() {
			unit = strings.Repeat(" ", e.Options.TabSize)
		}
		e.eachSelectedLine(func(n int) (at, moved int) {
			if e.Buf.Line(n) == "" {
				return 0, 0
			}
			e.Buf.Insert(buffer.Pos{Line: n}, unit)
			return 0, len(unit)
		})
		return nil
	}
	if !e.usesSpaces() {
		e.TypeText("\t")
		return nil
	}
	line, x := e.Buf.Line(e.Cursor.Line), 0
	for g := displaywidth.StringGraphemes(line[:buffer.ByteCol(line, e.Cursor.Col)]); g.Next(); {
		if g.Value() == "\t" {
			x += e.Options.TabSize - x%e.Options.TabSize
		} else {
			x += g.Width()
		}
	}
	e.TypeText(strings.Repeat(" ", e.Options.TabSize-x%e.Options.TabSize))
	return nil
}

func unindent(e *Editor) error {
	e.eachSelectedLine(func(n int) (at, moved int) {
		indent := indentOf(e.Buf.Line(n))
		cut := min(len(indent), e.Options.TabSize)
		if i := strings.IndexByte(indent[:cut], '\t'); i >= 0 {
			cut = i + 1
		}
		e.Buf.Delete(buffer.Pos{Line: n}, buffer.Pos{Line: n, Col: cut})
		return 0, -cut
	})
	return nil
}

// selectedLines returns the first and last line that the selection covers, or
// the cursor's line.
func (e *Editor) selectedLines() (first, last int) {
	from, to, ok := e.Selection()
	if !ok {
		return e.Cursor.Line, e.Cursor.Line
	}
	if to.Col == 0 {
		to.Line-- // the selection only touches this line's start
	}
	return from.Line, to.Line
}

// eachSelectedLine runs fn on the selected lines as one undo step. fn returns
// the column it changed the line at and how far the text after that moved, so
// that the selection can move with it.
func (e *Editor) eachSelectedLine(fn func(n int) (at, moved int)) {
	first, last := e.selectedLines()
	e.Buf.Group(func() {
		for n := first; n <= last; n++ {
			at, moved := fn(n)
			for _, p := range []*buffer.Pos{&e.anchor, &e.Cursor} {
				if p.Line == n && p.Col > at {
					p.Col = max(at, p.Col+moved)
				}
			}
		}
	})
}

// Words are runs of letters, digits and "_". Runs of other symbols count as
// words of their own.
func kind(r rune) int {
	switch {
	case unicode.IsSpace(r):
		return 0
	case r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.IsMark(r):
		return 1
	}
	return 2
}

func (e *Editor) wordRight() buffer.Pos {
	p, line := e.Cursor, []rune(e.Buf.Line(e.Cursor.Line))
	if p.Col >= len(line) {
		return e.right()
	}
	for p.Col < len(line) && kind(line[p.Col]) == 0 {
		p.Col++
	}
	for start := p.Col; p.Col < len(line) && kind(line[p.Col]) == kind(line[start]); {
		p.Col++
	}
	return p
}

func (e *Editor) wordLeft() buffer.Pos {
	p, line := e.Cursor, []rune(e.Buf.Line(e.Cursor.Line))
	if p.Col == 0 {
		return e.left()
	}
	for p.Col > 0 && kind(line[p.Col-1]) == 0 {
		p.Col--
	}
	for end := p.Col; p.Col > 0 && kind(line[p.Col-1]) == kind(line[end-1]); {
		p.Col--
	}
	return p
}

// GoTo moves to a place written as "line" or "line:col", counting from 1.
func (e *Editor) GoTo(place string) error {
	lineText, colText, hasCol := strings.Cut(strings.TrimSpace(place), ":")
	line, err := strconv.Atoi(lineText)
	col := 1
	if err == nil && hasCol {
		col, err = strconv.Atoi(colText)
	}
	if err != nil || line < 1 || col < 1 {
		return fmt.Errorf("%q is not a line number; use 12 or 12:5", place)
	}
	e.MoveTo(buffer.Pos{Line: line - 1, Col: col - 1}, false)
	return nil
}
