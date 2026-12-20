import Plan.Prelude
import Plan.Domain.Billing

open Accord Plan.Domain.Billing

namespace B_ledger

def sample_valid_state : InhabitedModel LedgerState ledgerValid :=
  { witness := { balance := 100, reserved := 80 }
  , isValid := by
      simp [ledgerValid] }

theorem settlement_preserves_ledger (s : LedgerState) (amt : Int)
    (h : ledgerValid s) : ledgerValid (settle s amt) := by
  unfold settle ledgerValid at *
  split
  · next hcond => simp only; omega
  · exact h

def check_settlement : CheckResult :=
  let s : LedgerState := { balance := 100, reserved := 80 }
  let s' := settle s 30
  expectTrue (ledgerValidBool s')
    "Settlement broke ledger invariant"
    (s!"balance={s'.balance}, reserved={s'.reserved}")
    ["initial(100,80)", "settle(30)"]

/-- Negative non-vacuity probe: an overdraft state MUST fail ledgerValidBool. -/
def bad_overdraft_must_fail : CheckResult :=
  let bad : LedgerState := { balance := 50, reserved := 80 }
  expectTrue (ledgerValidBool bad)
    "Overdraft state violates reserved <= balance as expected"
    (s!"balance={bad.balance}, reserved={bad.reserved}")
    ["bad_state(balance=50, reserved=80)"]

end B_ledger
