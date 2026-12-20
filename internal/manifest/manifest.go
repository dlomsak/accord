package manifest

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"sort"
	"strings"

	"github.com/dlomsak/accord/internal/schema"
)

// Selection captures the partitioned Beads state for a verification run.
type Selection struct {
	Target            string
	ActiveBeads       []schema.FormalizedBead
	TargetBeadIDs     []string
	AllFormalizedByID map[string]schema.FormalizedBead
	Coverage          schema.CoverageSummary
	ParseFindings     []schema.Finding
}

// Select builds a deterministic verification scope from `bd export` records.
func Select(beads []schema.BeadRecord, targetID string, includeAll bool) Selection {
	superseded := schema.SupersededBeadIDs(beads)

	byID := make(map[string]schema.BeadRecord, len(beads))
	childrenOf := make(map[string][]string)
	gateIDs := make(map[string]bool)
	for _, b := range beads {
		byID[b.ID] = b
		if b.IssueType == "gate" {
			gateIDs[b.ID] = true
		}
		for _, d := range b.Dependencies {
			if d.Type == "parent-child" && d.DependsOnID != "" {
				childrenOf[d.DependsOnID] = append(childrenOf[d.DependsOnID], b.ID)
			}
		}
	}
	gatedImpl := make(map[string]bool)
	for _, b := range beads {
		for _, d := range b.Dependencies {
			if d.Type == "blocks" && gateIDs[d.DependsOnID] {
				gatedImpl[b.ID] = true
			}
		}
	}

	formalizedByID := make(map[string]schema.FormalizedBead)
	var parseFindings []schema.Finding
	var unformalizedIDs []string
	var cov schema.CoverageSummary

	// First pass: extract accord metadata and compute coverage.
	// Identify container epics that have formalized or waived children so we don't
	// force container epics themselves to carry redundant Lean modules.
	hasAccordChild := make(map[string]bool)
	for _, b := range beads {
		if schema.IsInfraBeadType(b.IssueType) || superseded[b.ID] {
			continue
		}
		meta, err := schema.ExtractAccordMeta(b)
		if err != nil {
			parseFindings = append(parseFindings, schema.Finding{
				Code:    schema.StatusLeanError,
				BeadID:  b.ID,
				Message: err.Error(),
				Hint:    "Fix metadata.accord JSON on this bead via `bd update <id> --metadata '{...}'`.",
			})
			continue
		}
		if meta != nil {
			for _, d := range b.Dependencies {
				if d.Type == "parent-child" && d.DependsOnID != "" {
					hasAccordChild[d.DependsOnID] = true
				}
			}
			if !meta.Waived && meta.Scope != "superseded" && meta.Scope != "archived" {
				formalizedByID[b.ID] = schema.FormalizedBead{Bead: b, Meta: *meta}
			}
		}
	}

	for _, b := range beads {
		if schema.IsInfraBeadType(b.IssueType) || superseded[b.ID] {
			continue
		}
		meta, err := schema.ExtractAccordMeta(b)
		if err != nil {
			continue
		}
		// Container epic whose children carry formal specs/waivers, or a downstream
		// implementation task already gated behind a `gate` bead, does not count as a gap.
		if meta == nil && ((b.IssueType == "epic" && hasAccordChild[b.ID]) || gatedImpl[b.ID]) {
			continue
		}
		cov.TotalPlanBeads++
		if meta == nil {
			cov.Unformalized++
			unformalizedIDs = append(unformalizedIDs, b.ID)
		} else if meta.Waived {
			cov.Waived++
		} else if meta.Scope == "superseded" || meta.Scope == "archived" {
			cov.TotalPlanBeads--
		} else {
			cov.Formalized++
		}
	}
	sort.Strings(unformalizedIDs)
	cov.UnformalizedIDs = unformalizedIDs

	// Second pass: determine which formalized beads are in verification scope.
	selectedSet := make(map[string]bool)
	var targetBeadIDs []string

	if includeAll || targetID == "" {
		for id := range formalizedByID {
			selectedSet[id] = true
			targetBeadIDs = append(targetBeadIDs, id)
		}
	} else {
		// Always include all previously accepted/proved baseline formalized beads
		// so new requirements are checked against the entire existing baseline.
		for id, fb := range formalizedByID {
			if fb.Bead.Status == "closed" || schema.HasLabel(fb.Bead, "accord:proved") {
				selectedSet[id] = true
			}
		}

		// BFS from targetID across parent-child children and direct blockers.
		queue := []string{targetID}
		visited := make(map[string]bool)
		for len(queue) > 0 {
			cur := queue[0]
			queue = queue[1:]
			if visited[cur] {
				continue
			}
			visited[cur] = true
			if _, ok := formalizedByID[cur]; ok {
				selectedSet[cur] = true
				targetBeadIDs = append(targetBeadIDs, cur)
			}
			for _, child := range childrenOf[cur] {
				if !visited[child] {
					queue = append(queue, child)
				}
			}
			if b, ok := byID[cur]; ok {
				for _, d := range b.Dependencies {
					if (d.Type == "blocks" || d.Type == "related") && d.DependsOnID != "" {
						if _, ok := formalizedByID[d.DependsOnID]; ok && !visited[d.DependsOnID] {
							queue = append(queue, d.DependsOnID)
						}
					}
				}
			}
		}
	}

	activeIDs := make([]string, 0, len(selectedSet))
	for id := range selectedSet {
		activeIDs = append(activeIDs, id)
	}
	sort.Strings(activeIDs)
	sort.Strings(targetBeadIDs)

	active := make([]schema.FormalizedBead, 0, len(activeIDs))
	for _, id := range activeIDs {
		active = append(active, formalizedByID[id])
	}

	targetLabel := targetID
	if targetLabel == "" {
		targetLabel = "all"
	}

	return Selection{
		Target:            targetLabel,
		ActiveBeads:       active,
		TargetBeadIDs:     targetBeadIDs,
		AllFormalizedByID: formalizedByID,
		Coverage:          cov,
		ParseFindings:     parseFindings,
	}
}

