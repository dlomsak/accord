package gate

import (
	"fmt"
	"sort"

	"github.com/dlomsak/accord/internal/bd"
	"github.com/dlomsak/accord/internal/checker"
	"github.com/dlomsak/accord/internal/lockfile"
	"github.com/dlomsak/accord/internal/manifest"
	"github.com/dlomsak/accord/internal/schema"
)

// Options configures `accord gate`.
type Options struct {
	WorkspaceDir string
	TargetID     string
	Strict       bool
}

// Run executes the mechanical Accord gate:
//  1. Exports all beads via `bd` and verifies harmony via the Checker backend.
//  2. On failure: marks target `accord=conflict`, leaves gates open, returns Accepted=false.
//  3. On success: updates `plan/accord.lock`, stamps `metadata.accord.proofCert`, marks
//     `accord=proved`, closes verified formalized beads, resolves associated `gate` beads,
//     and reports newly unblocked tasks from `bd ready --json`.
func Run(bdClient *bd.Client, chk checker.Checker, opts Options) (*schema.GateResult, error) {
	beads, err := bdClient.Export()
	if err != nil {
		return nil, err
	}

	byID := make(map[string]schema.BeadRecord, len(beads))
	for _, b := range beads {
		byID[b.ID] = b
	}
	targetBead, ok := byID[opts.TargetID]
	if !ok {
		return nil, fmt.Errorf("bead %q not found in .beads/", opts.TargetID)
	}

	readyBefore, _ := bdClient.Ready()
	readyBeforeSet := make(map[string]bool, len(readyBefore))
	for _, r := range readyBefore {
		readyBeforeSet[r.ID] = true
	}

	// Determine effective check target: if the user passed a `gate` bead directly,
	// also include its parent epic or blocking beads in selection.
	effectiveTarget := opts.TargetID
	if targetBead.IssueType == "gate" {
		if parentID := findParentID(targetBead); parentID != "" {
			effectiveTarget = parentID
		}
	}

	report, err := chk.Check(checker.CheckRequest{
		WorkspaceDir: opts.WorkspaceDir,
		Beads:        beads,
		TargetID:     effectiveTarget,
		IncludeAll:   false,
		Strict:       opts.Strict,
	})
	if err != nil {
		return nil, err
	}

	if !report.Passed {
		summary := fmt.Sprintf("Accord rejected (%s)", report.Status)
		if len(report.Findings) > 0 {
			summary = fmt.Sprintf("Accord rejected (%s): %s", report.Status, report.Findings[0].Message)
		}
		_ = bdClient.SetState(opts.TargetID, "accord", "conflict", summary)
		return &schema.GateResult{
			Accepted: false,
			TargetID: opts.TargetID,
			Report:   *report,
		}, nil
	}

	// Select target formalized beads to lock & stamp.
	sel := manifest.Select(beads, effectiveTarget, false)
	toLock := sel.TargetBeadIDs
	if len(toLock) == 0 {
		for _, fb := range sel.ActiveBeads {
			toLock = append(toLock, fb.Bead.ID)
		}
	}

	cert := &schema.ProofCert{
		ManifestHash: report.ManifestHash,
		VerifiedAt:   report.CheckedAt,
		LeanVersion:  report.BackendVersion,
		Modules:      report.Modules,
		Axioms:       report.Axioms,
		Target:       opts.TargetID,
	}

	// Stamp proofCert + `accord=proved` + close each verified formalized target bead
	// so any downstream `gate` bead depending on it becomes unblocked.
	updatedBeadsByID := make(map[string]schema.BeadRecord, len(beads))
	for k, v := range byID {
		updatedBeadsByID[k] = v
	}

	for _, id := range toLock {
		b, exists := byID[id]
		if !exists {
			continue
		}
		meta := cloneTopMetadata(b.Metadata)
		accordMap := cloneSubMap(meta["accord"])
		accordMap["proofCert"] = cert
		meta["accord"] = accordMap

		if err := bdClient.UpdateMetadata(id, meta); err != nil {
			return nil, fmt.Errorf("stamp proofCert on %s: %w", id, err)
		}
		_ = bdClient.SetState(id, "accord", "proved", fmt.Sprintf("Lean 4 verified (%s)", report.ManifestHash))
		if b.Status != "closed" {
			if err := bdClient.Close(id, fmt.Sprintf("Accord verified (%s)", report.ManifestHash)); err != nil {
				return nil, fmt.Errorf("close verified bead %s: %w", id, err)
			}
			b.Status = "closed"
			updatedBeadsByID[id] = b
		}
	}

	// Update `plan/accord.lock` with the updated bead statuses.
	refreshedBeads := make([]schema.BeadRecord, 0, len(beads))
	for _, b := range beads {
		refreshedBeads = append(refreshedBeads, updatedBeadsByID[b.ID])
	}
	lf, err := lockfile.Load(opts.WorkspaceDir)
	if err != nil {
		return nil, err
	}
	lockedIDs, retiredIDs := lf.LockBeads(refreshedBeads, toLock, report.Signatures)
	if err := lf.Save(opts.WorkspaceDir); err != nil {
		return nil, fmt.Errorf("save plan/accord.lock: %w", err)
	}

	// Find and resolve any open `gate` beads associated with targetID / effectiveTarget.
	gateIDs := findAssociatedOpenGates(beads, opts.TargetID, effectiveTarget)
	var resolvedGates []string
	for _, gid := range gateIDs {
		if err := bdClient.GateResolve(gid, fmt.Sprintf("Accord Lean 4 harmony proved (%s)", report.ManifestHash)); err != nil {
			return nil, fmt.Errorf("resolve gate %s: %w", gid, err)
		}
		resolvedGates = append(resolvedGates, gid)
	}

	// Also mark the target epic itself `accord=proved` if it wasn't in toLock.
	if !contains(toLock, opts.TargetID) && targetBead.IssueType != "gate" {
		_ = bdClient.SetState(opts.TargetID, "accord", "proved", fmt.Sprintf("Lean 4 verified (%s)", report.ManifestHash))
	}

	readyAfter, _ := bdClient.Ready()
	var unblocked []schema.ReadyBeadSummary
	for _, r := range readyAfter {
		if !readyBeforeSet[r.ID] {
			unblocked = append(unblocked, r)
		}
	}

	return &schema.GateResult{
		Accepted:        true,
		TargetID:        opts.TargetID,
		ResolvedGateIDs: resolvedGates,
		LockedBeadIDs:   lockedIDs,
		SupersededIDs:   retiredIDs,
		UnblockedTasks:  unblocked,
		ProofCert:       cert,
		Report:          *report,
	}, nil
}

