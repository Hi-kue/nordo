#!/usr/bin/env bash

# README
# *=*=*=*=*=*=*=*=*=*=*=*=*=*=*=*=*=*=*=*=*=*=*=*=*
# This script builds release versions of Nordo for
# Linux, Windows and macOS (`darwin`) into `dist/`.
# Each system gets an amd64 and an arm64 file, e.g.
# `dist/nordo-linux-amd64`.
#
# Compatible with Linux, macOS (Bash 3.2+) and Git Bash.
#
# Current File: build.sh
# Commands: [--port linux,windows,darwin|all] [--parallel|-p] [--no-cache] [--dry-run] [--help|-h]
# *=*=*=*=*=*=*=*=*=*=*=*=*=*=*=*=*=*=*=*=*=*=*=*=*

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT_DIR="$(cd "$SCRIPT_DIR/.." && pwd)"
source "$SCRIPT_DIR/logs.sh"

set -eo pipefail

VALID_PORTS=("linux" "windows" "darwin")
ARCHES=("amd64" "arm64")
BUILD_FLAGS=(-trimpath -ldflags "-s -w")
DRY_RUN=false

usage() {
    info "Usage: ./scripts/build.sh [options]"
    info "Options:"
    info "  --port <list>       Systems to build for, split by commas: linux, windows, darwin, or all"
    info "                      (default: the system you are on)"
    info "  --sequential, -s    Build one file after another (default)"
    info "  --parallel, -p      Build all files at the same time"
    info "  --no-cache          Rebuild every package, ignoring Go's build cache"
    info "  --dry-run           Log the build commands without running them"
    info "  --help, -h          Show this help message"
    info "Examples:"
    info "  ./scripts/build.sh"
    info "  ./scripts/build.sh --port linux,windows,darwin"
    info "  ./scripts/build.sh --port all --parallel"
}

build_one() {
    local goos="$1" goarch="$2"
    local output="dist/nordo-$goos-$goarch"
    if [[ "$goos" == "windows" ]]; then
        output="$output.exe"
    fi

    local cmd=(env CGO_ENABLED=0 GOOS="$goos" GOARCH="$goarch" go build "${BUILD_FLAGS[@]}" -o "$output" ./cmd/nordo)
    if $DRY_RUN; then
        info "[dry-run] Would run: ${cmd[*]}"
    elif "${cmd[@]}"; then
        success "Built $output"
    else
        error "Could not build $output"
        return 1
    fi
}

main() {
    local parallel=false
    local ports=""

    while [[ $# -gt 0 ]]; do
        case "$1" in
            --help | -h)
                usage
                exit 0
                ;;
            --port)
                if [[ -z "${2:-}" || "$2" == -* ]]; then
                    error "--port needs a list, such as: --port linux,windows"
                    exit 1
                fi
                ports="$ports,$2"
                shift
                ;;
            --sequential | -s)
                parallel=false
                ;;
            --parallel | -p)
                parallel=true
                ;;
            --no-cache)
                BUILD_FLAGS+=(-a)
                ;;
            --dry-run)
                DRY_RUN=true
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

    if [[ -z "$ports" ]]; then
        ports="$(go env GOHOSTOS)"
    fi

    local requested port
    IFS=',' read -r -a requested <<< "${ports#,}"
    for port in "${requested[@]}"; do
        case "$port" in
            linux | windows | darwin | all) ;;
            *)
                error "Unknown port: '$port'. Expected: linux, windows, darwin, or all."
                exit 1
                ;;
        esac
    done

    # Going through VALID_PORTS, not the request, builds a repeated port once.
    local arch pid
    local pids=()
    for port in "${VALID_PORTS[@]}"; do
        if [[ ",$ports," != *",$port,"* && ",$ports," != *",all,"* ]]; then
            continue
        fi
        for arch in "${ARCHES[@]}"; do
            if $parallel; then
                build_one "$port" "$arch" &
                pids+=($!)
            else
                build_one "$port" "$arch"
            fi
        done
    done

    local failed=0
    for pid in "${pids[@]}"; do
        wait "$pid" || failed=$(( failed + 1 ))
    done
    if (( failed > 0 )); then
        error "$failed build(s) failed, see output above."
        exit 1
    fi
}

main "$@"
