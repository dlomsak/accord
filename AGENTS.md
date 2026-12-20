<!-- accord:start -->
## Accord: Lean 4 Plan-Harmony Checker for Beads

This repository uses **Accord** with **Beads (`bd`)** so planned changes can be checked for consistency before implementation. Accord proves the Lean plan. It calls `bd` for Beads state, and it does not intercept `bd`. It does not prove that application code matches the spec.

### Workflow

1. **Plan with Beads.** Create plan beads with `bd create`, or pour the Accord formula with `bd mol pour accord-plan --var feature="<name>"`. Pouring creates a formalize task, a blocking `gate` bead, and an implement task. The implement task stays out of `bd ready` until `accord gate` resolves the gate.
2. **Formalize each non-waived plan bead** as its own Lean 4 module:
   - Put the spec in `plan/Plan/Beads/<ModuleName>.lean`.
   - Keep shared domain types under `plan/Plan/Domain/<Area>.lean`.
   - Link the bead with `bd update <id> --metadata`:
     ```json
     {
       "accord": {
         "module": "Plan.Beads.B_example",
         "theorems": ["B_example.preserves_invariants"],
         "checks": ["B_example.check_transitions"],
         "expectFails": ["B_example.bad_case_must_fail"],
         "modelWitness": "B_example.sample_valid_state"
       }
     }
     ```
   - Waive purely cosmetic chores instead of writing boilerplate:
     ```json
     { "accord": { "waived": true, "reason": "CSS spacing tweak" } }
     ```
3. **Iterate with counterexamples.** Run `accord check <id>` or `accord counterexample --module Plan.Beads.X <expr>`. If a new requirement conflicts with an accepted behavior, assess whether the new requirement explicitly acknowledges that existing behavior. If it does, the intent to supersede the old requirement is clear: record the conflict, supersede the old bead, and incorporate the new requirement. If it does not, stop and report the conflict with the counterexample. Do not weaken the existing invariant to make an unacknowledged requirement pass.
4. **Unlock implementation with `accord gate <id>`.** This is the step that verifies the plan, locks signatures in `plan/accord.lock`, stamps `metadata.accord.proofCert`, and resolves the blocking gate.

### Rules

- Invoke `accord check` and `accord gate` yourself. Beads hooks only mark changed formalized beads `accord:stale`.
- Do not hand-edit `plan/Plan/Harmony.lean`.
- Do not use `sorry`, `admit`, `axiom`, `unsafe`, `native_decide`, `@[extern]`, or `implemented_by`.
- Do not weaken locked invariants in `plan/accord.lock`. When the new requirement explicitly supersedes an accepted behavior, reopen the bead or replace it with `bd dep add <new-id> <old-id> -t supersedes`.
- When a conflict is surfaced, infer the resolution only when the new requirement clearly recognizes the prior behavior and intends to replace it. Otherwise stop and report the conflict.
- Provide an inhabited `modelWitness` and at least one negative `expectFails` probe when the spec can be vacuous.
- Resolve Accord gates with `accord gate`, not `bd gate resolve` or `bd close --force`.
- If implementation and spec disagree, stop and decide whether the spec or the code is wrong. Change that artifact, then re-check.
<!-- accord:end -->
