// Package buffer holds the text being edited and its undo history. It knows
// nothing about cursors, keys or screens.
package buffer

import (
	"slices"
	"strings"
	"unicode/utf8"
)

// Pos is a place in the text. Both fields start at 0, and Col counts runes.
type Pos struct{ Line, Col int }

// Less reports whether p comes before q.
func (p Pos) Less(q Pos) bool {
	return p.Line < q.Line || p.Line == q.Line && p.Col < q.Col
}

// edit replaced removed with inserted at one position.
type edit struct {
	at                Pos
	removed, inserted string
}

// Buffer is the text of one file, kept as a list of lines without their
// line endings. There is always at least one line.
type Buffer struct {
	lines []string
	crlf  bool

	undo, redo [][]edit // each step is a list of edits
	depth      int      // how many Group calls we are inside
	saved      int      // len(undo) at the last save, or -1 if out of reach
	rev        int
	changed    int // first line changed since TakeChanged

	path string
	disk stamp
}

// New returns a buffer with no file.
func New(text string) *Buffer {
	b := &Buffer{}
	n := strings.Count(text, "\n")
	// A file that mixes endings keeps its "\r"s as text, so saving it
	// changes nothing.
	if n > 0 && strings.Count(text, "\r\n") == n {
		b.crlf = true
		text = strings.ReplaceAll(text, "\r\n", "\n")
	}
	b.lines = strings.Split(text, "\n")
	return b
}

// String returns the text as it would be saved.
func (b *Buffer) String() string {
	if b.crlf {
		return strings.Join(b.lines, "\r\n")
	}
	return strings.Join(b.lines, "\n")
}

func (b *Buffer) LineCount() int    { return len(b.lines) }
func (b *Buffer) Line(n int) string { return b.lines[n] }

// LineLen is the number of runes in line n.
func (b *Buffer) LineLen(n int) int { return utf8.RuneCountInString(b.lines[n]) }

// End is the position after the last character.
func (b *Buffer) End() Pos {
	last := len(b.lines) - 1
	return Pos{last, b.LineLen(last)}
}

func (b *Buffer) Path() string   { return b.path }
func (b *Buffer) Modified() bool { return b.saved != len(b.undo) }

// Rev changes every time the text does.
func (b *Buffer) Rev() int { return b.rev }

// TakeChanged returns the first line that changed since the last call. Lines
// before it are the same as they were.
func (b *Buffer) TakeChanged() int {
	first := b.changed
	b.changed = len(b.lines)
	return first
}

// Clamp moves p to the nearest place that exists.
func (b *Buffer) Clamp(p Pos) Pos {
	if p.Line >= len(b.lines) {
		return b.End()
	}
	if p.Line < 0 {
		return Pos{}
	}
	p.Col = max(0, min(p.Col, b.LineLen(p.Line)))
	return p
}

// Text returns the text between two positions, with "\n" line endings.
func (b *Buffer) Text(from, to Pos) string {
	from, to = b.order(from, to)
	i, j := ByteCol(b.lines[from.Line], from.Col), ByteCol(b.lines[to.Line], to.Col)
	if from.Line == to.Line {
		return b.lines[from.Line][i:j]
	}
	parts := []string{b.lines[from.Line][i:]}
	parts = append(parts, b.lines[from.Line+1:to.Line]...)
	return strings.Join(append(parts, b.lines[to.Line][:j]), "\n")
}

// Insert adds text and returns the position after it. Only a buffer that saves
// with "\r\n" drops the "\r"s, as it adds them back.
func (b *Buffer) Insert(at Pos, text string) Pos {
	at = b.Clamp(at)
	if b.crlf {
		text = strings.ReplaceAll(text, "\r\n", "\n")
	}
	if text == "" {
		return at
	}
	b.record(edit{at: at, inserted: text})
	return b.replace(at, at, text)
}

