#!/usr/bin/env bash

# README
# *=*=*=*=*=*=*=*=*=*=*=*=*=*=*=*=*=*=*=*=*=*=*=*=*
# This script removes generated files: Go builds, test
# and coverage output, and Python caches. It never
# enters the folders in SKIP_DIRS, and never touches
# your config or logs in the home folder.
#
# Compatible with Linux, macOS (Bash 3.2+) and Git Bash.
#
# Current File: clean.sh
# Commands: [--dry-run] [--yes|-y] [--help|-h]
# *=*=*=*=*=*=*=*=*=*=*=*=*=*=*=*=*=*=*=*=*=*=*=*=*

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT_DIR="$(cd "$SCRIPT_DIR/.." && pwd)"
source "$SCRIPT_DIR/logs.sh"

set -eo pipefail

# Removed only from the top folder, since cmd/nordo is source code.
ROOT_ARTIFACTS=(nordo nordo.exe build dist coverage coverage.out coverage.html profile.cov .mygo)

SKIP_DIRS=(.git .agents tmp .venv node_modules)

usage() {
    info "Usage: ./scripts/clean.sh [options]"
    info "Options:"
    info "  --dry-run           List what would be deleted without deleting it"
    info "  --yes, -y           Skip the confirmation prompt"
    info "  --help, -h          Show this help message"
}

main() {
    local dry_run=false
    local skip_confirm=false

    while [[ $# -gt 0 ]]; do
        case "$1" in
            --help | -h)
                usage
                exit 0
                ;;
            --dry-run)
                dry_run=true
                ;;
            --yes | -y)
                skip_confirm=true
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

    local targets=()
    local name path
    for name in "${ROOT_ARTIFACTS[@]}"; do
        if [[ -e "$name" ]]; then
            targets+=("./$name")
        fi
    done

    local skip_args=()
    for name in "${SKIP_DIRS[@]}" "${ROOT_ARTIFACTS[@]}"; do
        skip_args+=(-path "./$name" -o)
    done
    while IFS= read -r -d '' path; do
        targets+=("$path")
    done < <(
        find . \( "${skip_args[@]}" -false \) -prune \
            -o -type d \( -name __pycache__ -o -name .pytest_cache \) -print0 -prune \
            -o -type f \( -name '*.test' -o -name '*.test.exe' -o -name '*.coverprofile' \) -print0
    )

    if (( ${#targets[@]} == 0 )); then
        info "Nothing to clean up."
        return 0
    fi

    info "Found ${#targets[@]} item(s) to remove:"
    for path in "${targets[@]}"; do
        info "  - $path"
    done

    if $dry_run; then
        info "Dry-run was set, nothing was deleted."
        return 0
    fi

    if ! $skip_confirm; then
        local answer=""
        read -r -p "Delete all of the above? [y/N] " answer || true
        case "$answer" in
            [yY] | [yY][eE][sS]) ;;
            *) info "Aborted."; return 0 ;;
        esac
    fi

    rm -rf -- "${targets[@]}"
    success "Removed ${#targets[@]} item(s)."
}

main "$@"
