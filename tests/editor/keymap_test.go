package editor_test

import (
	"strings"
	"testing"

	. "github.com/Hi-kue/nordo/internal/editor"
)

func TestParseKey(t *testing.T) {
	for in, want := range map[string]string{
		"Ctrl-D": "ctrl-d", "shift-ctrl-d": "ctrl-shift-d", "alt-shift-left": "alt-shift-left",
		"f5": "f5", "ctrl--": "ctrl--", "é": "é", "ctrl-pagedown": "ctrl-pagedown",
	} {
		got, err := ParseKey(in)
		if err != nil {
			t.Fatalf("%s: %v", in, err)
		}
		eq(t, got, want)
	}
	for _, bad := range []string{"", "ctrl-", "banana-d", "ctrl-ctrl-d", "f13", "CtrlD"} {
		if got, err := ParseKey(bad); err == nil {
			t.Fatalf("%q parsed as %q", bad, got)
		}
	}
}

func TestDefaultKeymap(t *testing.T) {
	m := DefaultKeymap()
	e := newEd("")
	for key, want := range map[string]string{
		"ctrl-s": "save", "ctrl-q": "quit", "ctrl-o": "open", "ctrl-z": "undo", "ctrl-y": "redo",
		"ctrl-c": "copy", "ctrl-x": "cut", "ctrl-v": "paste", "ctrl-f": "find", "ctrl-n": "find_next",
		"ctrl-a": "select_all", "ctrl-d": "duplicate_line", "ctrl-k": "cut_line", "ctrl-e": "command_bar", "ctrl-space": "show_keys",
		"ctrl-backspace": "delete_word_left", "ctrl-w": "delete_word_left", "ctrl-r": "replace", "alt-/": "toggle_comment", "ctrl-/": "toggle_comment", "ctrl-l": "goto_line", "shift-tab": "unindent", "alt-left": "word_left", "ctrl-right": "word_right",
		"shift-left": "select_left", "shift-right": "select_right", "shift-up": "select_up", "shift-down": "select_down",
	} {
		b, ok := m.Lookup(key)
		eq(t, ok, true)
		eq(t, b.Command, want)
	}
	for key, b := range m.Bindings {
		if canon, err := ParseKey(key); err != nil || canon != key {
			t.Fatalf("default key %q is not canonical: %v", key, err)
		}
		if !e.Known(b.Command) {
			t.Fatalf("%s runs unknown command %s", key, b.Command)
		}
	}
}

func TestBindOverridesDefault(t *testing.T) {
	e := newEd("a")
	called := false
	if err := e.Keys.Bind("Ctrl-S", Binding{Fn: func() error { called = true; return nil }}); err != nil {
		t.Fatal(err)
	}
	handled, err := e.Press("ctrl-s")
	eq(t, handled, true)
	eq(t, err, nil)
	eq(t, called, true)
	handled, _ = e.Press("ctrl-b")
	eq(t, handled, false)
	if e.Keys.Bind("nope-x", Binding{Command: "save"}) == nil {
		t.Fatal("want an error")
	}
}

func TestHints(t *testing.T) {
	e := newEd("")
	e.AddMacro(Macro{Name: "clean-up", Steps: []Step{{Cmd: "save"}}})
	e.AddMacro(Macro{Name: "bound", Steps: []Step{{Cmd: "save"}}})
	e.Keys.Bind("alt-b", Binding{Command: "bound"})
	e.Keys.Bind("alt-f", Binding{Fn: func() error { return nil }})
	e.Keys.Bind("ctrl--", Binding{Command: "undo"})
	at := map[string]int{}
	hints := e.Hints()
	for i, h := range hints {
		at[h.String()] = i
	}
	eq(t, len(at), len(hints)) // no repeats
	last := -1
	for _, want := range []string{
		"CTRL+-: Undoes the last change.",
		"CTRL+Q: Closes the nordo editor.",
		"ALT+B: Runs your bound macro.",
		"ALT+F: Runs a function from your config.",
		"clean-up: Runs your clean-up macro.",
		"quit_force: Closes without saving.",
		"SHIFT+LEFT: Selects one character left.",
		"LEFT: Moves one character left.",
	} {
		i, ok := at[want]
		if !ok || i < last {
			t.Fatalf("%q is missing or out of order in %v", want, hints)
		}
		last = i
	}
	for _, h := range hints {
		if strings.HasPrefix(h.Label, "save:") {
			t.Fatal("save has a key, so it should not be listed by name")
		}
	}
}

func TestHintFor(t *testing.T) {
	e := newEd("")
	e.Keys.Bind("alt-f", Binding{Fn: func() error { return nil }})
	eq(t, e.HintFor("ctrl-s").String(), "CTRL+S: Saves the file.")
	eq(t, e.HintFor("alt-f").String(), "ALT+F: Runs a function from your config.")
	eq(t, e.HintFor("ctrl-alt-j").String(), "CTRL+ALT+J: Not set.")
}

func TestEveryCommandIsDescribed(t *testing.T) {
	for name := range Builtins {
		if Descriptions[name] == "" {
			t.Errorf("no description for %s", name)
		}
	}
}
