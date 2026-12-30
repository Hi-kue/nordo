package editor

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/Hi-kue/nordo/internal/buffer"
)

// builtins are the commands every frontend has. Keys, macros and the command
// bar all use these names.
var builtins = map[string]Command{
	"save":       save,
	"save_all":   save, // Nordo edits one file, so they are the same
	"save_force": func(e *Editor) error { return e.SaveAs(e.Buf.Path(), true) },
	"quit":       quit,
	"quit_force": quitForce,

	// These need a screen, so a frontend replaces them.
	"open":        needsFrontend,
	"command_bar": needsFrontend,
	"show_keys":   needsFrontend,
	"goto_line":   needsFrontend,

	"undo":              undo,
	"redo":              redo,
	"copy":              copyText,
	"cut":               cut,
	"paste":             paste,
	"select_all":        func(e *Editor) error { e.selectRange(buffer.Pos{}, e.Buf.End()); return nil },
	"duplicate_line":    duplicateLine,
	"cut_line":          cutLine,
	"newline":           newline,
	"tab":               tab,
	"unindent":          unindent,
	"delete_word_left":  func(e *Editor) error { return erase(e, e.wordLeft()) },
	"delete_word_right": func(e *Editor) error { return erase(e, e.wordRight()) },
	"backspace":         func(e *Editor) error { return erase(e, e.left()) },
	"delete":            func(e *Editor) error { return erase(e, e.right()) },
	"find":              func(e *Editor) error { return e.Find(false) },
	"find_next":         func(e *Editor) error { return e.Find(true) },

	"cursor_left":  func(e *Editor) error { return arrow(e, false) },
	"cursor_right": func(e *Editor) error { return arrow(e, true) },
	"cursor_up":    func(e *Editor) error { return e.vertical(-1, false) },
	"cursor_down":  func(e *Editor) error { return e.vertical(1, false) },
	"page_up":      func(e *Editor) error { return e.vertical(-e.PageSize, false) },
	"page_down":    func(e *Editor) error { return e.vertical(e.PageSize, false) },
	"word_left":    func(e *Editor) error { e.MoveTo(e.wordLeft(), false); return nil },
	"word_right":   func(e *Editor) error { e.MoveTo(e.wordRight(), false); return nil },
	"line_start":   func(e *Editor) error { e.MoveTo(e.lineStart(), false); return nil },
	"line_end":     func(e *Editor) error { e.MoveTo(e.lineEnd(), false); return nil },
	"file_start":   func(e *Editor) error { e.MoveTo(buffer.Pos{}, false); return nil },
	"file_end":     func(e *Editor) error { e.MoveTo(e.Buf.End(), false); return nil },

	"select_left":       func(e *Editor) error { e.MoveTo(e.left(), true); return nil },
	"select_right":      func(e *Editor) error { e.MoveTo(e.right(), true); return nil },
	"select_up":         func(e *Editor) error { return e.vertical(-1, true) },
	"select_down":       func(e *Editor) error { return e.vertical(1, true) },
	"select_word_left":  func(e *Editor) error { e.MoveTo(e.wordLeft(), true); return nil },
	"select_word_right": func(e *Editor) error { e.MoveTo(e.wordRight(), true); return nil },
	"select_line_start": func(e *Editor) error { e.MoveTo(e.lineStart(), true); return nil },
	"select_line_end":   func(e *Editor) error { e.MoveTo(e.lineEnd(), true); return nil },
}

func needsFrontend(*Editor) error { return errors.New("this command only works from the screen") }

func save(e *Editor) error {
	if err := e.Buf.Save(); err != nil {
		return err
	}
	e.saved()
	return nil
}

// SaveAs saves under a new name. See buffer.SaveAs for force.
func (e *Editor) SaveAs(path string, force bool) error {
	if path == "" {
		return buffer.ErrNoPath
	}
	if err := e.Buf.SaveAs(path, force); err != nil {
		return err
	}
	e.saved()
	return nil
}

func (e *Editor) saved() {
	e.Message = "saved " + e.Buf.Path()
	e.emit("save")
}

func quit(e *Editor) error {
	if e.Buf.Modified() {
		return ErrUnsaved
	}
	return quitForce(e)
}

func quitForce(e *Editor) error {
	e.WantQuit = true
	e.emit("quit")
	return nil
}

func undo(e *Editor) error { return e.travel(e.Buf.Undo, "nothing to undo") }
func redo(e *Editor) error { return e.travel(e.Buf.Redo, "nothing to redo") }

func (e *Editor) travel(step func() (buffer.Pos, bool), none string) error {
	at, ok := step()
	if !ok {
		return errors.New(none)
	}
	e.MoveTo(at, false)
	return nil
}