// ComputeHash produces a deterministic SHA-256 fingerprint of the selected manifest.
func ComputeHash(active []schema.FormalizedBead) string {
	h := sha256.New()
	for _, fb := range active {
		fmt.Fprintf(h, "%s|%s|%s\n", fb.Bead.ID, fb.Meta.Module, fb.Meta.ModelWitness)
		for _, t := range fb.Meta.Theorems {
			fmt.Fprintf(h, "T:%s\n", t)
		}
		for _, c := range fb.Meta.Checks {
			fmt.Fprintf(h, "C:%s\n", c)
		}
		for _, e := range fb.Meta.ExpectFails {
			fmt.Fprintf(h, "E:%s\n", e)
		}
	}
	return hex.EncodeToString(h.Sum(nil))
}

// UniqueModules returns sorted unique Lean module names across active beads.
func UniqueModules(active []schema.FormalizedBead) []string {
	seen := make(map[string]bool)
	var out []string
	for _, fb := range active {
		if fb.Meta.Module != "" && !seen[fb.Meta.Module] {
			seen[fb.Meta.Module] = true
			out = append(out, fb.Meta.Module)
		}
	}
	sort.Strings(out)
	return out
}

// EmitHarmonyLean deterministically generates `plan/Plan/Harmony.lean`.
// It imports every active bead module and asks the Lean kernel to `#check`
// every declared theorem, check, expectFails probe, and model witness.
func EmitHarmonyLean(active []schema.FormalizedBead, manifestHash string) string {
	var b strings.Builder
	b.WriteString("-- AUTO-GENERATED BY ACCORD. DO NOT EDIT.\n")
	fmt.Fprintf(&b, "-- ManifestHash: %s\n", manifestHash)
	b.WriteString("import Plan.Prelude\n")
	for _, mod := range UniqueModules(active) {
		fmt.Fprintf(&b, "import %s\n", mod)
	}
	b.WriteString("\nnamespace AccordHarmony\n\n")

	for _, fb := range active {
		fmt.Fprintf(&b, "-- Bead %s (%s)\n", fb.Bead.ID, fb.Meta.Module)
		if fb.Meta.ModelWitness != "" {
			fmt.Fprintf(&b, "#check @%s\n", fb.Meta.ModelWitness)
		}
		for _, thm := range fb.Meta.Theorems {
			fmt.Fprintf(&b, "#check @%s\n", thm)
		}
		for _, chk := range fb.Meta.Checks {
			fmt.Fprintf(&b, "#check @%s\n", chk)
		}
		for _, ef := range fb.Meta.ExpectFails {
			fmt.Fprintf(&b, "#check @%s\n", ef)
		}
		b.WriteString("\n")
	}

	b.WriteString("end AccordHarmony\n")
	return b.String()
}

