package checker

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/dlomsak/accord/internal/lockfile"
	"github.com/dlomsak/accord/internal/manifest"
	"github.com/dlomsak/accord/internal/schema"
)

var allowedAxioms = map[string]bool{
	"propext":          true,
	"Classical.choice": true,
	"Quot.sound":       true,
}

type forbiddenRule struct {
	re     *regexp.Regexp
	reason string
}

var forbiddenRules = []forbiddenRule{
	{regexp.MustCompile(`\bsorry\b`), "`sorry` is forbidden in Accord plan formalizations"},
	{regexp.MustCompile(`\badmit\b`), "`admit` is forbidden in Accord plan formalizations"},
	{regexp.MustCompile(`\baxiom\b`), "custom `axiom` declarations are forbidden in Accord plan formalizations"},
	{regexp.MustCompile(`\bunsafe\b`), "`unsafe` blocks are forbidden in Accord plan formalizations"},
	{regexp.MustCompile(`\bnative_decide\b`), "`native_decide` trusts the code generator; use kernel-checked `decide`, `omega`, or tactics"},
	{regexp.MustCompile(`@\[[^\]]*extern[^\]]*\]`), "`@[extern]` declarations are forbidden in Accord plan formalizations"},
	{regexp.MustCompile(`\bimplemented_by\b`), "`implemented_by` overrides are forbidden in Accord plan formalizations"},
}

var wsRe = regexp.MustCompile(`\s+`)

// LeanChecker implements Checker using per-bead `.olean` incremental Lake builds.
type LeanChecker struct {
	WorkspaceDir string
}

// NewLeanChecker returns a LeanChecker bound to workspaceDir.
func NewLeanChecker(workspaceDir string) *LeanChecker {
	return &LeanChecker{WorkspaceDir: workspaceDir}
}

func (l *LeanChecker) Name() string { return "lean4" }

func (l *LeanChecker) planDir() string {
	return filepath.Join(l.WorkspaceDir, "plan")
}

func (l *LeanChecker) env() []string {
	env := os.Environ()
	if home, err := os.UserHomeDir(); err == nil {
		elanBin := filepath.Join(home, ".elan", "bin")
		localBin := filepath.Join(home, ".local", "bin")
		env = ensurePath(env, elanBin)
		env = ensurePath(env, localBin)
	}
	return env
}

func ensurePath(env []string, dir string) []string {
	for i, kv := range env {
		if strings.HasPrefix(kv, "PATH=") {
			val := strings.TrimPrefix(kv, "PATH=")
			if !strings.Contains(val, dir) {
				env[i] = "PATH=" + dir + string(os.PathListSeparator) + val
			}
			return env
		}
	}
	return append(env, "PATH="+dir)
}

func (l *LeanChecker) runCmd(dir string, name string, args ...string) (string, string, int, error) {
	bin := name
	if home, err := os.UserHomeDir(); err == nil {
		cand := filepath.Join(home, ".elan", "bin", name)
		if info, err := os.Stat(cand); err == nil && !info.IsDir() {
			bin = cand
		}
	}
	cmd := exec.Command(bin, args...)
	cmd.Dir = dir
	cmd.Env = l.env()
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	exitCode := 0
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			exitCode = ee.ExitCode()
		} else {
			return stdout.String(), stderr.String(), -1, err
		}
	}
	return stdout.String(), stderr.String(), exitCode, nil
}

// Version returns the installed Lean 4 version string.
func (l *LeanChecker) Version() (string, error) {
	dir := l.planDir()
	if _, err := os.Stat(dir); err != nil {
		dir = l.WorkspaceDir
	}
	stdout, stderr, code, err := l.runCmd(dir, "lean", "--version")
	if err != nil || code != 0 {
		msg := strings.TrimSpace(stderr)
		if msg == "" && err != nil {
			msg = err.Error()
		}
		return "", fmt.Errorf("lean --version failed: %s", msg)
	}
	return strings.TrimSpace(stdout), nil
}

type witnessOutput struct {
	BeadID  string   `json:"beadId"`
	Symbol  string   `json:"symbol"`
	Kind    string   `json:"kind"` // check | expectFail
	Passed  bool     `json:"passed"`
	Summary string   `json:"summary"`
	State   string   `json:"state"`
	Trace   []string `json:"trace"`
}

