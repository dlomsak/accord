#!/usr/bin/env bash
# Accord Beads hook (on_create / on_update).
# Marks modified formalized beads `accord=stale`. These hooks run after the
# Beads mutation and cannot reject a write. They never invoke Lean.
set -euo pipefail

PAYLOAD="$(cat || true)"
if [ -z "$PAYLOAD" ]; then
  exit 0
fi

# Only act on issues that carry a non-waived `"accord"` metadata object with a `"module"`.
case "$PAYLOAD" in
  *'"accord"'*'"module"'*) ;;
  *) exit 0 ;;
esac

# Skip if already waived, closed, or already labeled accord:stale.
case "$PAYLOAD" in
  *'"waived":true'*|*'"status":"closed"'*|*'"accord:stale"'*) exit 0 ;;
esac

# Beads payloads begin with the top-level issue id.
BEAD_ID="$(printf '%s' "$PAYLOAD" | sed -n 's/^{"id"[[:space:]]*:[[:space:]]*"\([^"]*\)".*/\1/p')"
if [ -z "$BEAD_ID" ]; then
  BEAD_ID="$(printf '%s' "$PAYLOAD" | sed -n 's/.*"id"[[:space:]]*:[[:space:]]*"\([^"]*\)".*/\1/p' | head -n 1)"
fi
if [ -z "$BEAD_ID" ]; then
  exit 0
fi

if command -v bd >/dev/null 2>&1; then
  BD_BIN="bd"
elif [ -x "$HOME/.local/bin/bd" ]; then
  BD_BIN="$HOME/.local/bin/bd"
else
  exit 0
fi

BD_NO_HOOKS=1 BD_NON_INTERACTIVE=1 "$BD_BIN" set-state "$BEAD_ID" accord=stale \
  --reason "Bead changed; re-run accord check/gate" >/dev/null 2>&1 || true