// EmitAuditLean generates a temporary Lean file that asks the elaborator for
// each declared symbol's type and axiom set, then writes `.accord_audit.json`.
func EmitAuditLean(active []schema.FormalizedBead) string {
	var b strings.Builder
	b.WriteString("-- AUTO-GENERATED BY ACCORD (structured kernel audit).\n")
	b.WriteString("import Lean\n")
	b.WriteString("import Plan.Prelude\n")
	for _, mod := range UniqueModules(active) {
		fmt.Fprintf(&b, "import %s\n", mod)
	}
	b.WriteString(`
open Lean Elab Command Meta

structure Probe where
  beadId : String
  kind : String
  name : String

`)
	b.WriteString("def probes : List Probe := [\n")
	var lines []string
	for _, fb := range active {
		if fb.Meta.ModelWitness != "" {
			lines = append(lines, fmt.Sprintf("  { beadId := %q, kind := \"witness\", name := %q }", fb.Bead.ID, fb.Meta.ModelWitness))
		}
		for _, thm := range fb.Meta.Theorems {
			lines = append(lines, fmt.Sprintf("  { beadId := %q, kind := \"theorem\", name := %q }", fb.Bead.ID, thm))
		}
		for _, chk := range fb.Meta.Checks {
			lines = append(lines, fmt.Sprintf("  { beadId := %q, kind := \"check\", name := %q }", fb.Bead.ID, chk))
		}
		for _, ef := range fb.Meta.ExpectFails {
			lines = append(lines, fmt.Sprintf("  { beadId := %q, kind := \"expectFail\", name := %q }", fb.Bead.ID, ef))
		}
	}
	for i, line := range lines {
		if i < len(lines)-1 {
			b.WriteString(line + ",\n")
		} else {
			b.WriteString(line + "\n")
		}
	}
	b.WriteString(`]

def parseName (s : String) : Name :=
  s.splitOn "." |>.foldl (fun n p => Name.str n p) Name.anonymous

def auditProbe (p : Probe) : MetaM Json := do
  let name := parseName p.name
  let ci ← getConstInfo name
  let axioms ← collectAxioms name
  let typeStr ← ppExpr ci.type
  return Json.mkObj [
    ("beadId", toJson p.beadId),
    ("kind", toJson p.kind),
    ("name", toJson p.name),
    ("type", toJson typeStr.pretty),
    ("axioms", toJson (axioms.map Name.toString))
  ]

run_cmd do
  let mut arr : Array Json := #[]
  for p in probes do
    arr := arr.push (← liftTermElabM <| auditProbe p)
  IO.FS.writeFile ".accord_audit.json" (Json.arr arr).compress
`)
	return b.String()
}

// HasExecutableChecks reports whether any active bead declares `checks` or `expectFails`.
func HasExecutableChecks(active []schema.FormalizedBead) bool {
	for _, fb := range active {
		if len(fb.Meta.Checks) > 0 || len(fb.Meta.ExpectFails) > 0 {
			return true
		}
	}
	return false
}

// EmitChecksRunnerLean generates a temporary Lean executable script that runs
// all declared `checks` and `expectFails` probes and writes `.accord_checks.json`.
func EmitChecksRunnerLean(active []schema.FormalizedBead) string {
	var b strings.Builder
	b.WriteString("-- AUTO-GENERATED BY ACCORD (witness & expectFails runner).\n")
	b.WriteString("import Plan.Prelude\n")
	for _, mod := range UniqueModules(active) {
		fmt.Fprintf(&b, "import %s\n", mod)
	}
	b.WriteString("\nopen Accord\n\n")
	b.WriteString("def main : IO Unit := do\n")
	b.WriteString("  let entries : List String := [\n")

	var lines []string
	for _, fb := range active {
		for _, chk := range fb.Meta.Checks {
			lines = append(lines, fmt.Sprintf("    checkResultToJson %q %q \"check\" (%s)", fb.Bead.ID, chk, chk))
		}
		for _, ef := range fb.Meta.ExpectFails {
			lines = append(lines, fmt.Sprintf("    checkResultToJson %q %q \"expectFail\" (%s)", fb.Bead.ID, ef, ef))
		}
	}
	for i, l := range lines {
		if i < len(lines)-1 {
			b.WriteString(l + ",\n")
		} else {
			b.WriteString(l + "\n")
		}
	}
	b.WriteString("  ]\n")
	b.WriteString("  IO.FS.writeFile \".accord_checks.json\" (\"[\" ++ String.intercalate \",\" entries ++ \"]\")\n")
	return b.String()
}
