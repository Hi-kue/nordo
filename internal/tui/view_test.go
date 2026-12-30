package tui

import (
	"math"
	"testing"

	"github.com/gdamore/tcell/v3"

	"github.com/Hi-kue/nordo/internal/buffer"
	"github.com/Hi-kue/nordo/internal/editor"
	"github.com/Hi-kue/nordo/internal/syntax"
)

func eq[T comparable](t *testing.T, got, want T) {
	t.Helper()
	if got != want {
		t.Fatalf("got %#v, want %#v", got, want)
	}
}

func TestTranslateKey(t *testing.T) {
	for _, c := range []struct {
		ev        *tcell.EventKey
		key, text string
	}{
		{tcell.NewEventKey(tcell.KeyCtrlS, "", tcell.ModCtrl), "ctrl-s", ""},
		{tcell.NewEventKey(tcell.KeyRune, "\x11", 0), "ctrl-q", ""},
		{tcell.NewEventKeyEx(tcell.KeyRune, "s", tcell.ModCtrl, true, 0, 1), "ctrl-s", ""},
		{tcell.NewEventKeyEx(tcell.KeyRune, "Z", tcell.ModCtrl|tcell.ModShift, true, 0, 1), "ctrl-shift-z", ""},
		{tcell.NewEventKey(tcell.KeyRune, "x", tcell.ModAlt), "alt-x", ""},
		{tcell.NewEventKey(tcell.KeyLeft, "", tcell.ModShift), "shift-left", ""},
		{tcell.NewEventKey(tcell.KeyF5, "", 0), "f5", ""},
		{tcell.NewEventKey(tcell.KeyBacktab, "", 0), "shift-tab", ""},
		{tcell.NewEventKey(tcell.KeyEnter, "", 0), "enter", ""},
		{tcell.NewEventKey(tcell.KeyRune, "é", 0), "é", "é"},
		{tcell.NewEventKey(tcell.KeyRune, "🇨🇦", 0), "🇨🇦", "🇨🇦"},
		{tcell.NewEventKey(tcell.KeyRune, " ", 0), "space", " "},
	} {
		key, text := translateKey(c.ev)
		if key != c.key || text != c.text {
			t.Fatalf("got %q %q, want %q %q", key, text, c.key, c.text)
		}
	}
}

func TestDisplayColWideAndTabs(t *testing.T) {
	line := "a\t😀🇨🇦b" // tab to 4, then two characters of width 2
	for col, want := range map[int]int{0: 0, 1: 1, 2: 4, 3: 6, 5: 8, 6: 9} {
		eq(t, displayCol(line, col, 4), want)
	}
	for x, want := range map[int]int{0: 0, 1: 1, 3: 1, 4: 2, 5: 2, 6: 3, 7: 3, 8: 5, 9: 6, 99: 6} {
		eq(t, colAt(line, x, 4), want)
	}
}

func TestControlCharactersAreMadeVisible(t *testing.T) {
	for _, line := range []string{"\x1b[31m", "\r", "\x7f", "\u009b", "​", "\xff"} {
		eachCell(line, 4, func(c cell) bool {
			for _, r := range c.s {
				if r < ' ' || r == 0x7f || r >= 0x80 && r < 0xa0 {
					t.Fatalf("%q draws %q", line, c.s)
				}
			}
			if c.w < 1 {
				t.Fatalf("%q has a cell with no width", line)
			}
			return true
		})
	}
}

func TestPosFromScreenWithGutterScrollAndEmoji(t *testing.T) {
	ed := editor.New(buffer.New("zero\none\n😀😀ab"))
	v := view{w: 20, h: 10, top: 1}
	g := v.gutter(ed)
	eq(t, v.posAt(ed, g+0, 0), buffer.Pos{Line: 1, Col: 0})
	eq(t, v.posAt(ed, g+2, 1), buffer.Pos{Line: 2, Col: 1})
	eq(t, v.posAt(ed, g+3, 1), buffer.Pos{Line: 2, Col: 1})
	eq(t, v.posAt(ed, 0, 1), buffer.Pos{Line: 2, Col: 0})
	eq(t, v.posAt(ed, g+99, 8), buffer.Pos{Line: 2, Col: 4})
	v.left = 4
	eq(t, v.posAt(ed, g, 1), buffer.Pos{Line: 2, Col: 2})
	ed.Options.LineNumbers = false
	eq(t, v.gutter(ed), 0)
}

