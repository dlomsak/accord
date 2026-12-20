# Accord

This project is inspired by the recent success of agents using Lean. The core idea is to imbue the requirements with a sense of soundness as they are planned, and to offer a means of detecting conflicts among them without reconsidering all tasks anew from their text.

Accord is a Lean 4 plan-harmony checker for [Beads](https://github.com/gastownhall/beads). Each formalized plan bead contributes a Lean module. When a new requirement cuts against an accepted behavior, Accord reports a concrete counterexample. If the new requirement explicitly acknowledges the existing behavior, the agent may infer that the old requirement should be superseded. Otherwise the agent should stop and report the conflict before implementation starts.

Accord is a standalone CLI. It calls `bd` to read Beads state and, after a successful gate, to stamp proof certificates and resolve gates. Day-to-day tracking stays on `bd`: agents still run `bd create`, `bd ready`, and related commands directly. Accord does not intercept those commands. Agents run `accord check` and `accord gate` themselves.

This repository is the checker itself, and it uses Accord on its own Beads plan. `plan/`, `plan/accord.lock`, and the formalized contract beads live here so changes to Accord are checked with Accord.

## Where Accord sits

Beads remains the tracker. Lean remains the prover. Accord is the checker between them.

![How Accord sits between Beads and Lean](docs/ecosystem.svg)

The figure shows the handoff: Beads holds the plan and the gate, the agent writes the Lean modules, and Accord is the only step that asks Lean whether those modules still agree. `accord check` reports. `accord gate` writes back.

## What Accord checks

- Executable invariants and negative `expectFails` probes
- Lean kernel proofs, with only `propext`, `Classical.choice`, and `Quot.sound`
- Anti-weakening of previously accepted signatures in `plan/accord.lock`
- Coverage: every non-waived plan bead is formalized or explicitly waived under `--strict`

Accord does **not** prove that application code implements the Lean spec. If code and spec disagree, the agent decides whether the goal or the code should change.

## Requirements

- Linux or macOS
- Go 1.24+
- Beads (`bd`) 1.4.0+
- Lean 4 and Lake, usually via [elan](https://github.com/leanprover/elan)

## Install

From a clone:

```bash
git clone https://github.com/dlomsak/accord.git
cd accord
make install
```

This builds `accord` and copies it to `~/.local/bin/accord`.

Or install with Go:

```bash
go install github.com/dlomsak/accord/cmd/accord@latest
```

## Quick start

In a Beads repository:

```bash
accord init
```

In a fresh repository:

```bash
accord init --init-beads --prefix app
```

Then:

```bash
accord check
accord gate <bead-or-epic-id>
accord status
```

Optional later checks:

```bash
accord init --pre-push --ci
```

`--pre-push` installs a fail-closed git hook that runs `accord check --all --strict`. `--ci` writes `.github/workflows/accord.yml`. Both are opt-in.

`bd mol pour accord-plan --var feature="<name>"` creates a formalize task, a blocking gate bead, and an implement task. Run `accord gate` to resolve that gate.

## Workflow

1. Create plan beads, including a `gate` that blocks implementation.
2. Write `plan/Plan/Beads/<Module>.lean` and attach `metadata.accord`.
3. Run `accord check` while iterating. Conflicts come back with a state and trace. If the new requirement explicitly acknowledges the existing behavior, supersede the old requirement. Otherwise stop and report the conflict.
4. Run `accord gate <id>` to lock signatures, stamp a proof certificate, and resolve the gate.
5. Implement the unblocked work. If the code and spec disagree, change one of them and re-check.

Waive cosmetic chores instead of writing empty Lean:

```json
{ "accord": { "waived": true, "reason": "CSS spacing tweak" } }
```

Formalized bead metadata:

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

When the new requirement explicitly supersedes an accepted invariant, reopen the bead or add a Beads `supersedes` edge:

```bash
bd dep add <new-id> <old-id> -t supersedes
```

## Commands

| Command | Purpose |
|---|---|
| `accord init` | Scaffold `plan/`, formula, stale-marking hooks, and `AGENTS.md` |
| `accord check [<id>]` | Report harmony; does not change bead state |
| `accord gate <id>` | Prove harmony and unlock implementation |
| `accord counterexample <expr>` | Run one executable check |
| `accord status` | Show coverage, gates, and ready work |

All commands accept `--json`. `accord help <command>` prints command flags.

Exit codes:

- `0` harmonious or command succeeded
- `1` conflict, counterexample, vacuous spec, weakened signature, coverage gap, or axiom violation
- `2` invalid usage, missing bead/file, or Lean build error

## Files Accord writes

| Path | Role |
|---|---|
| `plan/` | Lake project for the plan model |
| `plan/Plan/Prelude.lean` | Shared Accord primitives |
| `plan/Plan/Beads/` | One module per formalized bead |
| `plan/Plan/Harmony.lean` | Generated; do not edit |
| `plan/accord.lock` | Locked signatures of accepted beads |
| `.beads/formulas/accord-plan.formula.toml` | Formalize → gate → implement |
| `.beads/hooks/on_create`, `on_update` | Mark changed formalized beads stale |
| `AGENTS.md` | Marker-delimited agent workflow |

The Beads hooks run after a mutation and cannot reject a write. `bd gate resolve` and `bd close --force` still work unless a later check catches the result. That is the Accord contract: discipline plus optional git/CI re-verification.

## Demo

```bash
make demo
```

The conflict demo initializes a temporary workspace, locks a ledger invariant, shows a refund requirement fail with a counterexample, rejects a weakened signature, then expands scope and unlocks implementation.

## Development

```bash
make build
make test
make check
make demo
```

Tests use the real `bd` and Lean toolchains in temporary directories. `make check` builds this tree's `accord` binary and runs `accord check --all --strict` against this repository's own plan.

## License

Accord is released under the MIT License. See [LICENSE](LICENSE). Copyright (c) 2026 Dan Lomsak.