// Check executes the full Accord verification pipeline:
//  1. Selection & strict coverage audit
//  2. Lexical anti-cheat scan across all active `.lean` files
//  3. Incremental parallel `lake build` of active bead modules (preserving cached `.olean`s)
//  4. Counterexample-first execution of `checks` and `expectFails` negative probes
//  5. Deterministic `Plan/Harmony.lean` kernel check, then a structured Meta audit
//     that writes theorem types and axiom sets to `plan/.accord_audit.json`
//  6. Anti-weakening lockfile verification against `plan/accord.lock`
func (l *LeanChecker) Check(req CheckRequest) (*schema.CheckReport, error) {
	start := time.Now()
	if req.WorkspaceDir != "" {
		l.WorkspaceDir = req.WorkspaceDir
	}
	planDir := l.planDir()
	if _, err := os.Stat(filepath.Join(planDir, "lakefile.toml")); err != nil {
		return nil, fmt.Errorf("missing %s/lakefile.toml — run `accord init` first", planDir)
	}

	leanVer, _ := l.Version()
	if leanVer == "" {
		leanVer = "Lean 4"
	}

	sel := manifest.Select(req.Beads, req.TargetID, req.IncludeAll)
	modules := manifest.UniqueModules(sel.ActiveBeads)
	manifestHash := manifest.ComputeHash(sel.ActiveBeads)

	report := &schema.CheckReport{
		Status:         schema.StatusHarmonious,
		Passed:         true,
		Target:         sel.Target,
		Backend:        l.Name(),
		BackendVersion: leanVer,
		ManifestHash:   manifestHash,
		CheckedAt:      time.Now().UTC().Format(time.RFC3339),
		Modules:        modules,
		Axioms:         []string{},
		Coverage:       sel.Coverage,
		Findings:       []schema.Finding{},
	}

	if len(sel.ParseFindings) > 0 {
		report.Findings = append(report.Findings, sel.ParseFindings...)
		return finalizeReport(report, start), nil
	}

	if req.Strict && sel.Coverage.Unformalized > 0 {
		for _, id := range sel.Coverage.UnformalizedIDs {
			report.Findings = append(report.Findings, schema.Finding{
				Code:    schema.StatusCoverageGap,
				BeadID:  id,
				Message: fmt.Sprintf("Plan bead %s is neither formalized (`metadata.accord.module`) nor explicitly waived (`metadata.accord.waived: true`)", id),
				Hint:    fmt.Sprintf("Formalize %s in plan/Plan/Beads/ or waive it with `bd update %s --metadata '{\"accord\":{\"waived\":true,\"reason\":\"...\"}}'`.", id, id),
			})
		}
	}

	// Step 2: Verify every declared module file exists and scan for forbidden keywords.
	for _, fb := range sel.ActiveBeads {
		rel := schema.ModuleToRelPath(fb.Meta.Module)
		fullPath := filepath.Join(planDir, rel)
		raw, err := os.ReadFile(fullPath)
		if err != nil {
			report.Findings = append(report.Findings, schema.Finding{
				Code:    schema.StatusLeanError,
				BeadID:  fb.Bead.ID,
				Module:  fb.Meta.Module,
				Message: fmt.Sprintf("Lean module file %s not found for bead %s", rel, fb.Bead.ID),
				Hint:    fmt.Sprintf("Create plan/%s with the formal spec for bead %s.", rel, fb.Bead.ID),
			})
			continue
		}
		if reason := ScanLeanSafety(string(raw)); reason != "" {
			report.Findings = append(report.Findings, schema.Finding{
				Code:    schema.StatusAxiomViolation,
				BeadID:  fb.Bead.ID,
				Module:  fb.Meta.Module,
				Message: fmt.Sprintf("Bead %s (%s): %s", fb.Bead.ID, fb.Meta.Module, reason),
				Hint:    "Remove forbidden keywords and supply a kernel-checked proof (`by decide`, `by omega`, or structured tactics).",
			})
		}
	}

	// Scan shared Prelude and Domain modules so axioms or sorry cannot hide there.
	if err := scanManagedLeanSafety(planDir, filepath.Join(planDir, "Plan", "Prelude.lean"), report); err != nil {
		return nil, err
	}
	if err := scanDomainLeanSafety(planDir, report); err != nil {
		return nil, err
	}

	if hasFindingCode(report.Findings, schema.StatusAxiomViolation) || hasFindingCode(report.Findings, schema.StatusLeanError) {
		return finalizeReport(report, start), nil
	}

	// Step 3: Incrementally build all active bead modules via `lake build`.
	// Lake caches `.olean` per module and compiles independent beads in parallel.
	buildTargets := append([]string{"Plan.Prelude"}, modules...)
	buildArgs := append([]string{"build"}, buildTargets...)
	bStdout, bStderr, bCode, err := l.runCmd(planDir, "lake", buildArgs...)
	if err != nil {
		return nil, fmt.Errorf("failed to invoke lake build: %w", err)
	}
	if bCode != 0 {
		diag := combineOutput(bStdout, bStderr)
		report.Diagnostics = diag
		report.Findings = append(report.Findings, schema.Finding{
			Code:    schema.StatusLeanError,
			Message: "Lean 4 incremental build failed for one or more bead modules",
			Hint:    "Inspect the Lean diagnostics. Run `accord counterexample` on executable checks to check whether the requirement itself conflicts with existing behaviors.",
		})
		return finalizeReport(report, start), nil
	}

	// Step 4: Counterexample-first execution of `checks` and `expectFails` negative probes.
	if manifest.HasExecutableChecks(sel.ActiveBeads) {
		checksPath := filepath.Join(planDir, ".accord_checks.lean")
		checksSrc := manifest.EmitChecksRunnerLean(sel.ActiveBeads)
		if err := os.WriteFile(checksPath, []byte(checksSrc), 0o644); err != nil {
			return nil, fmt.Errorf("write %s: %w", checksPath, err)
		}
		defer os.Remove(checksPath)

		cStdout, cStderr, cCode, err := l.runCmd(planDir, "lake", "env", "lean", "--run", checksPath)
		if err != nil {
			return nil, fmt.Errorf("failed to execute checks runner: %w", err)
		}
		if cCode != 0 {
			diag := combineOutput(cStdout, cStderr)
			report.Diagnostics = diag
			report.Findings = append(report.Findings, schema.Finding{
				Code:    schema.StatusLeanError,
				Message: "Executable witness / expectFails runner failed to typecheck or execute",
				Hint:    "Ensure every symbol in `checks` and `expectFails` has type `Accord.CheckResult`.",
			})
			return finalizeReport(report, start), nil
		}

		checksJSON, err := os.ReadFile(filepath.Join(planDir, ".accord_checks.json"))
		if err != nil {
			report.Diagnostics = combineOutput(cStdout, cStderr)
			report.Findings = append(report.Findings, schema.Finding{
				Code:    schema.StatusLeanError,
				Message: fmt.Sprintf("Witness runner did not write plan/.accord_checks.json: %v", err),
			})
			return finalizeReport(report, start), nil
		}
		defer os.Remove(filepath.Join(planDir, ".accord_checks.json"))

		var results []witnessOutput
		if err := json.Unmarshal(checksJSON, &results); err != nil {
			report.Diagnostics = string(checksJSON)
			report.Findings = append(report.Findings, schema.Finding{
				Code:    schema.StatusLeanError,
				Message: fmt.Sprintf("Failed to parse witness runner JSON output: %v", err),
			})
			return finalizeReport(report, start), nil
		}

		for _, r := range results {
			if r.Kind == "check" && !r.Passed {
				ce := schema.Counterexample{
					BeadID:  r.BeadID,
					Check:   r.Symbol,
					Summary: r.Summary,
					State:   r.State,
					Trace:   r.Trace,
				}
				report.Counterexamples = append(report.Counterexamples, ce)
				report.Findings = append(report.Findings, schema.Finding{
					Code:           schema.StatusConflict,
					BeadID:         r.BeadID,
					Symbol:         r.Symbol,
					Message:        fmt.Sprintf("Plan conflict counterexample in %s: %s", r.Symbol, r.Summary),
					Counterexample: &ce,
					Hint:           "The plan violates an executable invariant. If the new requirement explicitly acknowledges the existing behavior, supersede the old requirement. Otherwise stop and report the conflict.",
				})
			} else if r.Kind == "expectFail" && r.Passed {
				report.Findings = append(report.Findings, schema.Finding{
					Code:    schema.StatusVacuousSpec,
					BeadID:  r.BeadID,
					Symbol:  r.Symbol,
					Message: fmt.Sprintf("Negative probe %s unexpectedly PASSED on bead %s — specification may be vacuous or tautological", r.Symbol, r.BeadID),
					Hint:    "Verify that the invariant actually rejects the known-bad scenario tested by `expectFails`.",
				})
			}
		}
	}

	// Step 5: Deterministically emit `plan/Plan/Harmony.lean` and ask the kernel
	// to typecheck every declared symbol.
	harmonyPath := filepath.Join(planDir, "Plan", "Harmony.lean")
	harmonySrc := manifest.EmitHarmonyLean(sel.ActiveBeads, manifestHash)
	if err := os.WriteFile(harmonyPath, []byte(harmonySrc), 0o644); err != nil {
		return nil, fmt.Errorf("write %s: %w", harmonyPath, err)
	}

	hStdout, hStderr, hCode, err := l.runCmd(planDir, "lake", "env", "lean", harmonyPath)
	if err != nil {
		return nil, fmt.Errorf("failed to run harmony check: %w", err)
	}
	if hCode != 0 {
		diag := combineOutput(hStdout, hStderr)
		report.Diagnostics = diag
		report.Findings = append(report.Findings, schema.Finding{
			Code:    schema.StatusLeanError,
			Message: "Harmony manifest failed Lean 4 kernel typechecking",
			Hint:    "Check that all declared `theorems`, `checks`, `expectFails`, and `modelWitness` identifiers exist and match their module exports.",
		})
		return finalizeReport(report, start), nil
	}

	auditPath := filepath.Join(planDir, ".accord_audit.lean")
	auditJSONPath := filepath.Join(planDir, ".accord_audit.json")
	if err := os.WriteFile(auditPath, []byte(manifest.EmitAuditLean(sel.ActiveBeads)), 0o644); err != nil {
		return nil, fmt.Errorf("write %s: %w", auditPath, err)
	}
	defer os.Remove(auditPath)
	defer os.Remove(auditJSONPath)

	aStdout, aStderr, aCode, err := l.runCmd(planDir, "lake", "env", "lean", auditPath)
	if err != nil {
		return nil, fmt.Errorf("failed to run structured audit: %w", err)
	}
	if aCode != 0 {
		report.Diagnostics = combineOutput(aStdout, aStderr)
		report.Findings = append(report.Findings, schema.Finding{
			Code:    schema.StatusLeanError,
			Message: "Structured Lean audit failed",
			Hint:    "Check that every declared theorem, check, expectFails probe, and modelWitness exists in the imported modules.",
		})
		return finalizeReport(report, start), nil
	}

	auditBytes, err := os.ReadFile(auditJSONPath)
	if err != nil {
		report.Diagnostics = combineOutput(aStdout, aStderr)
		report.Findings = append(report.Findings, schema.Finding{
			Code:    schema.StatusLeanError,
			Message: fmt.Sprintf("Structured audit did not write plan/.accord_audit.json: %v", err),
		})
		return finalizeReport(report, start), nil
	}

	audit, err := ParseAuditJSON(auditBytes)
	if err != nil {
		report.Diagnostics = string(auditBytes)
		report.Findings = append(report.Findings, schema.Finding{
			Code:    schema.StatusLeanError,
			Message: fmt.Sprintf("Failed to parse structured audit JSON: %v", err),
		})
		return finalizeReport(report, start), nil
	}

	axiomSet := make(map[string]bool)
	for _, fb := range sel.ActiveBeads {
		for _, thm := range fb.Meta.Theorems {
			rec, ok := audit.Lookup(fb.Bead.ID, "theorem", thm)
			if !ok {
				report.Findings = append(report.Findings, schema.Finding{
					Code:    schema.StatusLeanError,
					BeadID:  fb.Bead.ID,
					Module:  fb.Meta.Module,
					Symbol:  thm,
					Message: fmt.Sprintf("Structured audit did not return theorem %q", thm),
				})
				continue
			}
			var bad []string
			for _, ax := range rec.Axioms {
				axiomSet[ax] = true
				if !allowedAxioms[ax] {
					bad = append(bad, ax)
				}
			}
			if len(bad) > 0 {
				report.Findings = append(report.Findings, schema.Finding{
					Code:    schema.StatusAxiomViolation,
					BeadID:  fb.Bead.ID,
					Module:  fb.Meta.Module,
					Symbol:  thm,
					Message: fmt.Sprintf("Theorem %s depends on disallowed axioms: %s", thm, strings.Join(bad, ", ")),
					Hint:    "Eliminate `sorryAx`, `Lean.ofReduceBool`, or custom axioms so only standard kernel axioms (`propext`, `Classical.choice`, `Quot.sound`) remain.",
				})
			}
		}
	}

	for ax := range axiomSet {
		report.Axioms = append(report.Axioms, ax)
	}
	sort.Strings(report.Axioms)

	extractedSigs, missing := SignaturesFromAudit(audit, sel.ActiveBeads)
	for _, miss := range missing {
		report.Findings = append(report.Findings, miss)
	}
	report.Signatures = extractedSigs

	// Step 6: Verify anti-weakening lockfile (`plan/accord.lock`).
	lf, err := lockfile.Load(l.WorkspaceDir)
	if err != nil {
		report.Findings = append(report.Findings, schema.Finding{
			Code:    schema.StatusLeanError,
			Message: fmt.Sprintf("Failed to load plan/accord.lock: %v", err),
		})
	} else {
		lockFindings := lf.Verify(req.Beads, extractedSigs)
		report.Findings = append(report.Findings, lockFindings...)
	}

	return finalizeReport(report, start), nil
}

