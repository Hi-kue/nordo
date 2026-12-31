package config_test

import (
	"os"
	"path/filepath"
	"testing"

	. "github.com/Hi-kue/nordo/internal/config"
)

// themes makes a home folder with these files, by name, in its themes folder.
func themes(t *testing.T, files ...string) {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("USERPROFILE", os.Getenv("HOME")) // Windows
	eq(t, os.MkdirAll(ThemesDir(), 0o755), nil)
	for i := 0; i < len(files); i += 2 {
		eq(t, os.WriteFile(filepath.Join(ThemesDir(), files[i]), []byte(files[i+1]), 0o644), nil)
	}
}

func TestThemeFiles(t *testing.T) {
	themes(t, "sea.json", `{ "name": "Deep Sea", "appearance": "light", "colors": { "keywords": "#ff0000" } }`,
		"mine.lua", `-- my theme
		local red = "#ff0000"
		return { name = "My Own", appearance = "light", colors = { keywords = red } }`,
		"unnamed.lua", `return { appearance = "light", colors = { keywords = "#ff0000" } }`,
		"broken.json", "{", "notes.txt", "")
	for _, name := range []string{"deep sea", "My Own", "unnamed"} {
		ed := attach(t, files(t, `return { options = { theme = "`+name+`" } }`))
		eq(t, ed.Options.Theme, "light") // what it leaves out comes from here
		eq(t, ed.Options.ThemeColors["keywords"], 0xff0000)
	}
	found, broken := Themes()
	eq(t, len(found), 5)
	eq(t, len(broken), 1)
	eq(t, found[0].Name, "Dark")
	eq(t, found[2].Name, "Deep Sea")
	eq(t, found[3].Name, "My Own")
}

func TestThemesInOneFile(t *testing.T) {
	themes(t, "melange.lua", `
		local melange_light = { name = "Melange Light", appearance = "light", colors = { text = "#111111" } }
		local melange_dark = { name = "Melange Dark", colors = { text = "#eeeeee" } }
		return { melange_light, melange_dark }`,
		"part.lua", `return { { name = "Good" }, { name = "Bad", colors = { text = "red" } }, { appearance = "dark" } }`,
		"typo.lua", `return { missing, { name = "After" } }`)
	ed := attach(t, files(t, `return { options = { theme = "Melange Light" } }`))
	eq(t, ed.Options.Theme, "light")
	eq(t, ed.Options.ThemeColors["text"], 0x111111)
	ed = attach(t, files(t, `return { options = { theme = "melange dark" } }`))
	eq(t, ed.Options.Theme, "dark")
	eq(t, ed.Options.ThemeColors["text"], 0xeeeeee)

	names := ""
	found, broken := Themes()
	for _, th := range found {
		names += th.Name + ", "
	}
	eq(t, names, "Dark, Light, After, Good, Melange Dark, Melange Light, ")
	eq(t, len(broken), 3)
	contains(t, broken[0], "part.lua", "colors.text")
	contains(t, broken[1], "part.lua", "theme 3", "name")
	contains(t, broken[2], "typo.lua", "theme 1", "nil")
}

func TestBrokenThemeDoesNotHideOneThatWorks(t *testing.T) {
	themes(t, "ember.lua", `return { missing, { name = "Ember", colors = { text = "#ff0000" } } }`)
	ed := attach(t, files(t, `return { options = { theme = "Ember" } }`))
	eq(t, ed.Options.ThemeColors["text"], 0xff0000)
}

func TestThemeMistakes(t *testing.T) {
	themes(t, "broken.json", "{", "typo.json", `{ "color": {} }`,
		"red.json", `{ "name": "Red", "colors": { "text": "red" } }`,
		"code.lua", `return os.execute("true")`,
		"sky.lua", `return { colors = { sky = "#ffffff" } }`,
		"extra.lua", `return { color = {} }`,
		"look.lua", `return { appearance = "pink" }`)
	for name, want := range map[string][]string{
		"nope":   {"nope", "Dark", "broken.json"},
		"broken": {"broken.json"},
		"typo":   {"typo.json", "color"},
		"Red":    {"red.json", "colors.text"},
		"code":   {"code.lua"},
		"sky":    {"sky.lua", "sky"},
		"extra":  {"extra.lua", "color"},
		"look":   {"look.lua", "appearance"},
	} {
		_, err := Load(files(t, `return { options = { theme = "`+name+`" } }`))
		contains(t, err, want...)
	}
}

func TestBuiltInThemeDropsTheOneBefore(t *testing.T) {
	themes(t, "mine.lua", `return { colors = { text = "#ff0000" } }`)
	proj := files(t, `return { options = { theme = "dark" } }`)
	ed, err := inProject(t, `return { options = { project_config = true, theme = "mine" } }`, filepath.Join(filepath.Dir(proj), "a.go"))
	eq(t, err, nil)
	eq(t, len(ed.Options.ThemeColors), 0)
}

func TestSavingAThemeAppliesIt(t *testing.T) {
	themes(t, "mine.lua", `return { colors = { text = "#ff0000" } }`)
	eq(t, os.WriteFile(DefaultPath(), []byte(`return { options = { theme = "mine" } }`), 0o644), nil)
	ed := attach(t, DefaultPath())
	ReloadOnSave(ed, DefaultPath())
	eq(t, ed.OpenPath(filepath.Join(ThemesDir(), "mine.lua"), true), nil)
	saveOver(t, ed, `return { colors = { text = "#00ff00" } }`)
	eq(t, ed.Options.ThemeColors["text"], 0x00ff00)
	saveOver(t, ed, `return {`)
	contains(t, errString(ed.Message), "not applied", "mine.lua")
	eq(t, ed.Options.ThemeColors["text"], 0x00ff00)
}

func TestSetTheme(t *testing.T) {
	for src, want := range map[string]string{
		`{ log_keep = "1d", theme = 'dark', x = 1 }`:                    `{ log_keep = "1d", theme = "A \"b\"", x = 1 }`,
		"-- theme = \"x\"\n--[[ theme = \"y\"\n]] theme=\"dark\" -- hi": "-- theme = \"x\"\n--[[ theme = \"y\"\n]] theme=\"A \\\"b\\\"\" -- hi",
		"options = {\n\n  tabsize = 2,\n}":                              "options = {\n  theme = \"A \\\"b\\\"\",\n\n  tabsize = 2,\n}",
		"options = { tabsize = 2 }":                                     `options = { theme = "A \"b\"", tabsize = 2 }`,
		"options = {}":                                                  `options = {theme = "A \"b\"",}`,
		`say("theme = 'x'") my_theme = "z"`:                             "",
		`theme = "a" theme = "b"`:                                       "",
		`theme = pick()`:                                                "",
	} {
		got, ok := SetTheme(src, `A "b"`)
		if ok != (want != "") || ok && got != want {
			t.Errorf("%s\nbecame %v\n%s", src, ok, got)
		}
	}
}
