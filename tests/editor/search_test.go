package editor_test

import (
	"strings"
	"testing"
	"time"

	"github.com/Hi-kue/nordo/internal/buffer"
	. "github.com/Hi-kue/nordo/internal/editor"
)

func TestFindCountsAndMarksMatches(t *testing.T) {
	e := newEd("Foo é foo\nx\nFOO")
	eq(t, len(e.Matches(e.Buf.Line(0))), 0)
	e.Query = "foo"
	run(t, e, "find")
	eq(t, e.Message, "match 1 of 3")
	got := e.Matches(e.Buf.Line(0))
	eq(t, len(got), 2)
	eq(t, got[1], [2]int{6, 9}) // columns, not bytes
	run(t, e, "find_next", "find_next")
	eq(t, e.Message, "match 3 of 3")
	e.ClearMatches()
	eq(t, len(e.Matches(e.Buf.Line(0))), 0)
	run(t, e, "find_next") // the search itself is remembered
	eq(t, e.Message, "match 1 of 3")
	eq(t, len(e.Matches("foo")), 1)
	e.Query = "zzz"
	if e.Run("find") == nil {
		t.Fatal("want an error")
	}
}

func startReplace(t *testing.T, e *Editor, query, with string) *Replacer {
	t.Helper()
	r, err := e.StartReplace(query, with)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestReplaceOneByOneWraps(t *testing.T) {
	e := newEd("a1 a2 a3\na4")
	e.Cursor = pos(0, 4) // between a2 and a3
	r := startReplace(t, e, "a", "bbb")
	from, to, _ := e.Selection()
	eq(t, from, pos(0, 6))
	eq(t, to, pos(0, 7))
	eq(t, r.Replace(), true)
	eq(t, r.Skip(), true) // a4
	eq(t, r.Replace(), true)
	eq(t, r.Replace(), false) // back where it began
	eq(t, e.Buf.String(), "bbb1 bbb2 bbb3\na4")
	eq(t, r.Count, 3)
	run(t, e, "undo")
	eq(t, e.Buf.String(), "bbb1 a2 bbb3\na4")
}

func TestReplaceAll(t *testing.T) {
	for _, c := range []struct {
		text      string
		at        buffer.Pos
		from, to  string
		want      string
		wantCount int
	}{
		{"foo foo\nFoo foo", pos(0, 0), "foo", "bar", "bar bar\nFoo bar", 3}, // case matters
		{"foo foo\nfoo", pos(0, 5), "foo", "foofoo", "foofoo foofoo\nfoofoo", 3},
		{"aaaa", pos(0, 0), "a", "", "", 4},
		{"aaaa", pos(0, 2), "a", "", "", 4},
		{"x.y xzy", pos(0, 0), "x.y", "$1", "$1 xzy", 1}, // plain text, not patterns
		{"é😀é", pos(0, 0), "é", "ab", "ab😀ab", 2},
	} {
		e := newEd(c.text)
		e.Cursor = c.at
		changes := 0
		e.On("change", func() { changes++ })
		r := startReplace(t, e, c.from, c.to)
		r.All()
		eq(t, e.Buf.String(), c.want)
		eq(t, r.Count, c.wantCount)
		eq(t, changes, 1)
		run(t, e, "undo") // one step for all of them
		eq(t, e.Buf.String(), c.text)
	}
}

func TestReplaceStopsIfTheTextChangedUnderneath(t *testing.T) {
	e := newEd("a a")
	r := startReplace(t, e, "a", "b")
	e.Buf.Insert(pos(0, 0), "zz") // as a macro could
	eq(t, r.Replace(), false)
	eq(t, e.Buf.String(), "zza a")
}

func TestReplaceNothing(t *testing.T) {
	e := newEd("Foo")
	for _, q := range []string{"foo", "", "zzz"} {
		if _, err := e.StartReplace(q, "x"); err == nil {
			t.Fatalf("%q: want an error", q)
		}
	}
}

func TestReplaceAllIsFastEnough(t *testing.T) {
	e := newEd(strings.Repeat("the quick brown fox\n", 100_000))
	r := startReplace(t, e, "quick", "slow")
	r.All()
	eq(t, r.Count, 100_000)
}

func TestReplaceAllOnOneLongLine(t *testing.T) {
	e := newEd(strings.Repeat("foo bar x;", 20_000))
	r := startReplace(t, e, "foo", "quux")
	start := time.Now()
	r.All()
	if took := time.Since(start); took > 5*time.Second {
		t.Fatalf("took %v", took)
	}
	eq(t, r.Count, 20_000)
	eq(t, e.Buf.String(), strings.Repeat("quux bar x;", 20_000))
}

func TestReplaceAllLeavesSkippedMatches(t *testing.T) {
	for _, c := range []struct {
		at    buffer.Pos
		steps string // y replaces and n skips, before all the rest
		want  string
		count int
		end   buffer.Pos
	}{
		{pos(0, 0), "n", "a bb bb\nbb bb", 4, pos(1, 5)},
		{pos(0, 2), "n", "bb a bb\nbb bb", 4, pos(0, 2)},
		{pos(0, 2), "nnnn", "bb a a\na a", 1, pos(0, 2)}, // around to the start already
		{pos(1, 2), "yn", "a bb bb\nbb bb", 4, pos(1, 2)},
		{pos(1, 2), "yyn", "bb a bb\nbb bb", 4, pos(1, 2)},
	} {
		e := newEd("a a a\na a")
		e.Cursor = c.at
		r := startReplace(t, e, "a", "bb")
		for _, s := range c.steps {
			if s == 'y' {
				eq(t, r.Replace(), true)
			} else {
				eq(t, r.Skip(), true)
			}
		}
		r.All()
		eq(t, e.Buf.String(), c.want)
		eq(t, r.Count, c.count)
		eq(t, e.Cursor, c.end)
	}
}
