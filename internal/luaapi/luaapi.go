// Package luaapi is the nordo table that configs and plugins use from Lua.
package luaapi

import (
	"context"
	"errors"
	"strings"
	"time"

	lua "github.com/yuin/gopher-lua"

	"github.com/Hi-kue/nordo/internal/buffer"
	"github.com/Hi-kue/nordo/internal/editor"
)

// Timeout is how long one call into Lua may take. Lua runs on the same
// goroutine as typing, so an endless loop would otherwise freeze the editor.
var Timeout = 5 * time.Second

// Call runs a Lua function and returns its error as one line.
func Call(L *lua.LState, fn *lua.LFunction, args ...lua.LValue) error {
	if L.Context() == nil { // not already inside another call
		ctx, cancel := context.WithTimeout(context.Background(), Timeout)
		defer cancel()
		L.SetContext(ctx)
		defer L.RemoveContext()
	}
	err := L.CallByParam(lua.P{Fn: fn, NRet: 0, Protect: true}, args...)
	if err != nil && errors.Is(L.Context().Err(), context.DeadlineExceeded) {
		return errors.New("the Lua function took too long and was stopped")
	}
	return OneLine(err)
}

// OneLine drops the stack trace from a Lua error.
func OneLine(err error) error {
	var api *lua.ApiError
	if errors.As(err, &api) {
		msg, _, _ := strings.Cut(strings.TrimSpace(api.Object.String()), "\n")
		return errors.New(msg)
	}
	return err
}

// Install defines the nordo table for one editor. Lines and columns start at
// 1 in Lua.
func Install(L *lua.LState, ed *editor.Editor) {
	message := func(L *lua.LState) int {
		parts := make([]string, L.GetTop())
		for i := range parts {
			parts[i] = L.ToStringMeta(L.Get(i + 1)).String()
		}
		ed.Message = strings.Join(parts, " ")
		return 0
	}
	L.SetGlobal("print", L.NewFunction(message))
	L.SetGlobal("nordo", L.SetFuncs(L.NewTable(), map[string]lua.LGFunction{
		"message": message,
		"insert": func(L *lua.LState) int {
			ed.TypeText(L.CheckString(1))
			return 0
		},
		"lines": func(L *lua.LState) int {
			L.Push(lua.LNumber(ed.Buf.LineCount()))
			return 1
		},
		"line": func(L *lua.LState) int {
			n := L.CheckInt(1)
			if n < 1 || n > ed.Buf.LineCount() {
				L.Push(lua.LNil)
			} else {
				L.Push(lua.LString(ed.Buf.Line(n - 1)))
			}
			return 1
		},
		"cursor": func(L *lua.LState) int {
			t := L.NewTable()
			t.RawSetString("line", lua.LNumber(ed.Cursor.Line+1))
			t.RawSetString("col", lua.LNumber(ed.Cursor.Col+1))
			L.Push(t)
			return 1
		},
		"move": func(L *lua.LState) int {
			ed.MoveTo(buffer.Pos{Line: L.CheckInt(1) - 1, Col: L.CheckInt(2) - 1}, false)
			return 0
		},
		"run": func(L *lua.LState) int {
			if err := ed.Run(L.CheckString(1)); err != nil {
				L.RaiseError("%s", err)
			}
			return 0
		},
	}))
}
