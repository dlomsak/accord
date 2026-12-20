package checker

import (
	"testing"

	"github.com/dlomsak/accord/internal/schema"
)

func TestScanLeanSafety(t *testing.T) {
	clean := `
/- This block comment mentions sorry, admit, axiom, unsafe, native_decide, @[extern] -/
-- Single line comment with sorry and implemented_by
def msg : String := "sorry native_decide axiom"
theorem ok : 1 + 1 = 2 := by decide
`
	if reason := ScanLeanSafety(clean); reason != "" {
		t.Fatalf("expected empty reason on clean file with comments/strings, got %q", reason)
	}

	cases := []struct {
		name string
		src  string
	}{
		{"sorry", "theorem bad : False := by sorry\n"},
		{"admit", "theorem bad : False := by admit\n"},
		{"axiom", "axiom cheat : False\n"},
		{"unsafe", "unsafe def bad : Nat := 0\n"},
		{"native_decide", "theorem bad : 1 = 1 := by native_decide\n"},
		{"extern", "@[extern \"c_fn\"] opaque bad : Nat\n"},
		{"implemented_by", "@[implemented_by foo] def bad : Nat := 0\n"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if reason := ScanLeanSafety(tc.src); reason == "" {
				t.Fatalf("expected anti-cheat rejection for %s, got empty reason", tc.name)
			}
		})
	}
}

func TestParseAuditJSONAndSignatures(t *testing.T) {
	raw := []byte(`[
	  {"beadId":"b1","kind":"theorem","name":"B1.thm","type":"∀ (x : Nat), x = x","axioms":["propext"]},
	  {"beadId":"b1","kind":"check","name":"B1.chk","type":"Accord.CheckResult","axioms":[]}
	]`)
	audit, err := ParseAuditJSON(raw)
	if err != nil {
		t.Fatalf("ParseAuditJSON: %v", err)
	}
	rec, ok := audit.Lookup("b1", "theorem", "B1.thm")
	if !ok || rec.Type != "∀ (x : Nat), x = x" || len(rec.Axioms) != 1 {
		t.Fatalf("unexpected theorem record: ok=%v rec=%+v", ok, rec)
	}

	active := []schema.FormalizedBead{
		{
			Bead: schema.BeadRecord{ID: "b1"},
			Meta: schema.AccordMeta{
				Module:   "Plan.Beads.B1",
				Theorems: []string{"B1.thm"},
				Checks:   []string{"B1.chk"},
			},
		},
	}
	sigs, missing := SignaturesFromAudit(audit, active)
	if len(missing) != 0 {
		t.Fatalf("expected no missing symbols, got %+v", missing)
	}
	if sigs["b1"].TheoremSignatures["B1.thm"] == "" || sigs["b1"].CheckSignatures["B1.chk"] == "" {
		t.Fatalf("expected hashed signatures, got %+v", sigs["b1"])
	}

	spaced := []byte(`[{"beadId":"b1","kind":"theorem","name":"B1.thm","type":"∀ (x : Nat),\n  x = x","axioms":["propext"]}]`)
	audit2, err := ParseAuditJSON(spaced)
	if err != nil {
		t.Fatalf("ParseAuditJSON spaced: %v", err)
	}
	sigs2, _ := SignaturesFromAudit(audit2, []schema.FormalizedBead{{
		Bead: schema.BeadRecord{ID: "b1"},
		Meta: schema.AccordMeta{Module: "Plan.Beads.B1", Theorems: []string{"B1.thm"}},
	}})
	if sigs2["b1"].TheoremSignatures["B1.thm"] != sigs["b1"].TheoremSignatures["B1.thm"] {
		t.Fatalf("expected whitespace-normalized hashes to match")
	}
}
