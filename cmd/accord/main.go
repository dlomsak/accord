package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/dlomsak/accord/internal/bd"
	"github.com/dlomsak/accord/internal/checker"
	"github.com/dlomsak/accord/internal/gate"
	"github.com/dlomsak/accord/internal/initcmd"
	"github.com/dlomsak/accord/internal/schema"
)

const version = "0.1.0"

func main() {
	os.Exit(run(os.Args[1:]))
}

func run(args []string) int {
	if len(args) == 0 || args[0] == "-h" || args[0] == "--help" || args[0] == "help" && len(args) == 1 {
		printUsage()
		return 0
	}
	if args[0] == "-v" || args[0] == "--version" || args[0] == "version" {
		fmt.Printf("accord %s\n", version)
		return 0
	}

	sub := args[0]
	rest := args[1:]
	if sub == "help" {
		return printCommandHelp(rest[0])
	}

	switch sub {
	case "init":
		return runInit(rest)
	case "check":
		return runCheck(rest)
	case "gate":
		return runGate(rest)
	case "counterexample":
		return runCounterexample(rest)
	case "status":
		return runStatus(rest)
	default:
		fmt.Fprintf(os.Stderr, "accord: unknown command %q\n\n", sub)
		printUsage()
		return 2
	}
}

func printUsage() {
	fmt.Print(`Accord — Lean 4 plan-harmony checker for Beads (bd)

Accord proves that formalized plan beads are consistent with each other.
It calls bd when it needs Beads state. Agents still use bd directly, and they
invoke accord check / accord gate themselves.

Usage:
  accord init [--dir .] [--init-beads] [--prefix app] [--pre-push] [--ci] [--skip-warm] [--json]
  accord check [<bead-or-epic-id>] [--dir .] [--all] [--strict] [--json]
  accord gate <bead-or-epic-id> [--dir .] [--strict] [--json]
  accord counterexample [--dir .] [--module Plan.Beads.X] <expr> [--json]
  accord status [--dir .] [--json]
  accord help [command]

Exit codes:
  0  Harmonious / command succeeded
  1  Plan conflict, counterexample, vacuous spec, weakened signature, coverage gap, or axiom violation
  2  Invalid usage, missing bead/file, or Lean syntax/build error
`)
}

func printCommandHelp(cmd string) int {
	switch cmd {
	case "init":
		fmt.Print(`Usage: accord init [flags]

Scaffold an Accord workspace: plan/ Lake project, lockfile, Beads formula,
stale-marking hooks, and AGENTS.md guidance.

Flags:
  --dir .            Target workspace directory
  --init-beads       Run bd init if .beads/ is missing
  --prefix app       Beads issue prefix when using --init-beads
  --pre-push         Install a fail-closed git pre-push harmony check
  --ci               Write .github/workflows/accord.yml
  --skip-warm        Skip pre-warming base Lean .olean artifacts
  --json             Output JSON
`)
	case "check":
		fmt.Print(`Usage: accord check [<bead-or-epic-id>] [flags]

Verify plan harmony. With no id, checks every active formalized bead.
This command reports findings; it does not change bead state or close gates.

Flags:
  --dir .    Workspace directory
  --all      Check all non-superseded formalized beads
  --strict   Fail if any non-waived plan bead is unformalized
  --json     Output JSON
`)
	case "gate":
		fmt.Print(`Usage: accord gate <bead-or-epic-id> [flags]

Prove harmony for a bead, epic, or gate. On success, lock signatures,
stamp proofCert, close verified plan beads, and resolve associated gates.
On failure, mark the target accord=conflict and leave gates open.

Flags:
  --dir .    Workspace directory
  --strict   Fail if any non-waived plan bead is unformalized
  --json     Output JSON
`)
	case "counterexample":
		fmt.Print(`Usage: accord counterexample [--module Plan.Beads.X] <expr> [flags]

Run an executable Accord.CheckResult expression and print a concrete
counterexample when the check fails.

Flags:
  --dir .                 Workspace directory
  --module Plan.Beads.X   Lean module to import
  --json                  Output JSON
`)
	case "status":
		fmt.Print(`Usage: accord status [flags]

Show coverage, open gates, ready work, and per-bead Accord state.

Flags:
  --dir .    Workspace directory
  --json     Output JSON
`)
	default:
		fmt.Fprintf(os.Stderr, "accord: unknown command %q\n\n", cmd)
		printUsage()
		return 2
	}
	return 0
}