// Counterexample runs an executable CheckResult expression and returns a
// concrete counterexample when the check fails.
func (l *LeanChecker) Counterexample(req CounterexampleRequest) (*CounterexampleReport, error) {
	if req.WorkspaceDir != "" {
		l.WorkspaceDir = req.WorkspaceDir
	}
	planDir := l.planDir()
	if _, err := os.Stat(filepath.Join(planDir, "lakefile.toml")); err != nil {
		return nil, fmt.Errorf("missing %s/lakefile.toml — run `accord init` first", planDir)
	}
	if req.Module != "" && !schema.ValidModuleName(req.Module) {
		return nil, fmt.Errorf("invalid Lean module name %q", req.Module)
	}
	if !schema.ValidIdentName(req.Expr) {
		return nil, fmt.Errorf("invalid Lean identifier %q", req.Expr)
	}

	// Pre-build imported module if provided so `.olean` is up to date.
	buildTargets := []string{"Plan.Prelude"}
	if req.Module != "" {
		buildTargets = append(buildTargets, req.Module)
	}
	bArgs := append([]string{"build"}, buildTargets...)
	if bOut, bErr, bCode, err := l.runCmd(planDir, "lake", bArgs...); err != nil || bCode != 0 {
		return nil, fmt.Errorf("failed building %v: %s", buildTargets, combineOutput(bOut, bErr))
	}

	probePath := filepath.Join(planDir, ".accord_probe.lean")
	defer os.Remove(probePath)

	var src strings.Builder
	src.WriteString("import Plan.Prelude\n")
	if req.Module != "" {
		fmt.Fprintf(&src, "import %s\n", req.Module)
	}
	src.WriteString("\nopen Accord\n\n")
	fmt.Fprintf(&src, "def main : IO Unit := do\n  let out := checkResultToJson \"\" %q \"check\" (%s)\n  IO.FS.writeFile \".accord_probe.json\" out\n", req.Expr, req.Expr)
	if err := os.WriteFile(probePath, []byte(src.String()), 0o644); err != nil {
		return nil, err
	}
	probeJSONPath := filepath.Join(planDir, ".accord_probe.json")
	defer os.Remove(probeJSONPath)
	out, stderr, code, err := l.runCmd(planDir, "lake", "env", "lean", "--run", probePath)
	if err != nil {
		return nil, err
	}
	if code != 0 {
		return nil, fmt.Errorf("counterexample probe failed: %s", combineOutput(out, stderr))
	}
	probeJSON, err := os.ReadFile(probeJSONPath)
	if err != nil {
		return nil, fmt.Errorf("counterexample probe did not write plan/.accord_probe.json: %w", err)
	}
	var res witnessOutput
	if err := json.Unmarshal(probeJSON, &res); err != nil {
		return nil, fmt.Errorf("parse probe output: %w (raw: %s)", err, strings.TrimSpace(string(probeJSON)))
	}
	rep := &CounterexampleReport{
		Found:     !res.Passed,
		Kind:      "executable",
		RawOutput: strings.TrimSpace(string(probeJSON)),
	}
	if !res.Passed {
		rep.Counterexample = &schema.Counterexample{
			Check:   req.Expr,
			Summary: res.Summary,
			State:   res.State,
			Trace:   res.Trace,
		}
	}
	return rep, nil
}

