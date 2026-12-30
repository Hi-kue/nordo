package tui

import (
	"fmt"
	"maps"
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

func newTheme(p map[string]int32) theme {
	on := func(fg, bg string) tcell.Style {
		return tcell.StyleDefault.Foreground(tcell.NewHexColor(p[fg])).Background(tcell.NewHexColor(p[bg]))
	}
	th := theme{
		text: on("text", "background"), line: on("text", "current_line"),
		selected: on("text", "selection"), match: on("text", "match"),
		gutter: on("line_numbers", "background"), gutterNow: on("accent", "current_line"),
		status: on("text", "status_bar"), prompt: on("accent", "status_bar"),
		code: map[string]tcell.Color{},
	}
	for _, group := range syntax.Groups {
		th.code[group] = tcell.NewHexColor(p[group])
	}
	return th
}

// palettes hold every one of editor.ColorNames for each theme.
var palettes = map[string]map[string]int32{
	"dark": {
		"background": 0x1b1d23, "text": 0xd7dae0, "current_line": 0x23262e, "selection": 0x3b4a6b,
		"match": 0x5c4b1f, "line_numbers": 0x6b7280, "status_bar": 0x2c303a, "accent": 0x8ab4f8,
		"keywords": 0xc792ea, "types": 0x5ccfe6, "functions": 0x82aaff, "constants": 0xff8f80,
		"numbers": 0xf5a767, "strings": 0xa5d680, "comments": 0x8a93a3,
	},
	"light": {
		"background": 0xfafafa, "text": 0x24292f, "current_line": 0xf0f1f3, "selection": 0xbcd6fb,
		"match": 0xffe08a, "line_numbers": 0x7d8590, "status_bar": 0xe4e6ea, "accent": 0x0b57d0,
		"keywords": 0x8a2fb8, "types": 0x0a6a7a, "functions": 0x1f55c4, "constants": 0xb3261e,
		"numbers": 0x924900, "strings": 0x2c6e1f, "comments": 0x626a75,
	},
}

var themes = map[string]theme{"dark": newTheme(palettes["dark"]), "light": newTheme(palettes["light"])}

// themeFor is the theme with the config's own colours in it.
func themeFor(o editor.Options) theme {
	if len(o.Colors) == 0 {
		return themes[o.Theme]
	}
	p := maps.Clone(palettes[o.Theme])
	maps.Copy(p, o.Colors)
	return newTheme(p)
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
	topRow    int // first row shown of the top line, if lines wrap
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
	x := displayCol(ed.Buf.Line(line), ed.Cursor.Col, ed.Options.TabSize)
	if ed.Options.SoftWrap {
		v.left = 0
		at := row{line, rowAt(v.starts(ed, line), x)}
		if top := (row{v.top, v.topRow}); at.before(top) {
			v.top, v.topRow = at.line, at.n
		} else if v.step(ed, top, v.rows()-1).before(at) {
			top = v.step(ed, at, 1-v.rows())
			v.top, v.topRow = top.line, top.n
		}
		return
	}
	v.topRow = 0
	v.top = min(v.top, line)
	v.top = max(v.top, line-v.rows()+1)
	v.left = min(v.left, x)
	v.left = max(v.left, x-max(1, v.w-v.gutter(ed))+1)
}

func (v *view) scroll(ed *editor.Editor, rows int) {
	top := v.step(ed, row{v.top, v.topRow}, rows)
	v.top, v.topRow = top.line, top.n
}

// posAt is the text position under a screen position.
func (v *view) posAt(ed *editor.Editor, x, y int) buffer.Pos {
	y = max(0, min(y, v.rows()-1))
	at := v.step(ed, row{v.top, v.topRow}, y)
	if v.step(ed, at, -y) != (row{v.top, v.topRow}) { // below the last line
		return ed.Buf.End()
	}
	return v.posIn(ed, at, max(0, x-v.gutter(ed)))
}

func (a *app) draw() {
	ed, v, th := a.ed, &a.view, themeFor(a.ed.Options)
	a.scr.SetStyle(th.text)
	a.scr.Clear()
	a.scr.HideCursor()
	gutter := v.gutter(ed)
	from, to, selecting := ed.Selection()
	code := ed.Syntax()
	// The limit keeps typing quick when a bracket is never closed.
	bracket, partner, paired := ed.Bracket(2000)

	limit := min(v.rows(), v.h-1)
	cursorX, cursorY := -1, -1
	for n, y := v.top, -v.topRow; y < limit && n < ed.Buf.LineCount(); n++ {
		starts := v.starts(ed, n)
		text, number := th.text, th.gutter
		if n == ed.Cursor.Line {
			text, number = th.line, th.gutterNow
			for i := max(0, y); i < min(y+len(starts), limit); i++ {
				a.scr.FillArea(0, i, v.w, 1, ' ', text)
			}
			x := displayCol(ed.Buf.Line(n), ed.Cursor.Col, ed.Options.TabSize)
			r := rowAt(starts, x)
			cursorX, cursorY = gutter+x-starts[r], y+r
			if ed.Options.SoftWrap { // a space may hang over the edge
				cursorX = min(cursorX, v.w-1)
			}
		}
		if gutter > 0 && y >= 0 {
			a.scr.PutStrStyled(0, y, fmt.Sprintf("%*d", gutter-1, n+1), number)
		}
		end, r := 0, 0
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
			for r+1 < len(starts) && c.x >= starts[r+1] {
				r++
			}
			x, y := gutter+c.x-starts[r], y+r
			end = c.x + c.w
			switch {
			case y >= limit:
				return false
			case y < 0:
			case x >= v.w:
				return ed.Options.SoftWrap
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
		if x := gutter + end - starts[r]; selecting && n >= from.Line && n < to.Line && x >= gutter && y+r >= 0 && y+r < limit {
			a.scr.Put(x, y+r, " ", th.selected)
		}
		y += len(starts)
	}

	x, y := cursorX, cursorY
	if a.prompt == nil && y >= 0 && y < limit && x >= gutter && x < v.w {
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
