package schema

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
)

var (
	validModuleRe = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*(\.[A-Za-z_][A-Za-z0-9_]*)*$`)
	validIdentRe  = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_']*(\.[A-Za-z_][A-Za-z0-9_']*)*$`)
)

// CheckStatus enumerates all Accord verification outcomes.
type CheckStatus string

const (
	StatusHarmonious        CheckStatus = "HARMONIOUS"
	StatusConflict          CheckStatus = "CONFLICT"
	StatusVacuousSpec       CheckStatus = "VACUOUS_SPEC"
	StatusSignatureWeakened CheckStatus = "SIGNATURE_WEAKENED"
	StatusAxiomViolation    CheckStatus = "AXIOM_VIOLATION"
	StatusCoverageGap       CheckStatus = "COVERAGE_GAP"
	StatusLeanError         CheckStatus = "LEAN_ERROR"
)

// BeadDependency mirrors a dependency record emitted by `bd export`.
type BeadDependency struct {
	IssueID     string `json:"issue_id"`
	DependsOnID string `json:"depends_on_id"`
	Type        string `json:"type"`
	CreatedAt   string `json:"created_at,omitempty"`
	CreatedBy   string `json:"created_by,omitempty"`
	Metadata    string `json:"metadata,omitempty"`
}

// BeadRecord mirrors one issue line emitted by `bd export`.
type BeadRecord struct {
	RecordType   string                 `json:"_type,omitempty"`
	ID           string                 `json:"id"`
	Title        string                 `json:"title"`
	Description  string                 `json:"description,omitempty"`
	Status       string                 `json:"status"`
	Priority     int                    `json:"priority"`
	IssueType    string                 `json:"issue_type"`
	Owner        string                 `json:"owner,omitempty"`
	Assignee     string                 `json:"assignee,omitempty"`
	CreatedAt    string                 `json:"created_at,omitempty"`
	UpdatedAt    string                 `json:"updated_at,omitempty"`
	ClosedAt     string                 `json:"closed_at,omitempty"`
	Labels       []string               `json:"labels,omitempty"`
	Dependencies []BeadDependency       `json:"dependencies,omitempty"`
	Metadata     map[string]interface{} `json:"metadata,omitempty"`
	AwaitType    string                 `json:"await_type,omitempty"`
	AwaitID      string                 `json:"await_id,omitempty"`
}

// ProofCert is stamped into metadata.accord.proofCert when `accord gate` passes.
type ProofCert struct {
	ManifestHash string   `json:"manifestHash"`
	VerifiedAt   string   `json:"verifiedAt"`
	LeanVersion  string   `json:"leanVersion"`
	Modules      []string `json:"modules"`
	Axioms       []string `json:"axioms"`
	Target       string   `json:"target"`
}

// AccordMeta is stored inside bead.Metadata["accord"].
type AccordMeta struct {
	Module       string     `json:"module,omitempty"`
	Theorems     []string   `json:"theorems,omitempty"`
	Checks       []string   `json:"checks,omitempty"`
	ExpectFails  []string   `json:"expectFails,omitempty"`
	ModelWitness string     `json:"modelWitness,omitempty"`
	Waived       bool       `json:"waived,omitempty"`
	Reason       string     `json:"reason,omitempty"`
	Scope        string     `json:"scope,omitempty"`
	ProofCert    *ProofCert `json:"proofCert,omitempty"`
}

// FormalizedBead pairs a BeadRecord with its validated AccordMeta.
type FormalizedBead struct {
	Bead BeadRecord
	Meta AccordMeta
}

// Counterexample represents a concrete failing trace or state discovered by a check.
type Counterexample struct {
	BeadID  string   `json:"beadId,omitempty"`
	Check   string   `json:"check"`
	Summary string   `json:"summary"`
	State   string   `json:"state,omitempty"`
	Trace   []string `json:"trace,omitempty"`
}

// Finding represents a single diagnostic produced by Accord verification.
type Finding struct {
	Code           CheckStatus     `json:"code"`
	BeadID         string          `json:"beadId,omitempty"`
	Module         string          `json:"module,omitempty"`
	Symbol         string          `json:"symbol,omitempty"`
	Message        string          `json:"message"`
	Counterexample *Counterexample `json:"counterexample,omitempty"`
	Hint           string          `json:"hint,omitempty"`
}

