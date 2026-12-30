package luaapi_test

import (
	"strings"
	"testing"
	"time"

	lua "github.com/yuin/gopher-lua"

	"github.com/Hi-kue/nordo/internal/buffer"
	"github.com/Hi-kue/nordo/internal/editor"
	. "github.com/Hi-kue/nordo/internal/luaapi"
)

func setup(t *testing.T, text string) (*lua.LState, *editor.Editor) {
	t.Helper()
	L := lua.NewState()
	t.Cleanup(L.Close)
	ed := editor.New(buffer.New(text))
	Install(L, ed)
	return L, ed
}

func TestLuaAPI(t *testing.T) {
	L, ed := setup(t, "one\ntwo")
	err := L.DoString(`
		assert(nordo.lines() == 2)
		assert(nordo.line(2) == "two")
		assert(nordo.line(3) == nil and nordo.line(0) == nil)
		local c = nordo.cursor()
		assert(c.line == 1 and c.col == 1)
		nordo.move(2, 4)
		c = nordo.cursor()
		assert(c.line == 2 and c.col == 4)
		nordo.insert("!")
		assert(nordo.line(2) == "two!")
		nordo.run("undo")
		assert(nordo.line(2) == "two")
		nordo.message("hi")
	`)
	if err != nil {
		t.Fatal(err)
	}
	if ed.Message != "hi" {
		t.Fatal(ed.Message)
	}
	// print would draw over the screen, so it goes to the status bar.
	L.DoString(`print("a", 1)`)
	if ed.Message != "a 1" {
		t.Fatal(ed.Message)
	}
	if err := L.DoString(`nordo.run("nope")`); err == nil || !strings.Contains(err.Error(), "unknown command") {
		t.Fatalf("got %v", err)
	}
}

func TestCallStopsEndlessLoops(t *testing.T) {
	L, _ := setup(t, "")
	old := Timeout
	Timeout = 50 * time.Millisecond
	defer func() { Timeout = old }()
	fn, _ := L.LoadString(`while true do end`)
	if err := Call(L, fn); err == nil || !strings.Contains(err.Error(), "too long") {
		t.Fatalf("got %v", err)
	}
	fn, _ = L.LoadString(`nordo.message("still works")`)
	if err := Call(L, fn); err != nil {
		t.Fatal(err)
	}
}

func TestCallErrorIsOneLine(t *testing.T) {
	L, _ := setup(t, "")
	fn, _ := L.LoadString(`error("boom")`)
	err := Call(L, fn)
	if err == nil || !strings.Contains(err.Error(), "boom") || strings.Contains(err.Error(), "\n") {
		t.Fatalf("got %v", err)
	}
}
