package tui

import (
	"fmt"
	"strings"

	"github.com/Hi-kue/nordo/internal/buffer"
	"github.com/Hi-kue/nordo/internal/editor"
)

// The most the key box takes up: its width with the border, and its rows
// without it.
const boxWidth, boxRows = 44, 8

// keyBox returns the rows of a box of hints that starts at hint top and fits
// in w by h, or nothing if there is no room for one.
func keyBox(hints []editor.Hint, top, w, h int) []string {
	rows := min(boxRows, h-2, len(hints))
	inner := min(boxWidth, w) - 4
	if rows < 1 || inner < 16 {
		return nil
	}
	top = max(0, min(top, len(hints)-rows))
	title := fmt.Sprintf(" Keys %d-%d of %d ↑↓ ", top+1, top+rows, len(hints))
	if width(title) > inner {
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
	box := []string{"╭" + title + strings.Repeat("─", inner+2-width(title)) + "╮"}
	for _, line := range lines {
		box = append(box, "│ "+fit(line, inner)+" │")
	}
	return append(box, "╰"+strings.Repeat("─", inner+2)+"╯")
}

func (a *app) drawKeys(th theme) {
	box := keyBox(a.ed.Hints(), a.keysTop, a.view.w, a.view.h-1)
	for i, row := range box {
		a.put(a.view.w-width(row), a.view.h-1-len(box)+i, row, th.status, a.view.w)
	}
}

func (a *app) scrollKeys(lines int) {
	rows := min(boxRows, a.view.h-3)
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
		a.scrollKeys(-boxRows)
	case "pagedown":
		a.scrollKeys(boxRows)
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

func width(s string) int { return displayCol(s, len(s), 1) }

// fit cuts or pads s to exactly w columns.
func fit(s string, w int) string {
	if width(s) > w {
		s = s[:buffer.ByteCol(s, colAt(s, w-1, 1))] + "…"
	}
	return s + strings.Repeat(" ", w-width(s))
}
