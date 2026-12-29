// Package stdlibhistory provides the embedded stdlib release ledger mapping
// every exported stdlib function, type, and ADT constructor to the AILANG
// release that introduced it, the release that removed it (if any), and its
// replacement name (if renamed).
//
// The ledger is generated mechanically from git release tags by
// tools/stdlib-history and verified against live std/ by drift_test.go
// (M-PKG-VERSION-FLOOR-CONTRACT, #2685).
package stdlibhistory

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"sync"
)

//go:embed data/stdlib-history.json
var embeddedLedgerJSON []byte

// Row records the lifecycle of one exported stdlib symbol.
type Row struct {
	Module      string `json:"module"`
	Name        string `json:"name"`
	Kind        string `json:"kind"` // "func" | "pure" | "type" | "ctor"
	Introduced  string `json:"introduced"`
	Removed     string `json:"removed,omitempty"`
	Replacement string `json:"replacement,omitempty"`
}

// LedgerFile is the serialized format of data/stdlib-history.json.
type LedgerFile struct {
	Schema        string `json:"schema"`
	GeneratedFrom string `json:"generated_from"`
	TagCount      int    `json:"tag_count"`
	Rows          []Row  `json:"rows"`
}

// ImportRef is one stdlib symbol reference discovered in a package's source.
type ImportRef struct {
	Module string // e.g. "std/list"
	Name   string // e.g. "nthOr"
	File   string // relative path within package, e.g. "src/core.ail"
	Line   int    // 1-based line number (0 if unknown)
}

// ViolationKind classifies why a stdlib import fails a declared floor.
type ViolationKind string

const (
	ViolationBeforeFloor    ViolationKind = "before-floor"
	ViolationRemovedInRange ViolationKind = "removed-in-range"
	ViolationUnknownSymbol  ViolationKind = "unknown-symbol"
)

// Violation describes one stdlib import that is not satisfied across the
// entire range admitted by the package's declared [package] ailang floor.
type Violation struct {
	Module         string        `json:"module"`
	Name           string        `json:"name"`
	File           string        `json:"file,omitempty"`
	Line           int           `json:"line,omitempty"`
	Kind           ViolationKind `json:"kind"`
	DeclaredFloor  string        `json:"declared_floor"`
	Introduced     string        `json:"introduced,omitempty"`
	Removed        string        `json:"removed,omitempty"`
	Replacement    string        `json:"replacement,omitempty"`
	SuggestedFloor string        `json:"suggested_floor,omitempty"`
}

type rowKey struct {
	module string
	name   string
}

// Ledger indexes stdlib symbol history for fast lookup and floor checking.
type Ledger struct {
	meta LedgerFile
	byID map[rowKey]Row
}

var (
	defaultOnce   sync.Once
	defaultLedger *Ledger
)

// Default returns the embedded stdlib release ledger.
func Default() *Ledger {
	defaultOnce.Do(func() {
		var lf LedgerFile
		if err := json.Unmarshal(embeddedLedgerJSON, &lf); err != nil {
			panic(fmt.Sprintf("stdlibhistory: corrupt embedded ledger: %v", err))
		}
		defaultLedger = NewLedger(lf)
	})
	return defaultLedger
}

// NewLedger builds a Ledger from a LedgerFile (used by Default and tests).
func NewLedger(lf LedgerFile) *Ledger {
	m := make(map[rowKey]Row, len(lf.Rows))
	for _, r := range lf.Rows {
		m[rowKey{module: r.Module, name: r.Name}] = r
	}
	return &Ledger{meta: lf, byID: m}
}

// GeneratedFrom returns the release version the ledger was generated from.
func (l *Ledger) GeneratedFrom() string { return l.meta.GeneratedFrom }

// Rows returns a copy of all ledger rows.
func (l *Ledger) Rows() []Row {
	out := make([]Row, len(l.meta.Rows))
	copy(out, l.meta.Rows)
	return out
}

// Lookup returns the ledger row for (module, name).
func (l *Ledger) Lookup(module, name string) (Row, bool) {
	r, ok := l.byID[rowKey{module: module, name: name}]
	return r, ok
}

// Introduced returns the earliest release that exported (module, name).
func (l *Ledger) Introduced(module, name string) (string, bool) {
	r, ok := l.Lookup(module, name)
	if !ok || r.Introduced == "" {
		return "", false
	}
	return r.Introduced, true
}

// Removed returns the release in which (module, name) was removed, if any.
func (l *Ledger) Removed(module, name string) (string, bool) {
	r, ok := l.Lookup(module, name)
	if !ok || r.Removed == "" {
		return "", false
	}
	return r.Removed, true
}