// BuildStatus produces a compact summary for `accord status`.
func BuildStatus(bdClient *bd.Client, chk checker.Checker, workspaceDir string) (*schema.StatusReport, error) {
	beads, err := bdClient.Export()
	if err != nil {
		return nil, err
	}
	lf, _ := lockfile.Load(workspaceDir)
	ver, _ := chk.Version()
	if ver == "" {
		ver = "Lean 4"
	}

	sel := manifest.Select(beads, "", true)
	superseded := schema.SupersededBeadIDs(beads)

	gateIDs := make(map[string]bool)
	hasAccordChild := make(map[string]bool)
	for _, b := range beads {
		if b.IssueType == "gate" {
			gateIDs[b.ID] = true
		}
		if m, err := schema.ExtractAccordMeta(b); err == nil && m != nil {
			for _, d := range b.Dependencies {
				if d.Type == "parent-child" && d.DependsOnID != "" {
					hasAccordChild[d.DependsOnID] = true
				}
			}
		}
	}

	var openGates []schema.ReadyBeadSummary
	var entries []schema.StatusEntry

	for _, b := range beads {
		if b.IssueType == "gate" && b.Status != "closed" {
			openGates = append(openGates, schema.ReadyBeadSummary{
				ID:        b.ID,
				Title:     b.Title,
				Status:    b.Status,
				IssueType: b.IssueType,
			})
			continue
		}
		if schema.IsInfraBeadType(b.IssueType) || superseded[b.ID] {
			continue
		}
		meta, _ := schema.ExtractAccordMeta(b)
		entry := schema.StatusEntry{
			ID:        b.ID,
			Title:     b.Title,
			Status:    b.Status,
			IssueType: b.IssueType,
			Labels:    b.Labels,
		}
		if lf != nil {
			_, entry.Locked = lf.Entries[b.ID]
		}
		switch {
		case schema.HasLabel(b, "accord:proved"):
			entry.ProofState = "proved"
		case schema.HasLabel(b, "accord:conflict"):
			entry.ProofState = "conflict"
		case schema.HasLabel(b, "accord:stale"):
			entry.ProofState = "stale"
		}
		isGatedImpl := false
		for _, d := range b.Dependencies {
			if d.Type == "blocks" && gateIDs[d.DependsOnID] {
				isGatedImpl = true
				break
			}
		}
		if meta == nil {
			switch {
			case b.IssueType == "epic" && hasAccordChild[b.ID]:
				entry.AccordKind = "epic"
			case isGatedImpl:
				entry.AccordKind = "gated-impl"
			default:
				entry.AccordKind = "unformalized"
			}
		} else if meta.Waived {
			entry.AccordKind = "waived"
			entry.WaiveReason = meta.Reason
		} else {
			entry.AccordKind = "formalized"
			entry.Module = meta.Module
		}
		entries = append(entries, entry)
	}

	sort.Slice(entries, func(i, j int) bool { return entries[i].ID < entries[j].ID })
	ready, _ := bdClient.Ready()
	if openGates == nil {
		openGates = []schema.ReadyBeadSummary{}
	}
	if ready == nil {
		ready = []schema.ReadyBeadSummary{}
	}

	return &schema.StatusReport{
		Workspace:      workspaceDir,
		Backend:        chk.Name(),
		BackendVersion: ver,
		Coverage:       sel.Coverage,
		OpenGates:      openGates,
		ReadyBeads:     ready,
		Entries:        entries,
	}, nil
}

