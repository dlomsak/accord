import Plan.Prelude
import Plan.Domain.Contract

open Accord Plan.Domain.Contract

namespace B_gate_failure

def sample_valid_state : InhabitedModel Transition gateFailure :=
  { witness := {
      cmd := .gate
      harmonious := false
      before := sampleOpenSnapshot
      after := applyGateFailure sampleOpenSnapshot
    }
  , isValid := by
      intro _ _
      simp [applyGateFailure, sampleOpenSnapshot] }

/-- A rejected gate leaves the gate open, implement blocked, and lock/close state unchanged. -/
theorem failed_gate_keeps_block (s : Snapshot) :
    gateFailure {
      cmd := .gate
      harmonious := false
      before := s
      after := applyGateFailure s
    } := by
  intro _ _
  simp [applyGateFailure]

def check_gate_failure : CheckResult :=
  let t : Transition := {
    cmd := .gate
    harmonious := false
    before := sampleOpenSnapshot
    after := applyGateFailure sampleOpenSnapshot
  }
  expectTrue (gateFailureBool t)
    "Rejected accord gate unlocked implement or mutated lock state"
    (s!"gateOpen={t.after.gateOpen}, implReady={t.after.implReady}, locked={t.after.locked}")
    ["conflicting plan", "accord gate", "implement stays blocked"]

/-- Negative probe: a rejected gate that unblocks implement must fail. -/
def bad_failed_gate_unblocks_must_fail : CheckResult :=
  let before := sampleOpenSnapshot
  let after := { applyGateFailure before with implReady := true, gateOpen := false }
  let t : Transition := { cmd := .gate, harmonious := false, before := before, after := after }
  expectTrue (gateFailureBool t)
    "A rejected gate that unblocks implement is rejected as expected"
    (s!"implReady={after.implReady}, gateOpen={after.gateOpen}")
    ["conflicting plan", "implement unblocked"]

end B_gate_failure
