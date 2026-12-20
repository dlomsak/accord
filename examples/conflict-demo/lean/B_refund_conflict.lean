import Plan.Prelude
import Plan.Domain.Billing
import Plan.Beads.B_ledger

open Accord Plan.Domain.Billing

namespace B_refund

/-- Naive Instant Refund requirement: deducts from balance without checking reserved settlement holds! -/
def naiveInstantRefund (s : LedgerState) (amt : Int) : LedgerState :=
  if 0 ≤ amt ∧ amt ≤ s.balance then
    { balance := s.balance - amt, reserved := s.reserved }
  else
    s

def sample_valid_state : InhabitedModel LedgerState ledgerValid :=
  B_ledger.sample_valid_state

/-- Executable counterexample check exposing how naiveInstantRefund cuts against ledgerValid! -/
def check_instant_refund : CheckResult :=
  let s : LedgerState := { balance := 100, reserved := 80 }
  let s' := naiveInstantRefund s 50
  expectTrue (ledgerValidBool s')
    "Instant Refund deducts reserved settlement funds, breaking reserved <= balance!"
    (s!"balance={s'.balance}, reserved={s'.reserved} (deficit={s'.reserved - s'.balance})")
    ["initial(balance=100, reserved=80)", "naiveInstantRefund(50)", "post(balance=50, reserved=80) -> VIOLATES reserved <= balance"]

end B_refund
