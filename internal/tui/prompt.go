package tui

import (
	"errors"
	"fmt"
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
	answers string // if set, the keys that answer it, rather than text
	done    func(answer string)
	cancel  func() // if set, runs on Escape

	choices []string // if set, a list to pick from, rather than text
	picked  int
	moved   func() // runs when another choice is picked
}

func (a *app) ask(label, text string, done func(string)) {
	a.prompt = &prompt{label: label, text: text, done: done}
}

func (a *app) confirm(label string, done func(yes bool)) {
	a.prompt = &prompt{label: label + " (y/n, Esc cancels)", answers: "yn", done: func(s string) { done(s == "y") }}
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
		if p.cancel != nil {
			p.cancel()
		}
	case p.choices != nil:
		p.choose(key, answer)
	case p.answers != "":
		if key = strings.ToLower(key); len(key) == 1 && strings.Contains(p.answers, key) {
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
	if line, _, _ := strings.Cut(text, "\n"); a.prompt.answers == "" && a.prompt.choices == nil && utf8.ValidString(line) {
		a.prompt.text += line
	}
}

// likelyQuery is the selected text, or the last search.
func (a *app) likelyQuery() string {
	if from, to, ok := a.ed.Selection(); ok && from.Line == to.Line {
		return a.ed.Buf.Text(from, to)
	}
	return a.ed.Query
}

func (a *app) askReplace() {
	a.ask("Replace:", a.likelyQuery(), func(query string) {
		if query == "" {
			return
		}
		a.ed.Query = query
		a.ask("Replace "+query+" with:", "", func(with string) {
			r, err := a.ed.StartReplace(query, with)
			if err != nil {
				a.report(err)
				return
			}
			a.askReplaceNext(r)
		})
	})
}

// askReplaceNext asks about the match that is selected now.
func (a *app) askReplaceNext(r *editor.Replacer) {
	finish := func() {
		a.ed.ClearMatches()
		a.ed.Message = fmt.Sprintf("replaced %d", r.Count)
	}
	a.prompt = &prompt{
		label:   "Replace this one? (y yes, n no, a all the rest, Esc stops)",
		answers: "yna",
		cancel:  finish,
		done: func(answer string) {
			more := false
			switch answer {
			case "y":
				more = r.Replace()
			case "n":
				more = r.Skip()
			case "a":
				r.All()
			}
			if more {
				a.askReplaceNext(r)
			} else {
				finish()
			}
		},
	}
}

func (a *app) askFind() {
	a.ask("Find:", a.likelyQuery(), func(s string) {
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
		case line[0] == '$': // only typed here, never from a config or a plugin
			a.report(a.askedShell(strings.TrimSpace(line[1:])))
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
	a.switchTo(config.Expand(path, ""), nil)
}

// switchTo opens a file, or a new one if path is empty, and then runs then.
// It asks first if that would lose something.
func (a *app) switchTo(path string, then func()) {
	open := func(force bool) error {
		err := a.openPath(path, force)
		if err == nil && then != nil {
			then()
		}
		return err
	}
	err := open(false)
	if errors.Is(err, editor.ErrUnsaved) {
		a.confirm("Discard unsaved changes?", func(yes bool) {
			if yes {
				a.report(open(true))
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
		a.ed.Message = Describe(err)
	}
}

// Describe puts the reason before the path, which may not fit on the screen.
func Describe(err error) string {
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
		a.ed.Message = Describe(err)
	}
}

func (a *app) saveAs(path string, then func()) {
	if path == "" {
		return
	}
	path = config.Expand(path, "")
	err := a.ed.SaveAs(path, false)
	if errors.Is(err, buffer.ErrChanged) {
		a.confirm("That file already exists. Overwrite it?", func(yes bool) {
			if yes {
				a.saveFailed(a.ed.SaveAs(path, true), then)
			}
		})
		return
	}
	a.saveFailed(err, then)
}
