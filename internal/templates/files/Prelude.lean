/-
  Accord Prelude — zero-Mathlib harmony primitives for Beads plan verification.
  Provides executable counterexamples, negative non-vacuity checks, inhabited
  model witnesses, and JSON witness serialization for `accord check` / `accord gate`.
-/

namespace Accord

structure Counterexample where
  summary : String
  state   : String := ""
  trace   : List String := []
  deriving Repr, BEq, DecidableEq

inductive CheckResult where
  | ok
  | fail (ce : Counterexample)
  deriving Repr, BEq, DecidableEq

def CheckResult.isOk : CheckResult → Bool
  | .ok => true
  | .fail _ => false

def CheckResult.isFail : CheckResult → Bool
  | .ok => false
  | .fail _ => true

/-- Assert a decidable boolean condition, returning a concrete Counterexample on failure. -/
def expectTrue (cond : Bool) (summary : String) (state : String := "") (trace : List String := []) : CheckResult :=
  if cond then .ok else .fail { summary, state, trace }

/-- Run a sequence of executable checks, stopping at the first counterexample. -/
def checkAll : List CheckResult → CheckResult
  | [] => .ok
  | .ok :: rest => checkAll rest
  | (.fail ce) :: _ => .fail ce

/-- Helper for anti-vacuity `modelWitness` declarations: proves a state type + invariant is inhabited. -/
structure InhabitedModel (α : Type) (inv : α → Prop) where
  witness : α
  isValid : inv witness

private def escapeJsonChar (c : Char) : String :=
  match c with
  | '"'  => "\\\""
  | '\\' => "\\\\"
  | '\n' => "\\n"
  | '\r' => "\\r"
  | '\t' => "\\t"
  | _    => String.singleton c

def escapeJson (s : String) : String :=
  String.join (s.toList.map escapeJsonChar)

def quoteJson (s : String) : String :=
  "\"" ++ escapeJson s ++ "\""

def stringListToJson (xs : List String) : String :=
  "[" ++ String.intercalate "," (xs.map quoteJson) ++ "]"

/-- Serialize one CheckResult entry for `accord check`'s witness runner. -/
def checkResultToJson (beadId sym kind : String) (r : CheckResult) : String :=
  match r with
  | .ok =>
    "{" ++
    "\"beadId\":" ++ quoteJson beadId ++ "," ++
    "\"symbol\":" ++ quoteJson sym ++ "," ++
    "\"kind\":" ++ quoteJson kind ++ "," ++
    "\"passed\":true," ++
    "\"summary\":\"ok\"," ++
    "\"state\":\"\"," ++
    "\"trace\":[]" ++
    "}"
  | .fail ce =>
    "{" ++
    "\"beadId\":" ++ quoteJson beadId ++ "," ++
    "\"symbol\":" ++ quoteJson sym ++ "," ++
    "\"kind\":" ++ quoteJson kind ++ "," ++
    "\"passed\":false," ++
    "\"summary\":" ++ quoteJson ce.summary ++ "," ++
    "\"state\":" ++ quoteJson ce.state ++ "," ++
    "\"trace\":" ++ stringListToJson ce.trace ++
    "}"

end Accord