// ScanLeanSafety strips Lean line/block comments and string literals before scanning
// for forbidden keywords (`sorry`, `admit`, `axiom`, `unsafe`, `native_decide`, etc.).
func ScanLeanSafety(source string) string {
	cleaned := stripLeanCommentsAndStrings(source)
	for _, r := range forbiddenRules {
		if r.re.MatchString(cleaned) {
			return r.reason
		}
	}
	return ""
}

func stripLeanCommentsAndStrings(src string) string {
	var out strings.Builder
	out.Grow(len(src))
	i := 0
	n := len(src)
	blockDepth := 0

	for i < n {
		if blockDepth > 0 {
			if i+1 < n && src[i] == '/' && src[i+1] == '-' {
				blockDepth++
				i += 2
				continue
			}
			if i+1 < n && src[i] == '-' && src[i+1] == '/' {
				blockDepth--
				i += 2
				out.WriteByte(' ')
				continue
			}
			if src[i] == '\n' {
				out.WriteByte('\n')
			}
			i++
			continue
		}

		// Start of block comment `/-`
		if i+1 < n && src[i] == '/' && src[i+1] == '-' {
			blockDepth = 1
			i += 2
			continue
		}
		// Start of line comment `--`
		if i+1 < n && src[i] == '-' && src[i+1] == '-' {
			for i < n && src[i] != '\n' {
				i++
			}
			continue
		}
		// String literal `"..."`
		if src[i] == '"' {
			out.WriteString(`""`)
			i++
			for i < n {
				if src[i] == '\\' && i+1 < n {
					i += 2
					continue
				}
				if src[i] == '"' {
					i++
					break
				}
				i++
			}
			continue
		}
		out.WriteByte(src[i])
		i++
	}
	return out.String()
}

