import Plan.Prelude
import Plan.Domain.Contract

open Accord Plan.Domain.Contract

namespace B_check_report

def sample_valid_state : InhabitedModel Transition checkReportOnly :=
  { witness := {
      cmd := .check
      harmonious := true
      before := sampleOpenSnapshot
      after := applyCheck sampleOpenSnapshot
    }
  , isValid := by
      intro h
      rfl }

/-- `applyCheck` leaves every snapshot field unchanged, so a check is report-only. -/
theorem check_does_not_mutate (s : Snapshot) :
    checkReportOnly {
      cmd := .check
      harmonious := true
      before := s
      after := applyCheck s
    } := by
  intro _
  rfl

def check_report_only : CheckResult :=
  let t : Transition := {
    cmd := .check
    harmonious := false
    before := sampleOpenSnapshot
    after := applyCheck sampleOpenSnapshot
  }
  expectTrue (checkReportOnlyBool t)
    "accord check mutated gate, lock, or bead state"
    (s!"gateOpen={t.after.gateOpen}, locked={t.after.locked}, closed={t.after.closed}")
    ["before=open-gate", "accord check", "after=unchanged"]

/-- Negative probe: a check that closes the bead must fail the report-only invariant. -/
def bad_check_closes_bead_must_fail : CheckResult :=
  let before := sampleOpenSnapshot
  let after := { before with closed := true }
  let t : Transition := { cmd := .check, harmonious := true, before := before, after := after }
  expectTrue (checkReportOnlyBool t)
    "A mutating check is rejected as expected"
    (s!"closedBefore={before.closed}, closedAfter={after.closed}")
    ["accord check", "closed bead"]

end B_check_report
