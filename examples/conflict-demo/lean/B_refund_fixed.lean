import Plan.Prelude
import Plan.Domain.Billing
import Plan.Beads.B_ledger

open Accord Plan.Domain.Billing

namespace B_refund

/-- Expanded scope: Safe Instant Refund only refunds up to available (unreserved) funds. -/
def safeInstantRefund (s : LedgerState) (amt : Int) : LedgerState :=
  if 0 ≤ amt ∧ amt ≤ availableFunds s then
    { balance := s.balance - amt, reserved := s.reserved }
  else
    s

def sample_valid_state : InhabitedModel LedgerState ledgerValid :=
  B_ledger.sample_valid_state

theorem instant_refund_preserves_ledger (s : LedgerState) (amt : Int)
    (h : ledgerValid s) : ledgerValid (safeInstantRefund s amt) := by
  unfold safeInstantRefund availableFunds ledgerValid at *
  split
  · next hcond => simp only; omega
  · exact h

def check_instant_refund : CheckResult :=
  let s : LedgerState := { balance := 100, reserved := 80 }
  let s1 := safeInstantRefund s 20
  let s2 := safeInstantRefund s 50
  checkAll [
    expectTrue (ledgerValidBool s1 && s1.balance == 80)
      "Refund within available funds failed"
      (s!"balance={s1.balance}, reserved={s1.reserved}"),
    expectTrue (ledgerValidBool s2 && s2.balance == 100)
      "Refund exceeding available funds was not rejected by escrow guard"
      (s!"balance={s2.balance}, reserved={s2.reserved}")
  ]

def bad_refund_over_available_must_fail : CheckResult :=
  let illegal : LedgerState := { balance := 50, reserved := 80 }
  expectTrue (ledgerValidBool illegal)
    "Illegal post-refund state violates reserved <= balance as expected"
    (s!"balance={illegal.balance}, reserved={illegal.reserved}")

end B_refund