// AuditRecord is one symbol returned by the structured Lean audit.
type AuditRecord struct {
	BeadID string   `json:"beadId"`
	Kind   string   `json:"kind"`
	Name   string   `json:"name"`
	Type   string   `json:"type"`
	Axioms []string `json:"axioms"`
}

// AuditReport is the decoded contents of `plan/.accord_audit.json`.
type AuditReport struct {
	Records []AuditRecord
	byKey   map[string]AuditRecord
}

func auditKey(beadID, kind, name string) string {
	return beadID + "\x00" + kind + "\x00" + name
}

// Lookup returns the audit record for one declared symbol.
func (a AuditReport) Lookup(beadID, kind, name string) (AuditRecord, bool) {
	rec, ok := a.byKey[auditKey(beadID, kind, name)]
	return rec, ok
}

// ParseAuditJSON decodes the structured audit file written by Lean.
func ParseAuditJSON(data []byte) (AuditReport, error) {
	var records []AuditRecord
	if err := json.Unmarshal(data, &records); err != nil {
		return AuditReport{}, err
	}
	byKey := make(map[string]AuditRecord, len(records))
	for _, rec := range records {
		if rec.Axioms == nil {
			rec.Axioms = []string{}
		}
		byKey[auditKey(rec.BeadID, rec.Kind, rec.Name)] = rec
	}
	return AuditReport{Records: records, byKey: byKey}, nil
}

