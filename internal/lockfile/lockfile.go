package lockfile

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"time"

	"github.com/dlomsak/accord/internal/schema"
)

const CurrentVersion = 1

// LockedBead records the Lean-elaborated signature hashes for an accepted bead.
type LockedBead struct {
	BeadID                string            `json:"beadId"`
	Module                string            `json:"module"`
	LockedStatus          string            `json:"lockedStatus"`
	TheoremSignatures     map[string]string `json:"theoremSignatures,omitempty"`
	CheckSignatures       map[string]string `json:"checkSignatures,omitempty"`
	ExpectFailSignatures  map[string]string `json:"expectFailSignatures,omitempty"`
	ModelWitnessSignature string            `json:"modelWitnessSignature,omitempty"`
	LockedAt              string            `json:"lockedAt"`
}

// Lockfile represents `plan/accord.lock` for anti-weakening enforcement.
type Lockfile struct {
	Version int                   `json:"version"`
	Entries map[string]LockedBead `json:"entries"`
}

// NewEmpty returns an empty Version-1 lockfile.
func NewEmpty() *Lockfile {
	return &Lockfile{
		Version: CurrentVersion,
		Entries: make(map[string]LockedBead),
	}
}

// Path returns the canonical lockfile path `<workspace>/plan/accord.lock`.
func Path(workspaceDir string) string {
	return filepath.Join(workspaceDir, "plan", "accord.lock")
}

// Load reads `plan/accord.lock`. If the file does not exist, returns an empty Lockfile.
func Load(workspaceDir string) (*Lockfile, error) {
	p := Path(workspaceDir)
	data, err := os.ReadFile(p)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return NewEmpty(), nil
		}
		return nil, fmt.Errorf("read %s: %w", p, err)
	}
	var lf Lockfile
	if err := json.Unmarshal(data, &lf); err != nil {
		return nil, fmt.Errorf("parse %s: %w", p, err)
	}
	if lf.Version == 0 {
		lf.Version = CurrentVersion
	}
	if lf.Entries == nil {
		lf.Entries = make(map[string]LockedBead)
	}
	return &lf, nil
}

// Save writes `plan/accord.lock` atomically with deterministic formatting.
func (lf *Lockfile) Save(workspaceDir string) error {
	p := Path(workspaceDir)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	if lf.Version == 0 {
		lf.Version = CurrentVersion
	}
	if lf.Entries == nil {
		lf.Entries = make(map[string]LockedBead)
	}
	data, err := json.MarshalIndent(lf, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, p)
}

// Verify compares current Lean-elaborated signatures against all locked entries.
// A locked bead's signatures may only change or disappear if:
//  1. It is explicitly targeted by a Beads `supersedes` edge (`bd dep add <new> <old> -t supersedes`), OR
//  2. It was locked while `closed` and has since been explicitly reopened (`status != "closed"`).
func (lf *Lockfile) Verify(
	beads []schema.BeadRecord,
	extracted map[string]schema.BeadSignatures,
) []schema.Finding {
	if lf == nil || len(lf.Entries) == 0 {
		return nil
	}
	beadsByID := make(map[string]schema.BeadRecord, len(beads))
	for _, b := range beads {
		beadsByID[b.ID] = b
	}
	superseded := schema.SupersededBeadIDs(beads)

	ids := make([]string, 0, len(lf.Entries))
	for id := range lf.Entries {
		ids = append(ids, id)
	}
	sort.Strings(ids)

	var findings []schema.Finding
	for _, id := range ids {
		locked := lf.Entries[id]

		// Explicitly superseded via Beads `supersedes` edge -> allowed to change/retire.
		if superseded[id] {
			continue
		}

		bead, exists := beadsByID[id]
		if !exists {
			findings = append(findings, schema.Finding{
				Code:    schema.StatusSignatureWeakened,
				BeadID:  id,
				Module:  locked.Module,
				Message: fmt.Sprintf("Locked bead %s (%s) was removed without a `supersedes` edge", id, locked.Module),
				Hint:    fmt.Sprintf("Restore bead %s or supersede it explicitly with `bd dep add <new-id> %s -t supersedes`.", id, id),
			})
			continue
		}

		// Explicitly reopened after being closed -> allowed to evolve before next `accord gate`.
		if locked.LockedStatus == "closed" && bead.Status != "closed" {
			continue
		}

		cur, ok := extracted[id]
		if !ok {
			findings = append(findings, schema.Finding{
				Code:    schema.StatusSignatureWeakened,
				BeadID:  id,
				Module:  locked.Module,
				Message: fmt.Sprintf("Locked bead %s (%s) is no longer formalized in the active plan", id, locked.Module),
				Hint:    fmt.Sprintf("Reopen %s (`bd reopen %s`) or supersede it with `bd dep add <new-id> %s -t supersedes`.", id, id, id),
			})
			continue
		}

		if cur.Module != locked.Module {
			findings = append(findings, schema.Finding{
				Code:    schema.StatusSignatureWeakened,
				BeadID:  id,
				Module:  cur.Module,
				Message: fmt.Sprintf("Locked bead %s changed module from %s to %s without reopening or superseding", id, locked.Module, cur.Module),
				Hint:    fmt.Sprintf("Use `bd dep add <new-id> %s -t supersedes` to intentionally replace this bead's formalization.", id),
			})
		}

		findings = append(findings, compareSigMap(id, locked.Module, "theorem", locked.TheoremSignatures, cur.TheoremSignatures)...)
		findings = append(findings, compareSigMap(id, locked.Module, "check", locked.CheckSignatures, cur.CheckSignatures)...)
		findings = append(findings, compareSigMap(id, locked.Module, "expectFails", locked.ExpectFailSignatures, cur.ExpectFailSignatures)...)

		if locked.ModelWitnessSignature != "" && cur.ModelWitnessSignature != locked.ModelWitnessSignature {
			findings = append(findings, schema.Finding{
				Code:    schema.StatusSignatureWeakened,
				BeadID:  id,
				Module:  locked.Module,
				Symbol:  "modelWitness",
				Message: fmt.Sprintf("Locked bead %s altered or removed its modelWitness signature", id),
				Hint:    fmt.Sprintf("Restore the original witness or supersede bead %s with `bd dep add <new-id> %s -t supersedes`.", id, id),
			})
		}
	}
	return findings
}

