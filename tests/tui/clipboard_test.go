package tui_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	. "github.com/Hi-kue/nordo/internal/tui"
)

// fakeClipboard is a file, so that tests leave the real clipboard alone.
func fakeClipboard(t *testing.T) (Clipboard, string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("uses sh")
	}
	path := filepath.Join(t.TempDir(), "clip")
	return Clipboard{
		Copy:  []string{"sh", "-c", "cat > '" + path + "'"},
		Paste: []string{"cat", path},
	}, path
}

func TestCopyAndPasteWithOtherApps(t *testing.T) {
	clip, path := fakeClipboard(t)
	s := startWith(t, clip, "héllo 😀")
	s.keys(ctrlC)
	s.wait("copied", func() bool { b, _ := os.ReadFile(path); return string(b) == "héllo 😀\n" })
	eq(t, string(s.term.Backend().GetClipboard()), "") // the terminal wasn't needed

	os.WriteFile(path, []byte("from elsewhere\r\nßé"), 0o644)
	s.keys("\x01", ctrlV, ctrlS)
	s.file("from elsewhere\nßé")

	s.keys(ctrlF, "\x15", ctrlV) // into a prompt, as one line
	s.see(9, "Find: from elsewhere")
	s.keys(esc, ctrlQ)
	s.exits()
}

func TestBrokenClipboardToolFallsBack(t *testing.T) {
	s := startWith(t, Clipboard{Copy: []string{"false"}, Paste: []string{"no-such-tool"}}, "line")
	s.keys(ctrlC)
	s.wait("terminal clipboard", func() bool { return string(s.term.Backend().GetClipboard()) == "line\n" })
	s.keys(ctrlV, ctrlS)
	s.file("line\nline")
	s.keys(ctrlQ)
	s.exits()
}

func TestHungClipboardToolGivesUp(t *testing.T) {
	old := ClipboardTimeout
	ClipboardTimeout = 100 * time.Millisecond
	defer func() { ClipboardTimeout = old }()
	start := time.Now()
	_, ok := Clipboard{Paste: []string{"sleep", "5"}}.Read()
	eq(t, ok, false)
	if time.Since(start) > 2*time.Second {
		t.Fatal("waited too long")
	}
}

func TestFindClipboard(t *testing.T) {
	for _, c := range []struct{ goos, env, tools, want string }{
		{"darwin", "", "pbcopy pbpaste", "pbcopy"},
		{"darwin", "SSH_CONNECTION", "pbcopy pbpaste", ""}, // that would be the wrong computer
		{"linux", "WAYLAND_DISPLAY DISPLAY", "wl-copy wl-paste xclip", "wl-copy"},
		{"linux", "WAYLAND_DISPLAY DISPLAY", "xclip", "xclip"},
		{"linux", "DISPLAY", "wl-copy wl-paste xsel", "xsel"},
		{"linux", "", "xclip", ""},
		{"windows", "", "powershell", "powershell"},
	} {
		has := func(list string) func(string) bool {
			return func(s string) bool { return slices.Contains(strings.Fields(list), s) }
		}
		got := ""
		if clip := FindClipboard(c.goos, has(c.env), has(c.tools)); len(clip.Copy) > 0 {
			got = clip.Copy[0]
		}
		if got != c.want {
			t.Errorf("%+v: got %q", c, got)
		}
	}
}

// The ruler pasteboard is one that nobody uses.
func TestMacClipboardKeepsUnicode(t *testing.T) {
	if _, err := exec.LookPath("pbcopy"); err != nil {
		t.Skip("needs macOS")
	}
	t.Setenv("LANG", "")
	t.Setenv("LC_ALL", "C")
	clip := FindClipboard("darwin", func(string) bool { return false }, func(string) bool { return true })
	clip.Copy = append(clip.Copy, "-pboard", "ruler")
	clip.Paste = append(clip.Paste, "-pboard", "ruler")
	eq(t, clip.Write("héllo 😀 日本\n"), true)
	got, ok := clip.Read()
	eq(t, ok, true)
	eq(t, got, "héllo 😀 日本\n")
}
