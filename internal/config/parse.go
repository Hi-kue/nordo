package config

import (
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	lua "github.com/yuin/gopher-lua"

	"github.com/Hi-kue/nordo/internal/editor"
	"github.com/Hi-kue/nordo/internal/luaapi"
	"github.com/Hi-kue/nordo/internal/syntax"
)

// section is what one config or plugin table asks for. Only what the table
// sets is here, so that a later section can win over an earlier one.
type section struct {
	options []func(*editor.Options)
	keys    map[string]editor.Binding
	hooks   map[string]*lua.LFunction
	macros  []editor.Macro
	plugins []plugin
}

type plugin struct {
	dir     string
	enabled bool
}

// parse checks a whole table before anything in it is used. Only the main
// config may define macros and plugins.
func parse(L *lua.LState, t *lua.LTable, main bool) (*section, error) {
	s := &section{keys: map[string]editor.Binding{}, hooks: map[string]*lua.LFunction{}}
	err := each(t, func(name string, v lua.LValue) error {
		if !main && (name == "macros" || name == "plugins") {
			return fmt.Errorf("plugins can't define %s", name)
		}
		var read func(*lua.LState, *lua.LTable) error
		switch name {
		case "options":
			read = s.parseOptions
		case "keys":
			read = s.parseKeys
		case "functions":
			read = s.parseFunctions
		case "macros":
			read = s.parseMacros
		case "plugins":
			read = s.parsePlugins
		default:
			return fmt.Errorf("unknown section %q; the sections are options, keys, functions, macros and plugins", name)
		}
		sub, err := asTable(name, v)
		if err != nil {
			return err
		}
		return read(L, sub)
	})
	return s, err
}

// OptionNames are all the options. The default config has to show each one.
var OptionNames = []string{"tabsize", "tabstospaces", "autoindent", "line_numbers", "softwrap", "dashboard", "key_viewer",
	"recovery", "remember_place", "project_config", "log_keep", "theme", "colors", "highlight"}

func (s *section) parseOptions(_ *lua.LState, t *lua.LTable) error {
	return each(t, func(name string, v lua.LValue) error {
		if name == "colours" {
			name = "colors"
		}
		if !slices.Contains(OptionNames, name) {
			return fmt.Errorf("unknown option %q", name)
		}
		set := func(fn func(*editor.Options)) error { s.options = append(s.options, fn); return nil }
		switch name {
		case "tabsize":
			n, ok := v.(lua.LNumber)
			if !ok || n < 1 || n > 16 || n != lua.LNumber(int(n)) {
				return fmt.Errorf("options.tabsize must be a whole number from 1 to 16")
			}
			return set(func(o *editor.Options) { o.TabSize = int(n) })
		case "theme":
			th, err := findTheme(v.String())
			if err != nil {
				return err
			}
			return set(th.Apply)
		case "line_numbers", "autoindent", "tabstospaces", "key_viewer", "project_config", "softwrap", "recovery", "remember_place", "dashboard":
			on, ok := v.(lua.LBool)
			if !ok {
				return fmt.Errorf("options.%s must be true or false", name)
			}
			return set(func(o *editor.Options) {
				field := map[string]*bool{
					"line_numbers": &o.LineNumbers, "autoindent": &o.AutoIndent,
					"tabstospaces": &o.TabsToSpaces, "key_viewer": &o.KeyViewer,
					"project_config": &o.ProjectConfig, "softwrap": &o.SoftWrap,
					"recovery": &o.Recovery, "remember_place": &o.RememberPlace,
					"dashboard": &o.Dashboard,
				}[name]
				*field = bool(on)
			})
		case "colors":
			table, err := colorTable("options.colors", v)
			if err != nil {
				return err
			}
			colors, err := readColors("options.colors", table)
			if err != nil {
				return err
			}
			return set(func(o *editor.Options) {
				o.Colors = maps.Clone(o.Colors) // others may still use the old one
				if o.Colors == nil {
					o.Colors = map[string]int32{}
				}
				maps.Copy(o.Colors, colors)
			})
		case "highlight":
			on, err := parseHighlight(v)
			if err != nil {
				return err
			}
			return set(func(o *editor.Options) {
				o.Highlight = maps.Clone(o.Highlight) // others may still use the old one
				if o.Highlight == nil {
					o.Highlight = map[string][]string{}
				}
				maps.Copy(o.Highlight, on)
			})
		case "log_keep":
			if _, _, err := editor.ParseKeep(v.String()); err != nil {
				return fmt.Errorf("options.%w", err)
			}
			return set(func(o *editor.Options) { o.LogKeep = v.String() })
		}
		return fmt.Errorf("option %q is not handled", name) // only if OptionNames is wrong
	})
}

