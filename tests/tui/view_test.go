package tui_test

import (
	"math"
	"testing"

	"github.com/gdamore/tcell/v3"

	"github.com/Hi-kue/nordo/internal/buffer"
	"github.com/Hi-kue/nordo/internal/editor"
	"github.com/Hi-kue/nordo/internal/syntax"
	. "github.com/Hi-kue/nordo/internal/tui"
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
		key, text := TranslateKey(c.ev)
		if key != c.key || text != c.text {
			t.Fatalf("got %q %q, want %q %q", key, text, c.key, c.text)
		}
	}
}

func TestDisplayColWideAndTabs(t *testing.T) {
	line := "a\t😀🇨🇦b" // tab to 4, then two characters of width 2
	for col, want := range map[int]int{0: 0, 1: 1, 2: 4, 3: 6, 5: 8, 6: 9} {
		eq(t, DisplayCol(line, col, 4), want)
	}
	for x, want := range map[int]int{0: 0, 1: 1, 3: 1, 4: 2, 5: 2, 6: 3, 7: 3, 8: 5, 9: 6, 99: 6} {
		eq(t, ColAt(line, x, 4), want)
	}
}

func TestControlCharactersAreMadeVisible(t *testing.T) {
	for _, line := range []string{"\x1b[31m", "\r", "\x7f", "\u009b", "​", "\xff"} {
		EachCell(line, 4, func(c Cell) bool {
			for _, r := range c.S {
				if r < ' ' || r == 0x7f || r >= 0x80 && r < 0xa0 {
					t.Fatalf("%q draws %q", line, c.S)
				}
			}
			if c.W < 1 {
				t.Fatalf("%q has a cell with no width", line)
			}
			return true
		})
	}
}

func TestPosFromScreenWithGutterScrollAndEmoji(t *testing.T) {
	ed := editor.New(buffer.New("zero\none\n😀😀ab"))
	v := View{W: 20, H: 10, Top: 1}
	g := v.Gutter(ed)
	eq(t, v.PosAt(ed, g+0, 0), buffer.Pos{Line: 1, Col: 0})
	eq(t, v.PosAt(ed, g+2, 1), buffer.Pos{Line: 2, Col: 1})
	eq(t, v.PosAt(ed, g+3, 1), buffer.Pos{Line: 2, Col: 1})
	eq(t, v.PosAt(ed, 0, 1), buffer.Pos{Line: 2, Col: 0})
	eq(t, v.PosAt(ed, g+99, 8), buffer.Pos{Line: 2, Col: 4})
	v.Left = 4
	eq(t, v.PosAt(ed, g, 1), buffer.Pos{Line: 2, Col: 2})
	ed.Options.LineNumbers = false
	eq(t, v.Gutter(ed), 0)
}

func TestScrollKeepsCursorVisible(t *testing.T) {
	long := ""
	for range 100 {
		long += "x"
	}
	ed := editor.New(buffer.New("a\nb\nc\nd\ne\nf\n" + long))
	v := View{W: 20, H: 4} // 3 rows of text
	ed.MoveTo(buffer.Pos{Line: 6, Col: 100}, false)
	v.Follow(ed)
	eq(t, v.Top, 4)
	x := DisplayCol(ed.Buf.Line(6), 100, 4) - v.Left
	if x < 0 || x >= v.W-v.Gutter(ed) {
		t.Fatalf("cursor drawn at %d", x)
	}
	ed.MoveTo(buffer.Pos{}, false)
	v.Follow(ed)
	eq(t, v.Top, 0)
	eq(t, v.Left, 0)
	v = View{W: 1, H: 1} // must not panic
	v.Follow(ed)
}

func TestThemesStayReadableIn256Colours(t *testing.T) {
	palette := make([]tcell.Color, 0, 240)
	for i := 16; i < 256; i++ {
		palette = append(palette, tcell.PaletteColor(i))
	}
	for name, th := range Themes {
		seen := map[tcell.Color]string{}
		for what, st := range map[string]tcell.Style{"text": th.Text, "selected": th.Selected, "match": th.Match, "status": th.Status} {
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

func TestCustomTheme(t *testing.T) {
	th := ThemeFor(editor.Options{Theme: "light", ThemeColors: map[string]int32{"background": 0x010203, "strings": 0x040506}, Colors: map[string]int32{"strings": 0x070809}})
	eq(t, th.Text.GetBackground().Hex(), 0x010203)
	eq(t, th.Code["strings"].Hex(), 0x070809) // the config's own colours win
	eq(t, th.Code["types"], Themes["light"].Code["types"])
}

func TestCustomColours(t *testing.T) {
	th := ThemeFor(editor.Options{Theme: "light", Colors: map[string]int32{"background": 0x010203, "strings": 0x040506}})
	eq(t, th.Text.GetBackground().Hex(), 0x010203)
	eq(t, th.Gutter.GetBackground().Hex(), 0x010203)
	eq(t, th.Text.GetForeground(), Themes["light"].Text.GetForeground())
	eq(t, th.Code["strings"].Hex(), 0x040506)
	eq(t, th.Code["types"], Themes["light"].Code["types"])
	for name, p := range Palettes {
		for _, colour := range editor.ColorNames {
			if _, ok := p[colour]; !ok {
				t.Errorf("%s has no %s", name, colour)
			}
		}
		eq(t, len(p), len(editor.ColorNames))
	}
}

func TestCodeColoursAreReadable(t *testing.T) {
	for name, th := range Themes {
		for _, group := range syntax.Groups {
			c, ok := th.Code[group]
			if !ok {
				t.Errorf("%s has no colour for %s", name, group)
				continue
			}
			for _, bg := range []tcell.Style{th.Text, th.Line} {
				if got := contrast(c, bg.GetBackground()); got < 4.5 {
					t.Errorf("%s: %s has a contrast of only %.1f", name, group, got)
				}
			}
		}
	}
}
