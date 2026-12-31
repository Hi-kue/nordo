package config

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	lua "github.com/yuin/gopher-lua"

	"github.com/Hi-kue/nordo/internal/editor"
	"github.com/Hi-kue/nordo/internal/luaapi"
)

// Theme is a built-in theme, or one from a file in ThemesDir.
type Theme struct {
	Name   string
	base   string // the built-in one that fills in the colours it leaves out
	colors map[string]int32
	err    error // why it can't be used
}

// themeFile is a theme as it is written, in Lua or in JSON.
type themeFile struct {
	Name       string            `json:"name"`
	Appearance string            `json:"appearance"`
	Colors     map[string]string `json:"colors"`
}

// ThemesDir is ~/.config/nordo/themes.
func ThemesDir() string { return filepath.Join(filepath.Dir(DefaultPath()), "themes") }

// Apply makes an editor use the theme.
func (th Theme) Apply(o *editor.Options) { o.Theme, o.ThemeColors = th.base, th.colors }

// Used reports whether the options hold this theme.
func (th Theme) Used(o editor.Options) bool {
	return o.Theme == th.base && maps.Equal(o.ThemeColors, th.colors)
}

// Themes returns the themes that work, the built-in ones first and the rest by
// name, and says what is wrong with the others.
func Themes() (themes []Theme, broken []error) {
	for _, th := range allThemes() {
		if th.err != nil {
			broken = append(broken, th.err)
		} else {
			themes = append(themes, th)
		}
	}
	slices.SortFunc(themes[2:], func(a, b Theme) int { return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)) })
	return themes, broken
}

// allThemes leaves out themes that have the name of a working one before them.
func allThemes() []Theme {
	themes := []Theme{{Name: "Dark", base: "dark"}, {Name: "Light", base: "light"}}
	entries, err := os.ReadDir(ThemesDir())
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		themes = append(themes, Theme{err: err})
	}
	for _, e := range entries {
		if ext := filepath.Ext(e.Name()); ext != ".json" && ext != ".lua" {
			continue
		}
		for _, th := range readThemes(filepath.Join(ThemesDir(), e.Name())) {
			if !slices.ContainsFunc(themes, func(o Theme) bool { return o.err == nil && strings.EqualFold(o.Name, th.Name) }) {
				themes = append(themes, th)
			}
		}
	}
	return themes
}

// findTheme looks for a theme by name, in any case.
func findTheme(name string) (Theme, error) {
	var names []string
	var broken error // the one called name
	for _, th := range allThemes() {
		same := strings.EqualFold(th.Name, name)
		switch {
		case same && th.err == nil:
			return th, nil
		case same && broken == nil:
			broken = th.err
		case th.err != nil:
			names = append(names, fmt.Sprintf("a broken one (%v)", th.err))
		default:
			names = append(names, th.Name)
		}
	}
	if broken != nil {
		return Theme{}, broken
	}
	return Theme{}, fmt.Errorf("options.theme: no theme is called %q; there are %s", name, strings.Join(names, ", "))
}

// readThemes reads one file. A Lua file can hold a list of themes, such as the
// dark and light versions of one. A mistake in one doesn't stop the others.
func readThemes(path string) []Theme {
	base := filepath.Base(path)
	fallback := strings.TrimSuffix(base, filepath.Ext(base))
	check := func(file themeFile, err error) Theme {
		th, err := file.theme(fallback, err)
		if err != nil {
			th.err = fmt.Errorf("theme %s: %w", base, err)
		}
		return th
	}
	if filepath.Ext(path) == ".json" {
		var file themeFile
		data, err := os.ReadFile(path)
		if err == nil {
			d := json.NewDecoder(bytes.NewReader(data))
			d.DisallowUnknownFields() // most likely a typo
			err = d.Decode(&file)
		}
		return []Theme{check(file, err)}
	}

	// The file may have been downloaded, so it gets none of Lua's libraries.
	cfg := &Config{L: lua.NewState(lua.Options{SkipOpenLibs: true})}
	defer cfg.L.Close()
	fn, err := cfg.L.LoadFile(path)
	if err != nil {
		return []Theme{check(themeFile{}, luaapi.OneLine(err))}
	}
	table, err := cfg.eval(fn)
	if err != nil {
		return []Theme{check(themeFile{}, err)}
	}
	if table.Len() == 0 {
		return []Theme{check(luaTheme(table))}
	}
	var themes []Theme
	for i := 1; i <= table.Len(); i++ {
		var file themeFile
		where := fmt.Sprintf("theme %d in the list", i)
		t, err := asTable(where, table.RawGetInt(i)) // nil if a variable's name has a typo
		if err == nil {
			file, err = luaTheme(t)
		}
		if err == nil && file.Name == "" {
			err = fmt.Errorf("%s needs a name", where)
		}
		themes = append(themes, check(file, err))
	}
	return themes
}

// theme checks what a file holds, unless reading it already went wrong.
// Without a name of its own, the theme gets fallback.
func (file themeFile) theme(fallback string, err error) (Theme, error) {
	th := Theme{Name: cmp.Or(file.Name, fallback), base: cmp.Or(file.Appearance, "dark")}
	if err == nil && th.base != "dark" && th.base != "light" {
		err = errors.New(`appearance must be "dark" or "light"`)
	}
	if err == nil {
		th.colors, err = readColors("colors", file.Colors)
	}
	return th, err
}

func luaTheme(t *lua.LTable) (file themeFile, err error) {
	err = each(t, func(name string, v lua.LValue) (err error) {
		switch name {
		case "name":
			file.Name = v.String()
		case "appearance":
			file.Appearance = v.String()
		case "colors", "colours":
			file.Colors, err = colorTable("colors", v)
		default:
			return fmt.Errorf("unknown setting %q; use name, appearance and colors", name)
		}
		return err
	})
	return file, err
}

// themeSetting finds a theme set in a config. The first parts skip comments
// and text, where the word can also be.
var themeSetting = regexp.MustCompile(`(?s)--\[\[.*?\]\]|--[^\n]*|\[\[.*?\]\]|\btheme\s*=\s*("[^"\n]*"|'[^'\n]*')|\boptions\s*=\s*\{(\s*)|"(?:\\.|[^"\\\n])*"|'(?:\\.|[^'\\\n])*'`)

// SetTheme returns a config's text with another theme in it, and leaves the
// rest alone. It returns false if it can't tell where the theme belongs.
func SetTheme(src, name string) (string, bool) {
	quoted := `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", `\n`).Replace(name) + `"`
	var set, options [][]int
	for _, m := range themeSetting.FindAllStringSubmatchIndex(src, -1) {
		if m[2] >= 0 {
			set = append(set, m[2:4])
		} else if m[4] >= 0 {
			options = append(options, m[4:6])
		}
	}
	switch {
	case len(set) == 1:
		return src[:set[0][0]] + quoted + src[set[0][1]:], true
	case len(set) == 0 && len(options) == 1:
		at, space := options[0][0], src[options[0][0]:options[0][1]]
		if i := strings.LastIndexByte(space, '\n'); i >= 0 {
			space = space[i:]
		}
		return src[:at] + space + "theme = " + quoted + "," + src[at:], true
	}
	return src, false
}
