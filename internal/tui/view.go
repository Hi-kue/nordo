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

// Theme is the look of the terminal editor.
type Theme struct {
	Text, Line, Selected, Match, Gutter, GutterNow, Status, Prompt tcell.Style

	Code map[string]tcell.Color // for each of syntax.Groups
}

func newTheme(p map[string]int32) Theme {
	on := func(fg, bg string) tcell.Style {
		return tcell.StyleDefault.Foreground(tcell.NewHexColor(p[fg])).Background(tcell.NewHexColor(p[bg]))
	}
	th := Theme{
		Text: on("text", "background"), Line: on("text", "current_line"),
		Selected: on("text", "selection"), Match: on("text", "match"),
		Gutter: on("line_numbers", "background"), GutterNow: on("accent", "current_line"),
		Status: on("text", "status_bar"), Prompt: on("accent", "status_bar"),
		Code: map[string]tcell.Color{},
	}
	for _, group := range syntax.Groups {
		th.Code[group] = tcell.NewHexColor(p[group])
	}
	return th
}

// Palettes hold every one of editor.ColorNames for each theme.
var Palettes = map[string]map[string]int32{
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

var Themes = map[string]Theme{"dark": newTheme(Palettes["dark"]), "light": newTheme(Palettes["light"])}

// ThemeFor is the theme with a custom theme's colours in it, and then the
// config's own.
func ThemeFor(o editor.Options) Theme {
	if len(o.Colors)+len(o.ThemeColors) == 0 {
		return Themes[o.Theme]
	}
	p := maps.Clone(Palettes[o.Theme])
	maps.Copy(p, o.ThemeColors)
	maps.Copy(p, o.Colors)
	return newTheme(p)
}

// Cell is one character as it is drawn.
type Cell struct {
	S    string
	Col  int // rune column in the line
	N    int // runes
	X, W int // screen columns
}

// EachCell lays a line out from the left until fn returns false. Characters
// that would disturb the terminal are swapped for visible stand-ins.
func EachCell(line string, tab int, fn func(Cell) bool) {
	c := Cell{}
	for g := displaywidth.StringGraphemes(line); g.Next(); {
		c.S, c.W = g.Value(), g.Width()
		c.N = utf8.RuneCountInString(c.S)
		r, _ := utf8.DecodeRuneInString(c.S)
		switch {
		case r == '\t':
			c.S, c.W = " ", tab-c.X%tab
		case r < ' ':
			c.S, c.W = string(0x2400+r), 1
		case r == utf8.RuneError:
			c.S, c.W = "�", 1
		case c.W == 0 || unicode.IsControl(r):
			c.S, c.W = "·", 1
		}
		if !fn(c) {
			return
		}
		c.X += c.W
		c.Col += c.N
	}
}

// DisplayCol is the screen column where a rune column is drawn.
func DisplayCol(line string, col, tab int) int {
	x := 0
	EachCell(line, tab, func(c Cell) bool {
		if c.Col >= col {
			return false
		}
		x = c.X + c.W
		return true
	})
	return x
}

// ColAt is the rune column of the character drawn at a screen column.
func ColAt(line string, x, tab int) int {
	col := 0
	EachCell(line, tab, func(c Cell) bool {
		if x < c.X+c.W {
			col = c.Col
			return false
		}
		col = c.Col + c.N
		return true
	})
	return col
}

// View is which part of the text is on screen. The bottom row is the status
// bar.
type View struct {
	W, H      int
	Top, Left int // first line and screen column shown
	TopRow    int // first row shown of the top line, if lines wrap
	Pane      int // rows above the status bar that aren't text
}

func (v *View) rows() int { return max(1, v.H-1-v.Pane) }

// Gutter is the width of the line numbers.
func (v *View) Gutter(ed *editor.Editor) int {
	if !ed.Options.LineNumbers {
		return 0
	}
	return max(3, len(strconv.Itoa(ed.Buf.LineCount()))) + 2
}

// Follow scrolls just enough to show the cursor.
func (v *View) Follow(ed *editor.Editor) {
	line := ed.Cursor.Line
	x := DisplayCol(ed.Buf.Line(line), ed.Cursor.Col, ed.Options.TabSize)
	if ed.Options.SoftWrap {
		v.Left = 0
		at := row{line, rowAt(v.starts(ed, line), x)}
		if top := (row{v.Top, v.TopRow}); at.before(top) {
			v.Top, v.TopRow = at.line, at.n
		} else if v.step(ed, top, v.rows()-1).before(at) {
			top = v.step(ed, at, 1-v.rows())
			v.Top, v.TopRow = top.line, top.n
		}
		return
	}
	v.TopRow = 0
	v.Top = min(v.Top, line)
	v.Top = max(v.Top, line-v.rows()+1)
	v.Left = min(v.Left, x)
	v.Left = max(v.Left, x-max(1, v.W-v.Gutter(ed))+1)
}

func (v *View) Scroll(ed *editor.Editor, rows int) {
	top := v.step(ed, row{v.Top, v.TopRow}, rows)
	v.Top, v.TopRow = top.line, top.n
}

// PosAt is the text position under a screen position.
func (v *View) PosAt(ed *editor.Editor, x, y int) buffer.Pos {
	y = max(0, min(y, v.rows()-1))
	at := v.step(ed, row{v.Top, v.TopRow}, y)
	if v.step(ed, at, -y) != (row{v.Top, v.TopRow}) { // below the last line
		return ed.Buf.End()
	}
	return v.posIn(ed, at, max(0, x-v.Gutter(ed)))
}

func (a *app) draw() {
	th := ThemeFor(a.ed.Options)
	a.scr.SetStyle(th.Text)
	a.scr.Fill(' ', th.Text) // Clear would leave empty cells in the last theme
	a.scr.HideCursor()
	x, y := -1, -1
	if a.atHome() {
		a.drawHome(th)
	} else {
		x, y = a.drawText(th)
	}
	a.drawOutput(th)
	a.drawViewer(th, x, y)
	if a.showKeys {
		a.drawKeys(th)
	}
	a.drawChoices(th)
	a.drawStatus(th)
	a.scr.Show()
}

// drawText draws the file, and returns where the cursor is on the screen.
func (a *app) drawText(th Theme) (cursorX, cursorY int) {
	ed, v := a.ed, &a.view
	gutter := v.Gutter(ed)
	from, to, selecting := ed.Selection()
	code := ed.Syntax()
	// The limit keeps typing quick when a bracket is never closed.
	bracket, partner, paired := ed.Bracket(2000)

	limit := min(v.rows(), v.H-1)
	cursorX, cursorY = -1, -1
	for n, y := v.Top, -v.TopRow; y < limit && n < ed.Buf.LineCount(); n++ {
		starts := v.starts(ed, n)
		text, number := th.Text, th.Gutter
		if n == ed.Cursor.Line {
			text, number = th.Line, th.GutterNow
			for i := max(0, y); i < min(y+len(starts), limit); i++ {
				a.scr.FillArea(0, i, v.W, 1, ' ', text)
			}
			x := DisplayCol(ed.Buf.Line(n), ed.Cursor.Col, ed.Options.TabSize)
			r := rowAt(starts, x)
			cursorX, cursorY = gutter+x-starts[r], y+r
			if ed.Options.SoftWrap { // a space may hang over the edge
				cursorX = min(cursorX, v.W-1)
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
				return th.Selected
			}
			for len(matches) > 0 && matches[0][1] <= col {
				matches = matches[1:] // columns only go up
			}
			if len(matches) > 0 && matches[0][0] <= col {
				return th.Match
			}
			if paired && (p == bracket || p == partner) {
				return text.Foreground(th.Prompt.GetForeground()).Bold(true).Underline(true)
			}
			for len(spans) > 0 && spans[0].End <= col {
				spans = spans[1:]
			}
			if len(spans) > 0 && spans[0].Group != "" {
				return text.Foreground(th.Code[spans[0].Group])
			}
			return text
		}
		EachCell(ed.Buf.Line(n), ed.Options.TabSize, func(c Cell) bool {
			for r+1 < len(starts) && c.X >= starts[r+1] {
				r++
			}
			x, y := gutter+c.X-starts[r], y+r
			end = c.X + c.W
			switch {
			case y >= limit:
				return false
			case y < 0:
			case x >= v.W:
				return ed.Options.SoftWrap
			case x < gutter || x+c.W > v.W: // cut by an edge
				for i := max(x, gutter); i < min(x+c.W, v.W); i++ {
					a.scr.Put(i, y, " ", styleAt(c.Col))
				}
			case c.S == " ": // spaces and tabs
				a.scr.FillArea(x, y, c.W, 1, ' ', styleAt(c.Col))
			default:
				a.scr.Put(x, y, c.S, styleAt(c.Col))
			}
			return true
		})
		// Show that a selection includes the end of the line.
		if x := gutter + end - starts[r]; selecting && n >= from.Line && n < to.Line && x >= gutter && y+r >= 0 && y+r < limit {
			a.scr.Put(x, y+r, " ", th.Selected)
		}
		y += len(starts)
	}

	x, y := cursorX, cursorY
	if a.prompt == nil && y >= 0 && y < limit && x >= gutter && x < v.W {
		a.scr.ShowCursor(x, y)
	}
	return x, y
}

func (a *app) drawStatus(th Theme) {
	y, w := a.view.H-1, a.view.W
	if y < 0 {
		return
	}
	a.scr.FillArea(0, y, w, 1, ' ', th.Status)
	if a.prompt != nil {
		x := a.put(1, y, a.prompt.label+" ", th.Prompt, w)
		// Keep the end of a long answer in sight.
		text := a.prompt.text
		if a.prompt.answers != "" {
			text = ""
		}
		over := DisplayCol(text, len(text), 1) - (w - x - 1)
		x = a.put(x, y, text[buffer.ByteCol(text, ColAt(text, max(0, over), 1)):], th.Status, w)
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
		right = fmt.Sprintf("running %s, Esc stops it | %s", fit(a.running, min(Width(a.running), 30)), right)
	}
	if a.atHome() {
		name = "Ctrl-Space shows every key"
		if right = ""; a.running != "" {
			right = "Esc stops " + fit(a.running, min(Width(a.running), 30)) + " "
		}
	}
	edge := max(0, w-len(right))
	left := name
	if ed.Message != "" { // it can be long, so it comes before the file name
		left = ed.Message + " | " + name
	}
	a.put(1, y, left, th.Status, edge-1)
	a.put(edge, y, right, th.Prompt, w)
}

// put draws text up to a screen column and returns where it stopped.
func (a *app) put(x, y int, text string, style tcell.Style, limit int) int {
	end := x
	EachCell(text, 1, func(c Cell) bool {
		if x+c.X+c.W > limit {
			return false
		}
		a.scr.Put(x+c.X, y, c.S, style)
		end = x + c.X + c.W
		return true
	})
	return end
}