// CoverageSummary summarizes formalization coverage across plan beads.
type CoverageSummary struct {
	TotalPlanBeads  int      `json:"totalPlanBeads"`
	Formalized      int      `json:"formalized"`
	Waived          int      `json:"waived"`
	Unformalized    int      `json:"unformalized"`
	UnformalizedIDs []string `json:"unformalizedIds,omitempty"`
}

// CheckReport is the structured output of `accord check`.
type CheckReport struct {
	Status          CheckStatus               `json:"status"`
	Passed          bool                      `json:"passed"`
	Target          string                    `json:"target"`
	Backend         string                    `json:"backend"`
	BackendVersion  string                    `json:"backendVersion"`
	ManifestHash    string                    `json:"manifestHash"`
	CheckedAt       string                    `json:"checkedAt"`
	DurationMs      int64                     `json:"durationMs"`
	Modules         []string                  `json:"modules"`
	Axioms          []string                  `json:"axioms"`
	Signatures      map[string]BeadSignatures `json:"signatures,omitempty"`
	Coverage        CoverageSummary           `json:"coverage"`
	Findings        []Finding                 `json:"findings"`
	Counterexamples []Counterexample          `json:"counterexamples,omitempty"`
	Diagnostics     string                    `json:"diagnostics,omitempty"`
}

// BeadSignatures holds normalized SHA-256 hashes of Lean-elaborated signatures for one bead.
type BeadSignatures struct {
	Module                string            `json:"module"`
	TheoremSignatures     map[string]string `json:"theoremSignatures,omitempty"`
	CheckSignatures       map[string]string `json:"checkSignatures,omitempty"`
	ExpectFailSignatures  map[string]string `json:"expectFailSignatures,omitempty"`
	ModelWitnessSignature string            `json:"modelWitnessSignature,omitempty"`
}

// ReadyBeadSummary is a compact view of a bead returned by `bd ready --json`.
type ReadyBeadSummary struct {
	ID        string `json:"id"`
	Title     string `json:"title"`
	Status    string `json:"status"`
	IssueType string `json:"issue_type"`
}

// GateResult is the structured output of `accord gate`.
type GateResult struct {
	Accepted        bool               `json:"accepted"`
	TargetID        string             `json:"targetId"`
	ResolvedGateIDs []string           `json:"resolvedGateIds,omitempty"`
	LockedBeadIDs   []string           `json:"lockedBeadIds,omitempty"`
	SupersededIDs   []string           `json:"supersededIds,omitempty"`
	UnblockedTasks  []ReadyBeadSummary `json:"unblockedTasks,omitempty"`
	ProofCert       *ProofCert         `json:"proofCert,omitempty"`
	Report          CheckReport        `json:"report"`
}

// StatusEntry represents one bead's Accord status in `accord status`.
type StatusEntry struct {
	ID          string   `json:"id"`
	Title       string   `json:"title"`
	Status      string   `json:"status"`
	IssueType   string   `json:"issueType"`
	AccordKind  string   `json:"accordKind"` // formalized | waived | unformalized
	Module      string   `json:"module,omitempty"`
	WaiveReason string   `json:"waiveReason,omitempty"`
	ProofState  string   `json:"proofState,omitempty"`
	Locked      bool     `json:"locked"`
	Labels      []string `json:"labels,omitempty"`
}

// StatusReport is the structured output of `accord status`.
type StatusReport struct {
	Workspace      string             `json:"workspace"`
	Backend        string             `json:"backend"`
	BackendVersion string             `json:"backendVersion"`
	Coverage       CoverageSummary    `json:"coverage"`
	OpenGates      []ReadyBeadSummary `json:"openGates"`
	ReadyBeads     []ReadyBeadSummary `json:"readyBeads"`
	Entries        []StatusEntry      `json:"entries"`
}

// IsInfraBeadType returns true for Beads internal/coordination issue types
// that should not be counted as plan/work beads for coverage checks.
func IsInfraBeadType(issueType string) bool {
	switch strings.ToLower(strings.TrimSpace(issueType)) {
	case "event", "gate", "message", "agent", "role", "molecule", "convoy", "wisp":
		return true
	default:
		return false
	}
}

