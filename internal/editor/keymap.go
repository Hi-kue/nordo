package editor

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"unicode/utf8"
)

// Binding is what a key runs: a command or macro name, or a function.
type Binding struct {
	Command string
	Fn      func() error
}

// Keymap maps key names such as "ctrl-d" to bindings.
type Keymap struct{ Bindings map[string]Binding }

var modifiers = []string{"ctrl", "alt", "shift"}

var namedKeys = strings.Fields(`left right up down home end pageup pagedown
	enter tab backspace delete insert escape space
	f1 f2 f3 f4 f5 f6 f7 f8 f9 f10 f11 f12`)

// ParseKey checks a key name and returns its one true spelling: lowercase,
// with the modifiers in the order ctrl, alt, shift.
func ParseKey(s string) (string, error) {
	rest := strings.ToLower(s)
	var has [3]bool
	for again := true; again; {
		again = false
		for i, m := range modifiers {
			if after, ok := strings.CutPrefix(rest, m+"-"); ok && !has[i] {
				rest, has[i], again = after, true, true
			}
		}
	}
	if utf8.RuneCountInString(rest) != 1 && !slices.Contains(namedKeys, rest) {
		return "", fmt.Errorf("%q is not a key; write keys like \"ctrl-d\" or \"alt-shift-left\"", s)
	}
	return KeyName(has[0], has[1], has[2], rest), nil
}

// KeyName joins modifiers and a base key in the canonical order.
func KeyName(ctrl, alt, shift bool, base string) string {
	name := ""
	for i, on := range []bool{ctrl, alt, shift} {
		if on {
			name += modifiers[i] + "-"
		}
	}
	return name + base
}

// Bind sets what a key runs, replacing anything it ran before.
func (m *Keymap) Bind(key string, b Binding) error {
	key, err := ParseKey(key)
	if err != nil {
		return err
	}
	m.Bindings[key] = b
	return nil
}

// Clone returns a copy that can be changed on its own.
func (m *Keymap) Clone() *Keymap { return &Keymap{Bindings: maps.Clone(m.Bindings)} }

// Lookup finds the binding for a canonical key name.
func (m *Keymap) Lookup(key string) (Binding, bool) {
	b, ok := m.Bindings[key]
	return b, ok
}

// DefaultKeymap returns the keys Nordo starts with, which follow micro's.
func DefaultKeymap() *Keymap {
	m := &Keymap{Bindings: map[string]Binding{}}
	for key, command := range map[string]string{
		"ctrl-s": "save",
		"ctrl-q": "quit",
		"ctrl-o": "open",
		"ctrl-e": "command_bar",
		"ctrl-z": "undo",
		"ctrl-y": "redo",
		"ctrl-c": "copy",
		"ctrl-x": "cut",
		"ctrl-v": "paste",
		"ctrl-a": "select_all",
		"ctrl-d": "duplicate_line",
		"ctrl-k": "cut_line",
		"ctrl-f": "find",
		"ctrl-n": "find_next",
		"ctrl-r": "replace",

		"ctrl-l": "goto_line",
		"ctrl-t": "pick_theme",

		"ctrl-/": "toggle_comment",
		"alt-/":  "toggle_comment",
		"alt-z":  "toggle_wrap",

		"ctrl-space": "show_keys",

		"enter":     "newline",
		"tab":       "tab",
		"shift-tab": "unindent",
		"backspace": "backspace",
		"delete":    "delete",

		"left":      "cursor_left",
		"right":     "cursor_right",
		"up":        "cursor_up",
		"down":      "cursor_down",
		"home":      "line_start",
		"end":       "line_end",
		"pageup":    "page_up",
		"pagedown":  "page_down",
		"ctrl-home": "file_start",
		"ctrl-end":  "file_end",

		// Terminals differ in what they send for these; macOS ones send
		// Option with an arrow as alt-b and alt-f.
		"ctrl-left":        "word_left",
		"ctrl-right":       "word_right",
		"alt-left":         "word_left",
		"alt-right":        "word_right",
		"alt-b":            "word_left",
		"alt-f":            "word_right",
		"ctrl-shift-left":  "select_word_left",
		"ctrl-shift-right": "select_word_right",
		"alt-shift-left":   "select_word_left",
		"alt-shift-right":  "select_word_right",
		"ctrl-backspace":   "delete_word_left",
		"alt-backspace":    "delete_word_left",
		"ctrl-w":           "delete_word_left", // for terminals that can't send ctrl-backspace
		"alt-delete":       "delete_word_right",
		"alt-d":            "delete_word_right",

		"shift-left":  "select_left",
		"shift-right": "select_right",
		"shift-up":    "select_up",
		"shift-down":  "select_down",
		"shift-home":  "select_line_start",
		"shift-end":   "select_line_end",
	} {
		m.Bindings[key] = Binding{Command: command}
	}
	return m
}
