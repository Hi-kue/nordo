// Package config finds, runs and checks nordo.cfg.lua, and applies it to an
// editor.
package config

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	lua "github.com/yuin/gopher-lua"

	"github.com/Hi-kue/nordo/defaults"
	"github.com/Hi-kue/nordo/internal/editor"
	"github.com/Hi-kue/nordo/internal/luaapi"
)

// Config is a checked config, with its plugins, ready to attach.
type Config struct {
	L        *lua.LState
	sections []*section // plugins in order, then the main config, which wins
	warnings []error
}

// DefaultPath is ~/.config/nordo/nordo.cfg.lua.
func DefaultPath() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return FileName
	}
	return filepath.Join(home, ".config", "nordo", FileName)
}

// ThemesDir is ~/.config/nordo/themes.
func ThemesDir() string {
	return filepath.Join(filepath.Dir(DefaultPath()), "themes")
}

// Create writes the default config to path, unless there is a file already.
func Create(path string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if errors.Is(err, fs.ErrExist) {
		return nil
	}
	if err != nil {
		return err
	}
	_, err = f.WriteString(defaults.Config)
	return errors.Join(err, f.Close())
}

// Default returns the config that ships with Nordo.
func Default() *Config {
	cfg := &Config{L: lua.NewState()}
	fn, err := cfg.L.Load(strings.NewReader(defaults.Config), "default config")
	if err == nil {
		err = cfg.load(fn, filepath.Dir(DefaultPath()))
	}
	if err != nil {
		// Tests load this file, so a release can't get here.
		panic("nordo: the built-in config is broken: " + err.Error())
	}
	return cfg
}

// Load reads a config file. A mistake in the file is an error, but a plugin
// that doesn't load is only a warning.
func Load(path string) (*Config, error) {
	cfg := &Config{L: lua.NewState()}
	fn, err := cfg.L.LoadFile(path)
	if err == nil {
		err = cfg.load(fn, filepath.Dir(path))
	}
	if err != nil {
		cfg.L.Close()
		return nil, luaapi.OneLine(err)
	}
	return cfg, nil
}

// LoadOrDefault always returns a config that works. warn says what was wrong
// with the user's own, if anything; a missing file is fine.
func LoadOrDefault(path string) (cfg *Config, warn error) {
	if _, err := os.Stat(path); errors.Is(err, fs.ErrNotExist) {
		return Default(), nil
	}
	cfg, err := Load(path)
	if err != nil {
		return Default(), fmt.Errorf("using the defaults, because the config has a mistake: %w", err)
	}
	return cfg, oneLine(cfg.warnings)
}

func (cfg *Config) load(fn *lua.LFunction, dir string) error {
	table, err := cfg.eval(fn)
	if err != nil {
		return err
	}
	main, err := parse(cfg.L, table, true)
	if err != nil {
		return err
	}
	for _, p := range main.plugins {
		if !p.enabled {
			continue
		}
		s, err := cfg.loadPlugin(Expand(p.dir, dir))
		if err != nil {
			cfg.warnings = append(cfg.warnings, fmt.Errorf("plugin %s: %w", p.dir, err))
			continue
		}
		cfg.sections = append(cfg.sections, s)
	}
	cfg.sections = append(cfg.sections, main)
	return nil
}

func (cfg *Config) loadPlugin(dir string) (*section, error) {
	fn, err := cfg.L.LoadFile(filepath.Join(dir, "init.lua"))
	if err != nil {
		return nil, luaapi.OneLine(err)
	}
	table, err := cfg.eval(fn)
	if err != nil {
		return nil, err
	}
	return parse(cfg.L, table, false)
}

