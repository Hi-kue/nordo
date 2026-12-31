# README
# *=*=*=*=*=*=*=*=*=*=*=*=*=*=*=*=*=*=*=*=*=*=*=*=*
# This Makefile is the global Makefile for Nordo. It
# chains scripts in 'scripts/*.sh' and gop into common
# commands that we run such as building Nordo into
# different ports (MacOS, Linux, Windows) or cleaning
# artifacts from the entire codebase and its dirs, subdirs.
#
# Compat: Linux             AND
#         macOS (Bash 3.2+) AND
#         Windows WSL       AND
#         Git Bash (Windows)
# Current File: Makefile
# Commands: run "make help"
# *=*=*=*=*=*=*=*=*=*=*=*=*=*=*=*=*=*=*=*=*=*=*=*=*

# NOTE
# For Windows, this would need to use Git Bash's bash.exe
# first on PATH (we can't use WSL's bash profiles). To make
# these scripts work for Windows, either use Git Bash or
# create ps1/cmd files for Windows users.
SCRIPT = bash scripts/$(1).sh

CLEAN := $(call SCRIPT,clean)
BUILD := $(call SCRIPT,build)
TEST := $(call SCRIPT,test)
ENABLE := $(call SCRIPT,enable)

ARGS ?=

.DEFAULT_GOAL := help

define HELP_TEXT
Usage: make <command> [ARGS="--dry-run"]

Project:
	setup            Unblock scripts and download dependencies.
	dev              Test, build, then run Nordo (ARGS is the file to open).
	run              Run Nordo from source (ARGS="README.md" opens a file).
	build            Build into dist/ for this system (ARGS="--port linux,windows,darwin" picks others).

	clean            Remove generated files, after a prompt (ARGS=--yes skips the prompt).

	install          Install nordo into your Go bin folder.
	uninstall        Remove nordo from your Go bin folder.
	upgrade          Upgrade dependencies (changes go.mod and go.sum).

Quality:
	test             Run all checks: format, vet, tests and race detector (ARGS="--run TestName" runs one test).
	check            Check formatting and run go vet, without the tests.
	format           Format with gofmt (writes changes).

Other:
	help             Show this message.

Use ARGS=--help with build, clean or test to see all their options.
endef

.PHONY: help setup dev run build clean
.PHONY: install upgrade test format check uninstall

# make help
help:
	$(info $(HELP_TEXT))
	@exit 0

# make setup
setup:
	$(ENABLE)
	go mod download
	go mode verify

# make dev
dev:
	$(TEST)
	$(BUILD)
	go run ./cmd/nordo $(ARGS)

# make run
run:
	go run ./cmd/nordo $(ARGS)

# make ARGS="--[port {linux,windows,darwin,all}, parallel, sequential, no-cache, dry-run]"
build:
	$(BUILD) $(ARGS)

# make clean ARGS="--[dry-run, yes]"
clean:
	$(CLEAN) $(ARGS)

# make install
install:
	go install ./cmd/nordo

# make upgrade
upgrade:
	go get -u ./...
	go mod tidy

# make format
format:
	gofmt -w cmd internal defaults tests

# make test ARGS="--[format-only, vet-only, test-only, race-only, cover-only]"
# make test ARGS="--run <name>"
test:
	$(TEST) $(ARGS)

# make check
check:
	$(TEST) --format-only --vet-only

# make uninstall
uninstall:
	rm -f "$$(go list -f '{{.Target}}' ./cmd/nordo)"
