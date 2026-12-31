package tui

import (
	"fmt"
	"os"

	"github.com/Hi-kue/nordo/internal/buffer"
	"github.com/Hi-kue/nordo/internal/config"
)

// pickTheme shows each theme as the user goes through the list.
func (a *app) pickTheme() {
	ed := a.ed
	themes, broken := config.Themes()
	before, colors := ed.Options.Theme, ed.Options.ThemeColors
	p := &prompt{label: "Theme (Enter keeps it, Esc goes back)"}
	if len(broken) > 0 {
		p.label = Describe(broken[0]) + " |"
	}
	for i, th := range themes {
		p.choices = append(p.choices, th.Name)
		if th.Used(ed.Options) {
			p.picked = i
		}
	}
	p.moved = func() { themes[p.picked].Apply(&ed.Options) }
	p.cancel = func() { ed.Options.Theme, ed.Options.ThemeColors = before, colors }
	p.done = func(name string) {
		p.moved()
		a.keepTheme(name)
	}
	a.prompt = p
}

// keepTheme writes the theme to the global config.
func (a *app) keepTheme(name string) {
	ed, path := a.ed, config.DefaultPath()
	defer func(wrap bool) { ed.Options.SoftWrap = wrap }(ed.Options.SoftWrap)
	cant := func() { ed.Message = fmt.Sprintf("only until you quit; to keep it, put theme = %q in options", name) }

	open, errOpen := os.Stat(ed.Buf.Path())
	if st, err := os.Stat(path); err == nil && errOpen == nil && os.SameFile(open, st) { // it is being edited here
		unsaved := ed.Buf.Modified()
		text, ok := config.SetTheme(ed.Buf.String(), name)
		if !ok {
			cant()
			return
		}
		if text != ed.Buf.String() {
			ed.Recover(text, ed.Cursor)
		}
		if ed.Message = "theme changed; save the config to keep it"; !unsaved {
			a.save(nil)
		}
		return
	}

	if err := config.Create(path); err != nil {
		a.report(err)
		return
	}
	src, err := os.ReadFile(path)
	if err != nil {
		a.report(err)
		return
	}
	text, ok := config.SetTheme(string(src), name)
	if !ok {
		cant()
		return
	}
	if err := buffer.WriteFile(path, text); err != nil {
		a.report(err)
		return
	}
	config.Reload(ed, path, "theme "+name+" saved in "+path)
}

// choose handles a key in a list of choices.
func (p *prompt) choose(key string, answer func(string)) {
	last := p.picked
	switch key {
	case "up", "shift-tab":
		p.picked = (p.picked + len(p.choices) - 1) % len(p.choices)
	case "down", "tab":
		p.picked = (p.picked + 1) % len(p.choices)
	case "enter":
		answer(p.choices[p.picked])
		return
	}
	if p.picked != last {
		p.moved()
	}
}

// drawChoices draws the list just above the prompt, around what is picked.
func (a *app) drawChoices(th Theme) {
	if a.prompt == nil || a.prompt.choices == nil {
		return
	}
	p := a.prompt
	rows, inner := min(BoxRows, a.view.H-3, len(p.choices)), min(BoxWidth, a.view.W)-4
	if rows < 1 || inner < 1 {
		return
	}
	top := max(0, min(p.picked-rows/2, len(p.choices)-rows))
	box := frame("", p.choices[top:top+rows], inner)
	y := a.view.H - 1 - len(box)
	for i, row := range box {
		a.put(0, y+i, row, th.Status, a.view.W)
	}
	a.put(1, y+1+p.picked-top, " "+fit(p.choices[p.picked], inner)+" ", th.Selected, a.view.W)
}