// Replacement returns the replacement symbol name for a deprecated/removed export.
func (l *Ledger) Replacement(module, name string) string {
	r, ok := l.Lookup(module, name)
	if !ok {
		return ""
	}
	return r.Replacement
}

// Package-level helpers operating on the embedded Default() ledger.
func Lookup(module, name string) (Row, bool)        { return Default().Lookup(module, name) }
func Introduced(module, name string) (string, bool) { return Default().Introduced(module, name) }
func Removed(module, name string) (string, bool)    { return Default().Removed(module, name) }
func Replacement(module, name string) string        { return Default().Replacement(module, name) }
func Check(floor string, imports []ImportRef) ([]Violation, error) {
	return Default().Check(floor, imports)
}

// Check verifies every stdlib import in imports against the declared floor.
//
// Semantics: a name is floor-admissible iff `introduced <= floor` AND
// `removed == ""`. Because a floor `>=X` admits every release >= X, any symbol
// removed in any release fails the range (e.g. the 16 pre-1.0 renames removed
// in v0.64.0). Empty, "dev", and "unknown" floors bypass the check (matching
// pkg.SatisfiesAILANGVersion).
func (l *Ledger) Check(floor string, imports []ImportRef) ([]Violation, error) {
	trimmed := strings.TrimSpace(floor)
	if trimmed == "" {
		return nil, nil
	}
	minStr, err := parseFloorConstraint(trimmed)
	if err != nil {
		return nil, err
	}
	if minStr == "dev" || minStr == "unknown" {
		return nil, nil
	}
	floorVer, err := parseSemver(minStr)
	if err != nil {
		return nil, fmt.Errorf("invalid ailang floor %q: %w", floor, err)
	}

	var violations []Violation
	for _, imp := range imports {
		row, ok := l.Lookup(imp.Module, imp.Name)
		if !ok {
			violations = append(violations, Violation{
				Module:        imp.Module,
				Name:          imp.Name,
				File:          imp.File,
				Line:          imp.Line,
				Kind:          ViolationUnknownSymbol,
				DeclaredFloor: trimmed,
			})
			continue
		}
		if row.Removed != "" {
			suggested := ""
			if row.Replacement != "" {
				if replRow, rOk := l.Lookup(imp.Module, row.Replacement); rOk && replRow.Introduced != "" {
					// Raise the floor only if it admits releases without the
					// replacement. A floor that already excludes them would
					// otherwise be told to go down.
					replVer, vErr := parseSemver(replRow.Introduced)
					if vErr != nil {
						return nil, fmt.Errorf("ledger row %s.%s has invalid introduced version %q: %w", replRow.Module, replRow.Name, replRow.Introduced, vErr)
					}
					if !floorVer.gte(replVer) {
						suggested = formatFloor(replRow.Introduced)
					}
				}
			}
			violations = append(violations, Violation{
				Module:         imp.Module,
				Name:           imp.Name,
				File:           imp.File,
				Line:           imp.Line,
				Kind:           ViolationRemovedInRange,
				DeclaredFloor:  trimmed,
				Introduced:     row.Introduced,
				Removed:        row.Removed,
				Replacement:    row.Replacement,
				SuggestedFloor: suggested,
			})
			continue
		}
		introVer, iErr := parseSemver(row.Introduced)
		if iErr != nil {
			return nil, fmt.Errorf("ledger row %s.%s has invalid introduced version %q: %w", row.Module, row.Name, row.Introduced, iErr)
		}
		if !floorVer.gte(introVer) {
			violations = append(violations, Violation{
				Module:         imp.Module,
				Name:           imp.Name,
				File:           imp.File,
				Line:           imp.Line,
				Kind:           ViolationBeforeFloor,
				DeclaredFloor:  trimmed,
				Introduced:     row.Introduced,
				SuggestedFloor: formatFloor(row.Introduced),
			})
		}
	}

	sort.Slice(violations, func(i, j int) bool {
		a, b := violations[i], violations[j]
		if a.File != b.File {
			return a.File < b.File
		}
		if a.Line != b.Line {
			return a.Line < b.Line
		}
		if a.Module != b.Module {
			return a.Module < b.Module
		}
		return a.Name < b.Name
	})
	return violations, nil
}

