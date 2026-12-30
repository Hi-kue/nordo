package tui_test

import (
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/gdamore/tcell/v3"
	"github.com/gdamore/tcell/v3/vt"

	"github.com/Hi-kue/nordo/internal/buffer"
	"github.com/Hi-kue/nordo/internal/editor"
	"github.com/Hi-kue/nordo/internal/syntax"
	. "github.com/Hi-kue/nordo/internal/tui"
)

// session is a real editor running on tcell's pretend terminal.
type session struct {
	t    *testing.T
	term vt.MockTerm
	ed   *editor.Editor
	path string
	done chan error
}

const (
	ctrlC, ctrlE, ctrlF, ctrlO = "\x03", "\x05", "\x06", "\x0f"
	ctrlQ, ctrlS, ctrlV, ctrlZ = "\x11", "\x13", "\x16", "\x1a"
	esc, enter, ctrlSpace      = "\x1b", "\r", "\x00"
)

func start(t *testing.T, text string, setup ...func(*editor.Editor)) *session {
	t.Helper()
	return startWith(t, Clipboard{}, text, setup...)
}

func startWith(t *testing.T, clip Clipboard, text string, setup ...func(*editor.Editor)) *session {
	t.Helper()
	path := filepath.Join(t.TempDir(), "f.txt")
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	buf, err := buffer.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	ed := editor.New(buf)
	ed.LogDir, ed.StateDir = t.TempDir(), t.TempDir()
	for _, fn := range setup {
		fn(ed)
	}
	term := vt.NewMockTerm(vt.MockOptSize{X: 100, Y: 10}, vt.MockOptColors(1<<24))
	scr, err := tcell.NewTerminfoScreenFromTty(&KeyTty{Tty: term})
	if err != nil {
		t.Fatal(err)
	}
	if err := scr.Init(); err != nil {
		t.Fatal(err)
	}
	s := &session{t, term, ed, path, make(chan error, 1)}
	go func() {
		defer scr.Fini()
		s.done <- RunOn(scr, ed, clip)
	}()
	return s
}

func (s *session) keys(keys ...string) {
	for _, k := range keys {
		s.term.SendRaw([]byte(k))
		if k == esc { // a lone escape is told apart from a sequence by time
			time.Sleep(200 * time.Millisecond)
		}
	}
}

func (s *session) row(y int) string {
	var b strings.Builder
	for x := 0; x < 100; x++ {
		b.WriteString(s.term.GetCell(vt.Coord{X: vt.Col(x), Y: vt.Row(y)}).C)
	}
	return b.String()
}

func (s *session) wait(what string, ok func() bool) {
	s.t.Helper()
	for end := time.Now().Add(3 * time.Second); time.Now().Before(end); time.Sleep(5 * time.Millisecond) {
		if ok() {
			return
		}
	}
	s.t.Fatalf("never happened: %s\nscreen:\n%s\n%s\n%s", what, s.row(0), s.row(1), s.row(9))
}

func (s *session) see(row int, text string) {
	s.t.Helper()
	s.wait("row shows "+text, func() bool { return strings.Contains(s.row(row), text) })
}

func (s *session) file(want string) {
	s.t.Helper()
	s.wait("file is "+want, func() bool { b, _ := os.ReadFile(s.path); return string(b) == want })
}

func (s *session) exits() {
	s.t.Helper()
	select {
	case err := <-s.done:
		eq(s.t, err, nil)
	case <-time.After(3 * time.Second):
		s.t.Fatal("did not quit; status: " + s.row(9))
	}
}

func TestTypeSaveQuit(t *testing.T) {
	s := start(t, "hello")
	s.see(0, "1 hello")
	s.keys("é", "😀", enter)
	s.see(1, "2 hello")
	s.see(9, "[+]")
	s.keys(ctrlS)
	s.see(9, "saved")
	s.file("é😀\nhello")
	s.keys(ctrlQ)
	s.exits()
}

