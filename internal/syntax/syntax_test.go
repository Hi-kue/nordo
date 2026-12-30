package syntax

import (
	"fmt"
	"math/rand/v2"
	"strings"
	"testing"

	"github.com/Hi-kue/nordo/internal/buffer"
)

// show writes a line as "group‹text›", leaving out what has no colour.
func show(line string, spans []Span) string {
	var out []string
	runes, at := []rune(line), 0
	for _, s := range spans {
		if s.Group != "" {
			out = append(out, s.Group+"‹"+strings.TrimSpace(string(runes[at:s.End]))+"›")
		}
		at = s.End
	}
	return strings.Join(out, " ")
}

func all(names ...string) map[string][]string {
	m := map[string][]string{}
	for _, n := range names {
		name, _ := Language(n)
		m[name] = Groups
	}
	return m
}

func open(t *testing.T, name, text string) *buffer.Buffer {
	t.Helper()
	b := buffer.New(text)
	if err := b.SaveAs(t.TempDir()+"/"+name, true); err != nil {
		t.Fatal(err)
	}
	return b
}

func TestLanguages(t *testing.T) {
	for _, c := range []struct{ setting, file, text, want string }{
		{"go", "a.go", "func f() { return nil } // é", "keywords‹func› functions‹f› keywords‹return› constants‹nil› comments‹// é›"},
		{"lua", "a.lua", `local x = "é" .. 1`, "keywords‹local› strings‹\"é\"› numbers‹1›"},
		{"python", "a.py", "def f(x: int): # hi", "keywords‹def› functions‹f› types‹int› comments‹# hi›"},
		{"bash", "a.sh", "if true; then # hi", "keywords‹if› keywords‹then› comments‹# hi›"},
		{"bash", "script", "#!/usr/bin/env bash", "comments‹#!/usr/bin/env bash›"}, // no extension
		{"zig", "a.zig", "const x: u32 = 5;", "keywords‹const› types‹u32› numbers‹5›"},
		{"c", "a.h", "int x = 5; /* a */", "types‹int› numbers‹5› comments‹/* a */›"},
	} {
		h := Highlighter{}
		h.Use(open(t, c.file, c.text), all(c.setting))
		if got := show(c.text, h.Line(0)); got != c.want {
			t.Errorf("%s:\ngot  %s\nwant %s", c.file, got, c.want)
		}
	}
	if _, ok := Language("klingon"); ok {
		t.Error("klingon is not a language")
	}
}

func TestOnlyWhatWasAskedFor(t *testing.T) {
	line := `return "a" // b`
	b := open(t, "a.go", line)
	h := Highlighter{}
	for want, on := range map[string]map[string][]string{
		"":               nil,
		"strings‹\"a\"›": {"Go": {"strings"}},
		"comments‹// b›": {"Go": {"comments"}, "Lua": Groups},
	} {
		h.Use(b, on)
		if got := show(line, h.Line(0)); got != want {
			t.Errorf("%v: got %q, want %q", on, got, want)
		}
	}
	h.Use(b, all("lua", "python"))
	if h.Line(0) != nil {
		t.Error("Go was coloured without being asked for")
	}
	h.Use(buffer.New(line), all("go"))
	if h.Line(0) != nil {
		t.Error("a file with no name was coloured")
	}
}

// However the text is edited, the colours must match those of a fresh start.
func TestColoursFollowEdits(t *testing.T) {
	b := open(t, "a.go", strings.Repeat("x := 1\n", 40))
	h := Highlighter{}
	r := rand.New(rand.NewPCG(1, 2))
	bits := []string{"/*", "*/", "`", "\"", "\n", "a\nb\nc", "//", "func", " "}
	for step := range 3000 {
		at := b.Clamp(buffer.Pos{Line: r.IntN(b.LineCount()), Col: r.IntN(8)})
		switch r.IntN(5) {
		case 0:
			b.Undo()
		case 1:
			b.Redo()
		case 2:
			b.Delete(at, buffer.Pos{Line: at.Line + r.IntN(3), Col: r.IntN(8)})
		default:
			b.Insert(at, bits[r.IntN(len(bits))])
		}
		if step%3 > 0 { // several edits can come between two draws
			continue
		}
		h.Use(b, all("go"))
		fresh := Highlighter{}
		other := buffer.New(b.String())
		fresh.buf, fresh.lang, fresh.groups = other, h.lang, h.groups
		for range 5 {
			n := r.IntN(b.LineCount())
			if got, want := fmt.Sprint(h.Line(n)), fmt.Sprint(fresh.Line(n)); got != want {
				t.Fatalf("step %d, line %d %q: got %s, want %s", step, n, b.Line(n), got, want)
			}
		}
	}
}
