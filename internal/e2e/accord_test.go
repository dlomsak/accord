package e2e

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/dlomsak/accord/internal/schema"
)

type exportedBead struct {
	ID        string `json:"id"`
	Title     string `json:"title"`
	Status    string `json:"status"`
	IssueType string `json:"issue_type"`
}

var accordBin string

func TestMain(m *testing.M) {
	tmpDir, err := os.MkdirTemp("", "accord-e2e-bin-*")
	if err != nil {
		panic(err)
	}
	defer os.RemoveAll(tmpDir)

	accordBin = filepath.Join(tmpDir, "accord")
	repoRoot, err := filepath.Abs("../..")
	if err != nil {
		panic(err)
	}
	cmd := exec.Command("go", "build", "-o", accordBin, "./cmd/accord")
	cmd.Dir = repoRoot
	if out, err := cmd.CombinedOutput(); err != nil {
		panic("failed to build accord binary: " + err.Error() + "\n" + string(out))
	}
	os.Exit(m.Run())
}

func runCmd(t *testing.T, dir string, bin string, args ...string) (string, int) {
	t.Helper()
	cmd := exec.Command(bin, args...)
	cmd.Dir = dir
	home, _ := os.UserHomeDir()
	pathEnv := os.Getenv("PATH")
	extra := filepath.Join(home, ".local", "bin") + ":" + filepath.Join(home, ".elan", "bin")
	cmd.Env = append(os.Environ(),
		"PATH="+extra+":"+pathEnv,
		"BD_NON_INTERACTIVE=1",
	)
	out, err := cmd.CombinedOutput()
	code := 0
	if err != nil {
		if exitErr, ok := err.(*exec.ExitError); ok {
			code = exitErr.ExitCode()
		} else {
			t.Fatalf("failed executing %s %v: %v", bin, args, err)
		}
	}
	return string(out), code
}

func runAccord(t *testing.T, dir string, args ...string) (string, int) {
	t.Helper()
	return runCmd(t, dir, accordBin, args...)
}

func runBD(t *testing.T, dir string, args ...string) string {
	t.Helper()
	return runBDEnv(t, dir, nil, args...)
}

func runBDEnv(t *testing.T, dir string, extraEnv []string, args ...string) string {
	t.Helper()
	cmd := exec.Command("bd", args...)
	cmd.Dir = dir
	home, _ := os.UserHomeDir()
	pathEnv := os.Getenv("PATH")
	extra := filepath.Join(home, ".local", "bin") + ":" + filepath.Join(home, ".elan", "bin")
	cmd.Env = append(os.Environ(),
		"PATH="+extra+":"+pathEnv,
		"BD_NON_INTERACTIVE=1",
	)
	cmd.Env = append(cmd.Env, extraEnv...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		code := 1
		if exitErr, ok := err.(*exec.ExitError); ok {
			code = exitErr.ExitCode()
		}
		t.Fatalf("bd %v failed (exit %d):\n%s", args, code, out)
	}
	return strings.TrimSpace(string(out))
}