func TestUnsavedQuitPrompt(t *testing.T) {
	s := start(t, "a")
	s.keys("x", ctrlQ)
	s.see(9, "Save changes")
	s.keys(esc, "y") // cancelled, so this y is typed
	s.see(0, "xya")
	s.keys(ctrlQ)
	s.see(9, "Save changes")
	s.keys("q") // not an answer
	s.keys("y")
	s.exits()
	s.file("xya")

	s = start(t, "a")
	s.keys("x", ctrlQ, "n")
	s.exits()
	s.file("a")
}

func TestQuitDoesNotLoseTextWhenSaveFails(t *testing.T) {
	s := start(t, "a")
	s.keys("x")
	s.see(0, "xa")
	os.Remove(s.path)
	os.Mkdir(s.path, 0o755)
	s.keys(ctrlQ, "y")
	s.see(9, "not a file")
	s.keys("z")
	s.see(0, "xza")
	s.keys(ctrlQ, "n")
	s.exits()
}

func TestReasonComesBeforePath(t *testing.T) {
	_, err := os.Open(filepath.Join(t.TempDir(), "gone"))
	if got := Describe(err); !strings.HasPrefix(got, "no such file") && runtime.GOOS != "windows" {
		t.Fatal(got)
	}
}

func TestSaveAsksBeforeOverwritingOutsideChange(t *testing.T) {
	s := start(t, "a")
	s.keys("x")
	s.see(0, "xa")
	os.WriteFile(s.path, []byte("someone else"), 0o644)
	s.keys(ctrlS)
	s.see(9, "changed on disk")
	s.keys("n")
	s.file("someone else")
	s.keys(ctrlS, "y")
	s.file("xa")
	s.keys(ctrlQ)
	s.exits()
}

func TestUnnamedTextAsksForAName(t *testing.T) {
	path := filepath.Join(t.TempDir(), "new.txt")
	s := start(t, "", func(ed *editor.Editor) { *ed = *editor.New(buffer.New("")) })
	s.keys("n", "hi", ctrlQ, "y") // n is New file on the start screen
	s.see(9, "Save as")
	s.keys(path, enter)
	s.exits()
	b, _ := os.ReadFile(path)
	eq(t, string(b), "hi")
}

func TestFindOpenAndCommandBar(t *testing.T) {
	s := start(t, "one\ntwo\nthree")
	s.keys(ctrlF)
	s.see(9, "Find:")
	s.keys("TWO", enter)
	s.keys("2")
	s.see(1, "2 2")
	s.keys(ctrlE)
	s.see(9, ">")
	s.keys("nope", enter)
	s.see(9, "unknown command: nope")
	s.keys(ctrlE, "undo", enter)
	s.see(1, "2 two")

	other := filepath.Join(filepath.Dir(s.path), "other.txt")
	os.WriteFile(other, []byte("other text"), 0o644)
	s.keys("x", ctrlO, other, enter)
	s.see(9, "Discard")
	s.keys("n")
	s.keys(ctrlO, other, enter, "y")
	s.see(0, "other text")
	s.keys(ctrlQ)
	s.exits()
}

func TestPasteIsOneUndoStepAndRunsNoKeys(t *testing.T) {
	s := start(t, "")
	s.keys("a", "\x1b[200~one\r\n\ttwo\rthree\x11\x1b[201~")
	s.see(2, "three")
	s.keys(ctrlS)
	s.file("aone\n\ttwo\nthree")
	s.keys(ctrlZ, ctrlS)
	s.file("a")
	s.keys(ctrlQ)
	s.exits()
}

func TestCopyReachesSystemClipboard(t *testing.T) {
	s := start(t, "line")
	s.see(0, "line")
	s.keys(ctrlC)
	s.wait("clipboard", func() bool { return string(s.term.Backend().GetClipboard()) == "line\n" })
	s.keys(ctrlV, ctrlS)
	s.file("line\nline")
	s.keys(ctrlQ)
	s.exits()
}