// SignaturesFromAudit hashes each declared symbol's elaborated type from the
// structured audit. Missing symbols become LEAN_ERROR findings.
func SignaturesFromAudit(audit AuditReport, active []schema.FormalizedBead) (map[string]schema.BeadSignatures, []schema.Finding) {
	sigs := make(map[string]schema.BeadSignatures, len(active))
	var missing []schema.Finding
	for _, fb := range active {
		bs := schema.BeadSignatures{
			Module:               fb.Meta.Module,
			TheoremSignatures:    make(map[string]string),
			CheckSignatures:      make(map[string]string),
			ExpectFailSignatures: make(map[string]string),
		}
		add := func(kind, name string) (string, bool) {
			rec, ok := audit.Lookup(fb.Bead.ID, kind, name)
			if !ok || strings.TrimSpace(rec.Type) == "" {
				missing = append(missing, schema.Finding{
					Code:    schema.StatusLeanError,
					BeadID:  fb.Bead.ID,
					Module:  fb.Meta.Module,
					Symbol:  name,
					Message: fmt.Sprintf("Structured audit did not return a type for %s %q", kind, name),
				})
				return "", false
			}
			return sha256Hex(normalizeSignature(rec.Type)), true
		}
		if fb.Meta.ModelWitness != "" {
			if hash, ok := add("witness", fb.Meta.ModelWitness); ok {
				bs.ModelWitnessSignature = hash
			}
		}
		for _, thm := range fb.Meta.Theorems {
			if hash, ok := add("theorem", thm); ok {
				bs.TheoremSignatures[thm] = hash
			}
		}
		for _, chk := range fb.Meta.Checks {
			if hash, ok := add("check", chk); ok {
				bs.CheckSignatures[chk] = hash
			}
		}
		for _, ef := range fb.Meta.ExpectFails {
			if hash, ok := add("expectFail", ef); ok {
				bs.ExpectFailSignatures[ef] = hash
			}
		}
		sigs[fb.Bead.ID] = bs
	}
	return sigs, missing
}

