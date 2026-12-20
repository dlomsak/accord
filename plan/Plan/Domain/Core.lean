/-
  Starter modular domain file for Accord plan formalizations.
  Split large domains into separate files under `plan/Plan/Domain/<Area>.lean`
  so editing one area preserves cached `.olean` artifacts in unrelated domains.
-/
import Plan.Prelude

namespace Plan.Domain.Core

/-- Replace or extend with your repository's shared domain states and invariants. -/
structure PlanMeta where
  version : Nat := 1
  deriving Repr, BEq, DecidableEq

end Plan.Domain.Core
