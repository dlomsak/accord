/-
  Shared model of Accord's own checker contract.
  These types describe report-only checks, gate write-back, anti-weakening,
  and strict coverage. They do not claim that the Go CLI implements the model.
-/
import Plan.Prelude

namespace Plan.Domain.Contract

inductive Cmd where
  | check
  | gate
  deriving Repr, BEq, DecidableEq

structure Snapshot where
  gateOpen   : Bool
  implReady  : Bool
  locked     : Bool
  closed     : Bool
  signature  : Nat
  deriving Repr, BEq, DecidableEq

structure Transition where
  cmd         : Cmd
  harmonious  : Bool
  before      : Snapshot
  after       : Snapshot
  deriving Repr, BEq, DecidableEq

/-- `accord check` reports only: bead, gate, lock, and ready state stay put. -/
def checkReportOnly (t : Transition) : Prop :=
  t.cmd = .check → t.after = t.before

def checkReportOnlyBool (t : Transition) : Bool :=
  if t.cmd = .check then t.after == t.before else true

/-- A harmonious `accord gate` locks the bead, closes it, resolves the gate, and unblocks implement. -/
def gateSuccess (t : Transition) : Prop :=
  t.cmd = .gate → t.harmonious = true →
    t.after.locked = true ∧
    t.after.closed = true ∧
    t.after.gateOpen = false ∧
    t.after.implReady = true ∧
    t.after.signature = t.before.signature

def gateSuccessBool (t : Transition) : Bool :=
  if t.cmd = .gate && t.harmonious then
    t.after.locked && t.after.closed && !t.after.gateOpen && t.after.implReady &&
      t.after.signature == t.before.signature
  else
    true

/-- A rejected `accord gate` leaves the gate open and implement blocked. -/
def gateFailure (t : Transition) : Prop :=
  t.cmd = .gate → t.harmonious = false →
    t.after.gateOpen = true ∧
    t.after.implReady = false ∧
    t.after.locked = t.before.locked ∧
    t.after.closed = t.before.closed

def gateFailureBool (t : Transition) : Bool :=
  if t.cmd = .gate && !t.harmonious then
    t.after.gateOpen && !t.after.implReady &&
      t.after.locked == t.before.locked &&
      t.after.closed == t.before.closed
  else
    true

structure Lock where
  lockedSig   : Nat
  currentSig  : Nat
  reopened    : Bool
  superseded  : Bool
  deriving Repr, BEq, DecidableEq

/-- A locked signature may change only after reopen or an explicit supersedes edge. -/
def lockValid (l : Lock) : Prop :=
  l.reopened = true ∨ l.superseded = true ∨ l.currentSig = l.lockedSig

def lockValidBool (l : Lock) : Bool :=
  l.reopened || l.superseded || l.currentSig == l.lockedSig

structure CoverageBead where
  waived      : Bool
  formalized  : Bool
  infra       : Bool
  deriving Repr, BEq, DecidableEq

def covered (b : CoverageBead) : Bool :=
  b.infra || b.waived || b.formalized

def allCovered (bs : List CoverageBead) : Bool :=
  bs.all covered

def sampleOpenSnapshot : Snapshot :=
  { gateOpen := true, implReady := false, locked := false, closed := false, signature := 7 }

def applyCheck (s : Snapshot) : Snapshot := s

def applyGateSuccess (s : Snapshot) : Snapshot :=
  { s with gateOpen := false, implReady := true, locked := true, closed := true }

def applyGateFailure (s : Snapshot) : Snapshot :=
  { s with gateOpen := true, implReady := false }

end Plan.Domain.Contract
