package editor

import "testing"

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
		"ctrl-a": "select_all", "ctrl-d": "duplicate_line", "ctrl-k": "cut_line", "ctrl-e": "command_bar",
		"shift-left": "select_left", "shift-right": "select_right", "shift-up": "select_up", "shift-down": "select_down",
	} {
		b, ok := m.Lookup(key)
		eq(t, ok, true)
		eq(t, b.Command, want)
	}
	for key, b := range m.bindings {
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
