package tui_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v3/vt"

	"github.com/Hi-kue/nordo/internal/config"
	"github.com/Hi-kue/nordo/internal/editor"
)

const ctrlT, down, up = "\x14", "\x1b[B", "\x1b[A"

// withTheme writes a config and a theme called Sea, and uses the config.
func withTheme(t *testing.T, cfg string) func(*editor.Editor) {
	t.Helper()
	os.MkdirAll(config.ThemesDir(), 0o755)
	os.WriteFile(filepath.Join(config.ThemesDir(), "sea.json"), []byte(`{ "name": "Sea", "colors": { "background": "#010203" } }`), 0o644)
	t.Cleanup(func() { os.RemoveAll(filepath.Dir(config.DefaultPath())) })
	if cfg != "" {
		os.WriteFile(config.DefaultPath(), []byte(cfg), 0o644)
	}
	return func(ed *editor.Editor) {
		c, warn := config.LoadOrDefault(config.DefaultPath())
		eq(t, warn, nil)
		eq(t, c.Attach(ed), nil)
		config.ReloadOnSave(ed, config.DefaultPath())
	}
}

func (s *session) config(want string) {
	s.t.Helper()
	s.wait("config has "+want, func() bool {
		b, _ := os.ReadFile(config.DefaultPath())
		return strings.Contains(string(b), want)
	})
}

func (s *session) background(want int32) {
	s.t.Helper()
	s.wait("background", func() bool { return s.term.GetCell(vt.Coord{X: 50, Y: 2}).S.Bg().Hex() == want })
}

func TestPickTheme(t *testing.T) {
	s := start(t, "text", withTheme(t, "return { options = { theme = \"light\" } } -- mine\n"))
	s.background(0xfafafa)
	s.keys(ctrlT, down)
	s.see(9, "Theme")
	s.see(7, "Sea")
	s.background(0x010203) // shown before it is kept
	s.keys("x", esc)
	s.background(0xfafafa)
	s.config(`"light"`)
	s.keys(ctrlT, up, up, enter) // round from the first to the last
	s.see(9, "saved in")
	s.background(0x010203)
	s.config("return { options = { theme = \"Sea\" } } -- mine\n")
	s.see(0, "1 text")
	s.keys(ctrlQ)
	s.exits()
}

func TestPickThemeMakesAConfig(t *testing.T) {
	s := start(t, "text", withTheme(t, ""))
	s.keys(ctrlT, down, enter)
	s.see(9, "saved in")
	s.background(0xfafafa)
	s.config(`theme = "Light"`)
	s.keys(ctrlQ)
	s.exits()
}

func TestPickThemeWhileEditingTheConfig(t *testing.T) {
	s := start(t, "text", withTheme(t, `return { options = { theme = "dark" } }`))
	s.keys(ctrlE, "open_config", enter)
	s.see(0, `theme = "dark"`)
	s.keys(ctrlT, down, enter)
	s.see(0, `theme = "Light"`)
	s.see(9, "saved")
	s.config(`"Light"`)

	s.keys("  ", ctrlT, down, enter) // other changes aren't saved for them
	s.see(9, "save the config to keep it")
	s.see(0, `theme = "Sea"`)
	s.config(`"Light"`)
	s.keys(ctrlQ, "n")
	s.exits()
}
