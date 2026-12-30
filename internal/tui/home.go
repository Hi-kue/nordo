package tui

import (
	_ "embed"
	"fmt"
	"os"
	"path/filepath"
	"runtime/debug"
	"strconv"
	"strings"
	"time"

	"github.com/gdamore/tcell/v3"

	"github.com/Hi-kue/nordo/internal/buffer"
	"github.com/Hi-kue/nordo/internal/config"
	"github.com/Hi-kue/nordo/internal/state"
)

//go:embed logo/nordo-logo-large.txt
var largeLogo string

//go:embed logo/nordo-logo-small.txt
var smallLogo string

// home is the start screen, which shows until there is something to edit.
type home struct {
	buf    *buffer.Buffer // the empty text it is shown for, or nil
	rev    int
	picked int // an index into HomeItems, and then recent
	recent []string
	folder string           // with its git branch
	clock  <-chan time.Time // fires when the time shown may be old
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
	if dir, err := os.Getwd(); err == nil {
		a.home.folder = "Folder: " + shortPath(dir, 50)
		if branch := GitBranch(dir); branch != "" {
			a.home.folder += " | Branch: " + branch
		}
	}
	if ed.StateDir != "" && ed.Options.RememberPlace {
		a.home.recent = state.Recent(ed.StateDir, 5)
	}
}

func (a *app) atHome() bool {
	buf := a.ed.Buf
	return a.home.buf == buf && a.home.rev == buf.Rev() && buf.Path() == ""
}

// watchClock plans a redraw, so that the time stays right.
func (a *app) watchClock() {
	if a.home.clock == nil && a.atHome() {
		now := time.Now()
		// At most 10 seconds, as timers can stop while a laptop sleeps.
		a.home.clock = time.After(min(10*time.Second, now.Truncate(time.Minute).Add(time.Minute).Sub(now)))
	}
}

// homeInfo is what stands below the logo, the most useful line first.
func (a *app) homeInfo() []string {
	build, _ := debug.ReadBuildInfo()
	o := a.ed.Options
	languages := 0
	for _, groups := range o.Highlight {
		if len(groups) > 0 {
			languages++
		}
	}
	version, commit := BuildLabel(build)
	date := " | Date: " + time.Now().Format("2006-01-02 15:04")
	first := "Nordo: " + version + " | Build: " + commit + date
	if Width(first) > a.view.W-2 {
		first = "Nordo: " + version + date
	}
	return []string{first, a.home.folder}
}

// Version is what a build without a version tag calls itself.
const Version = "v1"

// BuildLabel returns the version of a build, and the commit it was made from.
func BuildLabel(b *debug.BuildInfo) (version, commit string) {
	version, commit = Version, "unknown"
	if b == nil {
		return version, commit
	}
	changes := ""
	for _, s := range b.Settings {
		switch {
		case s.Key == "vcs.revision":
			commit = s.Value[:min(7, len(s.Value))]
		case s.Key == "vcs.modified" && s.Value == "true":
			changes = " (changed)" // since that commit
		}
	}
	// Without a tag, Go makes up a version that ends in the commit.
	if tag, _, _ := strings.Cut(b.Main.Version, "+"); strings.HasPrefix(tag, "v") && !strings.Contains(tag, commit) {
		version = tag
	}
	return version, commit + changes
}

// GitBranch is the branch checked out in dir, or a short commit if there is
// none, or "" outside a repository.
func GitBranch(dir string) string {
	for {
		git := filepath.Join(dir, ".git")
		if info, err := os.Stat(git); err == nil {
			if !info.IsDir() { // a worktree or submodule: a file that says where it is
				link, _ := os.ReadFile(git)
				path, ok := strings.CutPrefix(strings.TrimSpace(string(link)), "gitdir: ")
				if !ok {
					return ""
				}
				git = config.Expand(path, dir)
			}
			data, _ := os.ReadFile(filepath.Join(git, "HEAD"))
			head := strings.TrimSpace(string(data))
			if branch, ok := strings.CutPrefix(head, "ref: refs/heads/"); ok {
				return branch
			}
			return head[:min(7, len(head))]
		}
		if dir == filepath.Dir(dir) {
			return ""
		}
		dir = filepath.Dir(dir)
	}
}

// HomeRow is a row of the start screen. Item is what it picks, or -1.
type HomeRow struct {
	Text string
	Item int
	logo bool
	info bool
}

// HomeRows lays out as much as fits in w by h. The menu comes first, then the
// logo, a line of info, the recent files, more info, and a larger logo.
func HomeRows(w, h int, info, recent []string) []HomeRow {
	inner := max(1, min(44, w-4))
	line := func(label, key string, item int) HomeRow {
		return HomeRow{Text: " " + fit(label, max(1, inner-4)) + " " + key + " ", Item: item}
	}
	blank := HomeRow{Item: -1}
	var menu, files, about []HomeRow
	for i, item := range HomeItems {
		menu = append(menu, line(item.Label, item.Key, i))
	}
	for i, path := range recent {
		files = append(files, line(shortPath(path, inner-4), strconv.Itoa(i+1), len(HomeItems)+i))
	}
	free := h - len(menu)
	take := func(rows int) bool {
		if rows > free {
			return false
		}
		free -= rows
		return true
	}
	art := logoRows(smallLogo, w)
	if len(art) > 0 && !take(len(art)+1) { // with the empty row below
		art = nil
	}
	tell := func(text string) {
		rows := 1
		if len(art)+len(about) == 0 {
			rows++ // the empty row below
		}
		if text != "" && take(rows) {
			about = append(about, HomeRow{Text: fit(text, min(Width(text), max(1, w-2))), Item: -1, info: true})
		}
	}
	if len(art) > 0 && len(info) > 0 {
		tell(info[0])
		info = info[1:]
	}
	switch heading := []HomeRow{blank, {Text: fit(" Recent files", inner), Item: -1}}; {
	case len(files) > 0 && take(len(files)+len(heading)):
		files = append(heading, files...)
	case !take(len(files)):
		files = nil
	}
	for _, text := range info {
		tell(text)
	}
	if large := logoRows(largeLogo, w); len(art) > 0 && len(large) > 0 && take(len(large)-len(art)) {
		art = large
	}
	top := append(art, about...)
	if len(top) > 0 {
		top = append(top, blank)
	}
	return append(append(top, menu...), files...)
}

// logoRows is a logo as rows, or nothing if it is wider than w.
func logoRows(logo string, w int) (rows []HomeRow) {
	lines := strings.Split(strings.TrimRight(logo, "\n"), "\n")
	wide := 0
	for _, l := range lines {
		wide = max(wide, Width(l))
	}
	if wide > w {
		return nil
	}
	for _, l := range lines {
		rows = append(rows, HomeRow{Text: fit(l, wide), Item: -1, logo: true})
	}
	return rows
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
	rows = HomeRows(a.view.W, h, a.homeInfo(), a.home.recent)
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
		case row.info:
			a.put(x, y, row.Text, th.Text.Foreground(th.Prompt.GetForeground()), a.view.W)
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
