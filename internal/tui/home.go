package tui

import (
	_ "embed"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/gdamore/tcell/v3"

	"github.com/Hi-kue/nordo/internal/buffer"
	"github.com/Hi-kue/nordo/internal/config"
	"github.com/Hi-kue/nordo/internal/state"
)

//go:embed logo-large.txt
var largeLogo string

//go:embed logo-small.txt
var smallLogo string

// home is the start screen, which shows until there is something to edit.
type home struct {
	buf    *buffer.Buffer // the empty text it is shown for, or nil
	rev    int
	picked int // an index into HomeItems, and then recent
	recent []string
}

// HomeItem is a line of the start screen's menu.
type HomeItem struct{ Key, Label, Command string }

var HomeItems = []HomeItem{
	{"n", "New file", "new_file"},
	{"o", "Open a file", "open"},
	{"p", "Open a project", "open_project"},
	{"c", "Edit the config", "open_config"},
	{"e", "Command bar", "command_bar"},
	{"k", "Show all keys", "show_keys"},
	{"q", "Quit", "quit"},
}

func (a *app) showHome() {
	ed := a.ed
	a.home = home{}
	if !ed.Options.Dashboard || ed.Buf.Path() != "" || ed.Buf.End() != (buffer.Pos{}) {
		return
	}
	a.home = home{buf: ed.Buf, rev: ed.Buf.Rev()}
	if ed.StateDir != "" && ed.Options.RememberPlace {
		a.home.recent = state.Recent(ed.StateDir, 5)
	}
}

func (a *app) atHome() bool {
	buf := a.ed.Buf
	return a.home.buf == buf && a.home.rev == buf.Rev() && buf.Path() == ""
}

// HomeRow is a row of the start screen. Item is what it picks, or -1.
type HomeRow struct {
	Text string
	Item int
	logo bool
}

// HomeRows lays out as much as fits in w by h: the menu first, then the logo,
// then the recent files.
func HomeRows(w, h int, recent []string) []HomeRow {
	inner := max(1, min(44, w-4))
	line := func(label, key string, item int) HomeRow {
		return HomeRow{Text: " " + fit(label, max(1, inner-4)) + " " + key + " ", Item: item}
	}
	var menu, files, art []HomeRow
	for i, item := range HomeItems {
		menu = append(menu, line(item.Label, item.Key, i))
	}
	for i, path := range recent {
		files = append(files, line(shortPath(path, inner-4), strconv.Itoa(i+1), len(HomeItems)+i))
	}
	if len(files) > 0 {
		files = append([]HomeRow{{Item: -1}, {Text: fit(" Recent files", inner), Item: -1}}, files...)
	}
	free := h - len(menu)
	for _, logo := range []string{smallLogo, largeLogo} {
		lines := strings.Split(strings.TrimRight(logo, "\n"), "\n")
		wide := 0
		for _, l := range lines {
			wide = max(wide, Width(l))
		}
		extra := 0
		if len(art) > 0 { // the large one must leave room for the files
			extra = len(files)
		}
		if wide > w || len(lines)+1+extra > free {
			continue
		}
		art = nil
		for _, l := range lines {
			art = append(art, HomeRow{Text: fit(l, wide), Item: -1, logo: true})
		}
		art = append(art, HomeRow{Item: -1})
	}
	if len(files) > free-len(art) {
		files = files[min(2, len(files)):] // without the heading
	}
	if len(files) > free-len(art) {
		files = nil
	}
	return append(append(art, menu...), files...)
}

// shortPath writes a path to fit in w columns, keeping its end.
func shortPath(path string, w int) string {
	if dir, err := os.UserHomeDir(); err == nil {
		if rest, ok := strings.CutPrefix(path, dir+string(filepath.Separator)); ok {
			path = "~" + string(filepath.Separator) + rest
		}
	}
	if over := Width(path) - w; over > 0 {
		path = "…" + path[buffer.ByteCol(path, ColAt(path, over+1, 1)):]
	}
	return path
}

