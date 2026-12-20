import Plan.Prelude
import Plan.Domain.Contract

open Accord Plan.Domain.Contract

namespace B_anti_weaken

def sample_valid_state : InhabitedModel Lock lockValid :=
  { witness := { lockedSig := 7, currentSig := 7, reopened := false, superseded := false }
  , isValid := by
      simp [lockValid] }

/-- An unchanged signature keeps a lock valid. -/
theorem unchanged_lock_holds (l : Lock) (h : l.currentSig = l.lockedSig) : lockValid l := by
  simp [lockValid, h]

/-- Reopening a bead permits the locked signature to change. -/
theorem reopened_lock_may_change (l : Lock) (h : l.reopened = true) : lockValid l := by
  simp [lockValid, h]

/-- An explicit supersedes edge permits the locked signature to change. -/
theorem superseded_lock_may_change (l : Lock) (h : l.superseded = true) : lockValid l := by
  simp [lockValid, h]

def check_lock_stable : CheckResult :=
  let l : Lock := { lockedSig := 7, currentSig := 7, reopened := false, superseded := false }
  expectTrue (lockValidBool l)
    "Locked signature changed without reopen or supersede"
    (s!"locked={l.lockedSig}, current={l.currentSig}")
    ["lock signature 7", "recheck signature 7"]

/-- Negative probe: silently changing a locked signature must fail. -/
def bad_weaken_must_fail : CheckResult :=
  let l : Lock := { lockedSig := 7, currentSig := 9, reopened := false, superseded := false }
  expectTrue (lockValidBool l)
    "Weakened locked signature is rejected as expected"
    (s!"locked={l.lockedSig}, current={l.currentSig}")
    ["lock signature 7", "rewrite signature 9"]

end B_anti_weaken
