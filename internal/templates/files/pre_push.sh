#!/usr/bin/env bash
# Accord pre-push check: re-verify plan harmony before a push leaves the machine.
# This does not intercept bd. It fails closed if Accord is missing.
set -euo pipefail

if command -v accord >/dev/null 2>&1; then
  ACCORD_BIN="accord"
elif [ -x "$HOME/.local/bin/accord" ]; then
  ACCORD_BIN="$HOME/.local/bin/accord"
else
  echo "accord: binary not found; refusing to push without a harmony check" >&2
  exit 1
fi

echo "accord: verifying plan harmony before push..."
"$ACCORD_BIN" check --all --strict
