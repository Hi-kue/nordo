package tui

import (
	"context"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"
)

// ClipboardTimeout keeps a stuck clipboard tool from freezing the editor.
var ClipboardTimeout = 2 * time.Second

// Clipboard is the pair of commands that reach the computer's Clipboard. It
// is empty if there are none.
type Clipboard struct{ Copy, Paste []string }

func systemClipboard() Clipboard {
	return FindClipboard(runtime.GOOS,
		func(name string) bool { return os.Getenv(name) != "" },
		func(tool string) bool { _, err := exec.LookPath(tool); return err == nil })
}

func FindClipboard(goos string, env, installed func(string) bool) Clipboard {
	switch {
	case env("SSH_CONNECTION"):
		// The tools would reach the other computer's clipboard. The terminal
		// knows the right one.
		return Clipboard{}
	case goos == "darwin":
		return Clipboard{[]string{"pbcopy"}, []string{"pbpaste"}}
	case goos == "windows":
		// shortcut: starting PowerShell takes a moment; call the Windows API
		// if that is too slow.
		ps := []string{"powershell", "-NoProfile", "-NonInteractive", "-Command"}
		return Clipboard{
			append(ps[:4:4], "[Console]::InputEncoding=[Text.Encoding]::UTF8; Set-Clipboard -Value ([Console]::In.ReadToEnd())"),
			append(ps[:4:4], "[Console]::OutputEncoding=[Text.Encoding]::UTF8; [Console]::Out.Write((Get-Clipboard -Raw))"),
		}
	case env("WAYLAND_DISPLAY") && installed("wl-copy") && installed("wl-paste"):
		return Clipboard{[]string{"wl-copy"}, []string{"wl-paste", "--no-newline"}}
	case env("DISPLAY") && installed("xclip"):
		return Clipboard{[]string{"xclip", "-selection", "clipboard", "-in"}, []string{"xclip", "-selection", "clipboard", "-out"}}
	case env("DISPLAY") && installed("xsel"):
		return Clipboard{[]string{"xsel", "--clipboard", "--input"}, []string{"xsel", "--clipboard", "--output"}}
	}
	return Clipboard{}
}

func (c Clipboard) Write(text string) bool {
	_, ok := runTool(c.Copy, text)
	return ok
}

func (c Clipboard) Read() (string, bool) { return runTool(c.Paste, "") }

func runTool(args []string, input string) (string, bool) {
	if len(args) == 0 {
		return "", false
	}
	ctx, cancel := context.WithTimeout(context.Background(), ClipboardTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, args[0], args[1:]...)
	cmd.Stdin = strings.NewReader(input)
	// The Mac tools mangle accents and emoji unless told to use UTF-8.
	cmd.Env = append(os.Environ(), "LC_ALL=en_US.UTF-8")
	// Copying tools on Linux stay running to serve the text, so don't wait
	// for them to close their output.
	cmd.WaitDelay = 100 * time.Millisecond
	if input != "" {
		return "", cmd.Run() == nil
	}
	out, err := cmd.Output()
	return string(out), err == nil
}