func TestMouseClickDragAndWheel(t *testing.T) {
	s := start(t, strings.Repeat("abcdef\n", 50))
	s.see(0, "1 abcdef")
	g := strings.Index(s.row(0), "abcdef")
	mouse := func(button, x, y int, end string) {
		s.keys("\x1b[<" + strconv.Itoa(button) + ";" + strconv.Itoa(x+1) + ";" + strconv.Itoa(y+1) + end)
	}
	mouse(0, g+2, 1, "M")
	mouse(32, g+4, 1, "M")
	mouse(0, g+4, 1, "m")
	s.keys("X")
	s.see(1, "abXef")
	mouse(65, 5, 5, "M")
	s.see(0, "4 abcdef")
	s.keys(ctrlZ, ctrlQ)
	s.exits()
}

func TestMacroRunsWithoutBlockingTyping(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses sh")
	}
	s := start(t, "", func(ed *editor.Editor) {
		ed.AddMacro(editor.Macro{Name: "slow", Steps: []editor.Step{{Shell: "sleep 0.7; echo finished"}, {Cmd: "save"}}})
		ed.AddMacro(editor.Macro{Name: "hang", Steps: []editor.Step{{Shell: "sleep 60"}}})
	})
	s.keys(ctrlE, "slow", enter)
	s.see(9, "running slow")
	s.keys("typed")
	s.see(0, "typed")
	s.see(9, "running slow")
	s.keys(ctrlE, "slow", enter)
	s.see(9, "already running")
	s.see(9, "slow: done")
	s.file("typed")

	s.keys(ctrlE, "hang", enter)
	s.see(9, "running hang")
	s.keys(esc)
	s.see(9, "hang stopped at step 1")

	s.keys(ctrlE, "hang", enter)
	s.see(9, "running hang")
	s.keys(ctrlQ) // quitting doesn't wait for it
	s.exits()
}

func (s *session) screen() string {
	var rows []string
	for y := range 10 {
		rows = append(rows, s.row(y))
	}
	return strings.Join(rows, "\n")
}

func TestCtrlSpaceShowsTheKeys(t *testing.T) {
	s := start(t, "")
	shown := func() bool { return strings.Contains(s.screen(), "╯") }
	s.keys("a", " ", "b", " ") // a plain space only types
	s.see(0, "a b ")
	eq(t, shown(), false)

	s.keys(ctrlSpace)
	s.wait("the box", shown)
	eq(t, strings.Contains(s.screen(), "CTRL+/: Comments"), true)
	eq(t, strings.HasSuffix(strings.TrimRight(s.row(8), " "), "╯"), true) // bottom right
	s.keys(ctrlSpace)                                                     // and again closes it
	s.wait("closed", func() bool { return !shown() })
	s.keys("\x1b[32;5u") // how newer terminals send it
	s.wait("the box", shown)

	// Arrows and the wheel scroll the box, not the text, and stop at its ends.
	s.keys("\x1b[B")
	s.wait("scrolled", func() bool { return !strings.Contains(s.screen(), "CTRL+/:") })
	s.keys("\x1b[A", "\x1b[A")
	s.wait("scrolled back", func() bool { return strings.Contains(s.screen(), "CTRL+/:") })
	s.keys("\x1b[<65;5;5M")
	s.wait("wheel", func() bool { return !strings.Contains(s.screen(), "CTRL+/:") })
	for range 20 {
		s.keys("\x1b[6~")
	}
	s.wait("the end", func() bool { return strings.Contains(s.screen(), "UP: Moves up one line.") })

	s.keys("c") // closes it and still types
	s.see(0, "a b c")
	s.wait("closed", func() bool { return !shown() })
	s.keys(" ", ctrlE, "show_keys", enter)
	s.wait("the box, from the top", func() bool { return strings.Contains(s.screen(), "CTRL+/:") })
	s.keys(esc)
	s.wait("closed", func() bool { return !shown() })
	s.keys(ctrlS)
	s.file("a b c ")
	s.keys(ctrlQ)
	s.exits()
}

