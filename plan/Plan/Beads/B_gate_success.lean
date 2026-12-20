import Plan.Prelude
import Plan.Domain.Contract

open Accord Plan.Domain.Contract

namespace B_gate_success

def sample_valid_state : InhabitedModel Transition gateSuccess :=
  { witness := {
      cmd := .gate
      harmonious := true
      before := sampleOpenSnapshot
      after := applyGateSuccess sampleOpenSnapshot
    }
  , isValid := by
      intro _ _
      simp [applyGateSuccess, sampleOpenSnapshot] }

/-- A harmonious gate locks and closes the bead, resolves the gate, and unblocks implement. -/
theorem successful_gate_unlocks (s : Snapshot) :
    gateSuccess {
      cmd := .gate
      harmonious := true
      before := s
      after := applyGateSuccess s
    } := by
  intro _ _
  simp [applyGateSuccess]

def check_gate_success : CheckResult :=
  let t : Transition := {
    cmd := .gate
    harmonious := true
    before := sampleOpenSnapshot
    after := applyGateSuccess sampleOpenSnapshot
  }
  expectTrue (gateSuccessBool t)
    "Successful accord gate failed to lock, close, resolve, or unblock"
    (s!"locked={t.after.locked}, gateOpen={t.after.gateOpen}, implReady={t.after.implReady}")
    ["harmonious plan", "accord gate", "implement ready"]

/-- Negative probe: a harmonious gate that leaves implement blocked must fail. -/
def bad_gate_leaves_impl_blocked_must_fail : CheckResult :=
  let before := sampleOpenSnapshot
  let after := { applyGateSuccess before with implReady := false, gateOpen := true }
  let t : Transition := { cmd := .gate, harmonious := true, before := before, after := after }
  expectTrue (gateSuccessBool t)
    "A successful gate that keeps implement blocked is rejected as expected"
    (s!"implReady={after.implReady}, gateOpen={after.gateOpen}")
    ["harmonious plan", "gate left open"]

end B_gate_success