func (a *app) homeRows() (rows []HomeRow, top int) {
	h := min(a.view.rows(), a.view.H-1)
	rows = HomeRows(a.view.W, h, a.home.recent)
	return rows, max(0, (h-len(rows))/2)
}

func (a *app) drawHome(th Theme) {
	rows, top := a.homeRows()
	for i, row := range rows {
		x, y, w := (a.view.W-Width(row.Text))/2, top+i, Width(row.Text)
		if y >= min(a.view.rows(), a.view.H-1) {
			return
		}
		x = max(0, x)
		switch {
		case row.logo:
			for i, r := range []rune(row.Text) {
				a.scr.Put(x+i, y, string(r), th.Text.Foreground(logoColour(i, w)))
			}
		case row.Item < 0:
			a.put(x, y, row.Text, th.Gutter, a.view.W)
		default:
			style, key := th.Text, th.Text.Foreground(th.Prompt.GetForeground())
			if row.Item == a.home.picked {
				style, key = th.Selected, th.Selected.Bold(true)
			}
			a.put(x, y, row.Text, style, a.view.W)
			a.put(x+w-2, y, row.Text[len(row.Text)-2:], key, a.view.W)
		}
	}
}

// logoColour is the logo's own gradient, at column x of w.
func logoColour(x, w int) tcell.Color {
	from, to := [3]int{0x05, 0x6c, 0xd0}, [3]int{0x82, 0xaa, 0xff}
	var c [3]int32
	for i := range c {
		c[i] = int32(from[i] + (to[i]-from[i])*x/max(1, w-1))
	}
	return tcell.NewRGBColor(c[0], c[1], c[2])
}

// homeKey reports whether key was for the start screen. Shortcuts aren't.
func (a *app) homeKey(key string) bool {
	count := len(HomeItems)
	rows, _ := a.homeRows()
	for _, row := range rows { // the files count only if they fit
		count = max(count, row.Item+1)
	}
	switch key {
	case "up", "shift-tab":
		a.home.picked = (min(a.home.picked, count) + count - 1) % count
		return true
	case "down", "tab":
		a.home.picked = (a.home.picked + 1) % count
		return true
	case "enter":
		a.pick(min(a.home.picked, count-1))
		return true
	}
	for i := range count {
		if i < len(HomeItems) && key == HomeItems[i].Key || i >= len(HomeItems) && key == strconv.Itoa(i-len(HomeItems)+1) {
			a.pick(i)
			return true
		}
	}
	shortcut := strings.HasPrefix(key, "ctrl-") || strings.HasPrefix(key, "alt-") || len(key) > 1 && key[0] == 'f'
	return !shortcut
}

func (a *app) homeClick(y int) {
	rows, top := a.homeRows()
	if i := y - top; i >= 0 && i < len(rows) && rows[i].Item >= 0 {
		a.pick(rows[i].Item)
	}
}

func (a *app) pick(item int) {
	a.home.picked = item
	if item < len(HomeItems) {
		a.report(a.ed.Run(HomeItems[item].Command))
	} else {
		a.open(a.home.recent[item-len(HomeItems)])
	}
}

func (a *app) newFile() {
	if a.atHome() {
		a.home = home{}
		return
	}
	a.switchTo("", nil)
}

// askProject makes another folder the one that Nordo works in.
func (a *app) askProject() {
	a.ask("Project folder:", "", func(dir string) {
		if dir == "" {
			return
		}
		dir = config.Expand(dir, "")
		if info, err := os.Stat(dir); err != nil || !info.IsDir() {
			a.ed.Message = "not a folder: " + dir
			return
		}
		// The open file has to go first, as its path may be relative.
		a.switchTo("", func() {
			if err := os.Chdir(dir); err != nil {
				a.report(err)
				return
			}
			a.ed.Message = fmt.Sprintf("project %s", dir)
			if a.ed.OnOpen != nil {
				a.ed.OnOpen()
			}
			a.showHome()
		})
	})
}

func (a *app) openConfig() {
	path := config.DefaultPath()
	if err := config.Create(path); err != nil {
		a.report(err)
		return
	}
	a.switchTo(path, func() { a.ed.Message = "changes apply the next time Nordo starts" })
}
