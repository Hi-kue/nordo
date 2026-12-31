package tui

import (
	"bytes"

	"github.com/gdamore/tcell/v3"
)

// KeyTty lets tcell see Ctrl-Backspace on terminals that send the old code
// for it, which tcell would report as a plain Backspace. It swaps the code for
// the one that newer terminals send.
//
// shortcut: a few old terminals send this code for Backspace itself. There,
// set ["ctrl-backspace"] = "backspace" in the config.
type KeyTty struct {
	tcell.Tty
	pending []byte
}

func (t *KeyTty) Read(p []byte) (int, error) {
	if len(t.pending) == 0 {
		n, err := t.Tty.Read(p)
		if err != nil || bytes.IndexByte(p[:n], '\b') < 0 {
			return n, err
		}
		t.pending = bytes.ReplaceAll(p[:n], []byte("\b"), []byte("\x1b[127;5u"))
	}
	n := copy(p, t.pending)
	t.pending = t.pending[n:]
	return n, nil
}
