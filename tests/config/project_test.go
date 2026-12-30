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

// inProject opens file with a global config that has project configs on.
func inProject(t *testing.T, global, file string) (*editor.Editor, error) {
	t.Helper()
	path := files(t, global)
	cfg, warn := LoadOrDefault(path)
	if warn != nil {
		t.Fatal(warn)
	}
	buf, err := buffer.Open(file)
	if err != nil {
		t.Fatal(err)
	}
	ed := editor.New(buf)
	if err := cfg.Attach(ed); err != nil {
		t.Fatal(err)
	}
	return ed, FollowProjects(ed, path)
}

const projectsOn = `return {
	options = { project_config = true, tabsize = 2, highlight = { go = true } },
	keys = { ["ctrl-t"] = "save" },
	macros = { build = { "save" } },
}`

func TestProjectConfigWins(t *testing.T) {
	proj := filepath.Dir(files(t, `return { options = { tabsize = 8, highlight = { lua = true } }, keys = { ["ctrl-t"] = "undo" } }`, "deep/er/a.go", ""))
	other := t.TempDir()
	ed, err := inProject(t, projectsOn, filepath.Join(proj, "deep/er/a.go"))
	eq(t, err, nil)
	contains(t, errString(ed.Message), "using", proj)
	eq(t, ed.Options.TabSize, 8)
	eq(t, len(ed.Options.Highlight), 2) // the global languages stay
	b, _ := ed.Keys.Lookup("ctrl-t")
	eq(t, b.Command, "undo")

	eq(t, ed.OpenPath(filepath.Join(other, "b.go"), true), nil) // leaving the project
	eq(t, ed.Options.TabSize, 2)
	eq(t, len(ed.Options.Highlight), 1)
	b, _ = ed.Keys.Lookup("ctrl-t")
	eq(t, b.Command, "save")

	eq(t, ed.OpenPath(filepath.Join(proj, "c.go"), true), nil) // and coming back
	eq(t, ed.Options.TabSize, 8)
}

func TestToggledWrapSurvivesOpeningAFile(t *testing.T) {
	proj := filepath.Dir(files(t, `return { options = { softwrap = true } }`))
	other := t.TempDir()
	ed, err := inProject(t, projectsOn, filepath.Join(other, "a"))
	eq(t, err, nil)
	eq(t, ed.OpenPath(filepath.Join(proj, "b"), true), nil)
	eq(t, ed.Options.SoftWrap, true) // the project decides until the user does
	eq(t, ed.OpenPath(filepath.Join(other, "c"), true), nil)
	eq(t, ed.Options.SoftWrap, false)
	eq(t, ed.Run("toggle_wrap"), nil)
	for _, dir := range []string{other, proj, other} {
		eq(t, ed.OpenPath(filepath.Join(dir, "d"), true), nil)
		eq(t, ed.Options.SoftWrap, true)
	}
}

func TestFindProject(t *testing.T) {
	path := files(t, "return {}", "sub/x", "")
	t.Chdir(filepath.Dir(path))
	for _, file := range []string{"", "new.go", "sub/new.go"} {
		if got := FindProject(file, "none"); filepath.Base(got) != FileName || filepath.Base(filepath.Dir(got)) != filepath.Base(filepath.Dir(path)) {
			t.Errorf("%q: found %q", file, got)
		}
	}
}

func TestProjectConfigIsOffByDefault(t *testing.T) {
	proj := filepath.Dir(files(t, `return { options = { tabsize = 8 } }`))
	ed, err := inProject(t, `return { options = { tabsize = 2 } }`, filepath.Join(proj, "a.go"))
	eq(t, err, nil)
	eq(t, ed.Options.TabSize, 2)
}

// A project can come from anyone, so its config must not be able to run code
// or change more than how the editor looks and behaves.
func TestProjectConfigCannotRunAnything(t *testing.T) {
	made := filepath.Join(t.TempDir(), "made")
	for src, want := range map[string]string{
		`os.execute("touch ` + made + `") return {}`:                "'execute'",
		`io.open("` + made + `", "w") return {}`:                    "'open'",
		`dofile("x") return {}`:                                     "non-function",
		`require("os") return {}`:                                   "non-function",
		`nordo.run("save") return {}`:                               "'run'",
		`return { macros = { x = { "$touch ` + made + `" } } }`:     "macros",
		`return { plugins = { { dir = "x" } } }`:                    "plugins",
		`return { functions = { on = { save = function() end } } }`: "functions",
		`return { keys = { ["ctrl-s"] = function() end } }`:         "ctrl-s",
		`return { keys = { ["ctrl-s"] = "build" } }`:                "build",
		`return { keys = { ["ctrl-s"] = "nope" } }`:                 "nope",
		`return { options = { log_keep = "1h" } }`:                  "log_keep",
		`return { options = { project_config = false } }`:           "project_config",
		`return { options = { recovery = false } }`:                 "recovery",
		`return { options = { remember_place = false } }`:           "remember_place",
		`return { options = { tabsize = 99 } }`:                     "tabsize",
		`return {`:                                                  "nordo.cfg.lua",
	} {
		// Good settings next to a bad one aren't used either.
		src = strings.Replace(src, "return { keys", "return { options = { tabsize = 8 }, keys", 1)
		proj := filepath.Dir(files(t, src))
		ed, err := inProject(t, projectsOn, filepath.Join(proj, "a.go"))
		contains(t, err, want, "project")
		eq(t, ed.Options.TabSize, 2)
		b, _ := ed.Keys.Lookup("ctrl-s")
		eq(t, b.Command, "save")
	}
	if _, err := os.Stat(made); err == nil {
		t.Fatal("a project config made a file")
	}
}

func TestGlobalConfigIsNotAProject(t *testing.T) {
	path := files(t, projectsOn)
	cfg, _ := LoadOrDefault(path)
	buf, _ := buffer.Open(path) // editing the config itself
	ed := editor.New(buf)
	cfg.Attach(ed)
	eq(t, FollowProjects(ed, path), nil)
	eq(t, ed.Message, "")
}

type errString string

func (e errString) Error() string { return string(e) }
