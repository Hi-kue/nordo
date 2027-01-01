// Command nordo is a single-file text editor configured in Lua.
package main

import (
	"fmt"
	"os"
	"runtime/debug"
	"time"

	"github.com/Hi-kue/nordo/internal/buffer"
	"github.com/Hi-kue/nordo/internal/cli"
	"github.com/Hi-kue/nordo/internal/config"
	"github.com/Hi-kue/nordo/internal/editor"
	"github.com/Hi-kue/nordo/internal/tui"
)

func main() {
	mode, file, err := cli.ParseArgs(os.Args[1:])
	if err != nil {
		fmt.Fprintf(os.Stderr, "nordo: %v\n\n%s", err, cli.Usage)
		os.Exit(2)
	}
	switch mode {
	case "help":
		fmt.Print(cli.Usage)
		return
	// TODO(gui): bring this back once the GUI editor is built.
	// case "gui":
	// 	fmt.Fprintln(os.Stderr, "GUI mode is not built yet (phase 2)")
	// 	os.Exit(2)
	case "version":
		build, _ := debug.ReadBuildInfo()
		version, commit := tui.BuildLabel(build)
		fmt.Printf("Nordo %s, build %s\n", version, commit)
		return
	case "config":
		file = config.DefaultPath()
		err = config.Create(file)
	case "themes":
		file = config.ThemesDir()
		err = os.MkdirAll(file, 0o755)
	}
	if err == nil {
		err = edit(file)
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "nordo: %v\n", err)
		os.Exit(1)
	}
}

func edit(file string) error {
	if info, err := os.Stat(file); err == nil && info.IsDir() { // a project
		if err := os.Chdir(file); err != nil {
			return err
		}
		file = ""
	}
	buf := buffer.New("")
	if file != "" {
		var err error
		if buf, err = buffer.Open(file); err != nil {
			return err
		}
	}
	ed := editor.New(buf)

	// Problems here are worth a message, but never a reason not to open.
	cfg, warn := config.LoadOrDefault(config.DefaultPath())
	attach := cfg.Attach(ed)
	project := config.FollowProjects(ed, config.DefaultPath())
	config.ReloadOnSave(ed, config.DefaultPath())
	clean := editor.CleanLogsIfDue(ed.LogDir, ed.Options.LogKeep, time.Now())
	for _, err := range []error{clean, project, attach, warn} {
		if err != nil {
			ed.Message = err.Error()
		}
	}
	return tui.Run(ed)
}
