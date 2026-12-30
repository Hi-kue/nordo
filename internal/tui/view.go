package tui

import (
	"fmt"
	"path/filepath"
	"strconv"
	"unicode"
	"unicode/utf8"

	"github.com/clipperhouse/displaywidth"
	"github.com/gdamore/tcell/v3"

	"github.com/Hi-kue/nordo/internal/buffer"
	"github.com/Hi-kue/nordo/internal/editor"
	"github.com/Hi-kue/nordo/internal/syntax"
)

// theme is the look of the terminal editor.
type theme struct {
	text, line, selected, match, gutter, gutterNow, status, prompt tcell.Style

	code map[string]tcell.Color // for each of syntax.Groups
}

// newTheme takes the code colours in the order of syntax.Groups.
func newTheme(bg, fg, line, selected, match, muted, bar, accent int32, code ...int32) theme {
	colours := map[string]tcell.Color{}
	for i, c := range code {
		colours[syntax.Groups[i]] = tcell.NewHexColor(c)
	}
	on := func(fg, bg int32) tcell.Style {
		return tcell.StyleDefault.Foreground(tcell.NewHexColor(fg)).Background(tcell.NewHexColor(bg))
	}
	return theme{
		text: on(fg, bg), line: on(fg, line), selected: on(fg, selected), match: on(fg, match),
		gutter: on(muted, bg), gutterNow: on(accent, line),
		status: on(fg, bar), prompt: on(accent, bar),
		code: colours,
	}
}

var themes = map[string]theme{
	"dark": newTheme(0x1b1d23, 0xd7dae0, 0x23262e, 0x3b4a6b, 0x5c4b1f, 0x6b7280, 0x2c303a, 0x8ab4f8,
		0xc792ea, 0x5ccfe6, 0x82aaff, 0xff8f80, 0xf5a767, 0xa5d680, 0x8a93a3),
	"light": newTheme(0xfafafa, 0x24292f, 0xf0f1f3, 0xbcd6fb, 0xffe08a, 0x7d8590, 0xe4e6ea, 0x0b57d0,
		0x8a2fb8, 0x0a6a7a, 0x1f55c4, 0xb3261e, 0x924900, 0x2c6e1f, 0x626a75),
}

// cell is one character as it is drawn.
type cell struct {
	s    string
	col  int // rune column in the line
	n    int // runes
	x, w int // screen columns
}

// eachCell lays a line out from the left until fn returns false. Characters
// that would disturb the terminal are swapped for visible stand-ins.
func eachCell(line string, tab int, fn func(cell) bool) {
	c := cell{}
	for g := displaywidth.StringGraphemes(line); g.Next(); {
		c.s, c.w = g.Value(), g.Width()
		c.n = utf8.RuneCountInString(c.s)
		r, _ := utf8.DecodeRuneInString(c.s)
		switch {
		case r == '\t':
			c.s, c.w = " ", tab-c.x%tab
		case r < ' ':
			c.s, c.w = string(0x2400+r), 1
		case r == utf8.RuneError:
			c.s, c.w = "�", 1
		case c.w == 0 || unicode.IsControl(r):
			c.s, c.w = "·", 1
		}
		if !fn(c) {
			return
		}
		c.x += c.w
		c.col += c.n
	}
}

// displayCol is the screen column where a rune column is drawn.
func displayCol(line string, col, tab int) int {
	x := 0
	eachCell(line, tab, func(c cell) bool {
		if c.col >= col {
			return false
		}
		x = c.x + c.w
		return true
	})
	return x
}

// colAt is the rune column of the character drawn at a screen column.
func colAt(line string, x, tab int) int {
	col := 0
	eachCell(line, tab, func(c cell) bool {
		if x < c.x+c.w {
			col = c.col
			return false
		}
		col = c.col + c.n
		return true
	})
	return col
}

// view is which part of the text is on screen. The bottom row is the status
// bar.
type view struct {
	w, h      int
	top, left int // first line and screen column shown
	pane      int // rows above the status bar that aren't text
}

func (v *view) rows() int { return max(1, v.h-1-v.pane) }

// gutter is the width of the line numbers.
func (v *view) gutter(ed *editor.Editor) int {
	if !ed.Options.LineNumbers {
		return 0
	}
	return max(3, len(strconv.Itoa(ed.Buf.LineCount()))) + 2
}

// follow scrolls just enough to show the cursor.
func (v *view) follow(ed *editor.Editor) {
	line := ed.Cursor.Line
	v.top = min(v.top, line)
	v.top = max(v.top, line-v.rows()+1)
	x := displayCol(ed.Buf.Line(line), ed.Cursor.Col, ed.Options.TabSize)
	v.left = min(v.left, x)
	v.left = max(v.left, x-max(1, v.w-v.gutter(ed))+1)
}

func (v *view) scroll(ed *editor.Editor, lines int) {
	v.top = max(0, min(v.top+lines, ed.Buf.LineCount()-1))
}

// posAt is the text position under a screen position.
func (v *view) posAt(ed *editor.Editor, x, y int) buffer.Pos {
	line := v.top + max(0, min(y, v.rows()-1))
	if line >= ed.Buf.LineCount() {
		return ed.Buf.End()
	}
	x = max(0, x-v.gutter(ed)) + v.left
	return buffer.Pos{Line: line, Col: colAt(ed.Buf.Line(line), x, ed.Options.TabSize)}
}

