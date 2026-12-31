package config_test

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/Hi-kue/nordo/defaults"
	"github.com/Hi-kue/nordo/internal/buffer"
	. "github.com/Hi-kue/nordo/internal/config"
	"github.com/Hi-kue/nordo/internal/editor"
	"github.com/Hi-kue/nordo/internal/syntax"
	"github.com/Hi-kue/nordo/internal/tui"
)

func eq[T comparable](t *testing.T, got, want T) {
	t.Helper()
	if got != want {
		t.Fatalf("got %#v, want %#v", got, want)
	}
}

func contains(t *testing.T, err error, want ...string) {
	t.Helper()
	if err == nil {
		t.Fatalf("no error, want one with %q", want)
	}
	for _, w := range want {
		if !strings.Contains(err.Error(), w) {
			t.Fatalf("error %q lacks %q", err, w)
		}
	}
}

// files writes files into a new folder and returns the path of the config.
func files(t *testing.T, cfg string, more ...string) string {
	t.Helper()
	dir := t.TempDir()
	more = append(more, "nordo.cfg.lua", cfg)
	for i := 0; i < len(more); i += 2 {
		p := filepath.Join(dir, more[i])
		os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, []byte(more[i+1]), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return filepath.Join(dir, "nordo.cfg.lua")
}

// attach loads a config that must be fine and applies it to a new editor.
func attach(t *testing.T, path string) *editor.Editor {
	t.Helper()
	cfg, warn := LoadOrDefault(path)
	if warn != nil {
		t.Fatal(warn)
	}
	p := filepath.Join(t.TempDir(), "f.txt")
	buf, _ := buffer.Open(p)
	ed := editor.New(buf)
	if err := cfg.Attach(ed); err != nil {
		t.Fatal(err)
	}
	return ed
}

func press(t *testing.T, ed *editor.Editor, key string) error {
	t.Helper()
	ok, err := ed.Press(key)
	if !ok {
		t.Fatalf("%s is not bound", key)
	}
	return err
}

func TestLoadFullConfig(t *testing.T) {
	ed := attach(t, files(t, `return {
		options = { tabsize = 2, theme = "light", line_numbers = false, log_keep = "7d", autoindent = false, tabstospaces = true, key_viewer = false,
			softwrap = true, recovery = false, dashboard = false, remember_place = false, colors = { background = "#0A0b0c", strings = "#ffffff" },
			highlight = { go = true, bash = { "comments", "strings" }, lua = false } },
		keys = {
			["Ctrl-D"] = function() nordo.insert("from lua") end,
			["alt-m"] = "twice",
		},
		functions = { on = { save = function(buf) end } },
		macros = { twice = { trace = "status", "duplicate_line", function() nordo.message("ok") end, "duplicate_line" } },
		plugins = {},
	}`))
	want := editor.Options{TabSize: 2, Theme: "light", LogKeep: "7d", TabsToSpaces: true, SoftWrap: true,
		Colors: map[string]int32{"background": 0x0a0b0c, "strings": 0xffffff}, Highlight: map[string][]string{
			"Go": syntax.Groups, "Shell": {"comments", "strings"}, "Lua": nil,
		}}
	if !reflect.DeepEqual(ed.Options, want) {
		t.Fatalf("got %#v, want %#v", ed.Options, want)
	}
	eq(t, press(t, ed, "ctrl-d"), nil)
	eq(t, ed.Buf.String(), "from lua")
	eq(t, press(t, ed, "alt-m"), nil)
	eq(t, ed.Buf.LineCount(), 3)
	eq(t, ed.Message, "ok")
	eq(t, press(t, ed, "ctrl-z"), nil) // default keys stay
}

func TestBadConfigs(t *testing.T) {
	for src, want := range map[string]string{
		`return { colours = {} }`: "colours",
		`return { [1] = "x" }`:    "1",
		`return 5`:                "table",
		``:                        "table",
		`return { options = 5 }`:  "options",
		`return { options = { tabsize = "four" } }`:                  "tabsize",
		`return { options = { tabsize = 0 } }`:                       "tabsize",
		`return { options = { tabsize = 2.5 } }`:                     "tabsize",
		`return { options = { theme = "pink" } }`:                    "theme",
		`return { options = { line_numbers = 1 } }`:                  "line_numbers",
		`return { options = { softwrap = 1 } }`:                      "softwrap",
		`return { options = { colors = "red" } }`:                    "colors",
		`return { options = { colors = { sky = "#ffffff" } } }`:      "sky",
		`return { options = { colors = { text = "red" } } }`:         "colors.text",
		`return { options = { colors = { text = "#fffffff" } } }`:    "colors.text",
		`return { options = { project_config = 1 } }`:                "project_config",
		`return { options = { key_viewer = 1 } }`:                    "key_viewer",
		`return { options = { highlight = true } }`:                  "highlight",
		`return { options = { highlight = { "go" } } }`:              "name",
		`return { options = { highlight = { klingon = true } } }`:    "klingon",
		`return { options = { highlight = { go = "yes" } } }`:        "highlight.go",
		`return { options = { highlight = { go = { "vowels" } } } }`: "vowels",
		`return { options = { highlight = { go = { x = true } } } }`: "highlight.go",
		`return { options = { autoindent = "yes" } }`:                "autoindent",
		`return { options = { log_keep = "bogus" } }`:                "log_keep",
		`return { options = { tabsiz = 4 } }`:                        "tabsiz",
		`return { keys = { ["ctrl-d"] = 5 } }`:                       "ctrl-d",
		`return { keys = { ["banana-d"] = "save" } }`:                "banana-d",
		`return { keys = { ["ctrl-d"]="save", ["Ctrl-D"]="cut" }}`:   "twice",
		`return { functions = { save = function() end } }`:           "save",
		`return { functions = { on = { sav = function() end } } }`:   "sav",
		`return { functions = { on = { save = "x" } } }`:             "save",
		`return { macros = { a = { 5 } } }`:                          "step 1",
		`return { macros = { a = { "" } } }`:                         "step 1",
		`return { macros = { a = { "$ " } } }`:                       "step 1",
		`return { macros = { a = {} } }`:                             "no steps",
		`return { macros = { a = "save" } }`:                         "a",
		`return { macros = { a = { trace = "banana", "save" } } }`:   "banana",
		`return { macros = { a = { tracee = "logs", "save" } } }`:    "tracee",
		`return { plugins = { "x" } }`:                               "plugins",
		`return { plugins = { { enabled = true } } }`:                "dir",
		`return { plugins = { { dir = "x", enable = true } } }`:      "enable",
		"return {\n\n":           "nordo.cfg.lua",
		"local x = nil\nx.y = 1": "nordo.cfg.lua:2",
	} {
		_, err := Load(files(t, src))
		contains(t, err, want)
	}
}

func TestBrokenConfigFallsBackToDefaults(t *testing.T) {
	path := files(t, "return {")
	cfg, warn := LoadOrDefault(path)
	contains(t, warn, "nordo.cfg.lua", "defaults")
	ed := editor.New(buffer.New(""))
	cfg.Attach(ed)
	b, _ := ed.Keys.Lookup("ctrl-s")
	eq(t, b.Command, "save")
	eq(t, ed.Options.TabSize, 4)
}

func TestMissingFileUsesDefaultsSilently(t *testing.T) {
	attach(t, filepath.Join(t.TempDir(), "none.lua"))
}

// The file that ships must show every option, at the value it has anyway.
func TestDefaultConfigShowsEveryOption(t *testing.T) {
	ed := editor.New(buffer.New(""))
	want := ed.Options
	if err := Default().Attach(ed); err != nil {
		t.Fatal(err)
	}
	for lang, groups := range ed.Options.Highlight {
		eq(t, len(groups), 0) // off until asked for
		eq(t, lang != "", true)
	}
	eq(t, len(ed.Options.Highlight), 6)
	eq(t, len(ed.Options.Colors), 0)
	ed.Options.Highlight, ed.Options.Colors = nil, nil
	if !reflect.DeepEqual(ed.Options, want) {
		t.Fatalf("got %#v, want %#v", ed.Options, want)
	}
	for _, name := range append(slices.Clone(OptionNames), "keys", "functions", "macros", "plugins") {
		if !strings.Contains(defaults.Config, "\t"+name+" = ") {
			t.Errorf("%s is missing", name)
		}
	}
	for _, name := range editor.ColorNames {
		value, _, _ := strings.Cut(defaults.Config[strings.Index(defaults.Config, "-- "+name+" = ")+1:], ",")
		if want := fmt.Sprintf(`"#%06x"`, tui.Palettes["dark"][name]); !strings.HasSuffix(value, want) {
			t.Errorf("%s should be %s", name, want)
		}
	}
}

func TestEveryExampleInTheDefaultConfigWorks(t *testing.T) {
	src := regexp.MustCompile(`(?m)^(\t+)-- (\t*(\w+ = "#|\["|save = |"|trace = |\}|\{ dir))`).ReplaceAllString(defaults.Config, "$1$2")
	path := files(t, strings.Replace(src, "~/nordo/plugins/example", "example", 1), "example/init.lua", "return {}")
	ed := attach(t, path)
	eq(t, ed.IsMacro("clean-up"), true)
	eq(t, len(ed.Options.Colors), len(editor.ColorNames))
	eq(t, press(t, ed, "ctrl-p"), nil)
	eq(t, ed.Message, "hello")
}

func TestCreateConfig(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a", "b", "nordo.cfg.lua")
	eq(t, Create(path), nil)
	attach(t, path)
	os.WriteFile(path, []byte("mine"), 0o644)
	eq(t, Create(path), nil) // never over the user's own
	b, _ := os.ReadFile(path)
	eq(t, string(b), "mine")
}

func TestPluginMerge(t *testing.T) {
	ed := attach(t, files(t, `return {
		options = { tabsize = 2, highlight = { go = true } },
		keys = { ["ctrl-t"] = function() nordo.message("main") end },
		macros = { m = { "save" } },
		plugins = { { dir = "plug" }, { dir = "off", enabled = false } },
	}`, "plug/init.lua", `return {
		options = { tabsize = 8, theme = "light", highlight = { go = false, zig = true } },
		keys = {
			["Ctrl-T"] = function() nordo.message("plugin") end,
			["ctrl-u"] = function() nordo.message("plugin") end,
			["alt-m"] = "m",
		},
	}`, "off/init.lua", `error("must not run")`))
	eq(t, ed.Options.TabSize, 2)
	eq(t, ed.Options.Theme, "light")
	eq(t, len(ed.Options.Highlight["Go"]), len(syntax.Groups))
	eq(t, len(ed.Options.Highlight["Zig"]), len(syntax.Groups))
	press(t, ed, "ctrl-t")
	eq(t, ed.Message, "main")
	press(t, ed, "ctrl-u")
	eq(t, ed.Message, "plugin")
}

func TestBadPluginIsAWarningNotFatal(t *testing.T) {
	for init, want := range map[string]string{
		`return { macros = { x = { "save" } } }`:                "macros",
		`return { keys = { ["ctrl-t"] = "save", ["x-y"] = 1 }}`: "x-y",
		`error("boom")`: "boom",
		"":              "table",
	} {
		cfg, warn := LoadOrDefault(files(t, `return { options = { tabsize = 3 }, plugins = { { dir = "p" } } }`, "p/init.lua", init))
		contains(t, warn, want, "p")
		ed := editor.New(buffer.New(""))
		cfg.Attach(ed)
		eq(t, ed.Options.TabSize, 3)
		b, _ := ed.Keys.Lookup("ctrl-t") // nothing from a broken plugin is used
		eq(t, b.Command, "pick_theme")
	}
	_, warn := LoadOrDefault(files(t, `return { plugins = { { dir = "gone" } } }`))
	contains(t, warn, "gone")
}

func TestAttachReportsUnknownCommands(t *testing.T) {
	cfg, warn := LoadOrDefault(files(t, `return { keys = { ["ctrl-t"] = "nope", ["ctrl-u"] = "save" }, macros = { save = { "undo" } } }`))
	eq(t, warn, nil)
	ed := editor.New(buffer.New(""))
	err := cfg.Attach(ed)
	contains(t, err, "ctrl-t", "nope", `"save"`)
	b, _ := ed.Keys.Lookup("ctrl-u")
	eq(t, b.Command, "save")
}

func TestLuaErrorInKeyIsReturned(t *testing.T) {
	ed := attach(t, files(t, `return { keys = { ["ctrl-t"] = function() local x = nil; x.y = 1 end } }`))
	contains(t, press(t, ed, "ctrl-t"), "nordo.cfg.lua:1")
	ed.TypeText("fine")
	eq(t, ed.Buf.String(), "fine")
}

func TestHooksFire(t *testing.T) {
	ed := attach(t, files(t, `
		local log = ""
		return {
			functions = { on = {
				save = function(buf) log = log .. "s" .. tostring(buf.modified); nordo.message(buf.path) end,
				change = function(buf) log = log .. "c" .. tostring(buf.modified) end,
				quit = function() nordo.message(log) end,
			} },
		}`))
	ed.TypeText("a")
	if err := ed.Run("save"); err != nil {
		t.Fatal(err)
	}
	eq(t, ed.Message, ed.Buf.Path())
	ed.Run("quit")
	eq(t, ed.Message, "ctruesfalse")
}

func TestHookErrorShowsMessage(t *testing.T) {
	ed := attach(t, files(t, `return { functions = { on = { change = function() error("boom") end } } }`))
	ed.TypeText("a")
	if !strings.Contains(ed.Message, "boom") {
		t.Fatal(ed.Message)
	}
	eq(t, ed.Buf.String(), "a")
}

func TestHookInsideLuaCall(t *testing.T) {
	ed := attach(t, files(t, `return {
		keys = { ["ctrl-t"] = function() nordo.insert("a"); nordo.run("save"); nordo.insert("b") end },
		functions = { on = { save = function() nordo.message("hook") end } },
	}`))
	eq(t, press(t, ed, "ctrl-t"), nil)
	eq(t, ed.Message, "hook")
	eq(t, ed.Buf.String(), "ab")
}
