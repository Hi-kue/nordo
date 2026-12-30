package tui

import (
	"strings"

	"github.com/gdamore/tcell/v3"

	"github.com/Hi-kue/nordo/internal/editor"
)

var keyNames = map[tcell.Key]string{
	tcell.KeyLeft: "left", tcell.KeyRight: "right", tcell.KeyUp: "up", tcell.KeyDown: "down",
	tcell.KeyHome: "home", tcell.KeyEnd: "end", tcell.KeyPgUp: "pageup", tcell.KeyPgDn: "pagedown",
	tcell.KeyEnter: "enter", tcell.KeyTab: "tab", tcell.KeyBacktab: "tab",
	tcell.KeyBackspace: "backspace", tcell.KeyBackspace2: "backspace",
	tcell.KeyDelete: "delete", tcell.KeyInsert: "insert", tcell.KeyEsc: "escape",
	tcell.KeyF1: "f1", tcell.KeyF2: "f2", tcell.KeyF3: "f3", tcell.KeyF4: "f4",
	tcell.KeyF5: "f5", tcell.KeyF6: "f6", tcell.KeyF7: "f7", tcell.KeyF8: "f8",
	tcell.KeyF9: "f9", tcell.KeyF10: "f10", tcell.KeyF11: "f11", tcell.KeyF12: "f12",
}

// translateKey turns a key press into a key name like the config's, and the
// text it types if it isn't a shortcut.
func translateKey(ev *tcell.EventKey) (key, text string) {
	mod := ev.Modifiers()
	ctrl, alt, shift := mod&tcell.ModCtrl != 0, mod&tcell.ModAlt != 0, mod&tcell.ModShift != 0
	base := keyNames[ev.Key()]
	if k := ev.Key(); base == "" && k >= tcell.KeyCtrlA && k <= tcell.KeyCtrlZ {
		base, ctrl = string(rune('a'+k-tcell.KeyCtrlA)), true
	}
	if ev.Key() == tcell.KeyBacktab {
		shift = true
	}
	if base == "" {
		base = ev.Str()
		if base == "" {
			return "", ""
		}
		if !ctrl && !alt {
			text = base
		} else {
			base = strings.ToLower(base)
		}
		if ctrl && base == "_" {
			base = "/" // what many terminals send for ctrl-/
		}
		if base == " " {
			base = "space"
		}
	}
	return editor.KeyName(ctrl, alt, shift, base), text
}