// HasLabel returns true if the bead carries the exact label.
func HasLabel(b BeadRecord, label string) bool {
	for _, l := range b.Labels {
		if l == label {
			return true
		}
	}
	return false
}

// ExtractAccordMeta parses and validates metadata["accord"] from a BeadRecord.
// Returns (nil, nil) if the bead has no `accord` metadata key.
func ExtractAccordMeta(b BeadRecord) (*AccordMeta, error) {
	if b.Metadata == nil {
		return nil, nil
	}
	raw, ok := b.Metadata["accord"]
	if !ok || raw == nil {
		return nil, nil
	}
	bytes, err := json.Marshal(raw)
	if err != nil {
		return nil, fmt.Errorf("bead %s: failed to encode metadata.accord: %w", b.ID, err)
	}
	var meta AccordMeta
	if err := json.Unmarshal(bytes, &meta); err != nil {
		return nil, fmt.Errorf("bead %s: invalid metadata.accord JSON: %w", b.ID, err)
	}
	if err := ValidateAccordMeta(b.ID, &meta); err != nil {
		return nil, err
	}
	return &meta, nil
}

// ValidateAccordMeta enforces strict syntax on module and identifier names so
// generated Lean manifests can never be injected or malformed.
func ValidateAccordMeta(beadID string, m *AccordMeta) error {
	if m.Waived {
		if strings.TrimSpace(m.Reason) == "" {
			return fmt.Errorf("bead %s: metadata.accord.waived=true requires a non-empty reason", beadID)
		}
		return nil
	}
	if strings.TrimSpace(m.Module) == "" {
		return fmt.Errorf("bead %s: metadata.accord requires either 'module' or 'waived: true'", beadID)
	}
	if !validModuleRe.MatchString(m.Module) {
		return fmt.Errorf("bead %s: invalid Lean module name %q", beadID, m.Module)
	}
	if !strings.HasPrefix(m.Module, "Plan.") {
		return fmt.Errorf("bead %s: Lean module %q must live under the 'Plan.' namespace", beadID, m.Module)
	}
	if len(m.Theorems) == 0 && len(m.Checks) == 0 {
		return fmt.Errorf("bead %s: metadata.accord must declare at least one theorem or check", beadID)
	}
	for _, thm := range m.Theorems {
		if !validIdentRe.MatchString(thm) {
			return fmt.Errorf("bead %s: invalid theorem identifier %q", beadID, thm)
		}
	}
	for _, chk := range m.Checks {
		if !validIdentRe.MatchString(chk) {
			return fmt.Errorf("bead %s: invalid check identifier %q", beadID, chk)
		}
	}
	for _, ef := range m.ExpectFails {
		if !validIdentRe.MatchString(ef) {
			return fmt.Errorf("bead %s: invalid expectFails identifier %q", beadID, ef)
		}
	}
	if m.ModelWitness != "" && !validIdentRe.MatchString(m.ModelWitness) {
		return fmt.Errorf("bead %s: invalid modelWitness identifier %q", beadID, m.ModelWitness)
	}
	return nil
}

// ValidModuleName reports whether name is a safe Lean module path under Plan.
func ValidModuleName(name string) bool {
	return validModuleRe.MatchString(name) && strings.HasPrefix(name, "Plan.")
}

// ValidIdentName reports whether name is a safe Lean identifier or dotted name.
func ValidIdentName(name string) bool {
	return validIdentRe.MatchString(name)
}

// ModuleToRelPath converts "Plan.Beads.B_a1b2" -> "Plan/Beads/B_a1b2.lean".
func ModuleToRelPath(module string) string {
	return strings.ReplaceAll(module, ".", "/") + ".lean"
}

// SupersededBeadIDs returns the set of bead IDs explicitly targeted by a
// `supersedes` dependency edge from any active (non-deleted) bead.
func SupersededBeadIDs(beads []BeadRecord) map[string]bool {
	sup := make(map[string]bool)
	for _, b := range beads {
		for _, d := range b.Dependencies {
			if d.Type == "supersedes" && d.DependsOnID != "" {
				sup[d.DependsOnID] = true
			}
		}
		if HasLabel(b, "accord:superseded") {
			sup[b.ID] = true
		}
	}
	return sup
}
