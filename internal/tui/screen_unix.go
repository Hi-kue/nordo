//go:build unix

package tui

import "github.com/gdamore/tcell/v3"

func newScreen() (tcell.Screen, error) {
	tty, err := tcell.NewDevTty()
	if err != nil {
		return nil, err
	}
	return tcell.NewTerminfoScreenFromTty(&keyTty{Tty: tty})
}