func initWorkspace(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	out, code := runAccord(t, dir, "init", "--dir", dir, "--init-beads", "--prefix", "tst")
	if code != 0 {
		t.Fatalf("accord init failed (exit %d):\n%s", code, out)
	}
	return dir
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", path, err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

const billingDomainLean = `import Plan.Prelude

namespace Plan.Domain.Billing

structure LedgerState where
  balance  : Int
  reserved : Int
  deriving Repr, BEq, DecidableEq

def ledgerValid (s : LedgerState) : Prop :=
  0 ≤ s.balance ∧ 0 ≤ s.reserved ∧ s.reserved ≤ s.balance

def ledgerValidBool (s : LedgerState) : Bool :=
  decide (0 ≤ s.balance ∧ 0 ≤ s.reserved ∧ s.reserved ≤ s.balance)

def availableFunds (s : LedgerState) : Int :=
  s.balance - s.reserved

def settle (s : LedgerState) (amt : Int) : LedgerState :=
  if 0 ≤ amt ∧ amt ≤ s.reserved then
    { balance := s.balance - amt, reserved := s.reserved - amt }
  else
    s

end Plan.Domain.Billing
`

const ledgerBeadLean = `import Plan.Prelude
import Plan.Domain.Billing

open Accord Plan.Domain.Billing

namespace B_ledger

def sample_valid_state : InhabitedModel LedgerState ledgerValid :=
  { witness := { balance := 100, reserved := 80 }
  , isValid := by simp [ledgerValid] }

theorem settlement_preserves_ledger (s : LedgerState) (amt : Int)
    (h : ledgerValid s) : ledgerValid (settle s amt) := by
  unfold settle ledgerValid at *
  split
  · next hcond => simp only; omega
  · exact h

def check_settlement : CheckResult :=
  let s : LedgerState := { balance := 100, reserved := 80 }
  let s' := settle s 30
  expectTrue (ledgerValidBool s') "settlement broke ledger" (s!"balance={s'.balance}, reserved={s'.reserved}")

def bad_overdraft_must_fail : CheckResult :=
  let bad : LedgerState := { balance := 50, reserved := 80 }
  expectTrue (ledgerValidBool bad) "overdraft failed as expected" (s!"balance={bad.balance}, reserved={bad.reserved}")

end B_ledger
`

func TestInitAndIdempotency(t *testing.T) {
	dir := t.TempDir()
	// Init git repo so --pre-push can install .git/hooks/pre-push.
	if out, code := runCmd(t, dir, "git", "init", "-q"); code != 0 {
		t.Fatalf("git init failed: %s", out)
	}

	out1, code1 := runAccord(t, dir, "init", "--dir", dir, "--init-beads", "--prefix", "idem", "--pre-push", "--ci")
	if code1 != 0 {
		t.Fatalf("first accord init failed (exit %d):\n%s", code1, out1)
	}

	for _, rel := range []string{
		"plan/lean-toolchain",
		"plan/lakefile.toml",
		"plan/Plan/Prelude.lean",
		"plan/Plan/Domain/Core.lean",
		"plan/Plan/Harmony.lean",
		"plan/accord.lock",
		"plan/.lake/build/lib/lean/Plan/Prelude.olean",
		"plan/.lake/build/lib/lean/Plan/Domain/Core.olean",
		".beads/formulas/accord-plan.formula.toml",
		".beads/hooks/on_create",
		".beads/hooks/on_update",
		".git/hooks/pre-push",
		".github/workflows/accord.yml",
		".gitignore",
		"AGENTS.md",
	} {
		if _, err := os.Stat(filepath.Join(dir, rel)); err != nil {
			t.Errorf("expected initialized file %s: %v", rel, err)
		}
	}

	// Re-run `accord init` and verify idempotency (AGENTS.md marker block appears exactly once).
	out2, code2 := runAccord(t, dir, "init", "--dir", dir, "--pre-push", "--ci")
	if code2 != 0 {
		t.Fatalf("second accord init failed (exit %d):\n%s", code2, out2)
	}
	agentsBytes, err := os.ReadFile(filepath.Join(dir, "AGENTS.md"))
	if err != nil {
		t.Fatalf("read AGENTS.md: %v", err)
	}
	if count := strings.Count(string(agentsBytes), "<!-- accord:start -->"); count != 1 {
		t.Fatalf("expected exactly 1 accord marker block in AGENTS.md, got %d", count)
	}

	hookBytes, err := os.ReadFile(filepath.Join(dir, ".git/hooks/pre-push"))
	if err != nil {
		t.Fatalf("read pre-push hook: %v", err)
	}
	if !strings.Contains(string(hookBytes), "refusing to push without a harmony check") {
		t.Fatalf("expected fail-closed pre-push hook, got:\n%s", hookBytes)
	}

	for _, rel := range []string{"CLAUDE.md", ".claude", ".cursor", ".codex", ".agents"} {
		if _, err := os.Stat(filepath.Join(dir, rel)); err == nil {
			t.Errorf("accord init --init-beads should skip Beads agent scaffolding, found %s", rel)
		}
	}
}

func TestCLIHelp(t *testing.T) {
	dir := t.TempDir()
	for _, args := range [][]string{
		{"--help"},
		{"help"},
		{"help", "init"},
		{"init", "--help"},
		{"check", "--help"},
		{"gate", "--help"},
		{"counterexample", "--help"},
		{"status", "--help"},
	} {
		out, code := runAccord(t, dir, args...)
		if code != 0 {
			t.Fatalf("accord %v exited %d:\n%s", args, code, out)
		}
		if !strings.Contains(out, "Usage") && !strings.Contains(out, "Accord") {
			t.Fatalf("expected help text for %v, got:\n%s", args, out)
		}
	}
}

func TestIncrementalOleanCaching(t *testing.T) {
	dir := initWorkspace(t)
	writeFile(t, filepath.Join(dir, "plan/Plan/Domain/Billing.lean"), billingDomainLean)
	writeFile(t, filepath.Join(dir, "plan/Plan/Beads/B_ledger.lean"), ledgerBeadLean)

	runBD(t, dir, "create", "Ledger baseline", "--id", "tst-ledger", "--type", "feature",
		"--metadata", `{"accord":{"module":"Plan.Beads.B_ledger","theorems":["B_ledger.settlement_preserves_ledger"],"checks":["B_ledger.check_settlement"],"expectFails":["B_ledger.bad_overdraft_must_fail"],"modelWitness":"B_ledger.sample_valid_state"}}`, "--silent")

	if out, code := runAccord(t, dir, "gate", "tst-ledger", "--dir", dir); code != 0 {
		t.Fatalf("gate tst-ledger failed (exit %d):\n%s", code, out)
	}

	ledgerOlean := filepath.Join(dir, "plan/.lake/build/lib/lean/Plan/Beads/B_ledger.olean")
	infoBefore, err := os.Stat(ledgerOlean)
	if err != nil {
		t.Fatalf("expected B_ledger.olean to exist: %v", err)
	}

	// Sleep briefly so any rebuild would advance mtime distinctly.
	time.Sleep(150 * time.Millisecond)

	// Add an independent bead that does NOT import B_ledger.
	writeFile(t, filepath.Join(dir, "plan/Plan/Beads/B_auth.lean"), `import Plan.Prelude
import Plan.Domain.Core

open Accord

namespace B_auth
def sample_state : InhabitedModel Nat (fun n => n ≥ 1) :=
  { witness := 1, isValid := by omega }

theorem session_ttl_positive (ttl : Nat) (h : ttl ≥ 1) : ttl > 0 := by omega
end B_auth
`)
	runBD(t, dir, "create", "Auth TTL invariant", "--id", "tst-auth", "--type", "feature",
		"--metadata", `{"accord":{"module":"Plan.Beads.B_auth","theorems":["B_auth.session_ttl_positive"],"modelWitness":"B_auth.sample_state"}}`, "--silent")

	if out, code := runAccord(t, dir, "check", "tst-auth", "--dir", dir); code != 0 {
		t.Fatalf("check tst-auth failed (exit %d):\n%s", code, out)
	}

	infoAfter, err := os.Stat(ledgerOlean)
	if err != nil {
		t.Fatalf("stat B_ledger.olean after: %v", err)
	}
	if !infoBefore.ModTime().Equal(infoAfter.ModTime()) {
		t.Fatalf("expected untouched B_ledger.olean to remain cached (mtime %v != %v)", infoBefore.ModTime(), infoAfter.ModTime())
	}
}

func TestConflictCounterexampleAndGateUnlock(t *testing.T) {
	dir := initWorkspace(t)
	writeFile(t, filepath.Join(dir, "plan/Plan/Domain/Billing.lean"), billingDomainLean)
	writeFile(t, filepath.Join(dir, "plan/Plan/Beads/B_ledger.lean"), ledgerBeadLean)

	runBD(t, dir, "create", "Ledger baseline", "--id", "tst-ledger", "--type", "feature",
		"--metadata", `{"accord":{"module":"Plan.Beads.B_ledger","theorems":["B_ledger.settlement_preserves_ledger"],"checks":["B_ledger.check_settlement"],"expectFails":["B_ledger.bad_overdraft_must_fail"],"modelWitness":"B_ledger.sample_valid_state"}}`, "--silent")
	if out, code := runAccord(t, dir, "gate", "tst-ledger", "--dir", dir); code != 0 {
		t.Fatalf("baseline gate failed:\n%s", out)
	}

	// Conflicting Instant Refund epic with gate + downstream impl task.
	writeFile(t, filepath.Join(dir, "plan/Plan/Beads/B_refund.lean"), `import Plan.Prelude
import Plan.Domain.Billing
import Plan.Beads.B_ledger

open Accord Plan.Domain.Billing

namespace B_refund
def naiveRefund (s : LedgerState) (amt : Int) : LedgerState :=
  if 0 ≤ amt ∧ amt ≤ s.balance then { balance := s.balance - amt, reserved := s.reserved } else s

def sample_state : InhabitedModel LedgerState ledgerValid := B_ledger.sample_valid_state

def check_refund : CheckResult :=
  let s : LedgerState := { balance := 100, reserved := 80 }
  let s' := naiveRefund s 50
  expectTrue (ledgerValidBool s') "Instant refund violated reserved <= balance"
    (s!"balance={s'.balance}, reserved={s'.reserved}")
    ["init(100,80)", "naiveRefund(50)"]
end B_refund
`)

	runBD(t, dir, "create", "Epic: Instant Refunds", "--id", "tst-epic", "--type", "epic", "--silent")
	specID := runBD(t, dir, "create", "Formalize Instant Refund", "--type", "task", "--parent", "tst-epic",
		"--metadata", `{"accord":{"module":"Plan.Beads.B_refund","checks":["B_refund.check_refund"],"modelWitness":"B_refund.sample_state"}}`, "--silent")
	gateID := runBD(t, dir, "create", "Accord gate: Instant Refunds", "--type", "gate", "--parent", "tst-epic", "--silent")
	implID := runBD(t, dir, "create", "Implement Instant Refund", "--type", "task", "--parent", "tst-epic", "--silent")
	runBD(t, dir, "dep", "add", gateID, specID)
	runBD(t, dir, "dep", "add", implID, gateID)

	// Counterexample CLI command directly surfaces the concrete counterexample.
	ceOut, ceCode := runAccord(t, dir, "counterexample", "--dir", dir, "--module", "Plan.Beads.B_refund", "B_refund.check_refund", "--json")
	if ceCode != 1 {
		t.Fatalf("expected counterexample exit 1, got %d:\n%s", ceCode, ceOut)
	}
	if !strings.Contains(ceOut, "balance=50, reserved=80") {
		t.Fatalf("expected concrete state in counterexample output, got:\n%s", ceOut)
	}

	// Gate must REJECT with CONFLICT and keep implID out of `bd ready`.
	gateOut, gateCode := runAccord(t, dir, "gate", "tst-epic", "--dir", dir, "--json")
	if gateCode != 1 {
		t.Fatalf("expected conflicting gate to exit 1, got %d:\n%s", gateCode, gateOut)
	}
	var rej schema.GateResult
	if err := json.Unmarshal([]byte(gateOut), &rej); err != nil {
		t.Fatalf("parse gate JSON: %v\n%s", err, gateOut)
	}
	if rej.Accepted || rej.Report.Status != schema.StatusConflict {
		t.Fatalf("expected CONFLICT rejection, got %+v", rej)
	}

	readyBefore := runBD(t, dir, "ready", "--json")
	if strings.Contains(readyBefore, implID) {
		t.Fatalf("expected %s to remain blocked before gate resolution, ready:\n%s", implID, readyBefore)
	}

	// Expand scope with Escrow Guard and prove theorem.
	writeFile(t, filepath.Join(dir, "plan/Plan/Beads/B_refund.lean"), `import Plan.Prelude
import Plan.Domain.Billing
import Plan.Beads.B_ledger

open Accord Plan.Domain.Billing

namespace B_refund
def safeRefund (s : LedgerState) (amt : Int) : LedgerState :=
  if 0 ≤ amt ∧ amt ≤ availableFunds s then { balance := s.balance - amt, reserved := s.reserved } else s

def sample_state : InhabitedModel LedgerState ledgerValid := B_ledger.sample_valid_state

theorem refund_preserves_ledger (s : LedgerState) (amt : Int) (h : ledgerValid s) :
    ledgerValid (safeRefund s amt) := by
  unfold safeRefund availableFunds ledgerValid at *
  split
  · next hcond => simp only; omega
  · exact h

def check_refund : CheckResult :=
  let s : LedgerState := { balance := 100, reserved := 80 }
  expectTrue (ledgerValidBool (safeRefund s 20) && ledgerValidBool (safeRefund s 50))
    "safeRefund broke ledger" "state"
end B_refund
`)
	runBD(t, dir, "update", specID, "--metadata", `{"accord":{"module":"Plan.Beads.B_refund","theorems":["B_refund.refund_preserves_ledger"],"checks":["B_refund.check_refund"],"modelWitness":"B_refund.sample_state"}}`)

	accOut, accCode := runAccord(t, dir, "gate", "tst-epic", "--dir", dir, "--strict", "--json")
	if accCode != 0 {
		t.Fatalf("expected fixed gate to succeed (exit 0), got %d:\n%s", accCode, accOut)
	}
	var acc schema.GateResult
	if err := json.Unmarshal([]byte(accOut), &acc); err != nil {
		t.Fatalf("parse accepted gate JSON: %v\n%s", err, accOut)
	}
	if !acc.Accepted || len(acc.ResolvedGateIDs) != 1 || acc.ResolvedGateIDs[0] != gateID {
		t.Fatalf("expected gate %s resolved, got %+v", gateID, acc)
	}
	if acc.ProofCert == nil || acc.ProofCert.ManifestHash == "" {
		t.Fatalf("expected proofCert to be stamped, got %+v", acc.ProofCert)
	}
	readyAfter := runBD(t, dir, "ready", "--json")
	if !strings.Contains(readyAfter, implID) {
		t.Fatalf("expected %s to be unblocked in bd ready after gate, got:\n%s", implID, readyAfter)
	}
}

func TestExpectFailsNonVacuity(t *testing.T) {
	dir := initWorkspace(t)
	writeFile(t, filepath.Join(dir, "plan/Plan/Beads/B_vac.lean"), `import Plan.Prelude

open Accord

namespace B_vac
def positive_check : CheckResult := .ok
def tautology_probe : CheckResult := .ok
end B_vac
`)
	runBD(t, dir, "create", "Vacuous spec", "--id", "tst-vac", "--type", "feature",
		"--metadata", `{"accord":{"module":"Plan.Beads.B_vac","checks":["B_vac.positive_check"],"expectFails":["B_vac.tautology_probe"]}}`, "--silent")

	out, code := runAccord(t, dir, "check", "tst-vac", "--dir", dir, "--json")
	if code != 1 {
		t.Fatalf("expected VACUOUS_SPEC exit 1, got %d:\n%s", code, out)
	}
	var rep schema.CheckReport
	if err := json.Unmarshal([]byte(out), &rep); err != nil {
		t.Fatalf("parse report: %v\n%s", err, out)
	}
	if rep.Status != schema.StatusVacuousSpec {
		t.Fatalf("expected VACUOUS_SPEC, got %s", rep.Status)
	}
}

func TestAntiWeakeningLockfileAndSupersedes(t *testing.T) {
	dir := initWorkspace(t)
	writeFile(t, filepath.Join(dir, "plan/Plan/Domain/Billing.lean"), billingDomainLean)
	writeFile(t, filepath.Join(dir, "plan/Plan/Beads/B_ledger.lean"), ledgerBeadLean)

	runBD(t, dir, "create", "Ledger v1", "--id", "tst-v1", "--type", "feature",
		"--metadata", `{"accord":{"module":"Plan.Beads.B_ledger","theorems":["B_ledger.settlement_preserves_ledger"],"checks":["B_ledger.check_settlement"],"expectFails":["B_ledger.bad_overdraft_must_fail"],"modelWitness":"B_ledger.sample_valid_state"}}`, "--silent")
	if out, code := runAccord(t, dir, "gate", "tst-v1", "--dir", dir); code != 0 {
		t.Fatalf("gate v1 failed:\n%s", out)
	}

	// Quietly weaken theorem signature on already-locked closed bead tst-v1.
	writeFile(t, filepath.Join(dir, "plan/Plan/Beads/B_ledger.lean"), `import Plan.Prelude
import Plan.Domain.Billing

open Accord Plan.Domain.Billing

namespace B_ledger
def sample_valid_state : InhabitedModel LedgerState ledgerValid :=
  { witness := { balance := 100, reserved := 80 }, isValid := by simp [ledgerValid] }
theorem settlement_preserves_ledger (_s : LedgerState) (_amt : Int) (_h : ledgerValid _s) : True := trivial
def check_settlement : CheckResult := .ok
def bad_overdraft_must_fail : CheckResult :=
  expectTrue false "expected fail" "bad"
end B_ledger
`)
	out, code := runAccord(t, dir, "check", "tst-v1", "--dir", dir, "--json")
	if code != 1 {
		t.Fatalf("expected SIGNATURE_WEAKENED exit 1, got %d:\n%s", code, out)
	}
	var rep schema.CheckReport
	if err := json.Unmarshal([]byte(out), &rep); err != nil {
		t.Fatalf("parse check JSON: %v\n%s", err, out)
	}
	if rep.Status != schema.StatusSignatureWeakened {
		t.Fatalf("expected SIGNATURE_WEAKENED, got %s", rep.Status)
	}

	// Explicitly supersede tst-v1 with tst-v2 via Beads `supersedes` edge.
	writeFile(t, filepath.Join(dir, "plan/Plan/Beads/B_ledger_v2.lean"), `import Plan.Prelude
import Plan.Domain.Billing

open Accord Plan.Domain.Billing

namespace B_ledger_v2
def sample_valid_state : InhabitedModel LedgerState ledgerValid :=
  { witness := { balance := 200, reserved := 50 }, isValid := by simp [ledgerValid] }
theorem settlement_v2_preserves_ledger (s : LedgerState) (amt : Int) (h : ledgerValid s) :
    ledgerValid (settle s amt) := by
  unfold settle ledgerValid at *
  split
  · next hcond => simp only; omega
  · exact h
end B_ledger_v2
`)
	runBD(t, dir, "create", "Ledger v2 replacement", "--id", "tst-v2", "--type", "feature",
		"--metadata", `{"accord":{"module":"Plan.Beads.B_ledger_v2","theorems":["B_ledger_v2.settlement_v2_preserves_ledger"],"modelWitness":"B_ledger_v2.sample_valid_state"}}`, "--silent")
	runBD(t, dir, "dep", "add", "tst-v2", "tst-v1", "-t", "supersedes")

	supOut, supCode := runAccord(t, dir, "gate", "tst-v2", "--dir", dir, "--json")
	if supCode != 0 {
		t.Fatalf("expected superseded replacement gate to pass, got %d:\n%s", supCode, supOut)
	}
	var supRes schema.GateResult
	if err := json.Unmarshal([]byte(supOut), &supRes); err != nil {
		t.Fatalf("parse supRes: %v", err)
	}
	if !supRes.Accepted || len(supRes.SupersededIDs) != 1 || supRes.SupersededIDs[0] != "tst-v1" {
		t.Fatalf("expected tst-v1 retired via supersedes, got %+v", supRes)
	}
}

func TestStrictCoverageAndWaivers(t *testing.T) {
	dir := initWorkspace(t)
	runBD(t, dir, "create", "Unformalized chore", "--id", "tst-chore", "--type", "chore", "--silent")

	out, code := runAccord(t, dir, "check", "--all", "--strict", "--dir", dir, "--json")
	if code != 1 {
		t.Fatalf("expected COVERAGE_GAP exit 1, got %d:\n%s", code, out)
	}
	var rep schema.CheckReport
	if err := json.Unmarshal([]byte(out), &rep); err != nil {
		t.Fatalf("parse report: %v\n%s", err, out)
	}
	if rep.Status != schema.StatusCoverageGap {
		t.Fatalf("expected COVERAGE_GAP, got %s", rep.Status)
	}

	// Waive explicitly with reason -> passes --strict and appears in accord status.
	runBD(t, dir, "update", "tst-chore", "--metadata", `{"accord":{"waived":true,"reason":"Cosmetic padding change"}}`)

	out2, code2 := runAccord(t, dir, "check", "--all", "--strict", "--dir", dir, "--json")
	if code2 != 0 {
		t.Fatalf("expected waived bead to pass --strict, got %d:\n%s", code2, out2)
	}
	stOut, stCode := runAccord(t, dir, "status", "--dir", dir, "--json")
	if stCode != 0 {
		t.Fatalf("accord status failed (exit %d):\n%s", stCode, stOut)
	}
	var st schema.StatusReport
	if err := json.Unmarshal([]byte(stOut), &st); err != nil {
		t.Fatalf("parse status JSON: %v\n%s", err, stOut)
	}
	if st.Coverage.Waived != 1 || st.Coverage.Unformalized != 0 {
		t.Fatalf("expected 1 waived and 0 unformalized, got %+v", st.Coverage)
	}
}

func TestAntiCheatRejection(t *testing.T) {
	dir := initWorkspace(t)
	writeFile(t, filepath.Join(dir, "plan/Plan/Beads/B_cheat.lean"), `import Plan.Prelude

namespace B_cheat
theorem fake : False := by sorry
end B_cheat
`)
	runBD(t, dir, "create", "Cheat bead", "--id", "tst-cheat", "--type", "feature",
		"--metadata", `{"accord":{"module":"Plan.Beads.B_cheat","theorems":["B_cheat.fake"]}}`, "--silent")

	out, code := runAccord(t, dir, "check", "tst-cheat", "--dir", dir, "--json")
	if code != 1 {
		t.Fatalf("expected AXIOM_VIOLATION exit 1, got %d:\n%s", code, out)
	}
	var rep schema.CheckReport
	if err := json.Unmarshal([]byte(out), &rep); err != nil {
		t.Fatalf("parse report: %v\n%s", err, out)
	}
	if rep.Status != schema.StatusAxiomViolation {
		t.Fatalf("expected AXIOM_VIOLATION, got %s", rep.Status)
	}
}

func TestHookOnUpdateLoopSafety(t *testing.T) {
	dir := initWorkspace(t)
	writeFile(t, filepath.Join(dir, "plan/Plan/Beads/B_hook.lean"), `import Plan.Prelude

namespace B_hook
theorem ok : 1 + 1 = 2 := rfl
end B_hook
`)
	// Create without hooks so the explicit on_update invocation is what marks stale.
	runBDEnv(t, dir, []string{"BD_NO_HOOKS=1"}, "create", "Hook bead", "--id", "tst-hook", "--type", "feature",
		"--metadata", `{"accord":{"module":"Plan.Beads.B_hook","theorems":["B_hook.ok"]}}`, "--silent")
	if beadHasLabel(t, dir, "tst-hook", "accord:stale") {
		t.Fatalf("expected tst-hook to start without accord:stale")
	}

	hookPath := filepath.Join(dir, ".beads/hooks/on_update")
	payload := `{"id":"tst-hook","title":"Hook bead","status":"open","issue_type":"feature","metadata":{"accord":{"module":"Plan.Beads.B_hook","theorems":["B_hook.ok"]}}}`
	out, code := runCmdStdin(t, dir, hookPath, payload)
	if code != 0 {
		t.Fatalf("on_update hook failed (exit %d):\n%s", code, out)
	}

	if !beadHasLabel(t, dir, "tst-hook", "accord:stale") {
		t.Fatalf("expected on_update hook to mark tst-hook accord:stale")
	}

	// A second hook run must stay loop-safe.
	out, code = runCmdStdin(t, dir, hookPath, payload)
	if code != 0 {
		t.Fatalf("second on_update hook failed (exit %d):\n%s", code, out)
	}
}

func TestFormulaPourUnlocksImplement(t *testing.T) {
	dir := initWorkspace(t)
	writeFile(t, filepath.Join(dir, "plan/Plan/Domain/Billing.lean"), billingDomainLean)
	writeFile(t, filepath.Join(dir, "plan/Plan/Beads/B_ledger.lean"), ledgerBeadLean)

	runBD(t, dir, "mol", "pour", "accord-plan", "--var", "feature=Ledger")
	beads := exportBeads(t, dir)

	var rootID, formalID, gateID, implID string
	for _, b := range beads {
		switch {
		case b.IssueType == "molecule":
			rootID = b.ID
		case strings.HasPrefix(b.Title, "Formalize "):
			formalID = b.ID
		case b.IssueType == "gate":
			gateID = b.ID
		case strings.HasPrefix(b.Title, "Implement "):
			implID = b.ID
		}
	}
	if rootID == "" || formalID == "" || gateID == "" || implID == "" {
		t.Fatalf("expected poured molecule, formalize, gate, and implement beads, got %+v", beads)
	}

	runBD(t, dir, "update", formalID, "--metadata", `{"accord":{"module":"Plan.Beads.B_ledger","theorems":["B_ledger.settlement_preserves_ledger"],"checks":["B_ledger.check_settlement"],"expectFails":["B_ledger.bad_overdraft_must_fail"],"modelWitness":"B_ledger.sample_valid_state"}}`)

	readyBefore := runBD(t, dir, "ready", "--json")
	if strings.Contains(readyBefore, implID) {
		t.Fatalf("expected %s to stay blocked before accord gate, ready:\n%s", implID, readyBefore)
	}

	out, code := runAccord(t, dir, "gate", rootID, "--dir", dir, "--strict", "--json")
	if code != 0 {
		t.Fatalf("accord gate %s failed (exit %d):\n%s", rootID, code, out)
	}
	var res schema.GateResult
	if err := json.Unmarshal([]byte(out), &res); err != nil {
		t.Fatalf("parse gate JSON: %v\n%s", err, out)
	}
	if !res.Accepted {
		t.Fatalf("expected poured plan to pass accord gate, got %+v", res)
	}

	readyAfter := runBD(t, dir, "ready", "--json")
	if !strings.Contains(readyAfter, implID) {
		t.Fatalf("expected %s to enter bd ready after accord gate, got:\n%s", implID, readyAfter)
	}

	strictOut, strictCode := runAccord(t, dir, "check", "--all", "--strict", "--dir", dir, "--json")
	if strictCode != 0 {
		t.Fatalf("expected --strict to pass after formula gate, got %d:\n%s", strictCode, strictOut)
	}
}

func TestCounterexampleRejectsInvalidIdentifier(t *testing.T) {
	dir := initWorkspace(t)
	out, code := runAccord(t, dir, "counterexample", "--dir", dir, "True; IO.println \"injected\"")
	if code != 2 {
		t.Fatalf("expected invalid counterexample identifier to exit 2, got %d:\n%s", code, out)
	}
}

func runCmdStdin(t *testing.T, dir, bin, stdin string, args ...string) (string, int) {
	t.Helper()
	cmd := exec.Command(bin, args...)
	cmd.Dir = dir
	cmd.Stdin = strings.NewReader(stdin)
	home, _ := os.UserHomeDir()
	pathEnv := os.Getenv("PATH")
	extra := filepath.Join(home, ".local", "bin") + ":" + filepath.Join(home, ".elan", "bin")
	cmd.Env = append(os.Environ(),
		"PATH="+extra+":"+pathEnv,
		"BD_NON_INTERACTIVE=1",
	)
	out, err := cmd.CombinedOutput()
	code := 0
	if err != nil {
		if exitErr, ok := err.(*exec.ExitError); ok {
			code = exitErr.ExitCode()
		} else {
			t.Fatalf("failed executing %s %v: %v", bin, args, err)
		}
	}
	return string(out), code
}

func exportBeads(t *testing.T, dir string) []exportedBead {
	t.Helper()
	raw := runBD(t, dir, "export", "--all")
	var beads []exportedBead
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || !strings.HasPrefix(line, "{") {
			continue
		}
		var bead exportedBead
		if err := json.Unmarshal([]byte(line), &bead); err != nil {
			t.Fatalf("parse export line: %v\n%s", err, line)
		}
		if bead.ID == "" {
			continue
		}
		beads = append(beads, bead)
	}
	return beads
}

func beadHasLabel(t *testing.T, dir, id, label string) bool {
	t.Helper()
	raw := runBD(t, dir, "export", "--all")
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimSpace(line)
		if !strings.Contains(line, `"id":"`+id+`"`) && !strings.Contains(line, `"id": "`+id+`"`) {
			continue
		}
		return strings.Contains(line, label)
	}
	t.Fatalf("bead %s not found in export:\n%s", id, raw)
	return false
}
