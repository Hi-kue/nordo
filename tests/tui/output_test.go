package tui_test

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/Hi-kue/nordo/internal/editor"
	. "github.com/Hi-kue/nordo/internal/tui"
)

func needsSh(t *testing.T) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("uses sh")
	}
}

func TestRunShellCommand(t *testing.T) {
	needsSh(t)
	s := start(t, "one\ntwo")
	s.keys(ctrlE, "$ echo 'Hello World!'", enter)
	s.see(8, "Hello World!") // right above the status bar
	s.see(7, "$ echo 'Hello World!' | done")
	s.keys("x") // typing goes on, with the output still there
	s.see(0, "xone")
	s.see(8, "Hello World!")
	s.keys(ctrlE, "$", enter) // the same again
	s.see(7, "unsaved changes")
	s.keys(esc)
	s.wait("closed", func() bool { return !strings.Contains(s.screen(), "Hello") })

	s.keys(ctrlE, "$echo oops >&2; exit 3", enter)
	s.see(7, "exit status 3")
	s.see(8, "oops")
	s.keys(ctrlE, "$true", enter)
	s.see(8, "(no output)")
	s.keys(esc, ctrlS)
	s.file("xone\ntwo")
	s.keys(ctrlQ)
	s.exits()
}

func TestOutputScrollsAndKeepsTheCursorInSight(t *testing.T) {
	needsSh(t)
	s := start(t, strings.Repeat("line\n", 8)+"last")
	s.keys("\x1b[1;5F") // Ctrl-End
	s.keys(ctrlE, `$i=1; while [ $i -le 30 ]; do printf "\033[31mn$i\033[0m\tx\n"; i=$((i+1)); done`, enter)
	s.see(8, " n30    x") // it opens at the end, without the colour codes
	s.see(3, "last")
	s.keys("\x1b[5~") // PageUp
	s.see(8, " n26")
	for range 20 {
		s.keys("\x1b[5~")
	}
	s.see(5, " n1 ")
	s.keys("\x1b[6~")
	s.see(5, " n5 ")
	s.keys("\x1b[<64;5;8M") // the wheel, over the output
	s.see(5, " n2 ")
	s.keys(esc)
	s.wait("closed", func() bool { return !strings.Contains(s.screen(), " n2 ") })
	s.see(3, "last")
	s.keys(ctrlQ)
	s.exits()
}

func TestStopShellCommand(t *testing.T) {
	needsSh(t)
	s := start(t, "")
	s.keys(ctrlE, "$", enter)
	s.see(9, "type a shell command")
	s.keys(ctrlE, "$echo started; sleep 60", enter)
	s.see(9, "Esc stops it")
	s.keys(ctrlE, "$echo two", enter)
	s.see(9, "already running")
	s.keys(esc)
	s.see(8, "started")
	s.see(7, "stopped")
	s.keys(ctrlE, "$sleep 60", enter)
	s.see(9, "Esc stops it")
	s.keys(ctrlQ)
	s.exits()
}

func TestMacrosCannotUseTheDollarPrompt(t *testing.T) {
	path := filepath.Join(t.TempDir(), "made")
	s := start(t, "", func(ed *editor.Editor) {
		if ed.Run("$touch "+path) == nil {
			t.Error("Run took a shell command")
		}
	})
	s.keys(ctrlQ)
	s.exits()
	if _, err := os.Stat(path); err == nil {
		t.Error("it ran")
	}
}

func TestTailKeepsTheEnd(t *testing.T) {
	var w Tail
	for range 3 * MaxOutput / 10 {
		w.Write([]byte("123456789\n"))
	}
	w.Write([]byte("end"))
	if n := len(w.String()); n > MaxOutput || n < MaxOutput/2 {
		t.Errorf("kept %d bytes", n)
	}
	if !strings.HasPrefix(w.String(), "123456789\n") || !strings.HasSuffix(w.String(), "\nend") {
		t.Error("cut in the wrong place")
	}
}

func TestWrap(t *testing.T) {
	eq(t, strings.Join(Wrap("abcdef\n\n日本語x\r\n10%\r100%\n", 4), "|"), "abcd|ef||日本|語x|100%")
}
