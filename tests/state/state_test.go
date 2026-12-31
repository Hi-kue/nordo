package state_test

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/Hi-kue/nordo/internal/buffer"
	. "github.com/Hi-kue/nordo/internal/state"
)

func TestBackups(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "state")
	a, b := NewBackup(dir), NewBackup(dir)
	text := "é\r\n\xff\x00 {\"json\"}\n\n"
	for _, err := range []error{a.Write("x.txt", buffer.Pos{Line: 1, Col: 2}, "old"), a.Write("x.txt", buffer.Pos{Line: 1, Col: 2}, text), b.Write("", buffer.Pos{}, "untitled")} {
		if err != nil {
			t.Fatal(err)
		}
	}
	if got := a.Others("x.txt"); len(got) != 0 {
		t.Fatalf("a found its own backup: %v", got)
	}
	abs, _ := filepath.Abs("x.txt")
	got := b.Others(abs) // however the path is written
	if len(got) != 1 || got[0].Text != text || got[0].Cursor != (buffer.Pos{Line: 1, Col: 2}) || !got[0].Alive() {
		t.Fatalf("got %+v", got)
	}
	if len(a.Others("")) != 1 || len(a.Others("other.txt")) != 0 {
		t.Fatal("wrong file")
	}
	st, _ := os.Stat(filepath.Join(dir, "recovery"))
	if st.Mode().Perm()&0o077 != 0 {
		t.Fatalf("others can read the backups: %v", st.Mode())
	}
	a.Drop()
	a.Drop()
	if len(b.Others("x.txt")) != 0 {
		t.Fatal("still there")
	}
	os.WriteFile(filepath.Join(dir, "recovery", Key("x.txt")+"-zz"), []byte("not a backup"), 0o600)
	if len(b.Others("x.txt")) != 0 {
		t.Fatal("read a broken file")
	}
}

func TestPlaces(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "state")
	if _, ok := Place(dir, "a"); ok {
		t.Fatal("nothing is known yet")
	}
	for i := range MaxPlaces + 5 {
		if i%100 != 0 && i > 10 && i < MaxPlaces-10 {
			continue // enough to test the order
		}
		if err := SetPlace(dir, fmt.Sprint(i), buffer.Pos{Line: i, Col: 1}); err != nil {
			t.Fatal(err)
		}
	}
	SetPlace(dir, "3", buffer.Pos{Line: 7})
	if p, ok := Place(dir, "3"); !ok || p != (buffer.Pos{Line: 7}) {
		t.Fatalf("got %v %v", p, ok)
	}
	real := filepath.Join(t.TempDir(), "real")
	os.WriteFile(real, nil, 0o600)
	SetPlace(dir, real, buffer.Pos{}) // the start counts, for the recent files
	SetPlace(dir, "gone", buffer.Pos{})
	if got := Recent(dir, 5); len(got) != 1 || got[0] != real {
		t.Fatalf("got %v", got)
	}
	os.WriteFile(filepath.Join(dir, "places.json"), []byte("{oops"), 0o600)
	if err := SetPlace(dir, "a", buffer.Pos{Line: 1}); err != nil {
		t.Fatal(err)
	}
	if _, ok := Place(dir, "a"); !ok {
		t.Fatal("a broken file wasn't replaced")
	}
}

func TestPlacesForgetsTheOldest(t *testing.T) {
	var ps []Remembered
	for i := range MaxPlaces {
		ps = append(ps, Remembered{Path: fmt.Sprint(i)})
	}
	ps = Put(ps, Remembered{Path: "new", Line: 1})
	if len(ps) != MaxPlaces || ps[0].Path != "1" || ps[len(ps)-1].Path != "new" {
		t.Fatalf("%d, %v, %v", len(ps), ps[0], ps[len(ps)-1])
	}
}