func findParentID(b schema.BeadRecord) string {
	for _, d := range b.Dependencies {
		if d.Type == "parent-child" && d.DependsOnID != "" {
			return d.DependsOnID
		}
	}
	return ""
}

func findAssociatedOpenGates(beads []schema.BeadRecord, targetID, effectiveTarget string) []string {
	seen := make(map[string]bool)
	var out []string
	add := func(id string) {
		if !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	for _, b := range beads {
		if b.IssueType != "gate" || b.Status == "closed" {
			continue
		}
		if b.ID == targetID {
			add(b.ID)
			continue
		}
		for _, d := range b.Dependencies {
			if (d.Type == "parent-child" || d.Type == "blocks") &&
				(d.DependsOnID == targetID || d.DependsOnID == effectiveTarget) {
				add(b.ID)
			}
		}
	}
	// Also check if targetID itself depends on an open gate bead.
	for _, b := range beads {
		if b.ID != targetID && b.ID != effectiveTarget {
			continue
		}
		for _, d := range b.Dependencies {
			if d.Type == "blocks" && d.DependsOnID != "" {
				for _, cand := range beads {
					if cand.ID == d.DependsOnID && cand.IssueType == "gate" && cand.Status != "closed" {
						add(cand.ID)
					}
				}
			}
		}
	}
	sort.Strings(out)
	return out
}

func cloneTopMetadata(m map[string]interface{}) map[string]interface{} {
	out := make(map[string]interface{}, len(m)+1)
	for k, v := range m {
		out[k] = v
	}
	return out
}

func cloneSubMap(v interface{}) map[string]interface{} {
	out := make(map[string]interface{})
	if sub, ok := v.(map[string]interface{}); ok {
		for k, val := range sub {
			out[k] = val
		}
	}
	return out
}

func contains(list []string, target string) bool {
	for _, x := range list {
		if x == target {
			return true
		}
	}
	return false
}
