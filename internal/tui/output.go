package tui

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/Hi-kue/nordo/internal/buffer"
	"github.com/Hi-kue/nordo/internal/editor"
)

// output is what a shell command printed. It has its own rows between the
// text and the status bar.
type output struct {
	title string
	text  string
	lines []string // text, wrapped to the screen
	top   int      // first line shown
}

const maxOutputRows = 12

// askedShell runs what was typed after "$" in the command bar, or the last
// command again if that is nothing.
func (a *app) askedShell(command string) error {
	if command == "" {
		command = a.lastShell
	}
	if command == "" {
		return errors.New("type a shell command after $, such as $ python3 hello.py")
	}
	a.lastShell = command
	title := "$ " + command
	note := ""
	if a.ed.Buf.Modified() {
		note = " | ran without your unsaved changes"
	}
	return a.background(title, func(ctx context.Context) func() {
		var out tail
		err := editor.RunShell(ctx, command, &out)
		return func() {
			result := "done"
			if errors.Is(err, context.Canceled) {
				result = "stopped"
			} else if err != nil {
				result = err.Error()
			}
			text := out.String()
			if strings.TrimSpace(text) == "" {
				text = "(no output)"
			}
			a.output = &output{title: fit(title, min(width(title), 50)) + " | " + result + note, text: text}
			a.resize()
			a.scrollOutput(len(a.output.lines))
		}
	})
}

// layout wraps the output for the screen and gives it its rows.
func (a *app) layout() {
	a.view.pane = 0
	if o := a.output; o != nil {
		o.lines = wrap(o.text, max(1, a.view.w-2))
		a.view.pane = min(1+len(o.lines), 1+maxOutputRows, a.view.h/2)
		a.scrollOutput(0)
	}
}

func (a *app) scrollOutput(lines int) {
	o := a.output
	o.top = max(0, min(o.top+lines, len(o.lines)-a.view.pane+1))
}

// outputKey closes or scrolls the output, and reports whether key was for
// that. All other keys keep working on the text.
func (a *app) outputKey(key string) bool {
	page := a.view.pane - 1
	switch {
	case key == "escape" && a.stop == nil:
		a.output = nil
		a.resize()
	case key == "pageup" && len(a.output.lines) > page:
		a.scrollOutput(-page)
	case key == "pagedown" && len(a.output.lines) > page:
		a.scrollOutput(page)
	default:
		return false
	}
	return true
}

func (a *app) drawOutput(th theme) {
	o, rows := a.output, a.view.pane-1
	y := a.view.h - 1 - a.view.pane
	if o == nil || rows < 0 || y < 0 {
		return
	}
	help := "Esc closes "
	if len(o.lines) > rows {
		help = fmt.Sprintf("%d-%d of %d, PageUp/PageDown | ", o.top+1, o.top+rows, len(o.lines)) + help
	}
	a.scr.FillArea(0, y, a.view.w, 1, ' ', th.status)
	edge := max(0, a.view.w-width(help))
	a.put(1, y, o.title, th.status, edge-1)
	a.put(edge, y, help, th.prompt, a.view.w)
	for i := range rows {
		a.scr.FillArea(0, y+1+i, a.view.w, 1, ' ', th.line)
		a.put(1, y+1+i, o.lines[o.top+i], th.line, a.view.w)
	}
}

// Programs colour their output with these codes.
var escapeCodes = regexp.MustCompile(`\x1b(\[[0-?]*[ -/]*[@-~]|\][^\x07\x1b]*(\x07|\x1b\\)|[@-Z\\-_])`)

// wrap splits text into lines that are at most w columns wide.
func wrap(text string, w int) []string {
	text = escapeCodes.ReplaceAllString(text, "")
	text = strings.NewReplacer("\r\n", "\n", "\t", "    ").Replace(text)
	var lines []string
	for _, line := range strings.Split(strings.TrimRight(text, "\n"), "\n") {
		// Progress bars go back to the start and write over themselves.
		line = strings.TrimRight(line, "\r")
		line = line[strings.LastIndexByte(line, '\r')+1:]
		for {
			cut := len(line)
			eachCell(line, 1, func(c cell) bool {
				if c.x+c.w > w && c.col > 0 {
					cut = buffer.ByteCol(line, c.col)
					return false
				}
				return true
			})
			lines = append(lines, line[:cut])
			if line = line[cut:]; line == "" {
				break
			}
		}
	}
	return lines
}

const maxOutput = 1 << 20

// tail keeps the end of what is written to it, from the start of a line.
type tail struct{ b []byte }

func (t *tail) Write(p []byte) (int, error) {
	t.b = append(t.b, p...)
	if len(t.b) > maxOutput {
		rest := t.b[len(t.b)-maxOutput*3/4:]
		t.b = append([]byte(nil), rest[bytes.IndexByte(rest, '\n')+1:]...)
	}
	return len(p), nil
}

func (t *tail) String() string { return strings.ToValidUTF8(string(t.b), "�") }
