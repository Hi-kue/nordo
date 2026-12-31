#!/usr/bin/env bash

# README
# *=*=*=*=*=*=*=*=*=*=*=*=*=*=*=*=*=*=*=*=*=*=*=*=*
# This script runs the quality checks for Nordo. With
# no options it runs all of them: formatting, go vet
# for each system, the tests, and the tests again with
# the race detector.
#
# Compatible with Linux, macOS (Bash 3.2+) and Git Bash.
#
# Current File: test.sh
# Commands: [--format-only] [--vet-only] [--test-only] [--race-only] [--cover-only] [--run <name>] [--help|-h]
# *=*=*=*=*=*=*=*=*=*=*=*=*=*=*=*=*=*=*=*=*=*=*=*=*

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT_DIR="$(cd "$SCRIPT_DIR/.." && pwd)"
source "$SCRIPT_DIR/logs.sh"

set -eo pipefail

RUN_ARGS=()

usage() {
    info "Usage: ./scripts/test.sh [options]"
    info "Options (use several to run several, none to run all but coverage):"
    info "  --format-only       Check formatting with gofmt, without changing files"
    info "  --vet-only          Run go vet for Linux, Windows and macOS"
    info "  --test-only         Run the tests"
    info "  --race-only         Run the tests with the race detector (needs a C compiler)"
    info "  --cover-only        Run the tests and write coverage.out"
    info "  --run <name>        Run only the tests whose name matches; add --race-only to use the race detector"
    info "  --help, -h          Show this help message"
    info "Examples:"
    info "  ./scripts/test.sh"
    info "  ./scripts/test.sh --race-only"
    info "  ./scripts/test.sh --run '^TestWrap$'"
}

check_format() {
    info "Checking formatting..."
    local files
    files="$(gofmt -l cmd internal defaults tests)"
    if [[ -n "$files" ]]; then
        error "These files need 'make format':"
        echo "$files" >&2
        exit 1
    fi
}

# Files such as shell_windows.go are only checked when vetting for that system.
check_vet() {
    local goos
    for goos in linux windows darwin; do
        info "Running go vet for $goos..."
        GOOS="$goos" go vet ./...
    done
}

run_tests() {
    go test "$@" "${RUN_ARGS[@]}" ./...
}

main() {
    local checks=()
    local name=""

    while [[ $# -gt 0 ]]; do
        case "$1" in
            --help | -h)
                usage
                exit 0
                ;;
            --format-only | --vet-only | --test-only | --race-only | --cover-only)
                local check="${1#--}"
                checks+=("${check%-only}")
                ;;
            --run)
                if [[ -z "${2:-}" || "$2" == -* ]]; then
                    error "--run needs a test name, such as: --run TestWrap"
                    exit 1
                fi
                name="$2"
                shift
                ;;
            *)
                error "Unknown option: $1"
                usage
                exit 1
                ;;
        esac
        shift
    done

    cd "$ROOT_DIR"

    if [[ -n "$name" ]]; then
        # go test passes when no test matches, which would hide a typo.
        local found
        found="$(go test -list "${name%%/*}" ./...)" || { echo "$found" >&2; exit 1; }
        if ! grep -qE '^(Test|Fuzz|Example)' <<< "$found"; then
            error "No test matches '$name'."
            exit 1
        fi
        RUN_ARGS=(-v -run "$name")
        if (( ${#checks[@]} == 0 )); then
            checks=(test)
        fi
    fi
    if (( ${#checks[@]} == 0 )); then
        checks=(format vet test race)
    fi

    local check
    for check in "${checks[@]}"; do
        case "$check" in
            format) check_format ;;
            vet) check_vet ;;
            test)
                info "Running the tests..."
                run_tests
                ;;
            race)
                info "Running the tests with the race detector..."
                run_tests -race
                ;;
            cover)
                info "Running the tests with coverage..."
                # The tests live in tests/, so name the packages to measure.
                run_tests -coverpkg=./cmd/...,./internal/... -coverprofile=coverage.out
                go tool cover -func=coverage.out | tail -n 1
                info "See each line with: go tool cover -html=coverage.out"
                ;;
        esac
    done

    success "Passed: ${checks[*]}"
}

main "$@"
