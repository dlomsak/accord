package lockfile

import (
	"testing"

	"github.com/dlomsak/accord/internal/schema"
)

func TestVerifyAndSupersedes(t *testing.T) {
	dir := t.TempDir()
	lf := NewEmpty()
	beads := []schema.BeadRecord{
		{ID: "b1", Status: "closed"},
	}
	sigs := map[string]schema.BeadSignatures{
		"b1": {
			Module:            "Plan.Beads.B1",
			TheoremSignatures: map[string]string{"B1.thm": "hash-v1"},
			CheckSignatures:   map[string]string{"B1.chk": "chk-v1"},
		},
	}
	lockedIDs, _ := lf.LockBeads(beads, []string{"b1"}, sigs)
	if len(lockedIDs) != 1 || lockedIDs[0] != "b1" {
		t.Fatalf("expected b1 locked, got %v", lockedIDs)
	}
	if err := lf.Save(dir); err != nil {
		t.Fatalf("Save failed: %v", err)
	}
	loaded, err := Load(dir)
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}

	// Unchanged signature passes.
	if f := loaded.Verify(beads, sigs); len(f) != 0 {
		t.Fatalf("expected 0 findings for unchanged signatures, got %+v", f)
	}

	// Weakened signature on closed bead fails with SIGNATURE_WEAKENED.
	weak := map[string]schema.BeadSignatures{
		"b1": {
			Module:            "Plan.Beads.B1",
			TheoremSignatures: map[string]string{"B1.thm": "hash-weakened"},
			CheckSignatures:   map[string]string{"B1.chk": "chk-v1"},
		},
	}
	f := loaded.Verify(beads, weak)
	if len(f) != 1 || f[0].Code != schema.StatusSignatureWeakened {
		t.Fatalf("expected SIGNATURE_WEAKENED, got %+v", f)
	}

	// Reopening the bead permits signature updates.
	reopened := []schema.BeadRecord{{ID: "b1", Status: "open"}}
	if f := loaded.Verify(reopened, weak); len(f) != 0 {
		t.Fatalf("expected reopened bead to allow signature update, got %+v", f)
	}

	// Explicitly superseding the bead permits retirement/replacement.
	superseded := []schema.BeadRecord{
		{ID: "b1", Status: "closed"},
		{ID: "b2", Status: "open", Dependencies: []schema.BeadDependency{{IssueID: "b2", DependsOnID: "b1", Type: "supersedes"}}},
	}
	if f := loaded.Verify(superseded, weak); len(f) != 0 {
		t.Fatalf("expected superseded bead to bypass lockfile error, got %+v", f)
	}
}
