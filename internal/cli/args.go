// Package cli reads the command line.
package cli

import (
	"errors"
	"fmt"
	"strings"
)

// Usage is what --help prints.
const Usage = `Nordo, a text editor for the terminal.

Usage: nordo [--as-tedit | --as-gui] [file]

  --as-tedit   open the terminal editor (the default)
  --as-gui     open the GUI editor (not built yet)
  --help       show this message
`

// ParseArgs reads the command line. The flag package would stop at the file
// name and miss a flag after it.
func ParseArgs(args []string) (mode, file string, err error) {
	var files []string
	for i, arg := range args {
		if arg == "--" {
			files = append(files, args[i+1:]...)
			break
		}
		if !strings.HasPrefix(arg, "-") {
			files = append(files, arg)
			continue
		}
		var want string
		switch strings.TrimLeft(arg, "-") {
		case "as-tedit":
			want = "tedit"
		case "as-gui":
			want = "gui"
		case "help", "h":
			return "help", "", nil
		default:
			return "", "", fmt.Errorf("unknown flag %s", arg)
		}
		if mode != "" && mode != want {
			return "", "", errors.New("use only one of --as-tedit and --as-gui")
		}
		mode = want
	}
	if len(files) > 1 {
		return "", "", errors.New("Nordo edits one file at a time")
	}
	if len(files) == 1 {
		file = files[0]
	}
	if mode == "" {
		mode = "tedit"
	}
	return mode, file, nil
}