func parseFlags(fs *flag.FlagSet, args []string, help func()) (int, bool) {
	fs.SetOutput(io.Discard)
	fs.Usage = func() {}
	if err := fs.Parse(reorderFlags(args)); err != nil {
		if err == flag.ErrHelp {
			help()
			return 0, false
		}
		fmt.Fprintf(os.Stderr, "accord: %v\n\n", err)
		help()
		return 2, false
	}
	return 0, true
}

func runInit(args []string) int {
	fs := flag.NewFlagSet("init", flag.ContinueOnError)
	dir := fs.String("dir", ".", "Target workspace directory")
	initBeads := fs.Bool("init-beads", false, "Initialize .beads/ via `bd init` if missing")
	prefix := fs.String("prefix", "", "Beads issue prefix when using --init-beads")
	prePush := fs.Bool("pre-push", false, "Install git pre-push harmony check hook")
	ci := fs.Bool("ci", false, "Write .github/workflows/accord.yml CI workflow")
	skipWarm := fs.Bool("skip-warm", false, "Skip pre-warming base Lean .olean artifacts")
	jsonOut := fs.Bool("json", false, "Output JSON")

	help := func() { printCommandHelp("init") }
	if code, ok := parseFlags(fs, args, help); !ok {
		return code
	}
	res, err := initcmd.Run(initcmd.Options{
		WorkspaceDir: *dir,
		InitBeads:    *initBeads,
		Prefix:       *prefix,
		PrePush:      *prePush,
		CI:           *ci,
		SkipWarm:     *skipWarm,
	})
	if err != nil {
		return printError(err, *jsonOut)
	}
	if *jsonOut {
		emitJSON(res)
		return 0
	}
	fmt.Printf("Accord initialized in %s\n", res.WorkspaceDir)
	fmt.Printf("  Beads:     %s\n", res.BeadsVersion)
	fmt.Printf("  Toolchain: %s\n", res.LeanToolchain)
	if len(res.Created) > 0 {
		fmt.Printf("  Created:   %s\n", strings.Join(res.Created, ", "))
	}
	if len(res.Updated) > 0 {
		fmt.Printf("  Updated:   %s\n", strings.Join(res.Updated, ", "))
	}
	if res.WarmedOleans {
		fmt.Println("  .olean:    base Plan.Prelude & Plan.Domain.Core pre-warmed")
	}
	fmt.Print(`
Next:
  1. Formalize each plan bead in plan/Plan/Beads/ and set metadata.accord
  2. Run accord check while iterating
  3. Run accord gate <id> to prove harmony and unlock implementation

Accord marks changed formalized beads stale, but it does not intercept bd.
Invoke check and gate yourself. Optional later checks: accord init --pre-push --ci
`)
	return 0
}

func runCheck(args []string) int {
	fs := flag.NewFlagSet("check", flag.ContinueOnError)
	dir := fs.String("dir", ".", "Workspace directory")
	all := fs.Bool("all", false, "Check all non-superseded formalized beads")
	strict := fs.Bool("strict", false, "Fail if any non-waived plan bead is unformalized")
	jsonOut := fs.Bool("json", false, "Output JSON")

	help := func() { printCommandHelp("check") }
	if code, ok := parseFlags(fs, args, help); !ok {
		return code
	}
	targetID := ""
	if fs.NArg() > 0 {
		targetID = fs.Arg(0)
	}

	ws, err := filepath.Abs(*dir)
	if err != nil {
		return printError(err, *jsonOut)
	}
	bdClient, err := bd.NewClient(ws)
	if err != nil {
		return printError(err, *jsonOut)
	}
	beads, err := bdClient.Export()
	if err != nil {
		return printError(err, *jsonOut)
	}

	var chk checker.Checker = checker.NewLeanChecker(ws)
	report, err := chk.Check(checker.CheckRequest{
		WorkspaceDir: ws,
		Beads:        beads,
		TargetID:     targetID,
		IncludeAll:   *all || targetID == "",
		Strict:       *strict,
	})
	if err != nil {
		return printError(err, *jsonOut)
	}

	if *jsonOut {
		emitJSON(report)
	} else {
		printCheckReport(report)
	}
	return exitCodeForReport(report)
}

