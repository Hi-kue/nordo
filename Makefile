# FIXME: Edit the Makefile to make it align with nordo scripts/commands.

# README
# *=*=*=*=*=*=*=*=*=*=*=*=*=*=*=*=*=*=*=*=*=*=*=*=*
# This Makefile is the global Makefile for Melon NN.
# It chains the scripts in 'scripts/*.sh' and uv into
# common commands. The scripts run with bash on Linux,
# macOS and Windows (Git Bash).
#
# Current File: Makefile
# Commands: run "make help"
# *=*=*=*=*=*=*=*=*=*=*=*=*=*=*=*=*=*=*=*=*=*=*=*=*

# NOTE
# For Windows, this would need to use Git Bash's bash.exe first on PATH (we
# can't use WSL's bash profiles). To make these scripts work for Windows,
# either use Git Bash or create ps1/cmd files for Windows users.
SCRIPT = bash scripts/$(1).sh

CLEAN := $(call SCRIPT,clean)
BUILD := $(call SCRIPT,build)
RUN := $(call SCRIPT,run)
ENABLE := $(call SCRIPT,enable)

# NOTE
# Overrides for common script commands, e.g. make clean DIRS="src tests".
DIRS ?=
ARGS ?=

# NOTE
# The dataset folder that DVC tracks and stores in R2.
DATA := src/datasets/melons

.DEFAULT_GOAL := help

define HELP_TEXT
Usage: make <command> [DIRS="src tests"] [ARGS="--dry-run"]

Project:
  setup            Unblock scripts and install dependencies (dev included).
  dev              Clean, format, test, build, then run Melon.
  run              Run Melon from src/melon/cli.py (accepts ARGS).
  build            Clean, format, test, then build into dist/.
  clean            Remove build and cache artifacts, after a prompt
  				   (accepts DIRS and ARGS, ARGS=--yes skips the prompt).
  install          Install dependencies (dev included).
  upgrade          Upgrade dependencies and the lockfile.

Quality:
  test             Run tests with melon.cfg.
  lint             Lint with ruff.
  format           Format with ruff (writes changes).
  check            Lint and check formatting without writing (for CI).

Data:
  dvc-run          Record dataset changes with DVC, then push them to R2.
  dvc-push         Push the recorded dataset to R2 (doesn't record changes).

Other:
  help             Show this message.
endef

.PHONY: help setup dev run build clean install upgrade test lint format check dvc-run dvc-push

help:
	$(info $(HELP_TEXT))
	@exit 0

setup:
	$(ENABLE)
	uv sync --extra dev

dev:
	$(BUILD)
	$(RUN) $(ARGS)

run:
	$(RUN) $(ARGS)

build:
	$(BUILD)

clean:
	$(CLEAN) $(DIRS) $(ARGS)

install:
	uv sync --extra dev

upgrade:
	uv lock --upgrade
	uv sync --extra dev

test:
	uv run --extra dev pytest -c melon.cfg

lint:
	uv run --extra dev ruff check

format:
	uv run --extra dev ruff format

check:
	uv run --extra dev ruff check
	uv run --extra dev ruff format --check

dvc-run:
	uv run dvc add $(DATA)
	$(MAKE) dvc-push

dvc-push:
	uv run dvc push