// Delete removes the text between two positions and returns it.
func (b *Buffer) Delete(from, to Pos) string {
	from, to = b.order(from, to)
	text := b.Text(from, to)
	if text != "" {
		b.record(edit{at: from, removed: text})
		b.replace(from, to, "")
	}
	return text
}

// Group makes every edit inside fn one undo step.
func (b *Buffer) Group(fn func()) {
	if b.depth == 0 {
		b.undo = append(b.undo, nil)
	}
	b.depth++
	defer func() {
		b.depth--
		if last := len(b.undo) - 1; b.depth == 0 && len(b.undo[last]) == 0 {
			b.undo = b.undo[:last]
		}
	}()
	fn()
}

// Extend adds the edits inside fn to the previous undo step, so that a run of
// typing is undone together. It starts a new step if that one was saved.
func (b *Buffer) Extend(fn func()) {
	if len(b.undo) == 0 || !b.Modified() || len(b.redo) > 0 {
		b.Group(fn)
		return
	}
	b.depth++
	defer func() { b.depth-- }()
	fn()
}

// Undo takes back one step and returns where the cursor belongs.
func (b *Buffer) Undo() (Pos, bool) {
	if len(b.undo) == 0 {
		return Pos{}, false
	}
	step := b.undo[len(b.undo)-1]
	b.undo = b.undo[:len(b.undo)-1]
	b.redo = append(b.redo, step)
	var at Pos
	for _, e := range slices.Backward(step) {
		at = b.replace(e.at, endOf(e.at, e.inserted), e.removed)
	}
	return at, true
}

// Redo repeats the step that Undo took back.
func (b *Buffer) Redo() (Pos, bool) {
	if len(b.redo) == 0 {
		return Pos{}, false
	}
	step := b.redo[len(b.redo)-1]
	b.redo = b.redo[:len(b.redo)-1]
	b.undo = append(b.undo, step)
	var at Pos
	for _, e := range step {
		at = b.replace(e.at, endOf(e.at, e.removed), e.inserted)
	}
	return at, true
}

func (b *Buffer) record(e edit) {
	if b.depth == 0 {
		b.undo = append(b.undo, nil)
	}
	last := len(b.undo) - 1
	if last < b.saved {
		b.saved = -1 // the saved text was in the redo steps dropped here
	}
	b.undo[last] = append(b.undo[last], e)
	b.redo = nil
}

// replace swaps the text between two valid positions, without recording it.
func (b *Buffer) replace(from, to Pos, text string) Pos {
	b.rev++
	b.changed = min(b.changed, from.Line)
	first, last := b.lines[from.Line], b.lines[to.Line]
	text = first[:ByteCol(first, from.Col)] + text + last[ByteCol(last, to.Col):]
	end := endOf(Pos{from.Line, 0}, text)
	end.Col -= utf8.RuneCountInString(last) - to.Col
	if from.Line == to.Line && end.Line == from.Line {
		b.lines[from.Line] = text
		return end
	}
	b.lines = slices.Replace(b.lines, from.Line, to.Line+1, strings.Split(text, "\n")...)
	return end
}

func (b *Buffer) order(from, to Pos) (Pos, Pos) {
	from, to = b.Clamp(from), b.Clamp(to)
	if to.Less(from) {
		return to, from
	}
	return from, to
}

// endOf is where text ends when it starts at p.
func endOf(p Pos, text string) Pos {
	if n := strings.Count(text, "\n"); n > 0 {
		return Pos{p.Line + n, utf8.RuneCountInString(text[strings.LastIndexByte(text, '\n')+1:])}
	}
	return Pos{p.Line, p.Col + utf8.RuneCountInString(text)}
}

// ByteCol turns a rune column into a byte offset. Invalid UTF-8 counts one
// column per byte, so binary-ish files survive editing.
func ByteCol(line string, col int) int {
	for i := range line {
		if col == 0 {
			return i
		}
		col--
	}
	return len(line)
}