func runGate(args []string) int {
	fs := flag.NewFlagSet("gate", flag.ContinueOnError)
	dir := fs.String("dir", ".", "Workspace directory")
	strict := fs.Bool("strict", false, "Fail if any non-waived plan bead is unformalized")
	jsonOut := fs.Bool("json", false, "Output JSON")

	help := func() { printCommandHelp("gate") }
	if code, ok := parseFlags(fs, args, help); !ok {
		return code
	}
	if fs.NArg() < 1 {
		return printError(fmt.Errorf("usage: accord gate <bead-or-epic-id> [--strict] [--json]"), *jsonOut)
	}
	targetID := fs.Arg(0)

	ws, err := filepath.Abs(*dir)
	if err != nil {
		return printError(err, *jsonOut)
	}
	bdClient, err := bd.NewClient(ws)
	if err != nil {
		return printError(err, *jsonOut)
	}
	var chk checker.Checker = checker.NewLeanChecker(ws)

	res, err := gate.Run(bdClient, chk, gate.Options{
		WorkspaceDir: ws,
		TargetID:     targetID,
		Strict:       *strict,
	})
	if err != nil {
		return printError(err, *jsonOut)
	}

	if *jsonOut {
		emitJSON(res)
	} else {
		printCheckReport(&res.Report)
		if res.Accepted {
			fmt.Printf("GATE ACCEPTED: %s (manifest %s)\n", res.TargetID, res.Report.ManifestHash)
			if len(res.LockedBeadIDs) > 0 {
				fmt.Printf("  Locked in plan/accord.lock: %s\n", strings.Join(res.LockedBeadIDs, ", "))
			}
			if len(res.ResolvedGateIDs) > 0 {
				fmt.Printf("  Resolved gates:             %s\n", strings.Join(res.ResolvedGateIDs, ", "))
			}
			if len(res.UnblockedTasks) > 0 {
				names := make([]string, 0, len(res.UnblockedTasks))
				for _, t := range res.UnblockedTasks {
					names = append(names, fmt.Sprintf("%s (%s)", t.ID, t.Title))
				}
				fmt.Printf("  Newly unblocked in bd ready: %s\n", strings.Join(names, ", "))
			}
		} else {
			fmt.Printf("GATE REJECTED: %s remains blocked (%s)\n", res.TargetID, res.Report.Status)
		}
	}

	if res.Accepted {
		return 0
	}
	return exitCodeForReport(&res.Report)
}

func runCounterexample(args []string) int {
	fs := flag.NewFlagSet("counterexample", flag.ContinueOnError)
	dir := fs.String("dir", ".", "Workspace directory")
	mod := fs.String("module", "", "Optional Lean module to import (e.g. Plan.Beads.B_001)")
	jsonOut := fs.Bool("json", false, "Output JSON")

	help := func() { printCommandHelp("counterexample") }
	if code, ok := parseFlags(fs, args, help); !ok {
		return code
	}
	if fs.NArg() < 1 {
		return printError(fmt.Errorf("usage: accord counterexample [--module Plan.Beads.X] <expr>"), *jsonOut)
	}
	expr := strings.Join(fs.Args(), " ")

	ws, err := filepath.Abs(*dir)
	if err != nil {
		return printError(err, *jsonOut)
	}
	var chk checker.Checker = checker.NewLeanChecker(ws)
	rep, err := chk.Counterexample(checker.CounterexampleRequest{
		WorkspaceDir: ws,
		Module:       *mod,
		Expr:         expr,
	})
	if err != nil {
		return printError(err, *jsonOut)
	}

	if *jsonOut {
		emitJSON(rep)
	} else if rep.Found && rep.Counterexample != nil {
		fmt.Printf("COUNTEREXAMPLE FOUND (%s): %s\n", rep.Kind, rep.Counterexample.Summary)
		if rep.Counterexample.State != "" {
			fmt.Printf("  State: %s\n", rep.Counterexample.State)
		}
		if len(rep.Counterexample.Trace) > 0 {
			fmt.Printf("  Trace: %s\n", strings.Join(rep.Counterexample.Trace, " -> "))
		}
	} else {
		fmt.Printf("NO COUNTEREXAMPLE FOUND (%s)\n", rep.Kind)
	}
	if rep.Found {
		return 1
	}
	return 0
}

