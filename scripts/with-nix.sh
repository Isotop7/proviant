#!/usr/bin/env bash
# Wrapper that runs a command inside the nix-shell when available,
# or directly when nix-shell is not installed (non-NixOS machines).
#
# Usage: with-nix.sh <command> [args...]
#
# Examples:
#   with-nix.sh go version
#   with-nix.sh npm install
#   with-nix.sh python3 scripts/seed-products.py

set -euo pipefail

# Check if we're already inside a nix-shell
in_nix_shell="${IN_NIX_SHELL:-}"

# Check if nix-shell is available
if command -v nix-shell &>/dev/null && [[ -z "$in_nix_shell" ]]; then
    # Get the directory containing this script (project root)
    script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
   
exec nix-shell "$script_dir/shell.nix" --run "$(printf '%q ' "$@")"
else
    # Either nix-shell is not available, or we're already in a nix-shell.
    # Run the command directly.
    exec "$@"
fi
