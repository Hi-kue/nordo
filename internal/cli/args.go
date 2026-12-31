// Package cli reads the command line.
package cli

import (
	"errors"
	"fmt"
	"strings"
)

// Usage is what --help prints.
const Usage = `Nordo, a minimalist text editor with the spirit of Micro.

Usage: nordo [--as-tedit] [file]

  --as-tedit   Open the terminal editor (the default).
  --help       Show this help message to Nordo users.
  --version    Show the current version of this Nordo installation.
  --config     Open the config file for Nordo '~/.config/nordo/nordo.cfg.lua'
  --themes     Open the theme folder for Nordo '~/.config/nordo/themes'
`

// TODO(gui): add this line to Usage once the GUI editor is built.
//   --as-gui     Open the GUI editor.

// ParseArgs reads the command line. The mode is "tedit", "config", "themes",
// "version" or "help"; only "tedit" comes with a file. The flag package would
// stop at the file name and miss a flag after it.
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
		// TODO(gui): bring this back once the GUI editor is built.
		// case "as-gui":
		// 	want = "gui"
		case "config":
			want = "config"
		case "themes":
			want = "themes"
		case "version":
			return "version", "", nil
		case "help", "h":
			return "help", "", nil
		default:
			return "", "", fmt.Errorf("unknown flag %s", arg)
		}
		if mode != "" && mode != want {
			return "", "", errors.New("use only one of --as-tedit, --config and --themes")
		}
		mode = want
	}
	if len(files) > 0 && (mode == "config" || mode == "themes") {
		return "", "", fmt.Errorf("--%s doesn't take a file", mode)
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