func normalizeSignature(s string) string {
	return strings.TrimSpace(wsRe.ReplaceAllString(s, " "))
}

func sha256Hex(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

func combineOutput(stdout, stderr string) string {
	a := strings.TrimSpace(stdout)
	b := strings.TrimSpace(stderr)
	switch {
	case a != "" && b != "":
		return a + "\n" + b
	case a != "":
		return a
	default:
		return b
	}
}

func scanDomainLeanSafety(planDir string, report *schema.CheckReport) error {
	domainRoot := filepath.Join(planDir, "Plan", "Domain")
	err := filepath.WalkDir(domainRoot, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			if os.IsNotExist(err) {
				return nil
			}
			return err
		}
		if d.IsDir() || !strings.HasSuffix(path, ".lean") {
			return nil
		}
		return scanManagedLeanSafety(planDir, path, report)
	})
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

func scanManagedLeanSafety(planDir, path string, report *schema.CheckReport) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	if reason := ScanLeanSafety(string(raw)); reason != "" {
		rel, relErr := filepath.Rel(planDir, path)
		if relErr != nil {
			rel = path
		}
		report.Findings = append(report.Findings, schema.Finding{
			Code:    schema.StatusAxiomViolation,
			Module:  rel,
			Message: fmt.Sprintf("Shared module %s: %s", rel, reason),
			Hint:    "Remove forbidden keywords from Plan/Prelude.lean and Plan/Domain modules.",
		})
	}
	return nil
}

func hasFindingCode(findings []schema.Finding, code schema.CheckStatus) bool {
	for _, f := range findings {
		if f.Code == code {
			return true
		}
	}
	return false
}

func finalizeReport(r *schema.CheckReport, start time.Time) *schema.CheckReport {
	r.DurationMs = time.Since(start).Milliseconds()
	if len(r.Findings) == 0 {
		r.Status = schema.StatusHarmonious
		r.Passed = true
		return r
	}
	r.Passed = false
	// Priority order for primary report status:
	priority := []schema.CheckStatus{
		schema.StatusAxiomViolation,
		schema.StatusSignatureWeakened,
		schema.StatusConflict,
		schema.StatusVacuousSpec,
		schema.StatusCoverageGap,
		schema.StatusLeanError,
	}
	for _, p := range priority {
		if hasFindingCode(r.Findings, p) {
			r.Status = p
			return r
		}
	}
	r.Status = r.Findings[0].Code
	return r
}