func (a *app) draw() {
	ed, v, th := a.ed, &a.view, themes[a.ed.Options.Theme]
	a.scr.SetStyle(th.text)
	a.scr.Clear()
	a.scr.HideCursor()
	gutter := v.gutter(ed)
	from, to, selecting := ed.Selection()
	code := ed.Syntax()
	// The limit keeps typing quick when a bracket is never closed.
	bracket, partner, paired := ed.Bracket(2000)

	for y := 0; y < min(v.rows(), v.h-1) && v.top+y < ed.Buf.LineCount(); y++ {
		n := v.top + y
		text, number := th.text, th.gutter
		if n == ed.Cursor.Line {
			text, number = th.line, th.gutterNow
			a.scr.FillArea(0, y, v.w, 1, ' ', text)
		}
		if gutter > 0 {
			a.scr.PutStrStyled(0, y, fmt.Sprintf("%*d", gutter-1, n+1), number)
		}
		end := 0
		matches := ed.Matches(ed.Buf.Line(n))
		spans := code.Line(n)
		styleAt := func(col int) tcell.Style {
			p := buffer.Pos{Line: n, Col: col}
			if selecting && !p.Less(from) && p.Less(to) {
				return th.selected
			}
			for len(matches) > 0 && matches[0][1] <= col {
				matches = matches[1:] // columns only go up
			}
			if len(matches) > 0 && matches[0][0] <= col {
				return th.match
			}
			if paired && (p == bracket || p == partner) {
				return text.Foreground(th.prompt.GetForeground()).Bold(true).Underline(true)
			}
			for len(spans) > 0 && spans[0].End <= col {
				spans = spans[1:]
			}
			if len(spans) > 0 && spans[0].Group != "" {
				return text.Foreground(th.code[spans[0].Group])
			}
			return text
		}
		eachCell(ed.Buf.Line(n), ed.Options.TabSize, func(c cell) bool {
			x := gutter + c.x - v.left
			end = c.x + c.w
			switch {
			case x >= v.w:
				return false
			case x < gutter || x+c.w > v.w: // cut by an edge
				for i := max(x, gutter); i < min(x+c.w, v.w); i++ {
					a.scr.Put(i, y, " ", styleAt(c.col))
				}
			case c.s == " ": // spaces and tabs
				a.scr.FillArea(x, y, c.w, 1, ' ', styleAt(c.col))
			default:
				a.scr.Put(x, y, c.s, styleAt(c.col))
			}
			return true
		})
		// Show that a selection includes the end of the line.
		if x := gutter + end - v.left; selecting && n >= from.Line && n < to.Line && x >= gutter {
			a.scr.Put(x, y, " ", th.selected)
		}
	}

	y := ed.Cursor.Line - v.top
	x := gutter + displayCol(ed.Buf.Line(ed.Cursor.Line), ed.Cursor.Col, ed.Options.TabSize) - v.left
	if a.prompt == nil && y >= 0 && y < min(v.rows(), v.h-1) && x >= gutter && x < v.w {
		a.scr.ShowCursor(x, y)
	}
	a.drawOutput(th)
	a.drawViewer(th, x, y)
	if a.showKeys {
		a.drawKeys(th)
	}
	a.drawStatus(th)
	a.scr.Show()
}

func (a *app) drawStatus(th theme) {
	y, w := a.view.h-1, a.view.w
	if y < 0 {
		return
	}
	a.scr.FillArea(0, y, w, 1, ' ', th.status)
	if a.prompt != nil {
		x := a.put(1, y, a.prompt.label+" ", th.prompt, w)
		// Keep the end of a long answer in sight.
		text := a.prompt.text
		if a.prompt.answers != "" {
			text = ""
		}
		over := displayCol(text, len(text), 1) - (w - x - 1)
		x = a.put(x, y, text[buffer.ByteCol(text, colAt(text, max(0, over), 1)):], th.status, w)
		a.scr.ShowCursor(min(x, w-1), y)
		return
	}
	ed := a.ed
	name := "untitled"
	if path := ed.Buf.Path(); path != "" {
		name = filepath.Base(path)
	}
	if ed.Buf.Modified() {
		name += " [+]"
	}
	right := fmt.Sprintf("Ln %d, Col %d ", ed.Cursor.Line+1, ed.Cursor.Col+1)
	if a.running != "" {
		right = fmt.Sprintf("running %s, Esc stops it | %s", fit(a.running, min(width(a.running), 30)), right)
	}
	edge := max(0, w-len(right))
	left := name
	if ed.Message != "" { // it can be long, so it comes before the file name
		left = ed.Message + " | " + name
	}
	a.put(1, y, left, th.status, edge-1)
	a.put(edge, y, right, th.prompt, w)
}

// put draws text up to a screen column and returns where it stopped.
func (a *app) put(x, y int, text string, style tcell.Style, limit int) int {
	end := x
	eachCell(text, 1, func(c cell) bool {
		if x+c.x+c.w > limit {
			return false
		}
		a.scr.Put(x+c.x, y, c.s, style)
		end = x + c.x + c.w
		return true
	})
	return end
}
