# NORDO FOLDER STRUCTURE

The nordo folder structure is simple and easy to maintain. Designed with minimal
friction to understanding how the codebase works and working with the codebase
itself. Provided below is the proposed folder structure for nordo.

```bash
.
	.agents/
		skills/
			**/SKILL.md
		superpowers/{specs, plans, audits, etc} (gitignored)
		index.md
	.github/
		assets/
		logo/
		workflows/
			*.yml
		actions/
			*.yml
		CODE_OWNERS
	scripts/
		build.sh
		clean.sh
		enable.sh
		logs.sh
		run.sh
		ports.sh
		*.sh
	cmd/
		nordo/
		# nordo-gui/ (later, with the GUI editor)
	internal/
		buffer/
		editor/
		config/
		luaapi/
		cli/
		state/
		syntax/
		tui/
		# gui/ (later, with the GUI editor)
	tests/ (one folder for each package in internal/)
		**/*_test.go
	defaults/
		nordo.cfg.lua
	tmp/ (gitignored)
	Makefile (shell commands from scripts/ are chained and used here)
	.gitignore
	.gitattributes
	README.md
	CHANGELOG.md
	*.*
```

This folder structure is not solidified, and is subject to change.