func TestKeyBoxIsSmallAndFitsAnyScreen(t *testing.T) {
	ed := editor.New(buffer.New(""))
	ed.AddMacro(editor.Macro{Name: strings.Repeat("long😀", 30), Steps: []editor.Step{{Cmd: "save"}}})
	hints := ed.Hints()
	for w := range 130 {
		for h := range 50 {
			for _, top := range []int{0, 7, len(hints)} {
				rows := KeyBox(hints, top, w, h)
				if len(rows) > min(h, BoxRows+2) {
					t.Fatalf("%dx%d: %d rows", w, h, len(rows))
				}
				for _, r := range rows {
					if n := Width(r); n > min(w, BoxWidth) || n != Width(rows[0]) {
						t.Fatalf("%dx%d: row of %d in %q", w, h, n, rows)
					}
				}
			}
		}
	}
}

func TestGoToLineAndIndentKeys(t *testing.T) {
	s := start(t, "one\n\ttwo\nthree")
	s.keys("\x0c")
	s.see(9, "Go to line:")
	s.keys("2", enter, "\x1b[F", enter, "x")
	s.see(2, "3     x")
	s.keys(ctrlE, "goto 4", enter)
	s.see(9, "Ln 4, Col 1")
	s.keys("\t", "\x1b[Z")      // Tab, then Shift-Tab
	s.keys("\x1bf", "!", ctrlS) // how macOS terminals send Option-Right
	s.file("one\n\ttwo\n\tx\nthree!")
	s.keys(ctrlQ)
	s.exits()
}

func TestKeyViewer(t *testing.T) {
	old := ViewerTime
	ViewerTime = 400 * time.Millisecond
	defer func() { ViewerTime = old }()

	s := start(t, "a\nb\nc\nd\ne\nf\ng")
	s.keys("x", "\x1b[B") // typing and plain arrows aren't shortcuts
	s.see(1, "2 b")
	eq(t, strings.Contains(s.screen(), "╮"), false)

	s.keys(ctrlS)
	s.see(1, "CTRL+S: Saves the file.")
	eq(t, strings.HasSuffix(strings.TrimRight(s.row(0), " "), "╮"), true) // top right
	s.keys(ctrlZ, ctrlZ, "\x1bj")
	s.see(2, "CTRL+Z ×2: Undoes the last change.")
	s.see(3, "ALT+J: Not set.")
	s.keys(ctrlC) // only the last three stay
	s.see(3, "CTRL+C: ")
	s.see(1, "CTRL+Z ×2")
	s.wait("it goes away", func() bool { return !strings.Contains(s.screen(), "╮") })

	s.keys(ctrlF, "\x15") // Ctrl-U clears the prompt, so it isn't a shortcut here
	s.see(9, "Find:")
	s.see(1, "CTRL+F: Finds text.")
	eq(t, strings.Contains(s.screen(), "CTRL+U"), false)
	s.keys(esc, ctrlQ, "n")
	s.exits()
}

func TestKeyViewerCanBeTurnedOff(t *testing.T) {
	s := start(t, "a", func(ed *editor.Editor) { ed.Options.KeyViewer = false })
	s.keys(ctrlS)
	s.see(9, "saved")
	eq(t, strings.Contains(s.screen(), "╮"), false)
	s.keys(ctrlQ)
	s.exits()
}

func TestKeyViewerNeverCoversTheCursor(t *testing.T) {
	s := start(t, strings.Repeat("x", 90))
	s.keys("\x1b[F", ctrlS)
	s.see(9, "saved")
	eq(t, strings.Contains(s.screen(), "╮"), false)
	s.keys(ctrlQ)
	s.exits()
}

func TestCtrlBackspaceDeletesAWord(t *testing.T) {
	// The old code, the two newer ones, and Ctrl-W.
	for _, key := range []string{"\x08", "\x1b[127;5u", "\x1b[27;5;127~", "\x17"} {
		s := start(t, "")
		s.keys("one.two three", key, key, ctrlS)
		s.file("one.")
		s.keys("ab", "\x7f", ctrlS) // plain Backspace still takes one character
		s.file("one.a")
		s.keys(ctrlQ)
		s.exits()
	}
}