// colorTable reads { background = "#1b1d23", strings = "#a5d680" }. where is
// what errors call the table.
func colorTable(where string, v lua.LValue) (map[string]string, error) {
	t, err := asTable(where, v)
	if err != nil {
		return nil, err
	}
	colors := map[string]string{}
	return colors, each(t, func(name string, v lua.LValue) error {
		colors[name] = v.String()
		return nil
	})
}

func readColors(where string, table map[string]string) (map[string]int32, error) {
	colors := map[string]int32{}
	for name, value := range table {
		if !slices.Contains(editor.ColorNames, name) {
			return nil, fmt.Errorf("%q is not a colour in %s; use %s", name, where, strings.Join(editor.ColorNames, ", "))
		}
		hex, ok := strings.CutPrefix(value, "#")
		rgb, err := strconv.ParseUint(hex, 16, 24)
		if !ok || err != nil || len(hex) != 6 {
			return nil, fmt.Errorf(`%s.%s is %q; write it like "#a5d680"`, where, name, value)
		}
		colors[name] = int32(rgb)
	}
	return colors, nil
}

// parseHighlight reads { go = true, lua = { "comments", "strings" } }.
func parseHighlight(v lua.LValue) (map[string][]string, error) {
	t, err := asTable("options.highlight", v)
	if err != nil {
		return nil, err
	}
	on := map[string][]string{}
	return on, each(t, func(name string, v lua.LValue) error {
		lang, ok := syntax.Language(name)
		if !ok {
			return fmt.Errorf("%q is not a known language, in options.highlight", name) // the name first, as the status bar is short
		}
		usage := fmt.Errorf("options.highlight.%s must be true, false or a list of: %s", name, strings.Join(syntax.Groups, ", "))
		switch v := v.(type) {
		case lua.LBool:
			on[lang] = nil
			if v {
				on[lang] = syntax.Groups
			}
		case *lua.LTable:
			var err error
			v.ForEach(func(k, group lua.LValue) {
				if _, listed := k.(lua.LNumber); !listed {
					err = usage
				} else if !slices.Contains(syntax.Groups, group.String()) {
					err = fmt.Errorf("%q: %w", group.String(), usage)
				}
				on[lang] = append(on[lang], group.String())
			})
			return err
		default:
			return usage
		}
		return nil
	})
}

func (s *section) parseKeys(L *lua.LState, t *lua.LTable) error {
	return each(t, func(name string, v lua.LValue) error {
		key, err := editor.ParseKey(name)
		if err != nil {
			return fmt.Errorf("keys: %w", err)
		}
		if _, dup := s.keys[key]; dup {
			return fmt.Errorf("keys: %s is set twice", key)
		}
		switch v := v.(type) {
		case lua.LString:
			s.keys[key] = editor.Binding{Command: string(v)}
		case *lua.LFunction:
			s.keys[key] = editor.Binding{Fn: func() error { return luaapi.Call(L, v) }}
		default:
			return fmt.Errorf("keys: %s must be a command name or a function, not %s", key, v.Type())
		}
		return nil
	})
}

