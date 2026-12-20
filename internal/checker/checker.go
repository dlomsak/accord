package checker

import "github.com/dlomsak/accord/internal/schema"

// CheckRequest defines the inputs passed to a Checker backend.
type CheckRequest struct {
	WorkspaceDir string
	Beads        []schema.BeadRecord
	TargetID     string
	IncludeAll   bool
	Strict       bool
}

// CounterexampleRequest defines inputs for ad-hoc counterexample search.
type CounterexampleRequest struct {
	WorkspaceDir string
	Module       string // Optional module to import (e.g., Plan.Beads.B_001)
	Expr         string // Accord.CheckResult symbol or expression
}

// CounterexampleReport is returned by Checker.Counterexample.
type CounterexampleReport struct {
	Found          bool                   `json:"found"`
	Kind           string                 `json:"kind"`
	Counterexample *schema.Counterexample `json:"counterexample,omitempty"`
	RawOutput      string                 `json:"rawOutput,omitempty"`
}

// Checker is the verification backend used by check, gate, and status.
type Checker interface {
	Name() string
	Version() (string, error)
	Check(req CheckRequest) (*schema.CheckReport, error)
	Counterexample(req CounterexampleRequest) (*CounterexampleReport, error)
}