type fakeTty struct {
	tcell.Tty
	reads []string
}

func (f *fakeTty) Read(p []byte) (int, error) {
	n := copy(p, f.reads[0])
	f.reads = f.reads[1:]
	return n, nil
}

func TestKeyTtyKeepsWhatDoesNotFit(t *testing.T) {
	tty := &KeyTty{Tty: &fakeTty{reads: []string{"a\x08\x08b", "c"}}}
	got, p := "", make([]byte, 5)
	for !strings.HasSuffix(got, "c") {
		n, err := tty.Read(p)
		eq(t, err, nil)
		got += string(p[:n])
	}
	eq(t, got, "a\x1b[127;5u\x1b[127;5ubc")
}

// matched counts the cells of a row drawn in the match colour.
func (s *session) matched(y int) (n int) {
	want := Themes["dark"].Match.GetBackground().Hex()
	for x := range 100 {
		if s.term.GetCell(vt.Coord{X: vt.Col(x), Y: vt.Row(y)}).S.Bg().Hex() == want {
			n++
		}
	}
	return n
}

func TestFindMarksEveryMatch(t *testing.T) {
	s := start(t, "foo foo\nFoo")
	s.keys(ctrlF, "foo", enter)
	s.see(9, "match 1 of 3")
	s.wait("marks", func() bool { return s.matched(0) == 3 && s.matched(1) == 3 }) // the current one is selected
	s.keys(esc)
	s.wait("no marks", func() bool { return s.matched(0)+s.matched(1) == 0 })
	s.keys(ctrlQ)
	s.exits()
}

func TestReplacePrompts(t *testing.T) {
	const ctrlR = "\x12"
	s := start(t, "one two one two one")
	s.keys(ctrlR, "one", enter)
	s.see(9, "Replace one with:")
	s.keys("1", enter)
	s.see(9, "y yes")
	s.keys("x", "n", "y") // x isn't an answer
	s.see(0, "one two 1 two one")
	s.keys(esc)
	s.see(9, "replaced 1")
	s.keys(ctrlR, "\x15two", enter, "2", enter, "a")
	s.see(9, "replaced 2")
	s.keys(ctrlS)
	s.file("one 2 1 2 one")
	s.keys(ctrlR, "\x15gone", enter, "x", enter)
	s.see(9, "not found")
	s.keys(ctrlR, "\x15one", enter, enter, "y", "y") // with nothing, which deletes
	s.see(9, "replaced 2")
	s.keys(ctrlS)
	s.file(" 2 1 2 ")
	s.keys(ctrlQ)
	s.exits()
}

func TestHighlighting(t *testing.T) {
	asGo := func(ed *editor.Editor) {
		if err := ed.Buf.SaveAs(filepath.Join(t.TempDir(), "a.go"), true); err != nil {
			t.Fatal(err)
		}
	}
	on := func(ed *editor.Editor) {
		asGo(ed)
		ed.Options.Highlight = map[string][]string{"Go": syntax.Groups}
	}
	colour := func(s *session, x, y int) int32 {
		return s.term.GetCell(vt.Coord{X: vt.Col(x), Y: vt.Row(y)}).S.Fg().Hex()
	}
	th := Themes["dark"]
	plain, keyword, comment := th.Text.GetForeground().Hex(), th.Code["keywords"].Hex(), th.Code["comments"].Hex()

	s := start(t, "\treturn x\nreturn y", asGo) // off by default
	s.see(1, "return y")
	eq(t, colour(s, 5, 1), plain)
	s.keys(ctrlQ)
	s.exits()

	s = start(t, "\treturn x\nreturn y", on)
	s.wait("keywords", func() bool { return colour(s, 9, 0) == keyword && colour(s, 5, 1) == keyword })
	eq(t, colour(s, 16, 0), plain) // x
	s.keys("/*")                   // reaches the lines below
	s.wait("comment", func() bool { return colour(s, 5, 1) == comment })
	s.keys(ctrlZ)
	s.wait("no comment", func() bool { return colour(s, 5, 1) == keyword })
	s.keys(ctrlF, "return", enter) // marked text keeps its plain colour
	s.wait("a match", func() bool { return s.matched(1) == 6 && colour(s, 5, 1) == plain })
	s.keys(ctrlQ)
	s.exits()
}

