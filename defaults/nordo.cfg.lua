-- The default config for Nordo, with every option there is.
--
-- To change something, edit ~/.config/nordo/nordo.cfg.lua. "Edit the config"
-- on Nordo's start screen creates it as a copy of this file. Changes apply
-- when you save it in Nordo, and anything you leave out keeps its default.

return {
	options = {
		-- How wide a tab is, from 1 to 16 columns.
		tabsize = 4,

		-- What the Tab key adds in a file with no indentation yet: spaces if
		-- true, a tab if false. Other files keep the style they already have.
		tabstospaces = false,

		-- Start a new line with the same indentation as the one above.
		autoindent = true,

		-- Show line numbers.
		line_numbers = true,

		-- Wrap long lines to fit the screen. Alt-Z switches this while you
		-- edit. It never changes the file.
		softwrap = false,

		-- Show the start screen when Nordo opens without a file.
		dashboard = true,

		-- Show Ctrl and Alt shortcuts at the top right as you press them.
		key_viewer = true,

		-- Back up unsaved changes, and offer them after a crash.
		recovery = true,

		-- Open each file where you left the cursor, and list recent files on
		-- the start screen.
		remember_place = true,

		-- Let a nordo.cfg.lua in a project win over this one. It can only hold
		-- options, and keys for Nordo's own commands.
		project_config = false,

		-- How long to keep the logs of macros: "12h", "7d" or "forever".
		log_keep = "1d",

		-- The colours to start from: "dark", "light", or the name of a theme in
		-- ~/.config/nordo/themes. Ctrl-T picks one from a list.
		theme = "dark",

		-- Colours to use instead of the theme's, written as "#rrggbb".
		colors = {
			-- background = "#1b1d23",
			-- text = "#d7dae0",
			-- current_line = "#23262e",
			-- selection = "#3b4a6b",
			-- match = "#5c4b1f",        -- what Find has found
			-- line_numbers = "#6b7280",
			-- status_bar = "#2c303a",
			-- accent = "#8ab4f8",

			-- Code, where highlighting is on:
			-- keywords = "#c792ea",
			-- types = "#5ccfe6",
			-- functions = "#82aaff",
			-- constants = "#ff8f80",
			-- numbers = "#f5a767",
			-- strings = "#a5d680",
			-- comments = "#8a93a3",
		},

		-- Syntax highlighting for each language: true for all of it, or a list
		-- such as { "comments", "strings" }, with the names under "Code" above.
		-- Others work too, such as rust, json and markdown.
		highlight = {
			go = false,
			lua = false,
			python = false,
			bash = false,
			zig = false,
			c = false,
		},
	},

	-- What keys do: run a command, a macro or a Lua function. These are added
	-- to the default keys. Ctrl-Space in Nordo lists every key and command.
	keys = {
		-- ["ctrl-t"] = "duplicate_line",
		-- ["alt-m"] = "clean-up",
		-- ["ctrl-p"] = function() nordo.message("hello") end,
	},

	-- Functions that run after something happens: save, change or quit.
	functions = {
		on = {
			-- save = function(buf) nordo.message("saved " .. buf.path) end,
		},
	},

	-- Names for a chain of steps, to run from the command bar (Ctrl-E) or a
	-- key. A step is a command, a macro, a Lua function, or a shell command
	-- after "$". A macro stops at the first step that fails.
	macros = {
		-- ["clean-up"] = {
		-- 	trace = "logs", -- or "status", to only show the last line
		-- 	"save",
		-- 	"$make clean",
		-- 	"$./scripts/lint.sh",
		-- },
	},

	-- Folders with a plugin's init.lua, which returns a table like this one
	-- but without macros and plugins.
	plugins = {
		-- { dir = "~/nordo/plugins/example", enabled = true },
	},
}