func (s *section) parseFunctions(_ *lua.LState, t *lua.LTable) error {
	return each(t, func(name string, v lua.LValue) error {
		if name != "on" {
			return fmt.Errorf(`functions: unknown name %q; hooks go inside "on"`, name)
		}
		on, err := asTable("functions.on", v)
		if err != nil {
			return err
		}
		return each(on, func(event string, v lua.LValue) error {
			if !slices.Contains(editor.Events, event) {
				return fmt.Errorf("functions.on: unknown event %q; use %s", event, strings.Join(editor.Events, ", "))
			}
			fn, ok := v.(*lua.LFunction)
			if !ok {
				return fmt.Errorf("functions.on.%s must be a function", event)
			}
			s.hooks[event] = fn
			return nil
		})
	})
}

func (s *section) parseMacros(L *lua.LState, t *lua.LTable) error {
	return each(t, func(name string, v lua.LValue) error {
		steps, err := asTable("macro "+name, v)
		if err != nil {
			return err
		}
		m := editor.Macro{Name: name}
		for i := 1; i <= steps.Len(); i++ {
			step, err := parseStep(L, steps.RawGetInt(i))
			if err != nil {
				return fmt.Errorf("macro %s, step %d: %w", name, i, err)
			}
			m.Steps = append(m.Steps, step)
		}
		steps.ForEach(func(k, v lua.LValue) {
			if _, isStep := k.(lua.LNumber); isStep || err != nil {
				return
			}
			if k != lua.LString("trace") {
				err = fmt.Errorf("macro %s: unknown setting %q", name, k)
			} else if m.Trace = v.String(); m.Trace != "status" && m.Trace != "logs" {
				err = fmt.Errorf(`macro %s: trace is %q; use "status" or "logs"`, name, v)
			}
		})
		if err == nil && len(m.Steps) == 0 {
			err = fmt.Errorf("macro %s has no steps", name)
		}
		s.macros = append(s.macros, m)
		return err
	})
}

func parseStep(L *lua.LState, v lua.LValue) (editor.Step, error) {
	switch v := v.(type) {
	case *lua.LFunction:
		return editor.Step{Fn: func() error { return luaapi.Call(L, v) }}, nil
	case lua.LString:
		shell, isShell := strings.CutPrefix(string(v), "$")
		if strings.TrimSpace(shell) == "" {
			return editor.Step{}, fmt.Errorf("the step is empty")
		}
		if isShell {
			return editor.Step{Shell: strings.TrimSpace(shell)}, nil
		}
		return editor.Step{Cmd: shell}, nil
	}
	return editor.Step{}, fmt.Errorf(`must be a command, a "$shell command" or a function, not %s`, v.Type())
}

func (s *section) parsePlugins(_ *lua.LState, t *lua.LTable) error {
	for i := 1; i <= t.Len(); i++ {
		entry, err := asTable(fmt.Sprintf("plugins[%d]", i), t.RawGetInt(i))
		if err != nil {
			return err
		}
		p := plugin{enabled: true}
		err = each(entry, func(name string, v lua.LValue) error {
			var ok bool
			switch name {
			case "dir":
				p.dir, ok = v.String(), v.Type() == lua.LTString
			case "enabled":
				p.enabled, ok = lua.LVAsBool(v), v.Type() == lua.LTBool
			default:
				return fmt.Errorf("plugins[%d]: unknown setting %q; use dir and enabled", i, name)
			}
			if !ok {
				return fmt.Errorf("plugins[%d].%s can't be a %s", i, name, v.Type())
			}
			return nil
		})
		if err != nil {
			return err
		}
		if p.dir == "" {
			return fmt.Errorf("plugins[%d] needs a dir", i)
		}
		s.plugins = append(s.plugins, p)
	}
	return nil
}

func asTable(name string, v lua.LValue) (*lua.LTable, error) {
	t, ok := v.(*lua.LTable)
	if !ok {
		return nil, fmt.Errorf("%s must be a table, not %s", name, v.Type())
	}
	return t, nil
}

// each visits a table whose keys must all be names, and stops at an error.
func each(t *lua.LTable, fn func(name string, v lua.LValue) error) (err error) {
	t.ForEach(func(k, v lua.LValue) {
		if err != nil {
			return
		}
		if name, ok := k.(lua.LString); ok {
			err = fn(string(name), v)
		} else {
			err = fmt.Errorf("expected a name but found %s", k)
		}
	})
	return err
}