// FormatViolation formats one Violation into an actionable diagnostic line.
func FormatViolation(v Violation) string {
	loc := ""
	if v.File != "" {
		if v.Line > 0 {
			loc = fmt.Sprintf(" (%s:%d)", v.File, v.Line)
		} else {
			loc = fmt.Sprintf(" (%s)", v.File)
		}
	}
	sym := v.Module + "." + v.Name
	switch v.Kind {
	case ViolationBeforeFloor:
		return fmt.Sprintf("%s%s requires AILANG %s — the floor %q admits releases that lack it; raise [package] ailang to %q (earliest release exporting it: %s)",
			sym, loc, v.SuggestedFloor, v.DeclaredFloor, v.SuggestedFloor, v.Introduced)
	case ViolationRemovedInRange:
		if v.Replacement != "" {
			fix := fmt.Sprintf("migrate to %s", v.Replacement)
			if v.SuggestedFloor != "" {
				fix += fmt.Sprintf(" and raise [package] ailang to %q", v.SuggestedFloor)
			}
			return fmt.Sprintf("%s%s was removed in %s (use %s); the floor %q admits %s+ where the name does not exist — %s",
				sym, loc, v.Removed, v.Replacement, v.DeclaredFloor, v.Removed, fix)
		}
		return fmt.Sprintf("%s%s was removed in %s; the floor %q admits %s+ where the name does not exist",
			sym, loc, v.Removed, v.DeclaredFloor, v.Removed)
	case ViolationUnknownSymbol:
		return fmt.Sprintf("%s%s is not exported by any release in the stdlib ledger (floor %q)",
			sym, loc, v.DeclaredFloor)
	default:
		return fmt.Sprintf("%s%s violates floor %q", sym, loc, v.DeclaredFloor)
	}
}

// MaxSuggestedFloor returns the highest SuggestedFloor among violations
// (e.g. ">=0.60.3"), or "" if none carry a suggested floor.
func MaxSuggestedFloor(violations []Violation) string {
	var best semverTuple
	bestStr := ""
	for _, v := range violations {
		if v.SuggestedFloor == "" {
			continue
		}
		minStr, err := parseFloorConstraint(v.SuggestedFloor)
		if err != nil {
			continue
		}
		sv, err := parseSemver(minStr)
		if err != nil {
			continue
		}
		if bestStr == "" || !best.gte(sv) {
			best = sv
			bestStr = v.SuggestedFloor
		}
	}
	return bestStr
}

func formatFloor(release string) string {
	return ">=" + strings.TrimPrefix(strings.TrimSpace(release), "v")
}

// semverTuple mirrors internal/pkg.semverTuple so floor arithmetic is identical
// without creating an import cycle.
type semverTuple struct {
	Major, Minor, Patch int
}

func (a semverTuple) gte(b semverTuple) bool {
	if a.Major != b.Major {
		return a.Major > b.Major
	}
	if a.Minor != b.Minor {
		return a.Minor > b.Minor
	}
	return a.Patch >= b.Patch
}

func parseFloorConstraint(constraint string) (string, error) {
	c := strings.TrimSpace(constraint)
	if c == "" {
		return "", fmt.Errorf("empty version constraint")
	}
	if strings.Contains(c, ",") || strings.Contains(c, "||") {
		return "", fmt.Errorf("unsupported version constraint %q: only >=X.Y.Z is supported (no ranges)", constraint)
	}
	if strings.HasPrefix(c, ">=") {
		return strings.TrimSpace(strings.TrimPrefix(c, ">=")), nil
	}
	if c == "dev" || c == "unknown" {
		return c, nil
	}
	if _, err := parseSemver(c); err == nil {
		return c, nil
	}
	return "", fmt.Errorf("unsupported version constraint %q: only >=X.Y.Z is supported", constraint)
}

func parseSemver(version string) (semverTuple, error) {
	v := strings.TrimPrefix(strings.TrimSpace(version), "v")
	if v == "" || v == "dev" || v == "unknown" {
		return semverTuple{Major: 999, Minor: 999, Patch: 999}, nil
	}
	parts := strings.SplitN(v, ".", 3)
	if len(parts) < 2 {
		return semverTuple{}, fmt.Errorf("invalid version %q: expected major.minor[.patch]", version)
	}
	major, err := strconv.Atoi(parts[0])
	if err != nil {
		return semverTuple{}, fmt.Errorf("invalid major version in %q: %w", version, err)
	}
	minor, err := strconv.Atoi(parts[1])
	if err != nil {
		return semverTuple{}, fmt.Errorf("invalid minor version in %q: %w", version, err)
	}
	patch := 0
	if len(parts) == 3 {
		patchStr := strings.SplitN(parts[2], "-", 2)[0]
		patch, err = strconv.Atoi(patchStr)
		if err != nil {
			return semverTuple{}, fmt.Errorf("invalid patch version in %q: %w", version, err)
		}
	}
	return semverTuple{Major: major, Minor: minor, Patch: patch}, nil
}