// eval runs a config file and returns the table it returns.
func (cfg *Config) eval(fn *lua.LFunction) (*lua.LTable, error) {
	ctx, cancel := context.WithTimeout(context.Background(), luaapi.Timeout)
	defer cancel()
	cfg.L.SetContext(ctx)
	defer cfg.L.RemoveContext()
	if err := cfg.L.CallByParam(lua.P{Fn: fn, NRet: 1, Protect: true}); err != nil {
		return nil, luaapi.OneLine(err)
	}
	v := cfg.L.Get(-1)
	cfg.L.Pop(1)
	table, ok := v.(*lua.LTable)
	if !ok {
		return nil, fmt.Errorf("the config must return a table, not %s", v.Type())
	}
	return table, nil
}

// Attach applies the config to an editor. Everything that can be applied is;
// the error says what couldn't.
func (cfg *Config) Attach(ed *editor.Editor) error {
	luaapi.Install(cfg.L, ed)
	var errs []error
	for _, s := range cfg.sections {
		for _, set := range s.options {
			set(&ed.Options)
		}
		for event, fn := range s.hooks {
			ed.On(event, func() {
				buf := cfg.L.NewTable()
				buf.RawSetString("path", lua.LString(ed.Buf.Path()))
				buf.RawSetString("modified", lua.LBool(ed.Buf.Modified()))
				if err := luaapi.Call(cfg.L, fn, buf); err != nil {
					ed.Message = fmt.Sprintf("%s hook: %v", event, err)
				}
			})
		}
		for _, m := range s.macros {
			if err := ed.AddMacro(m); err != nil {
				errs = append(errs, err)
			}
		}
	}
	// Keys come last because they can name macros.
	for _, s := range cfg.sections {
		for key, b := range s.keys {
			if b.Fn == nil && !ed.Known(b.Command) {
				errs = append(errs, fmt.Errorf("key %s runs an unknown command, %q", key, b.Command))
				continue
			}
			if err := ed.Keys.Bind(key, b); err != nil {
				errs = append(errs, err)
			}
		}
	}
	return oneLine(errs)
}

// ReloadOnSave applies the global config again whenever it is saved in ed, or a
// theme is, and a project's config too if those are on. A config with a mistake changes
// nothing.
func ReloadOnSave(ed *editor.Editor, global string) {
	ed.OnSave = func() {
		same := func(a, b string) bool {
			x, errX := os.Stat(a)
			y, errY := os.Stat(b)
			return errX == nil && errY == nil && os.SameFile(x, y)
		}
		if _, err := os.Stat(global); err != nil {
			return
		}
		if !same(ed.Buf.Path(), global) && !same(filepath.Dir(ed.Buf.Path()), ThemesDir()) {
			if filepath.Base(ed.Buf.Path()) == FileName && ed.OnOpen != nil {
				ed.OnOpen()
			}
			return
		}
		Reload(ed, global, "saved and applied "+ed.Buf.Path())
	}
}

// Reload applies the global config again. done is the message if all is well.
func Reload(ed *editor.Editor, global, done string) {
	cfg, err := Load(global)
	if err != nil {
		ed.Message = fmt.Sprintf("saved, but not applied: %v", err)
		return
	}
	// The old Lua state stays open, as a running macro may still need it.
	ed.ResetConfig()
	attach := cfg.Attach(ed)
	project := FollowProjects(ed, global)
	ed.Message = done
	for _, err := range []error{project, attach, oneLine(cfg.warnings)} {
		if err != nil {
			ed.Message = err.Error()
		}
	}
}

// oneLine joins errors so that they fit in the status bar.
func oneLine(errs []error) error {
	if len(errs) == 0 {
		return nil
	}
	parts := make([]string, len(errs))
	for i, err := range errs {
		parts[i] = err.Error()
	}
	return errors.New("config: " + strings.Join(parts, "; "))
}

// Expand resolves "~", and puts relative paths inside dir.
func Expand(path, dir string) string {
	if rest, ok := strings.CutPrefix(path, "~"); ok && (rest == "" || rest[0] == '/') {
		if home, err := os.UserHomeDir(); err == nil {
			return filepath.Join(home, rest)
		}
	}
	if !filepath.IsAbs(path) {
		return filepath.Join(dir, path)
	}
	return path
}
