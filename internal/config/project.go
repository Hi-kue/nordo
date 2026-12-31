package config

import (
	"cmp"
	"fmt"
	"os"
	"path/filepath"

	lua "github.com/yuin/gopher-lua"

	"github.com/Hi-kue/nordo/internal/editor"
	"github.com/Hi-kue/nordo/internal/luaapi"
)

const FileName = "nordo.cfg.lua"

// FollowProjects makes the nearest nordo.cfg.lua above the open file win over
// the global one, if the global one asks for that. Call it after Attach.
func FollowProjects(ed *editor.Editor, global string) error {
	if !ed.Options.ProjectConfig {
		return nil
	}
	options, keys := ed.Options, ed.Keys
	wrap, toggled := options.SoftWrap, false
	apply := func() error {
		// Once the user has switched wrapping by hand, that wins.
		now := ed.Options.SoftWrap
		toggled = toggled || now != wrap
		defer func() {
			if wrap = ed.Options.SoftWrap; toggled {
				ed.Options.SoftWrap = now
			}
		}()
		ed.Options, ed.Keys = options, keys
		path := FindProject(ed.Buf.Path(), global)
		if path == "" {
			return nil
		}
		s, err := loadProject(path, ed)
		if err != nil {
			return fmt.Errorf("project config ignored: %w", err)
		}
		for _, set := range s.options {
			set(&ed.Options)
		}
		ed.Keys = keys.Clone()
		for key, b := range s.keys {
			ed.Keys.Bind(key, b) // parse has checked the name
		}
		ed.Message = "using " + path
		return nil
	}
	ed.OnOpen = func() {
		if err := apply(); err != nil {
			ed.Message = err.Error()
		}
	}
	return apply()
}

// FindProject looks in the folder of the open file, or the working folder if
// there is none, and then in those above it.
func FindProject(file, global string) string {
	file, err := filepath.Abs(cmp.Or(file, "untitled"))
	if err != nil {
		return ""
	}
	skip, _ := os.Stat(global)
	for dir := filepath.Dir(file); ; dir = filepath.Dir(dir) {
		path := filepath.Join(dir, FileName)
		if info, err := os.Stat(path); err == nil && info.Mode().IsRegular() && !os.SameFile(info, skip) {
			return path
		}
		if dir == filepath.Dir(dir) {
			return ""
		}
	}
}

// loadProject reads a config that may have come with a cloned repository, so
// it can only change settings and move Nordo's own commands to other keys.
// It gets none of Lua's libraries, and none of Nordo's API.
func loadProject(path string, ed *editor.Editor) (*section, error) {
	cfg := &Config{L: lua.NewState(lua.Options{SkipOpenLibs: true})}
	defer cfg.L.Close()
	fn, err := cfg.L.LoadFile(path)
	if err != nil {
		return nil, luaapi.OneLine(err)
	}
	table, err := cfg.eval(fn)
	if err != nil {
		return nil, err
	}
	for _, name := range []string{"functions", "macros", "plugins"} {
		if table.RawGetString(name) != lua.LNil {
			return nil, fmt.Errorf("%s only work in your global config", name)
		}
	}
	if options, ok := table.RawGetString("options").(*lua.LTable); ok {
		for _, name := range []string{"project_config", "log_keep", "recovery", "remember_place"} {
			if options.RawGetString(name) != lua.LNil {
				return nil, fmt.Errorf("%s only works in your global config", name)
			}
		}
	}
	s, err := parse(cfg.L, table, false)
	if err != nil {
		return nil, err
	}
	for key, b := range s.keys {
		if b.Fn != nil || ed.IsMacro(b.Command) || !ed.Known(b.Command) {
			return nil, fmt.Errorf("%s can't run %q, only Nordo's own commands", key, b.Command)
		}
	}
	return s, nil
}