func compareSigMap(beadID, module, kind string, locked, current map[string]string) []schema.Finding {
	if len(locked) == 0 {
		return nil
	}
	keys := make([]string, 0, len(locked))
	for k := range locked {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	var findings []schema.Finding
	for _, sym := range keys {
		want := locked[sym]
		got, ok := current[sym]
		if !ok {
			findings = append(findings, schema.Finding{
				Code:    schema.StatusSignatureWeakened,
				BeadID:  beadID,
				Module:  module,
				Symbol:  sym,
				Message: fmt.Sprintf("Locked %s %q on bead %s was removed without reopening or superseding", kind, sym, beadID),
				Hint:    fmt.Sprintf("Keep %s intact, or explicitly replace bead %s via `bd dep add <new-id> %s -t supersedes`.", sym, beadID, beadID),
			})
			continue
		}
		if got != want {
			findings = append(findings, schema.Finding{
				Code:    schema.StatusSignatureWeakened,
				BeadID:  beadID,
				Module:  module,
				Symbol:  sym,
				Message: fmt.Sprintf("Locked %s %q on bead %s changed its elaborated Lean signature (potential weakening)", kind, sym, beadID),
				Hint:    fmt.Sprintf("Do not weaken accepted invariants to satisfy a new bead. If the new requirement explicitly acknowledges the existing behavior, supersede %s via `bd dep add <new-id> %s -t supersedes`. Otherwise stop and report the conflict.", beadID, beadID),
			})
		}
	}
	return findings
}

// LockBeads records newly verified bead signatures into the lockfile and retires
// any entries superseded via Beads `supersedes` edges.
func (lf *Lockfile) LockBeads(
	beads []schema.BeadRecord,
	targetIDs []string,
	extracted map[string]schema.BeadSignatures,
) (lockedIDs []string, retiredIDs []string) {
	beadsByID := make(map[string]schema.BeadRecord, len(beads))
	for _, b := range beads {
		beadsByID[b.ID] = b
	}
	superseded := schema.SupersededBeadIDs(beads)

	for oldID := range superseded {
		if _, exists := lf.Entries[oldID]; exists {
			delete(lf.Entries, oldID)
			retiredIDs = append(retiredIDs, oldID)
		}
	}
	sort.Strings(retiredIDs)

	now := time.Now().UTC().Format(time.RFC3339)
	for _, id := range targetIDs {
		if superseded[id] {
			continue
		}
		sig, ok := extracted[id]
		if !ok {
			continue
		}
		status := "open"
		if b, ok := beadsByID[id]; ok {
			status = b.Status
		}
		lf.Entries[id] = LockedBead{
			BeadID:                id,
			Module:                sig.Module,
			LockedStatus:          status,
			TheoremSignatures:     cloneMap(sig.TheoremSignatures),
			CheckSignatures:       cloneMap(sig.CheckSignatures),
			ExpectFailSignatures:  cloneMap(sig.ExpectFailSignatures),
			ModelWitnessSignature: sig.ModelWitnessSignature,
			LockedAt:              now,
		}
		lockedIDs = append(lockedIDs, id)
	}
	sort.Strings(lockedIDs)
	return lockedIDs, retiredIDs
}

func cloneMap(m map[string]string) map[string]string {
	if len(m) == 0 {
		return nil
	}
	out := make(map[string]string, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}
