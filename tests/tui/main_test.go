package tui_test

import (
	"os"
	"testing"
)

// TestMain keeps every test away from the real home folder.
func TestMain(m *testing.M) {
	home, err := os.MkdirTemp("", "nordo-home")
	if err != nil {
		panic(err)
	}
	os.Setenv("HOME", home)
	os.Setenv("USERPROFILE", home) // Windows
	code := m.Run()
	os.RemoveAll(home)
	os.Exit(code)
}