func runStatus(args []string) int {
	fs := flag.NewFlagSet("status", flag.ContinueOnError)
	dir := fs.String("dir", ".", "Workspace directory")
	jsonOut := fs.Bool("json", false, "Output JSON")

	help := func() { printCommandHelp("status") }
	if code, ok := parseFlags(fs, args, help); !ok {
		return code
	}
	ws, err := filepath.Abs(*dir)
	if err != nil {
		return printError(err, *jsonOut)
	}
	bdClient, err := bd.NewClient(ws)
	if err != nil {
		return printError(err, *jsonOut)
	}
	var chk checker.Checker = checker.NewLeanChecker(ws)

	st, err := gate.BuildStatus(bdClient, chk, ws)
	if err != nil {
		return printError(err, *jsonOut)
	}
	if *jsonOut {
		emitJSON(st)
		return 0
	}

	fmt.Printf("Accord Status (%s)\n", st.Workspace)
	fmt.Printf("  Backend:    %s (%s)\n", st.Backend, st.BackendVersion)
	fmt.Printf("  Coverage:   %d formalized, %d waived, %d unformalized (%d total plan beads)\n",
		st.Coverage.Formalized, st.Coverage.Waived, st.Coverage.Unformalized, st.Coverage.TotalPlanBeads)
	fmt.Printf("  Open Gates: %d\n", len(st.OpenGates))
	for _, g := range st.OpenGates {
		fmt.Printf("    - [gate] %s: %s\n", g.ID, g.Title)
	}
	fmt.Printf("  Ready Work: %d\n", len(st.ReadyBeads))
	for _, r := range st.ReadyBeads {
		fmt.Printf("    - [%s] %s: %s\n", r.IssueType, r.ID, r.Title)
	}
	if len(st.Entries) > 0 {
		fmt.Println("  Plan Beads:")
		for _, e := range st.Entries {
			lockTag := ""
			if e.Locked {
				lockTag = " [locked]"
			}
			extra := e.Module
			if e.AccordKind == "waived" {
				extra = "waived: " + e.WaiveReason
			}
			fmt.Printf("    - %-14s %-12s %-10s %s%s\n", e.ID, e.AccordKind, e.Status, extra, lockTag)
		}
	}
	return 0
}

func printCheckReport(r *schema.CheckReport) {
	fmt.Printf("Accord check [%s] (%dms): %s (%d modules, %d/%d formalized, %d waived)\n",
		r.Target, r.DurationMs, r.Status, len(r.Modules), r.Coverage.Formalized, r.Coverage.TotalPlanBeads, r.Coverage.Waived)
	if len(r.Axioms) > 0 {
		fmt.Printf("  Axioms: %s\n", strings.Join(r.Axioms, ", "))
	}
	for _, f := range r.Findings {
		fmt.Printf("  [%s] %s\n", f.Code, f.Message)
		if f.Counterexample != nil {
			if f.Counterexample.State != "" {
				fmt.Printf("    State: %s\n", f.Counterexample.State)
			}
			if len(f.Counterexample.Trace) > 0 {
				fmt.Printf("    Trace: %s\n", strings.Join(f.Counterexample.Trace, " -> "))
			}
		}
		if f.Hint != "" {
			fmt.Printf("    Hint:  %s\n", f.Hint)
		}
	}
	if r.Diagnostics != "" {
		fmt.Printf("  Lean diagnostics:\n%s\n", r.Diagnostics)
	}
}

func exitCodeForReport(r *schema.CheckReport) int {
	if r.Passed {
		return 0
	}
	if r.Status == schema.StatusLeanError {
		return 2
	}
	return 1
}

func printError(err error, jsonOut bool) int {
	if jsonOut {
		emitJSON(map[string]string{"error": err.Error()})
	} else {
		fmt.Fprintf(os.Stderr, "Error: %s\n", err.Error())
	}
	return 2
}

func emitJSON(v interface{}) {
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	_ = enc.Encode(v)
}

// reorderFlags allows flags to appear after positional arguments (e.g. `accord gate bd-1 --json`),
// since Go's standard flag.FlagSet stops parsing at the first non-flag token.
func reorderFlags(args []string) []string {
	var flags, pos []string
	boolFlags := map[string]bool{
		"--init-beads": true,
		"--pre-push":   true,
		"--ci":         true,
		"--skip-warm":  true,
		"--json":       true,
		"--all":        true,
		"--strict":     true,
		"-h":           true,
		"--help":       true,
	}
	for i := 0; i < len(args); i++ {
		a := args[i]
		if strings.HasPrefix(a, "-") {
			flags = append(flags, a)
			if !strings.Contains(a, "=") && !boolFlags[a] && i+1 < len(args) {
				flags = append(flags, args[i+1])
				i++
			}
		} else {
			pos = append(pos, a)
		}
	}
	return append(flags, pos...)
}
