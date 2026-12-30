package buffer

import "testing"

func eq[T comparable](t *testing.T, got, want T) {
	t.Helper()
	if got != want {
		t.Fatalf("got %#v, want %#v", got, want)
	}
}

func TestInsertDelete(t *testing.T) {
	b := New("ab\ncd")
	end := b.Insert(Pos{0, 1}, "X\nY")
	eq(t, b.String(), "aX\nYb\ncd")
	eq(t, end, Pos{1, 1})
	eq(t, b.Delete(Pos{0, 1}, Pos{1, 1}), "X\nY")
	eq(t, b.String(), "ab\ncd")
}

func TestUndoRedo(t *testing.T) {
	b := New("one\ntwo")
	b.Insert(Pos{0, 3}, "!")
	b.Delete(Pos{0, 0}, Pos{1, 1})
	eq(t, b.String(), "wo")
	b.Undo()
	eq(t, b.String(), "one!\ntwo")
	at, ok := b.Undo()
	eq(t, ok, true)
	eq(t, at, Pos{0, 3})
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
		b.Insert(Pos{0, 0}, "a")
		b.Group(func() { b.Insert(Pos{0, 1}, "b") })
	})
	b.Undo()
	eq(t, b.String(), "")
	b.Redo()
	eq(t, b.String(), "ab")
}

func TestExtendJoinsPreviousStep(t *testing.T) {
	b := New("")
	b.Insert(Pos{0, 0}, "a")
	b.Extend(func() { b.Insert(Pos{0, 1}, "b") })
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
	b.Insert(Pos{0, 7}, "!")
	b.Insert(Pos{0, 2}, "-")
	eq(t, b.String(), "hé-llo 😀!")
}

func TestInvalidUTF8Survives(t *testing.T) {
	b := New("a\xffb")
	b.Insert(Pos{0, 3}, "c")
	b.Insert(Pos{0, 0}, "z")
	eq(t, b.String(), "za\xffbc")
}

func TestPositionsAreClamped(t *testing.T) {
	b := New("ab")
	b.Insert(Pos{9, 9}, "c")
	eq(t, b.String(), "abc")
	eq(t, b.Delete(Pos{0, 1}, Pos{5, 0}), "bc")
	eq(t, b.Delete(Pos{0, 1}, Pos{0, 0}), "a")
}
