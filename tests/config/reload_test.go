package config_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Hi-kue/nordo/internal/buffer"
	. "github.com/Hi-kue/nordo/internal/config"
	"github.com/Hi-kue/nordo/internal/editor"
)

// saveOver replaces the open file's text and saves it with Ctrl-S.
func saveOver(t *testing.T, ed *editor.Editor, text string) {
	t.Helper()
	ed.SelectRange(buffer.Pos{}, ed.Buf.End())
	ed.TypeText(text)
	eq(t, press(t, ed, "ctrl-s"), nil)
}

func TestSavingTheConfigAppliesIt(t *testing.T) {
	path := files(t, `return {
		options = { tabsize = 4, theme = "light" },
		keys = { ["ctrl-t"] = "undo" },
		macros = { old = { "save" } },
		functions = { on = { save = function() nordo.insert("old hook") end } },
	}`)
	ed := attach(t, path)
	ReloadOnSave(ed, path)
	eq(t, ed.OpenPath(path, true), nil)
	saveOver(t, ed, "-- a comment\nreturn {\n  options = { tabsize = 2 },\n  macros = { new = { \"save\" } },\n}\n")
	eq(t, ed.Options.TabSize, 2)
	eq(t, ed.Options.Theme, "dark") // what was taken out goes back to its default
	eq(t, ed.IsMacro("old"), false)
	eq(t, ed.IsMacro("new"), true)
	b, _ := ed.Keys.Lookup("ctrl-t")
	eq(t, b.Command, "pick_theme")
	contains(t, errString(ed.Message), "saved", "applied")

	ed.MoveTo(buffer.Pos{}, false)
	eq(t, press(t, ed, "tab"), nil)
	eq(t, ed.Buf.Line(0), "  -- a comment")
	eq(t, press(t, ed, "ctrl-s"), nil)
	eq(t, strings.Count(ed.Buf.String(), "old hook"), 1) // only from the save that replaced it
}

func TestSavingABrokenConfigKeepsTheOldSettings(t *testing.T) {
	path := files(t, `return { options = { tabsize = 3 }, keys = { ["ctrl-t"] = "undo" } }`)
	ed := attach(t, path)
	ReloadOnSave(ed, path)
	eq(t, ed.OpenPath(path, true), nil)
	saveOver(t, ed, `return { options = { tabsize = 99 } }`)
	contains(t, errString(ed.Message), "saved", "tabsize")
	eq(t, ed.Options.TabSize, 3)
	b, _ := ed.Keys.Lookup("ctrl-t")
	eq(t, b.Command, "undo")
}

func TestSavingAnotherFileDoesNotReload(t *testing.T) {
	path := files(t, `return { options = { tabsize = 3 } }`)
	ed := attach(t, path)
	ReloadOnSave(ed, path)
	eq(t, os.WriteFile(path, []byte(`return { options = { tabsize = 5 } }`), 0o644), nil)
	saveOver(t, ed, "text")
	eq(t, ed.Options.TabSize, 3)
}

func TestSavingAProjectConfigAppliesIt(t *testing.T) {
	proj := files(t, `return { options = { tabsize = 8 } }`)
	global := files(t, projectsOn)
	ed := attach(t, global)
	eq(t, FollowProjects(ed, global), nil)
	ReloadOnSave(ed, global)
	eq(t, ed.OpenPath(proj, true), nil)
	eq(t, ed.Options.TabSize, 8)
	saveOver(t, ed, `return { options = { tabsize = 6 } }`)
	eq(t, ed.Options.TabSize, 6)

	// Turning project configs off stops them from being used.
	eq(t, ed.OpenPath(global, true), nil)
	saveOver(t, ed, `return { options = { tabsize = 2 } }`)
	eq(t, ed.OpenPath(filepath.Join(filepath.Dir(proj), "a.go"), true), nil)
	eq(t, ed.Options.TabSize, 2)
}
