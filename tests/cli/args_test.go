package cli_test

import (
	"strings"
	"testing"

	. "github.com/Hi-kue/nordo/internal/cli"
)

func TestParseArgs(t *testing.T) {
	for _, c := range []struct{ args, mode, file, err string }{
		{"", "tedit", "", ""},
		{"a.txt", "tedit", "a.txt", ""},
		{"--as-tedit a.txt", "tedit", "a.txt", ""},
		{"-as-tedit", "tedit", "", ""},
		{"a.txt --as-tedit", "tedit", "a.txt", ""},
		// TODO(gui): bring these back once the GUI editor is built.
		// {"--as-gui a.txt", "gui", "a.txt", ""},
		// {"a.txt --as-gui", "gui", "a.txt", ""},
		// {"--as-gui --as-tedit", "", "", "one of"},
		{"--as-gui", "", "", "unknown flag --as-gui"},
		{"--help", "help", "", ""},
		{"-- --odd", "tedit", "--odd", ""},
		{"--version", "version", "", ""},
		{"--version a.txt", "version", "", ""},
		{"--config", "config", "", ""},
		{"-config", "config", "", ""},
		{"--themes", "themes", "", ""},
		{"-- --config", "tedit", "--config", ""},
		{"--config --themes", "", "", "one of"},
		{"--as-tedit --config", "", "", "one of"},
		{"--config a.txt", "", "", "--config doesn't take a file"},
		{"a.txt --themes", "", "", "--themes doesn't take a file"},
		{"--wat", "", "", "--wat"},
		{"a b", "", "", "one file"},
	} {
		mode, file, err := ParseArgs(strings.Fields(c.args))
		if c.err != "" {
			if err == nil || !strings.Contains(err.Error(), c.err) {
				t.Errorf("%q: error %v, want %q", c.args, err, c.err)
			}
			continue
		}
		if err != nil || mode != c.mode || file != c.file {
			t.Errorf("%q: got %q %q %v", c.args, mode, file, err)
		}
	}
}
