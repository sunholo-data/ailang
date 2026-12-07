package pkg

import (
	"encoding/json"
	"fmt"

	"github.com/sunholo-data/ailang/internal/verification"
)

// PackageVerifyReport is the JSON `ailang verify --package --json` emits and
// the registry validator decodes (M-PKG-QUALITY-LADDER M1). It lives here, not
// in cmd/ailang, so the producer and every consumer share one struct — the
// previous validator decoded a bare array while verify printed an object, and
// no contract was ever counted (0/373 published versions, measured 2026-09-17).
type PackageVerifyReport struct {
	verification.Evidence
	observedIntSort string
	ReasonCounts    map[verification.ReasonCode]int `json:"reason_counts"`
	Schema          string                          `json:"schema"`
	Package         string                          `json:"package"`
	Version         string                          `json:"version"`
	Verified        int                             `json:"verified"`
	Total           int                             `json:"total"`
	Counterexample  int                             `json:"counterexample"`
	// Inconclusive: bounded-unrolling sats — attempted, undecided; not refuted.
	Inconclusive int                  `json:"inconclusive"`
	Skipped      int                  `json:"skipped"`
	Errors       int                  `json:"errors"`
	Uncontracted int                  `json:"uncontracted"`
	WallSeconds  float64              `json:"wall_seconds"`
	WallCapHit   bool                 `json:"wall_cap_hit,omitempty"`
	Modules      []ModuleVerifyReport `json:"modules"`
}

// ModuleVerifyReport is one exported module's verification outcome.
type ModuleVerifyReport struct {
	ReasonCounts   map[verification.ReasonCode]int `json:"reason_counts"`
	Issues         []verification.ModuleIssue      `json:"issues,omitempty"`
	Module         string                          `json:"module"`
	File           string                          `json:"file"`
	Verified       int                             `json:"verified"`
	Counterexample int                             `json:"counterexample"`
	Inconclusive   int                             `json:"inconclusive"`
	Skipped        int                             `json:"skipped"`
	Errors         int                             `json:"errors"`
	Uncontracted   int                             `json:"uncontracted"`
	CompileError   string                          `json:"compile_error,omitempty"`
	Results        []FunctionVerifyItem            `json:"results,omitempty"`
}

// FunctionVerifyItem is the per-function status the verifier reports.
type FunctionVerifyItem struct {
	NumericModel *verification.NumericModel `json:"numeric_model,omitempty"`
	ReasonCode   verification.ReasonCode    `json:"reason_code,omitempty"`
	BoundedDepth int                        `json:"bounded_depth,omitempty"`
	Induction    string                     `json:"induction,omitempty"` // "structural on xs": proved for every input
	Rejections   []verification.Rejection   `json:"rejections,omitempty"`
	Function     string                     `json:"function"`
	Status       string                     `json:"status"`
	Reason       string                     `json:"reason,omitempty"`
	// Counterexample is the input Z3 found that breaks the contract (status
	// counterexample only), as file-mode `ailang verify` prints it.
	Counterexample []CounterexampleBinding `json:"counterexample,omitempty"`
}

// CounterexampleBinding is one variable of a counterexample.
type CounterexampleBinding struct {
	Name  string `json:"name"`
	Sort  string `json:"sort"`
	Value string `json:"value"`
}

// PackageVerifySchema is the schema tag on PackageVerifyReport.
const PackageVerifySchema = "ailang.package-verify/v1"

// DecodePackageVerifyReport parses the JSON produced by
// `ailang verify --package --json`, refusing anything that is not that shape
// so a producer/consumer drift fails loudly instead of counting zero.
func DecodePackageVerifyReport(data []byte) (*PackageVerifyReport, error) {
	var r PackageVerifyReport
	if err := json.Unmarshal(data, &r); err != nil {
		return nil, fmt.Errorf("decode package verify report: %w", err)
	}
	if r.Schema != PackageVerifySchema {
		return nil, fmt.Errorf("decode package verify report: schema %q, want %q", r.Schema, PackageVerifySchema)
	}
	return &r, nil
}

// Add folds one module's counts into the package totals.
func (r *PackageVerifyReport) Add(m ModuleVerifyReport) {
	r.Modules = append(r.Modules, m)
	if r.NumericModel != nil {
		for _, result := range m.Results {
			if result.NumericModel != nil {
				r.observedIntSort = verification.MergeIntSort(r.observedIntSort, result.NumericModel.IntSort)
			}
		}
		if r.observedIntSort != "" {
			r.NumericModel.IntSort = r.observedIntSort
		}
	}
	if m.ReasonCounts != nil {
		if r.ReasonCounts == nil {
			r.ReasonCounts = make(map[verification.ReasonCode]int)
		}
		for code, n := range m.ReasonCounts {
			r.ReasonCounts[code] += n
		}
	}
	r.Verified += m.Verified
	r.Counterexample += m.Counterexample
	r.Inconclusive += m.Inconclusive
	r.Skipped += m.Skipped
	r.Errors += m.Errors
	r.Uncontracted += m.Uncontracted
	r.Total = r.Verified + r.Counterexample + r.Inconclusive + r.Skipped + r.Errors
}
