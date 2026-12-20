import Plan.Prelude

namespace Plan.Domain.Billing

structure LedgerState where
  balance  : Int
  reserved : Int
  deriving Repr, BEq, DecidableEq

/-- Core organizational billing invariant: never negative and reserved funds never exceed balance. -/
def ledgerValid (s : LedgerState) : Prop :=
  0 ≤ s.balance ∧ 0 ≤ s.reserved ∧ s.reserved ≤ s.balance

def ledgerValidBool (s : LedgerState) : Bool :=
  decide (0 ≤ s.balance ∧ 0 ≤ s.reserved ∧ s.reserved ≤ s.balance)

def availableFunds (s : LedgerState) : Int :=
  s.balance - s.reserved

/-- Standard settlement transition: draws from reserved funds and balance together. -/
def settle (s : LedgerState) (amt : Int) : LedgerState :=
  if 0 ≤ amt ∧ amt ≤ s.reserved then
    { balance := s.balance - amt, reserved := s.reserved - amt }
  else
    s

end Plan.Domain.Billing
