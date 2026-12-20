#!/usr/bin/env bash
# End-to-end runnable demo of Accord:
#   1. Single-command `accord init --init-beads`
#   2. Baseline Billing bead with modelWitness + expectFails locked into plan/accord.lock
#   3. Waived UI chore bead passing `accord check --strict`
#   4. Conflicting "Instant Refund" requirement caught with a concrete counterexample; impl stays blocked
#   5. Scope expansion adding Escrow Guard -> `accord gate` unlocks implementation into `bd ready`
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"
ACCORD="${1:-accord}"
WORK_DIR="$(mktemp -d /tmp/accord-demo-XXXXXX)"
trap 'rm -rf "$WORK_DIR"' EXIT

export PATH="$HOME/.local/bin:$HOME/.elan/bin:$PATH"
export BD_NON_INTERACTIVE=1

echo "=== 1. One-command setup: accord init --init-beads ==="
"$ACCORD" init --dir "$WORK_DIR" --init-beads --prefix demo
cd "$WORK_DIR"

cp "$SCRIPT_DIR/lean/Billing.lean" "$WORK_DIR/plan/Plan/Domain/Billing.lean"
cp "$SCRIPT_DIR/lean/B_ledger.lean" "$WORK_DIR/plan/Plan/Beads/B_ledger.lean"

echo ""
echo "=== 2. Baseline Ledger bead + Waived UI chore bead ==="
bd create "Ledger Settlement Invariant" --id demo-ledger --type feature \
  --metadata '{"accord":{"module":"Plan.Beads.B_ledger","theorems":["B_ledger.settlement_preserves_ledger"],"checks":["B_ledger.check_settlement"],"expectFails":["B_ledger.bad_overdraft_must_fail"],"modelWitness":"B_ledger.sample_valid_state"}}' --silent >/dev/null

bd create "Align footer button padding" --id demo-css --type chore \
  --metadata '{"accord":{"waived":true,"reason":"Pure CSS spacing tweak — no state-invariant impact"}}' --silent >/dev/null

"$ACCORD" gate demo-ledger --dir "$WORK_DIR" --strict

echo ""
echo "=== 3. Conflicting requirement: Naive Instant Refund (gated) ==="
cp "$SCRIPT_DIR/lean/B_refund_conflict.lean" "$WORK_DIR/plan/Plan/Beads/B_refund.lean"

bd create "Epic: Instant Refunds" --id demo-epic-refund --type epic --silent >/dev/null
SPEC_ID="$(bd create "Formalize Instant Refund" --type task --parent demo-epic-refund \
  --metadata '{"accord":{"module":"Plan.Beads.B_refund","checks":["B_refund.check_instant_refund"],"modelWitness":"B_refund.sample_valid_state"}}' --silent)"
GATE_ID="$(bd create "Accord gate: Instant Refunds" --type gate --parent demo-epic-refund --silent)"
IMPL_ID="$(bd create "Implement Instant Refund endpoint" --type task --parent demo-epic-refund --silent)"

bd dep add "$GATE_ID" "$SPEC_ID" >/dev/null
bd dep add "$IMPL_ID" "$GATE_ID" >/dev/null

echo "Created children under demo-epic-refund: spec=$SPEC_ID gate=$GATE_ID impl=$IMPL_ID"
echo "Ready before gate ($IMPL_ID should stay blocked):"
bd ready --json | grep -o '"id": *"[^"]*"' || true

echo ""
echo "Running accord gate on conflicting plan (expected to REJECT with counterexample):"
if "$ACCORD" gate demo-epic-refund --dir "$WORK_DIR"; then
  echo "ERROR: conflicting plan should not have passed" >&2
  exit 1
fi

echo ""
echo "=== 4. Anti-weakening lockfile check (attempting to weaken demo-ledger) ==="
cat > "$WORK_DIR/plan/Plan/Beads/B_ledger.lean" <<'EOF'
import Plan.Prelude
import Plan.Domain.Billing

open Accord Plan.Domain.Billing

namespace B_ledger

def sample_valid_state : InhabitedModel LedgerState ledgerValid :=
  { witness := { balance := 100, reserved := 80 }
  , isValid := by simp [ledgerValid] }

/-- Attempted weakening: silently drops invariant conclusion to True. -/
theorem settlement_preserves_ledger (_s : LedgerState) (_amt : Int)
    (_h : ledgerValid _s) : True := trivial

def check_settlement : CheckResult := .ok

def bad_overdraft_must_fail : CheckResult :=
  let bad : LedgerState := { balance := 50, reserved := 80 }
  expectTrue (ledgerValidBool bad)
    "Overdraft state violates reserved <= balance as expected"
    (s!"balance={bad.balance}, reserved={bad.reserved}")

end B_ledger
EOF

echo "Running accord check after weakening accepted bead (expected SIGNATURE_WEAKENED):"
set +e
WEAK_OUT="$("$ACCORD" check demo-ledger --dir "$WORK_DIR" 2>&1)"
WEAK_RC=$?
set -e
echo "$WEAK_OUT"
if [ "$WEAK_RC" -ne 1 ] || ! echo "$WEAK_OUT" | grep -q "SIGNATURE_WEAKENED"; then
  echo "ERROR: expected exit 1 with SIGNATURE_WEAKENED, got rc=$WEAK_RC" >&2
  exit 1
fi
cp "$SCRIPT_DIR/lean/B_ledger.lean" "$WORK_DIR/plan/Plan/Beads/B_ledger.lean"

echo ""
echo "=== 5. Expand scope with Escrow Guard + prove in Lean 4 ==="
cp "$SCRIPT_DIR/lean/B_refund_fixed.lean" "$WORK_DIR/plan/Plan/Beads/B_refund.lean"
bd update "$SPEC_ID" \
  --metadata '{"accord":{"module":"Plan.Beads.B_refund","theorems":["B_refund.instant_refund_preserves_ledger"],"checks":["B_refund.check_instant_refund"],"expectFails":["B_refund.bad_refund_over_available_must_fail"],"modelWitness":"B_refund.sample_valid_state"}}' >/dev/null

"$ACCORD" gate demo-epic-refund --dir "$WORK_DIR"

echo ""
echo "=== 6. Final status and bd ready ($IMPL_ID is now unblocked) ==="
"$ACCORD" status --dir "$WORK_DIR"
