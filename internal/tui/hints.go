package tui

import (
	"fmt"
	"strings"

	"github.com/Hi-kue/nordo/internal/buffer"
	"github.com/Hi-kue/nordo/internal/editor"
)

// The most the key box takes up: its width with the border, and its rows
// without it.
const BoxWidth, BoxRows = 44, 8

// KeyBox returns the rows of a box of hints that starts at hint top and fits
// in w by h, or nothing if there is no room for one.
func KeyBox(hints []editor.Hint, top, w, h int) []string {
	rows := min(BoxRows, h-2, len(hints))
	inner := min(BoxWidth, w) - 4
	if rows < 1 || inner < 16 {
		return nil
	}
	top = max(0, min(top, len(hints)-rows))
	title := fmt.Sprintf(" Keys %d-%d of %d ↑↓ ", top+1, top+rows, len(hints))
	if Width(title) > inner {
		title = " Keys ↑↓ "
	}
	var lines []string
	for _, hint := range hints[top : top+rows] {
		lines = append(lines, hint.String())
	}
	return frame(title, lines, inner)
}

// frame draws a border around lines, each cut or padded to inner columns.
func frame(title string, lines []string, inner int) []string {
	box := []string{"╭" + title + strings.Repeat("─", inner+2-Width(title)) + "╮"}
	for _, line := range lines {
		box = append(box, "│ "+fit(line, inner)+" │")
	}
	return append(box, "╰"+strings.Repeat("─", inner+2)+"╯")
}

func (a *app) drawKeys(th Theme) {
	box := KeyBox(a.ed.Hints(), a.keysTop, a.view.W, a.view.H-1)
	for i, row := range box {
		a.put(a.view.W-Width(row), a.view.H-1-len(box)+i, row, th.Status, a.view.W)
	}
}

func (a *app) scrollKeys(lines int) {
	rows := min(BoxRows, a.view.H-3)
	a.keysTop = max(0, min(a.keysTop+lines, len(a.ed.Hints())-rows))
}

// keysKey scrolls the key box or closes it with its own key, and reports
// whether key was for that.
func (a *app) keysKey(key string) bool {
	switch key {
	case "up":
		a.scrollKeys(-1)
	case "down":
		a.scrollKeys(1)
	case "pageup":
		a.scrollKeys(-BoxRows)
	case "pagedown":
		a.scrollKeys(BoxRows)
	default:
		b, _ := a.ed.Keys.Lookup(key)
		if b.Command != "show_keys" {
			return false
		}
		a.hideKeys()
	}
	return true
}

func (a *app) hideKeys() { a.showKeys, a.keysTop = false, 0 }

func Width(s string) int { return DisplayCol(s, len(s), 1) }

// fit cuts or pads s to exactly w columns.
func fit(s string, w int) string {
	if Width(s) > w {
		s = s[:buffer.ByteCol(s, ColAt(s, w-1, 1))] + "…"
	}
	return s + strings.Repeat(" ", w-Width(s))
}
