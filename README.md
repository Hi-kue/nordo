[![Go](https://img.shields.io/badge/-Go_1.27-black?style=flat&logo=go&logoColor=00ADD8)](https://go.dev/)
[![Lua](https://img.shields.io/badge/-Lua_5.1-black?style=flat&logo=lua&logoColor=2C9CDB)](https://github.com/yuin/gopher-lua)
[![tcell](https://img.shields.io/badge/-tcell-black?style=flat)](https://github.com/gdamore/tcell)
[![MyGo](https://img.shields.io/badge/-MyGo-black?style=flat)](https://github.com/egoist/mygo)

<!--Nordo Logo (Ascii)-->

<img src=".github/assets/nordo-logo-ascii.svg" alt="Nordo Logo" width="180">

# Nordo

> The minimal, configure-once text editor.

<!--TODO(gui): > The minimal, configure-once, hybrid text editor.-->

Nordo is a single-file text editor in the spirit of [micro](https://github.com/micro-editor/micro).
There are no modes to learn: Ctrl-S saves and Ctrl-Q quits. It runs in your terminal.

<!--TODO(gui): It is a hybrid, so the same editor can run in your terminal or in its own window,
whichever you want to use for the day.-->

You shape all of it from one Lua file, `~/.config/nordo/nordo.cfg.lua`.

## Table of Contents

- [What Nordo Wants to Be](#what-nordo-wants-to-be)
- [How do I Run Nordo?](#how-do-i-run-nordo)
- [Configuration](#configuration)
- [Default Keys](#default-keys)
- [Built With](#built-with)
- [Platforms](#platforms)
- [Project Structure](#project-structure)
- [Roadmap](#roadmap)
- [Contributing](#contributing)
- [License](#license)

## What Nordo Wants to Be

- **A daily driver:** a sensible editor you can open and use straight away, without setting anything up
  first. It contains defaults that are found to be the most productive for users, and allows users to
  build ontop of them with minimal overhead.
- **Stylish:** as approachable as micro in the terminal.
  <!--TODO(gui): Stylish in both forms: with a good-looking window when you want one, or when you want
                  to try something new.-->
- **Yours to extend:** options, keys, hooks, macros and plugins all start from one config file.
- **Easy to read:** the code stays simple, because Nordo is also a way to learn how text editors work.

Nordo is currently designed to be able to edit a single file at a time. Other features like splits, tabs,
and multi window layouts are all future scoped changes that will happen iterativley as I work on
more changes later down the line.

## How do I Run Nordo?

| Command                     | What it Opens                                               |
| --------------------------- | ----------------------------------------------------------- |
| `nordo`                     | The start screen.                                           |
| `nordo my-project`          | The start screen, in that folder.                           |
| `nordo file.txt`            | The terminal editor, the default.                           |
| `nordo --as-tedit file.txt` | The terminal editor, by name.                               |
| `nordo --config`            | Your config file, created if needed.                        |
| `nordo --themes`            | The start screen, in your themes folder, created if needed. |

`nordo --version` prints the version and build, and `nordo --help` lists the flags.

<!--TODO(gui):
| `nordo --as-gui file.txt`   | The GUI editor, in its own window. |

Both the GUI and the terminal editor share the same config file, you pick the one you want to start
with through `--as-tedit` and `--as-gui` flags before passing on the file or `.`.
-->

### Start Screen

Without a file, Nordo shows a menu: new file, open a file, open a project, edit the config, and your recent
files. Below the logo it shows the version, build, date and time, and the folder with its git branch.
Press the key beside a line, click it, or use the arrows and Enter. Shortcuts such as Ctrl-E work too.

Opening a project makes Nordo work in that folder, so file names and `$` commands start from there. Set
`dashboard = false` in `options` to start with an empty file instead.

## Configuration

[`defaults/nordo.cfg.lua`](defaults/nordo.cfg.lua) shows every option, with what it does. "Edit the config"
on the start screen, or `open_config` in the command bar, creates your own copy at
`~/.config/nordo/nordo.cfg.lua` if you don't have one, and opens it. Changes apply
as soon as you save it in Nordo. If the config has a mistake, Nordo says so and keeps the settings it had.

`nordo.cfg.lua` returns one table with five sections:

| Section     | What it holds                                                 |
| ----------- | ------------------------------------------------------------- |
| `options`   | Settings such as tab size, theme and auto-indent.             |
| `keys`      | Key bindings. Each runs a command, a macro or a Lua function. |
| `functions` | Hooks that run after you save, change text or quit.           |
| `macros`    | Aliases that run a chain of steps under one name.             |
| `plugins`   | Local plugin folders, each with its own `init.lua`.           |

```lua
return {
  options = { tabsize = 4, theme = "dark", line_numbers = true },

  keys = {
    ["ctrl-d"] = "duplicate_line",
    ["ctrl-p"] = function() nordo.message("hello") end,
    ["alt-m"]  = "clean-up",
  },

  functions = {
    on = {
      save = function(buf) nordo.message("saved " .. buf.path) end,
    },
  },

  macros = {
    ["clean-up"] = {
      trace = "logs",
      "save",
      "$make clean",
      "$./scripts/lint.sh",
    },
  },

  plugins = { { dir = "~/nordo/plugins/", enabled = true } },
}
```

If the file is missing, Nordo uses its defaults. If it has a mistake, Nordo shows the error and still
opens with the defaults.

### Colours

`theme` picks `"dark"`, `"light"` or a theme of your own. To change some of its colours, list them in `colors`:

```lua
options = {
  theme = "dark",
  colors = { background = "#101014", strings = "#a5d680" },
},
```

The names are `background`, `text`, `current_line`, `selection`, `match`, `line_numbers`, `status_bar` and
`accent`, plus the kinds of code from Syntax Highlighting above.

Press Ctrl-T, or run `pick_theme`, to pick a theme from a list. The arrows show each one as you go, Enter
keeps it and writes it to your global config, and Escape goes back.

Your own themes go in `~/.config/nordo/themes/`, in Lua or JSON. This is `ember.lua`:

```lua
return {
  name = "Ember",      -- without one, the theme is called after its file
  appearance = "dark", -- or "light"; fills in any colour left out
  colors = { background = "#14100f", text = "#e6cc98", keywords = "#da7638" },
}
```

And the same as `ember.json`:

```json
{
	"name": "Ember",
	"appearance": "dark",
	"colors": {
		"background": "#14100f",
		"text": "#e6cc98",
		"keywords": "#da7638"
	}
}
```

Use it with `theme = "Ember"`. A theme with several versions can keep them in one Lua file, which returns a
list. Each needs its own name:

```lua
local ember_dark = {
  name = "Ember Dark",
  appearance = "dark",
  colors = { background = "#14100f", text = "#e6cc98" },
}

local ember_light = {
  name = "Ember Light",
  appearance = "light",
  colors = { background = "#f4ecdf", text = "#54433a" },
}

return { ember_dark, ember_light }
```

Saving a theme in Nordo applies it at once.

### Recovery and Your Place

Nordo backs up unsaved changes a couple of seconds after you type. If it crashes, or the terminal closes, it
offers them the next time you open that file. It also opens each file where you left the cursor.

Both are kept in `~/.local/state/nordo/`, where only you can read the backups. Saving, or quitting without
saving, deletes the backup. Turn them off with `recovery = false` and `remember_place = false` in `options`.

### Project Configs

A project can have its own `nordo.cfg.lua`, which wins over your global one. Turn this on in the global
config:

```lua
options = { project_config = true },
```

Nordo then uses the nearest `nordo.cfg.lua` in the open file's folder or any folder above it. Whatever the
project doesn't set comes from your global config.

A project's config might come from someone else, so it can only hold `options`, and `keys` for Nordo's own
commands. Lua functions, macros, plugins, `log_keep`, `recovery`, `remember_place` and `project_config` only work in
the global config. If the project's config has a mistake, Nordo says so and ignores it.

### Macros

Type a macro's name in the command bar (Ctrl-E), or bind it to a key. In the example above, `clean-up`
saves the file, then runs two shell commands.

- A step can be a command, another macro, a Lua function, or a shell command starting with `$`.
- A macro always stops at the first step that fails, and tells you which one it was.
- `trace = "status"` shows the result in the status bar. `trace = "logs"` also writes the full output to
  `~/.local/state/nordo/logs/`.
- Logs are kept for one day. Set `log_keep` in `options` to a duration such as `"7d"`, or to `"forever"`.
- Macros only come from your own config file, so a project you open can't run commands through them.

### Syntax Highlighting

Highlighting is off until you turn it on for a language:

```lua
options = {
  highlight = {
    go = true,                          -- colour everything
    python = { "comments", "strings" }, -- or only these
  },
},
```

- The languages Nordo is built around are `go`, `lua`, `python`, `bash`, `zig` and `c`. The others that
  MyGo knows, such as `rust` and `json`, work too. `bash` covers every kind of shell script.
- You can list `keywords`, `types`, `functions`, `constants`, `numbers`, `strings` and `comments`.
- Nordo tells the language from the file's name, or from its first line if that starts with `#!`.

## Default Keys

| Key                      | Action             | Key    | Action           |
| ------------------------ | ------------------ | ------ | ---------------- |
| Ctrl-S                   | Save               | Ctrl-F | Find             |
| Ctrl-Q                   | Quit               | Ctrl-N | Find Next        |
| Ctrl-O                   | Open a file        | Ctrl-A | Select All       |
| Ctrl-Z / Ctrl-Y          | Undo / redo        | Ctrl-D | Duplicate Line   |
| Ctrl-C / Ctrl-X / Ctrl-V | Copy / cut / paste | Ctrl-K | Cut Line         |
| Ctrl-Space               | Show all keys      | Ctrl-E | Open Command Bar |
| Tab / Shift-Tab          | Indent / unindent  | Ctrl-L | Go to Line       |
| Alt-Left / Alt-Right     | Move by word       | Ctrl-W | Delete Word      |
| Ctrl-/ or Alt-/          | Toggle comment     | Ctrl-R | Replace          |
| Ctrl-T                   | Pick a theme       |        |                  |

These follow micro's defaults, and you can change any of them in `keys`. To see every key and command while
you edit, press Ctrl-Space: a box opens at the bottom right. The up and down arrows or the mouse wheel
scroll it, and any other key closes it.

To run a shell command, press Ctrl-E and type `$` before it, such as `$ python3 hello.py`. What it prints
shows above the status bar, and you can keep typing meanwhile. PageUp and PageDown scroll it, and Esc
closes it, or stops a command that is still running. `$` by itself runs the last command again. Commands
run in the folder you started Nordo from and use the saved file, so save first. They can't ask for input.

Alt-Z wraps long lines to fit the screen, or stops. Set `softwrap = true` in `options` to start that way.
Wrapping never changes the file.

When the cursor is at a bracket, Nordo marks it and its partner. `goto_bracket` in the command bar jumps
between them, and you can bind it to a key.

Find marks every match until you press Esc, and ignores case. Replace asks about each match in turn: `y`
replaces it, `n` skips it and `a` replaces all the rest. It only matches text with the same case.

Copy, cut and paste use your computer's clipboard, so they work with other apps. With nothing selected,
Ctrl-C and Ctrl-X take the whole line. On Linux this needs `wl-clipboard`, `xclip` or `xsel`.

Ctrl-Backspace deletes a word too. Some terminals send the same signal for it as for Backspace, so use
Ctrl-W there.

Ctrl and Alt shortcuts also show at the top right for a moment as you press them, with what they do. Set
`key_viewer = false` in `options` to turn that off.

Tab follows the file you're in: spaces if it's already indented with spaces, tabs if it uses tabs. For
files with no indent yet, set `tabstospaces = true` in `options` to get spaces. New lines keep the indent
of the line above unless you set `autoindent = false`.

## Built With

| Package                                          | Version        | Used for                                 |
| ------------------------------------------------ | -------------- | ---------------------------------------- |
| [Go](https://go.dev/)                            | 1.27           | The whole editor, with no C code (cgo).  |
| [gopher-lua](https://github.com/yuin/gopher-lua) | v1.1.2         | Running the Lua config and plugins.      |
| [tcell](https://github.com/gdamore/tcell)        | v3.6.0         | The terminal editor.                     |
| [MyGo](https://github.com/egoist/mygo)           | v1.0.0-beta.19 | Syntax highlighting, and the GUI editor. |

<!--TODO(gui): MyGo is also for the GUI editor. It is still in beta, so the GUI will follow its changes
until it is stable.-->

## Platforms

| Platform | Planned Packages           |
| -------- | -------------------------- |
| macOS    | Intel (`darwin/amd64`)     |
| Linux    | Flatpak, Snap and `tar.gz` |
| Windows  | `msi` and `exe`            |

## Project Structure

The planned project structure can be currently found within the `

This is the planned layout:

```
cmd/nordo/          The nordo command: reads the flags and starts an editor.
internal/
  buffer/           The text itself, with undo and redo.
  editor/           Cursor, selection, commands, keys, search and macros.
  config/           Finds, loads and checks nordo.cfg.lua.
  syntax/           Finds the parts of code to colour.
  state/            Backups and cursor places, kept between runs.
  cli/              Reads the command line.
  luaapi/           The nordo.* functions available in Lua.
  tui/              The terminal editor.
defaults/           The default nordo.cfg.lua.
tests/              The tests, in a folder for each package. Run them with `go test ./...`.
.agents/            The design doc and the implementation plan.
```

## Roadmap

- [x] Build the editing core: text, undo and redo, selection and search.
- [x] Add the Lua config, hooks, macros and plugins.
- [x] Build the terminal editor.
- [x] Add syntax highlighting.
- [x] Package Nordo for macOS, Linux and Windows.

## Contributing

<!--TODO: Contributing documentation should go here, when required.-->

## License

<!--TODO: Add licensing info here when required.-->
