package tui

import (
	"fmt"
	"strings"
	"time"

	"github.com/Hi-kue/nordo/internal/editor"
)

// ViewerTime is how long the key viewer stays after the last shortcut.
var ViewerTime = 2 * time.Second

const viewerRows = 3

// press is a shortcut in the key viewer.
type press struct {
	key   string
	hint  editor.Hint
	times int
}

// viewKey adds a Ctrl or Alt shortcut to the key viewer.
func (a *app) viewKey(key string) {
	if !a.ed.Options.KeyViewer || !strings.HasPrefix(key, "ctrl-") && !strings.HasPrefix(key, "alt-") {
		return
	}
	if last := len(a.pressed) - 1; last >= 0 && a.pressed[last].key == key {
		a.pressed[last].times++
	} else {
		a.pressed = append(a.pressed, press{key, a.ed.HintFor(key), 1})
		a.pressed = a.pressed[max(0, len(a.pressed)-viewerRows):]
	}
	a.fade = time.After(ViewerTime)
}

// drawViewer shows the last shortcuts at the top right, unless they would
// hide the cursor at x, y.
func (a *app) drawViewer(th Theme, x, y int) {
	var lines []string
	inner := 0
	for _, p := range a.pressed {
		if p.times > 1 {
			p.hint.Label += fmt.Sprintf(" ×%d", p.times)
		}
		lines = append(lines, p.hint.String())
		inner = max(inner, Width(p.hint.String()))
	}
	inner = min(inner, BoxWidth-4, a.view.W-4)
	if len(lines) == 0 || inner < 8 || len(lines)+2 > a.view.H-1 {
		return
	}
	left := a.view.W - inner - 4
	if y >= 0 && y < len(lines)+2 && x >= left {
		return
	}
	for i, row := range frame("", lines, inner) {
		a.put(left, i, row, th.Status, a.view.W)
	}
}