func copyText(e *Editor) error {
	if from, to, ok := e.Selection(); ok {
		e.copy(e.Buf.Text(from, to))
	} else {
		e.copy(e.Buf.Line(e.Cursor.Line) + "\n")
	}
	return nil
}

func cut(e *Editor) error {
	if _, _, ok := e.Selection(); !ok {
		return cutLine(e)
	}
	copyText(e)
	e.deleteSelection()
	return nil
}

func paste(e *Editor) error {
	text := e.PasteText()
	if text == "" {
		return errors.New("there is no text to paste")
	}
	e.Paste(text)
	return nil
}

func cutLine(e *Editor) error {
	n := e.Cursor.Line
	e.selected = false
	e.copy(e.Buf.Line(n) + "\n")
	from, to := buffer.Pos{Line: n}, buffer.Pos{Line: n + 1}
	if n == e.Buf.LineCount()-1 { // the last line has no newline of its own
		to = e.Buf.End()
		if n > 0 {
			from = buffer.Pos{Line: n - 1, Col: e.Buf.LineLen(n - 1)}
		}
	}
	e.Buf.Delete(from, to)
	e.MoveTo(buffer.Pos{Line: n}, false)
	return nil
}

func duplicateLine(e *Editor) error {
	n := e.Cursor.Line
	e.Buf.Insert(buffer.Pos{Line: n, Col: e.Buf.LineLen(n)}, "\n"+e.Buf.Line(n))
	e.MoveTo(buffer.Pos{Line: n + 1, Col: e.Cursor.Col}, false)
	return nil
}

func erase(e *Editor, to buffer.Pos) error {
	if !e.deleteSelection() {
		from := e.Cursor
		e.Buf.Delete(from, to)
		if to.Less(from) {
			from = to
		}
		e.MoveTo(from, false)
	}
	return nil
}

// arrow moves one character, or to the edge of the selection if there is one.
func arrow(e *Editor, right bool) error {
	from, to, ok := e.Selection()
	switch {
	case ok && right:
		e.MoveTo(to, false)
	case ok:
		e.MoveTo(from, false)
	case right:
		e.MoveTo(e.right(), false)
	default:
		e.MoveTo(e.left(), false)
	}
	return nil
}

func (e *Editor) left() buffer.Pos {
	p := e.Cursor
	switch {
	case p.Col > 0:
		p.Col = prevCol(e.Buf.Line(p.Line), p.Col)
	case p.Line > 0:
		p = buffer.Pos{Line: p.Line - 1, Col: e.Buf.LineLen(p.Line - 1)}
	}
	return p
}

func (e *Editor) right() buffer.Pos {
	p := e.Cursor
	switch {
	case p.Col < e.Buf.LineLen(p.Line):
		p.Col = nextCol(e.Buf.Line(p.Line), p.Col)
	case p.Line < e.Buf.LineCount()-1:
		p = buffer.Pos{Line: p.Line + 1}
	}
	return p
}

func (e *Editor) lineStart() buffer.Pos { return buffer.Pos{Line: e.Cursor.Line} }
func (e *Editor) lineEnd() buffer.Pos {
	return buffer.Pos{Line: e.Cursor.Line, Col: e.Buf.LineLen(e.Cursor.Line)}
}

// vertical moves up or down, aiming for the column the run of moves began at.
func (e *Editor) vertical(lines int, extend bool) error {
	col := e.goalCol
	if col < 0 {
		col = e.Cursor.Col
	}
	line := max(0, min(e.Cursor.Line+lines, e.Buf.LineCount()-1))
	e.MoveTo(buffer.Pos{Line: line, Col: col}, extend)
	e.goalCol = col
	return nil
}

// Find selects the next match for Query, ignoring case. It starts at the
// cursor, or after the current match if next is set, and wraps around.
func (e *Editor) Find(next bool) error {
	if e.Query == "" {
		return errors.New("nothing to find yet")
	}
	re, err := regexp.Compile("(?i)" + regexp.QuoteMeta(e.Query))
	if err != nil {
		return err
	}
	start, end, ok := e.Selection()
	if !ok {
		start, end = e.Cursor, e.Cursor
	}
	if next {
		start = end
	}
	count := e.Buf.LineCount()
	for i := range count + 1 {
		n := (start.Line + i) % count
		line, skip := e.Buf.Line(n), 0
		if i == 0 {
			skip = buffer.ByteCol(line, start.Col)
		}
		if m := re.FindStringIndex(line[skip:]); m != nil {
			from := utf8.RuneCountInString(line[:skip+m[0]])
			to := utf8.RuneCountInString(line[:skip+m[1]])
			e.selectRange(buffer.Pos{Line: n, Col: from}, buffer.Pos{Line: n, Col: to})
			return nil
		}
	}
	return fmt.Errorf("%q not found", strings.TrimSpace(e.Query))
}
