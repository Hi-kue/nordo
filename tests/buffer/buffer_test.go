package buffer_test

import (
	"testing"

	. "github.com/Hi-kue/nordo/internal/buffer"
)

func pos(line, col int) Pos { return Pos{Line: line, Col: col} }

func eq[T comparable](t *testing.T, got, want T) {
	t.Helper()
	if got != want {
		t.Fatalf("got %#v, want %#v", got, want)
	}
}

func TestInsertDelete(t *testing.T) {
	b := New("ab\ncd")
	end := b.Insert(pos(0, 1), "X\nY")
	eq(t, b.String(), "aX\nYb\ncd")
	eq(t, end, pos(1, 1))
	eq(t, b.Delete(pos(0, 1), pos(1, 1)), "X\nY")
	eq(t, b.String(), "ab\ncd")
}

func TestUndoRedo(t *testing.T) {
	b := New("one\ntwo")
	b.Insert(pos(0, 3), "!")
	b.Delete(pos(0, 0), pos(1, 1))
	eq(t, b.String(), "wo")
	b.Undo()
	eq(t, b.String(), "one!\ntwo")
	at, ok := b.Undo()
	eq(t, ok, true)
	eq(t, at, pos(0, 3))
	eq(t, b.String(), "one\ntwo")
	_, ok = b.Undo()
	eq(t, ok, false)
	b.Redo()
	b.Redo()
	eq(t, b.String(), "wo")
	_, ok = b.Redo()
	eq(t, ok, false)
}

func TestNewEditDropsRedo(t *testing.T) {
	b := New("")
	b.Insert(Pos{}, "a")
	b.Undo()
	b.Insert(Pos{}, "b")
	_, ok := b.Redo()
	eq(t, ok, false)
	eq(t, b.String(), "b")
}

func TestGroupIsOneUndoStep(t *testing.T) {
	b := New("")
	b.Group(func() {
		b.Insert(pos(0, 0), "a")
		b.Group(func() { b.Insert(pos(0, 1), "b") })
	})
	b.Undo()
	eq(t, b.String(), "")
	b.Redo()
	eq(t, b.String(), "ab")
}

func TestExtendJoinsPreviousStep(t *testing.T) {
	b := New("")
	b.Insert(pos(0, 0), "a")
	b.Extend(func() { b.Insert(pos(0, 1), "b") })
	b.Undo()
	eq(t, b.String(), "")
}

func TestEmptyBufferHasOneLine(t *testing.T) {
	eq(t, New("").LineCount(), 1)
	eq(t, New("a\n").LineCount(), 2)
}

func TestUnicodeColsAreRunes(t *testing.T) {
	b := New("héllo 😀")
	eq(t, b.LineLen(0), 7)
	b.Insert(pos(0, 7), "!")
	b.Insert(pos(0, 2), "-")
	eq(t, b.String(), "hé-llo 😀!")
}

func TestInvalidUTF8Survives(t *testing.T) {
	b := New("a\xffb")
	b.Insert(pos(0, 3), "c")
	b.Insert(pos(0, 0), "z")
	eq(t, b.String(), "za\xffbc")
}

func TestPositionsAreClamped(t *testing.T) {
	b := New("ab")
	b.Insert(pos(9, 9), "c")
	eq(t, b.String(), "abc")
	eq(t, b.Delete(pos(0, 1), pos(5, 0)), "bc")
	eq(t, b.Delete(pos(0, 1), pos(0, 0)), "a")
}
