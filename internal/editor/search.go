package editor

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/Hi-kue/nordo/internal/buffer"
)

// search is the text being looked for, and whether its matches are marked.
type search struct {
	marked bool
	query  string // what re was made from
	exact  bool   // whether case matters
	re     *regexp.Regexp
}

func (e *Editor) setSearch(query string, exact bool) error {
	if query == "" {
		return errors.New("nothing to find yet")
	}
	s := &e.search
	if s.re == nil || s.query != query || s.exact != exact {
		pattern := regexp.QuoteMeta(query)
		if !exact {
			pattern = "(?i)" + pattern
		}
		re, err := regexp.Compile(pattern)
		if err != nil {
			return err
		}
		*s = search{query: query, exact: exact, re: re}
	}
	s.marked = true
	return nil
}

// ClearMatches stops marking matches. find_next still knows what to look for.
func (e *Editor) ClearMatches() { e.search.marked = false }

// Matches returns the start and end columns of the marked matches in a line.
func (e *Editor) Matches(line string) [][2]int {
	if !e.search.marked {
		return nil
	}
	var cols [][2]int
	at, col := 0, 0
	for _, m := range e.search.re.FindAllStringIndex(line, -1) {
		from := col + utf8.RuneCountInString(line[at:m[0]])
		at, col = m[1], from+utf8.RuneCountInString(line[m[0]:m[1]])
		cols = append(cols, [2]int{from, col})
	}
	return cols
}

// matchFrom finds the first match at or after p, without wrapping.
func (e *Editor) matchFrom(p buffer.Pos) (from, to buffer.Pos, ok bool) {
	for n := p.Line; n < e.Buf.LineCount(); n++ {
		line, skip := e.Buf.Line(n), 0
		if n == p.Line {
			skip = buffer.ByteCol(line, p.Col)
		}
		if m := e.search.re.FindStringIndex(line[skip:]); m != nil {
			start := utf8.RuneCountInString(line[:skip+m[0]])
			end := start + utf8.RuneCountInString(line[skip+m[0]:skip+m[1]])
			return buffer.Pos{Line: n, Col: start}, buffer.Pos{Line: n, Col: end}, true
		}
	}
	return from, to, false
}

// Find selects the next match for Query, ignoring case. It starts at the
// cursor, or after the current match if next is set, and wraps around.
func (e *Editor) Find(next bool) error {
	if err := e.setSearch(e.Query, false); err != nil {
		return err
	}
	start, end, ok := e.Selection()
	if !ok {
		start, end = e.Cursor, e.Cursor
	}
	if next {
		start = end
	}
	from, to, ok := e.matchFrom(start)
	if !ok {
		from, to, ok = e.matchFrom(buffer.Pos{})
	}
	if !ok {
		return fmt.Errorf("%q not found", e.Query)
	}
	e.SelectRange(from, to)

	nth, total := 0, 0
	for n := range e.Buf.LineCount() {
		for _, m := range e.Matches(e.Buf.Line(n)) {
			total++
			if !from.Less(buffer.Pos{Line: n, Col: m[0]}) {
				nth++
			}
		}
	}
	e.Message = fmt.Sprintf("match %d of %d", nth, total)
	return nil
}

// Replacer goes through the matches for a query one at a time, from the
// cursor and around to it again. The current match is selected.
type Replacer struct {
	Count int // replaced so far

	e       *Editor
	with    string
	limit   buffer.Pos // where it began
	wrapped bool
	rev     int
}

// StartReplace selects the first match. Unlike Find, it cares about case,
// because in code "foo" and "Foo" are different names.
func (e *Editor) StartReplace(query, with string) (*Replacer, error) {
	if err := e.setSearch(query, true); err != nil {
		return nil, err
	}
	start := e.Cursor
	if from, _, ok := e.Selection(); ok {
		start = from
	}
	r := &Replacer{e: e, with: with, limit: start, rev: e.Buf.Rev()}
	if !r.next(start) {
		return nil, fmt.Errorf("%q not found (replace is case-sensitive)", query)
	}
	return r, nil
}

func (r *Replacer) next(p buffer.Pos) bool {
	from, to, ok := r.e.matchFrom(p)
	if !ok && !r.wrapped {
		r.wrapped = true
		from, to, ok = r.e.matchFrom(buffer.Pos{})
	}
	if !ok || r.wrapped && !from.Less(r.limit) {
		r.e.MoveTo(r.e.Cursor, false)
		return false
	}
	r.e.SelectRange(from, to)
	return true
}

// Skip leaves the current match alone. It returns false after the last one.
func (r *Replacer) Skip() bool {
	_, to, ok := r.e.Selection()
	return ok && r.rev == r.e.Buf.Rev() && r.next(to)
}

// Replace replaces the current match and moves to the next. It returns false
// after the last one, or if something else changed the text.
func (r *Replacer) Replace() bool {
	e := r.e
	defer e.checkChange()
	from, to, ok := e.Selection()
	if !ok || r.rev != e.Buf.Rev() {
		return false
	}
	var end buffer.Pos
	e.Buf.Group(func() {
		e.Buf.Delete(from, to)
		end = e.Buf.Insert(from, r.with)
	})
	if r.wrapped && r.limit.Line == from.Line {
		r.limit.Col += end.Col - to.Col
	}
	r.Count++
	r.rev = e.Buf.Rev()
	e.MoveTo(end, false)
	return r.next(end)
}

// All replaces the current match and all that are left, as one undo step.
func (r *Replacer) All() {
	e := r.e
	from, _, ok := e.Selection()
	if !ok || r.rev != e.Buf.Rev() {
		return
	}
	e.Buf.Group(func() {
		if !r.wrapped {
			r.replaceBetween(from, e.Buf.End())
			from = buffer.Pos{}
		}
		r.replaceBetween(from, r.limit)
	})
	r.rev = e.Buf.Rev()
	e.MoveTo(e.Cursor, false)
	e.checkChange()
}

// replaceBetween replaces the matches that start at from or later, but before
// limit. Each line is one edit, as a long one can have thousands of matches.
func (r *Replacer) replaceBetween(from, limit buffer.Pos) {
	buf := r.e.Buf
	for n := from.Line; n <= limit.Line; n++ {
		line, start := buf.Line(n), buffer.Pos{Line: n}
		if n == from.Line {
			start = from
		}
		first := buffer.ByteCol(line, start.Col)
		stop := len(line)
		if n == limit.Line {
			stop = buffer.ByteCol(line, limit.Col)
		}
		var text strings.Builder
		done := first
		for _, m := range r.e.search.re.FindAllStringIndex(line[first:], -1) {
			if first+m[0] >= stop {
				break
			}
			text.WriteString(line[done:first+m[0]] + r.with)
			done = first + m[1]
			r.Count++
		}
		if done > first {
			buf.Delete(start, buffer.Pos{Line: n, Col: utf8.RuneCountInString(line[:done])})
			r.e.Cursor = buf.Insert(start, text.String())
		}
	}
}
