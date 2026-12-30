package tui

import (
	"errors"
	"io/fs"
	"strings"
	"unicode/utf8"

	"github.com/clipperhouse/displaywidth"

	"github.com/Hi-kue/nordo/internal/buffer"
	"github.com/Hi-kue/nordo/internal/config"
	"github.com/Hi-kue/nordo/internal/editor"
)

// prompt is a question on the bottom row. Escape always cancels it.
type prompt struct {
	label   string
	text    string
	confirm bool // y or n, rather than text
	done    func(answer string)
}

func (a *app) ask(label, text string, done func(string)) {
	a.prompt = &prompt{label: label, text: text, done: done}
}

func (a *app) confirm(label string, done func(yes bool)) {
	a.prompt = &prompt{label: label + " (y/n, Esc cancels)", confirm: true, done: func(s string) { done(s == "y") }}
}

func (a *app) promptKey(key, text string) {
	p := a.prompt
	answer := func(s string) {
		a.prompt = nil // first, because done may ask something else
		p.done(s)
	}
	switch {
	case key == "escape" || key == "ctrl-q" || key == "ctrl-c":
		a.prompt = nil
	case p.confirm:
		if key = strings.ToLower(key); key == "y" || key == "n" {
			answer(key)
		}
	case key == "enter":
		answer(p.text)
	case key == "ctrl-v":
		a.promptText(strings.ReplaceAll(a.ed.PasteText(), "\r\n", "\n"))
	case key == "ctrl-u":
		p.text = ""
	case key == "backspace":
		last := 0
		for g := displaywidth.StringGraphemes(p.text); g.Next(); {
			last = len(g.Value())
		}
		p.text = p.text[:len(p.text)-last]
	default:
		a.promptText(text)
	}
}

// promptText types into the prompt, which holds a single line.
func (a *app) promptText(text string) {
	if line, _, _ := strings.Cut(text, "\n"); !a.prompt.confirm && utf8.ValidString(line) {
		a.prompt.text += line
	}
}

func (a *app) askFind() {
	query := a.ed.Query
	if from, to, ok := a.ed.Selection(); ok && from.Line == to.Line {
		query = a.ed.Buf.Text(from, to)
	}
	a.ask("Find:", query, func(s string) {
		a.ed.Query = s
		a.report(a.ed.Find(false))
	})
}

func (a *app) askGoTo() {
	a.ask("Go to line:", "", func(place string) {
		if place != "" {
			a.report(a.ed.GoTo(place))
		}
	})
}

func (a *app) askOpen() {
	a.ask("Open:", "", func(path string) { a.open(path) })
}

func (a *app) askCommand() {
	a.ask(">", "", func(line string) {
		line = strings.TrimSpace(line)
		name, arg, _ := strings.Cut(line, " ")
		arg = strings.TrimSpace(arg)
		switch {
		case line == "":
		case a.ed.Known(line):
			a.report(a.ed.Run(line))
		case name == "open" && arg != "":
			a.open(arg)
		case name == "save" && arg != "":
			a.saveAs(arg, nil)
		case name == "goto" && arg != "":
			a.report(a.ed.GoTo(arg))
		default:
			a.report(a.ed.Run(line)) // says that it's unknown
		}
	})
}

func (a *app) open(path string) {
	if path == "" {
		return
	}
	path = config.Expand(path, "")
	err := a.ed.OpenPath(path, false)
	if errors.Is(err, editor.ErrUnsaved) {
		a.confirm("Discard unsaved changes?", func(yes bool) {
			if yes {
				a.report(a.ed.OpenPath(path, true))
			}
		})
		return
	}
	a.report(err)
}

// report shows what went wrong, or asks the question that would fix it.
func (a *app) report(err error) {
	switch {
	case err == nil:
	case errors.Is(err, editor.ErrUnsaved):
		a.confirm("Save changes before quitting?", func(yes bool) {
			if yes {
				a.save(func() { a.report(a.ed.Run("quit_force")) })
			} else {
				a.report(a.ed.Run("quit_force"))
			}
		})
	case errors.Is(err, buffer.ErrNoPath), errors.Is(err, buffer.ErrChanged):
		a.saveFailed(err, nil)
	default:
		a.ed.Message = describe(err)
	}
}

// describe puts the reason before the path, which may not fit on the screen.
func describe(err error) string {
	if path, ok := errors.AsType[*fs.PathError](err); ok {
		return path.Err.Error() + ": " + path.Path
	}
	return err.Error()
}

// save saves, asking what it needs to, and then runs then if it worked.
func (a *app) save(then func()) { a.saveFailed(a.ed.Run("save"), then) }

func (a *app) saveFailed(err error, then func()) {
	switch {
	case err == nil:
		if then != nil {
			then()
		}
	case errors.Is(err, buffer.ErrNoPath):
		a.ask("Save as:", "", func(path string) { a.saveAs(path, then) })
	case errors.Is(err, buffer.ErrChanged):
		a.confirm("The file changed on disk. Overwrite it?", func(yes bool) {
			if yes {
				a.saveFailed(a.ed.SaveAs(a.ed.Buf.Path(), true), then)
			}
		})
	default:
		a.ed.Message = describe(err)
	}
}

func (a *app) saveAs(path string, then func()) {
	if path == "" {
		return
	}
	path = config.Expand(path, "")
	err := a.ed.SaveAs(path, false)
	if errors.Is(err, buffer.ErrChanged) {
		a.confirm(path+" already exists. Overwrite it?", func(yes bool) {
			if yes {
				a.saveFailed(a.ed.SaveAs(path, true), then)
			}
		})
		return
	}
	a.saveFailed(err, then)
}
