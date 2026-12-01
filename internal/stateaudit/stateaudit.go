// Package stateaudit finds implicit state machines in one type-checked AILANG
// module (M-EXPLICIT-STATE, `ailang inspect --state`).
//
// It reads typed Core and its CoreTypeInfo, never the AST, and reports three
// things about the module's state records (a record type S declared in the
// module that some top-level function takes and returns):
//
//   - string modes: a string field compared with and assigned only string
//     literals (directly, by copying the same field, or through one level of
//     helper parameter that every in-module call fills with a literal);
//   - implied flags: bool fields a, b where b ⇒ a is an inductive invariant of
//     every write to S in the module;
//   - hidden pairs: the (state, event) values a catch-all arm covers in a
//     transition function over sum types, computed by exhaust.Check on the
//     match without that arm.
//
// A field access is attributed to a record only through its nominal type in
// CoreTI. An access through an open row (an unannotated helper) is counted as
// unattributed and shown beside a finding for a same-named field, never
// attributed. Any Core shape the matcher does not recognise makes the field
// unresolved, never a finding.
package stateaudit

import (
	"github.com/sunholo-data/ailang/internal/core"
	"github.com/sunholo-data/ailang/internal/types"
)

// Input is one type-checked module.
type Input struct {
	// Module is the module's nominal identity (pipeline Result.RootModuleKey):
	// the Module of the types it declares.
	Module string
	Core   *core.Program
	CoreTI types.CoreTypeInfo
	// Universe is the constructor universe the module was checked against.
	// nil means unknown: coverage is then reported as "unknown".
	Universe types.MatchUniverse
	// ExportedTypes names the module's exported types; a finding on an
	// exported record holds only for values this module builds.
	ExportedTypes map[string]bool
}

// Kind classifies a Finding.
type Kind string

// Finding kinds. Only KindMode, KindImpliedFlag and KindHiddenPairs are
// findings; KindUnresolved says a candidate could not be decided.
const (
	KindMode        Kind = "string_mode"
	KindImpliedFlag Kind = "implied_flag"
	KindHiddenPairs Kind = "hidden_pairs"
	KindUnresolved  Kind = "unresolved"
)

// CoverageUnknown is Finding.Coverage when the universe or the check could
// not decide a match: never read as "all explicit".
const CoverageUnknown = "unknown"

// Finding is one entry of the report.
type Finding struct {
	Kind Kind `json:"kind"`
	// Record is the state record's name (modes, flags, unresolved).
	Record string `json:"record,omitempty"`
	// Through lists the functions that take and return Record.
	Through []string `json:"through,omitempty"`
	// Field is the mode or unresolved field; for an implied flag, the
	// implying flag b of `b ⇒ a`.
	Field string `json:"field,omitempty"`
	// Implies is a of `b ⇒ a` (implied flags).
	Implies string `json:"implies,omitempty"`
	// Values is a mode's literal set, sorted.
	Values []string `json:"values,omitempty"`
	// Suggestion is the sum type a mode could become.
	Suggestion string `json:"suggestion,omitempty"`
	// Function is the transition function (hidden pairs).
	Function string `json:"function,omitempty"`
	// Context is the enclosing match arms of a nested match (hidden pairs).
	Context []string `json:"context,omitempty"`
	// Hidden is what the catch-all arm covers, as exhaust renders it.
	Hidden []string `json:"hidden,omitempty"`
	// Truncated is set when Hidden was cut at the witness limit.
	Truncated bool `json:"truncated,omitempty"`
	// Coverage is CoverageUnknown when the hidden pairs could not be computed.
	Coverage string `json:"coverage,omitempty"`
	// Reason says why a candidate is unresolved.
	Reason string `json:"reason,omitempty"`
	// Lines are the evidence lines (comparisons and writes, or the match).
	Lines []int `json:"lines,omitempty"`
	// WithinModule is set when the result holds only for values this module
	// builds: the record (or a helper it follows) is exported.
	WithinModule bool `json:"within_module,omitempty"`
	// UnattributedAccesses counts accesses of a same-named field through a
	// record no nominal type resolves (shown beside, never attributed).
	UnattributedAccesses int `json:"unattributed_accesses,omitempty"`
}

// IsFinding reports whether f is a finding rather than an unresolved note.
func (f Finding) IsFinding() bool { return f.Kind != KindUnresolved }

// Report is the audit of one module.
type Report struct {
	Findings []Finding
	// Unattributed counts, per field name, the accesses and writes made
	// through a record no nominal type resolves.
	Unattributed map[string]int
}

// HasFindings reports whether r holds at least one finding (not counting
// unresolved notes).
func (r Report) HasFindings() bool {
	for _, f := range r.Findings {
		if f.IsFinding() {
			return true
		}
	}
	return false
}

// Audit analyses one module.
func Audit(in Input) Report {
	w := newWalker(in)
	w.run()
	recs := w.stateRecords()
	var out []Finding
	for _, s := range recs {
		out = append(out, w.modeFindings(s)...)
		out = append(out, w.flagFindings(s)...)
	}
	out = append(out, w.coverageFindings()...)
	for i := range out {
		if out[i].Kind == KindMode || out[i].Kind == KindUnresolved {
			out[i].UnattributedAccesses = w.unattributed[out[i].Field]
		}
		if out[i].Kind == KindImpliedFlag {
			out[i].UnattributedAccesses = w.unattributed[out[i].Field] + w.unattributed[out[i].Implies]
		}
	}
	return Report{Findings: out, Unattributed: w.unattributed}
}
