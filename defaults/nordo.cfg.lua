-- Simple reference example for the nordo config file,
-- and also the default config that gets shipped for
-- all nordo editors.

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