func TestScrollKeepsCursorVisible(t *testing.T) {
	long := ""
	for range 100 {
		long += "x"
	}
	ed := editor.New(buffer.New("a\nb\nc\nd\ne\nf\n" + long))
	v := view{w: 20, h: 4} // 3 rows of text
	ed.MoveTo(buffer.Pos{Line: 6, Col: 100}, false)
	v.follow(ed)
	eq(t, v.top, 4)
	x := displayCol(ed.Buf.Line(6), 100, 4) - v.left
	if x < 0 || x >= v.w-v.gutter(ed) {
		t.Fatalf("cursor drawn at %d", x)
	}
	ed.MoveTo(buffer.Pos{}, false)
	v.follow(ed)
	eq(t, v.top, 0)
	eq(t, v.left, 0)
	v = view{w: 1, h: 1} // must not panic
	v.follow(ed)
}

func TestThemesStayReadableIn256Colours(t *testing.T) {
	palette := make([]tcell.Color, 0, 240)
	for i := 16; i < 256; i++ {
		palette = append(palette, tcell.PaletteColor(i))
	}
	for name, th := range themes {
		seen := map[tcell.Color]string{}
		for what, st := range map[string]tcell.Style{"text": th.text, "selected": th.selected, "match": th.match, "status": th.status} {
			c := tcell.FindColor(st.GetBackground(), palette)
			if other, dup := seen[c]; dup {
				t.Errorf("%s: %s and %s look the same", name, what, other)
			}
			seen[c] = what
		}
	}
}

// contrast is how far apart two colours are, from 1 to 21. Small text needs
// 4.5 to be easy to read.
func contrast(a, b tcell.Color) float64 {
	light := func(c tcell.Color) float64 {
		sum, weights := 0.0, []float64{0.2126, 0.7152, 0.0722}
		r, g, b := c.RGB()
		for i, v := range []int32{r, g, b} {
			sum += weights[i] * math.Pow((float64(v)/255+0.055)/1.055, 2.4)
		}
		return sum
	}
	x, y := light(a), light(b)
	return (max(x, y) + 0.05) / (min(x, y) + 0.05)
}

func TestCustomColours(t *testing.T) {
	th := themeFor(editor.Options{Theme: "light", Colors: map[string]int32{"background": 0x010203, "strings": 0x040506}})
	eq(t, th.text.GetBackground().Hex(), 0x010203)
	eq(t, th.gutter.GetBackground().Hex(), 0x010203)
	eq(t, th.text.GetForeground(), themes["light"].text.GetForeground())
	eq(t, th.code["strings"].Hex(), 0x040506)
	eq(t, th.code["types"], themes["light"].code["types"])
	for name, p := range palettes {
		for _, colour := range editor.ColorNames {
			if _, ok := p[colour]; !ok {
				t.Errorf("%s has no %s", name, colour)
			}
		}
		eq(t, len(p), len(editor.ColorNames))
	}
}

func TestCodeColoursAreReadable(t *testing.T) {
	for name, th := range themes {
		for _, group := range syntax.Groups {
			c, ok := th.code[group]
			if !ok {
				t.Errorf("%s has no colour for %s", name, group)
				continue
			}
			for _, bg := range []tcell.Style{th.text, th.line} {
				if got := contrast(c, bg.GetBackground()); got < 4.5 {
					t.Errorf("%s: %s has a contrast of only %.1f", name, group, got)
				}
			}
		}
	}
}
