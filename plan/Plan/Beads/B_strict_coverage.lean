import Plan.Prelude
import Plan.Domain.Contract

open Accord Plan.Domain.Contract

namespace B_strict_coverage

def sampleBeads : List CoverageBead :=
  [ { waived := false, formalized := true, infra := false }
  , { waived := true, formalized := false, infra := false }
  , { waived := false, formalized := false, infra := true } ]

def sample_valid_state : InhabitedModel (List CoverageBead) (fun bs => allCovered bs = true) :=
  { witness := sampleBeads
  , isValid := by
      simp [allCovered, covered, sampleBeads] }

/-- A bead is covered when it is formalized, waived, or infrastructure. -/
theorem covered_beads_pass (b : CoverageBead)
    (h : b.formalized = true ∨ b.waived = true ∨ b.infra = true) :
    covered b = true := by
  cases h with
  | inl hf => simp [covered, hf]
  | inr hrest =>
    cases hrest with
    | inl hw => simp [covered, hw]
    | inr hi => simp [covered, hi]

/-- The sample coverage list used by this repository is fully covered. -/
theorem sample_beads_are_covered : allCovered sampleBeads = true := by
  simp [allCovered, covered, sampleBeads]

def check_strict_coverage : CheckResult :=
  expectTrue (allCovered sampleBeads)
    "Strict coverage rejected a formalized, waived, or infra bead"
    "formalized + waived + infra"
    ["formalized bead", "waived chore", "gate infra"]

/-- Negative probe: an unformalized plan bead must fail strict coverage. -/
def bad_unformalized_must_fail : CheckResult :=
  let gap : CoverageBead := { waived := false, formalized := false, infra := false }
  expectTrue (covered gap)
    "Unformalized plan bead fails strict coverage as expected"
    "waived=false, formalized=false, infra=false"
    ["unformalized chore"]

end B_strict_coverage
