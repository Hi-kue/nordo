//go:build !unix

package tui

import "github.com/gdamore/tcell/v3"

func newScreen() (tcell.Screen, error) { return tcell.NewScreen() }
