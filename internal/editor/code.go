package editor

import (
	"errors"
	"math"
	"strings"

	"github.com/Hi-kue/nordo/internal/buffer"
	"github.com/Hi-kue/nordo/internal/syntax"
)

// Syntax knows the language of the text as it is now.
func (e *Editor) Syntax() *syntax.Highlighter {
	e.syntax.Use(e.Buf, e.Options.Highlight)
	return &e.syntax
}

// toggleComment comments out the selected lines, or uncomments them if every
// one is a comment already. Empty lines are left alone.
func toggleComment(e *Editor) error {
	mark := e.Syntax().LineComment()
	if mark == "" {
		return errors.New("Nordo doesn't know how to write line comments in this kind of file")
	}
	first, last := e.selectedLines()
	all, indent, shared := true, "", false
	for n := first; n <= last; n++ {
		line := e.Buf.Line(n)
		text := strings.TrimLeft(line, " \t")
		if text == "" {
			continue
		}
		all = all && strings.HasPrefix(text, mark)
		if !shared {
			indent, shared = indentOf(line), true
		}
		for !strings.HasPrefix(line, indent) {
			indent = indent[:len(indent)-1]
		}
	}
	e.eachSelectedLine(func(n int) (at, moved int) {
		line := e.Buf.Line(n)
		own := indentOf(line)
		if own == line {
			return 0, 0
		}
		if !all {
			at = len(indent)
			e.Buf.Insert(buffer.Pos{Line: n, Col: at}, mark+" ")
			return at, len(mark) + 1
		}
		at, moved = len(own), len(mark)
		if strings.HasPrefix(line[at+moved:], " ") {
			moved++
		}
		e.Buf.Delete(buffer.Pos{Line: n, Col: at}, buffer.Pos{Line: n, Col: at + moved})
		return at, -moved
	})
	return nil
}

const opening, closing = "([{", ")]}"

// Bracket finds the bracket at the cursor, or else just before it, and its
// partner, looking through at most limit lines. Those in strings and comments
// don't count.
func (e *Editor) Bracket(limit int) (at, match buffer.Pos, ok bool) {
	code := e.Syntax()
	line := []rune(code.Code(e.Cursor.Line))
	at = e.Cursor
	if at.Col >= len(line) || !strings.ContainsRune(opening+closing, line[at.Col]) {
		at.Col--
	}
	if at.Col < 0 || !strings.ContainsRune(opening+closing, line[at.Col]) {
		return at, match, false
	}
	same, other, step := line[at.Col], rune(0), 1
	if i := strings.IndexRune(opening, same); i >= 0 {
		other = rune(closing[i])
	} else {
		other, step = rune(opening[strings.IndexRune(closing, same)]), -1
	}
	depth, p := 0, at
	for {
		for ; p.Col >= 0 && p.Col < len(line); p.Col += step {
			switch line[p.Col] {
			case same:
				depth++
			case other:
				depth--
			}
			if depth == 0 {
				return at, p, true
			}
		}
		p.Line += step
		limit--
		if limit <= 0 || p.Line < 0 || p.Line >= e.Buf.LineCount() {
			return at, match, false
		}
		line, p.Col = nil, 0
		if strings.ContainsAny(e.Buf.Line(p.Line), opening+closing) {
			line = []rune(code.Code(p.Line))
		}
		if step < 0 {
			p.Col = len(line) - 1
		}
	}
}

func gotoBracket(e *Editor) error {
	_, match, ok := e.Bracket(math.MaxInt)
	if !ok {
		return errors.New("there is no matching bracket here")
	}
	e.MoveTo(match, false)
	return nil
}