func TestCtrlSlashComments(t *testing.T) {
	s := start(t, "a", func(ed *editor.Editor) {
		if err := ed.Buf.SaveAs(filepath.Join(t.TempDir(), "a.go"), true); err != nil {
			t.Fatal(err)
		}
	})
	for _, key := range []string{"\x1f", "\x1b[47;5u", "\x1b/"} {
		s.keys(key)
		s.wait("a comment", func() bool { return strings.HasPrefix(s.row(0), "   1 // a") })
		s.keys(key)
		s.wait("no comment", func() bool { return strings.HasPrefix(s.row(0), "   1 a") })
	}
	s.keys(ctrlQ, "n")
	s.exits()
}

func TestBracketsAreMarked(t *testing.T) {
	s := start(t, "(a)")
	marked := func(x int) bool {
		return s.term.GetCell(vt.Coord{X: vt.Col(x), Y: 0}).S.Attr()&vt.Bold != 0
	}
	s.wait("both brackets", func() bool { return marked(5) && !marked(6) && marked(7) })
	s.keys("x")
	s.keys("\x1b[F", "y")
	s.wait("none", func() bool { return !marked(6) && !marked(8) })
	s.keys(ctrlQ, "n")
	s.exits()
}

func TestTinyAndResizedScreens(t *testing.T) {
	s := start(t, "hello\nworld")
	s.see(0, "hello")
	for _, size := range []vt.Coord{{X: 1, Y: 1}, {X: 3, Y: 2}, {X: 60, Y: 10}} {
		s.term.SetSize(size)
		s.keys("\x1b[B", "\x1b[A")
		time.Sleep(20 * time.Millisecond)
	}
	s.see(1, "world")
	s.keys(ctrlQ)
	s.exits()
}

func TestSaveAsAsksBeforeOverwriting(t *testing.T) {
	// Long, as the question has to fit whatever the path is.
	taken := filepath.Join(t.TempDir(), strings.Repeat("long", 30))
	os.WriteFile(taken, []byte("keep me"), 0o644)
	s := start(t, "mine")
	s.see(0, "mine")
	s.keys(ctrlE, "save "+taken, enter)
	s.see(9, "Overwrite it? (y/n, Esc cancels)")
	s.keys("n")
	s.wait("the question goes away", func() bool { return !strings.Contains(s.row(9), "Overwrite it?") })
	b, _ := os.ReadFile(taken)
	eq(t, string(b), "keep me")
	s.keys(ctrlE, "save "+taken, enter)
	s.see(9, "Overwrite it?")
	s.keys("y")
	s.see(9, "saved")
	b, _ = os.ReadFile(taken)
	eq(t, string(b), "mine")
	s.keys(ctrlQ)
	s.exits()
}

func TestEmptyPasteKeepsTheSelection(t *testing.T) {
	s := start(t, "hello")
	s.see(0, "hello")
	s.keys("\x01", "\x1b[200~\x1b[201~", ctrlS)
	s.see(9, "saved")
	s.file("hello")
	s.keys(ctrlQ)
	s.exits()
}

func TestBigPasteIsQuick(t *testing.T) {
	s := start(t, "old")
	s.see(0, "old")
	text := strings.Repeat("some words to paste, ok\n", 8_000)
	begin := time.Now()
	s.keys("\x1b[200~"+strings.ReplaceAll(text, "\n", "\r")+"\x1b[201~", ctrlS)
	s.wait("the paste is saved", func() bool { b, _ := os.ReadFile(s.path); return string(b) == text+"old" })
	if took := time.Since(begin); took > 3*time.Second {
		t.Fatalf("took %v", took)
	}
	s.keys(ctrlQ)
	s.exits()
}
