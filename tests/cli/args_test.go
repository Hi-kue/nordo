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
		{"--as-gui a.txt", "gui", "a.txt", ""},
		{"a.txt --as-gui", "gui", "a.txt", ""},
		{"--help", "help", "", ""},
		{"-- --odd", "tedit", "--odd", ""},
		{"--as-gui --as-tedit", "", "", "one of"},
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
