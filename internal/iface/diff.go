package iface

import (
	"bytes"
	"encoding/json"
	"slices"
	"sort"
	"strings"

	"github.com/sunholo-data/ailang/internal/types"
)

// SideStatus describes whether one side of an interface diff compiled cleanly.
type SideStatus string

const (
	StatusAvailable       SideStatus = "available"
	StatusCompileFailed   SideStatus = "compile_failed"
	StatusSnapshotMissing SideStatus = "snapshot_missing"
)

// DiffSeverity classifies the blast radius of an edit between two interfaces.
// Total order: SeverityNone < SeverityAdditive < SeverityBreaking < SeverityUnavailable.
type DiffSeverity string

const (
	SeverityNone        DiffSeverity = "none"
	SeverityAdditive    DiffSeverity = "additive"
	SeverityBreaking    DiffSeverity = "breaking"
	SeverityUnavailable DiffSeverity = "unavailable"
)

// Rank returns the total-order rank of a DiffSeverity, or -1 if unknown.
func (s DiffSeverity) Rank() int {
	switch s {
	case SeverityNone:
		return 0
	case SeverityAdditive:
		return 1
	case SeverityBreaking:
		return 2
	case SeverityUnavailable:
		return 3
	default:
		return -1
	}
}

// IfaceDiff is the structured machine-readable verdict emitted by `ailang iface --diff`.
type IfaceDiff struct {
	A            string       `json:"a"`
	B            string       `json:"b"`
	AStatus      SideStatus   `json:"a_status"`
	BStatus      SideStatus   `json:"b_status"`
	CompileError bool         `json:"compile_error"`
	DigestEqual  *bool        `json:"digest_equal,omitempty"`
	Severity     DiffSeverity `json:"severity"`
	Funcs        *FuncDiff    `json:"funcs"`
	Types        *TypeDiff    `json:"types"`
}

// FuncDiff summarizes added, removed, and signature-changed exported functions.
type FuncDiff struct {
	Added   []string     `json:"added"`
	Removed []string     `json:"removed"`
	Changed []FuncChange `json:"changed"`
}

// FuncChange describes a change to an exported function's signature or effects.
type FuncChange struct {
	Name             string `json:"name"`
	From             string `json:"from"`
	To               string `json:"to"`
	EffectRowChanged bool   `json:"effect_row_changed"`
}

// TypeDiff summarizes added, removed, and definition-changed exported types.
type TypeDiff struct {
	Added        []string     `json:"added"`
	Removed      []string     `json:"removed"`
	CtorsChanged []TypeChange `json:"ctors_changed"`
}

// TypeChange describes a breaking change to an exported ADT or type alias.
type TypeChange struct {
	Name       string   `json:"name"`
	Added      []string `json:"added,omitempty"`
	Removed    []string `json:"removed,omitempty"`
	FromParams []string `json:"from_params,omitempty"`
	ToParams   []string `json:"to_params,omitempty"`
	FromAlias  string   `json:"from_alias,omitempty"`
	ToAlias    string   `json:"to_alias,omitempty"`
}

// UnavailableDiff builds a structured unavailable verdict when at least one side
// could not be loaded or compiled. It never coerces failure to SeverityNone.
func UnavailableDiff(aPath, bPath string, aStatus, bStatus SideStatus) *IfaceDiff {
	return &IfaceDiff{
		A:            aPath,
		B:            bPath,
		AStatus:      aStatus,
		BStatus:      bStatus,
		CompileError: true,
		DigestEqual:  nil,
		Severity:     SeverityUnavailable,
		Funcs:        nil,
		Types:        nil,
	}
}

// DiffInterfaces computes a pure, deterministic interface diff between two
// normalized module interfaces without mutating either input.
// If either input is nil, it returns a structured SeverityUnavailable verdict.
func DiffInterfaces(a, b *InterfaceJSON) *IfaceDiff {
	if a == nil || b == nil {
		aStatus := StatusAvailable
		if a == nil {
			aStatus = StatusSnapshotMissing
		}
		bStatus := StatusAvailable
		if b == nil {
			bStatus = StatusSnapshotMissing
		}
		return UnavailableDiff("", "", aStatus, bStatus)
	}

	funcDiff := diffFuncs(a.Funcs, b.Funcs)
	typeDiff := diffTypes(a.Types, b.Types)

	severity := SeverityNone
	switch {
	case len(funcDiff.Removed) > 0 || len(funcDiff.Changed) > 0 ||
		len(typeDiff.Removed) > 0 || len(typeDiff.CtorsChanged) > 0:
		severity = SeverityBreaking
	case len(funcDiff.Added) > 0 || len(typeDiff.Added) > 0:
		severity = SeverityAdditive
	}

	digestEqual := severity == SeverityNone
	return &IfaceDiff{
		AStatus:      StatusAvailable,
		BStatus:      StatusAvailable,
		CompileError: false,
		DigestEqual:  &digestEqual,
		Severity:     severity,
		Funcs:        funcDiff,
		Types:        typeDiff,
	}
}

// ToJSON encodes the diff as deterministic, indented JSON without escaping `->`
// arrows as HTML entities. No trailing newline is included, matching ToNormalizedJSON.
func (d *IfaceDiff) ToJSON() ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(d); err != nil {
		return nil, err
	}
	return bytes.TrimSuffix(buf.Bytes(), []byte("\n")), nil
}

func diffFuncs(aFuncs, bFuncs []FuncJSON) *FuncDiff {
	aMap := make(map[string]FuncJSON, len(aFuncs))
	for _, f := range aFuncs {
		aMap[f.Name] = f
	}
	bMap := make(map[string]FuncJSON, len(bFuncs))
	for _, f := range bFuncs {
		bMap[f.Name] = f
	}

	diff := &FuncDiff{
		Added:   make([]string, 0),
		Removed: make([]string, 0),
		Changed: make([]FuncChange, 0),
	}

	for name, bf := range bMap {
		af, existed := aMap[name]
		if !existed {
			diff.Added = append(diff.Added, name)
			continue
		}
		if ch, changed := compareFunc(af, bf); changed {
			diff.Changed = append(diff.Changed, ch)
		}
	}
	for name := range aMap {
		if _, exists := bMap[name]; !exists {
			diff.Removed = append(diff.Removed, name)
		}
	}

	sort.Strings(diff.Added)
	sort.Strings(diff.Removed)
	sort.Slice(diff.Changed, func(i, j int) bool {
		return diff.Changed[i].Name < diff.Changed[j].Name
	})
	return diff
}

func compareFunc(a, b FuncJSON) (FuncChange, bool) {
	aEffects := sortedCopy(a.Effects)
	bEffects := sortedCopy(b.Effects)
	aContracts := sortedCopy(a.Contracts)
	bContracts := sortedCopy(b.Contracts)
	aIFC := canonicalIFC(a.IFC)
	bIFC := canonicalIFC(b.IFC)

	fromSig := formatFuncSig(a)
	toSig := formatFuncSig(b)

	effectsChanged := !slices.Equal(aEffects, bEffects) ||
		a.Pure != b.Pure ||
		(a.Type == b.Type && a.TypeRows != b.TypeRows)
	contractsChanged := !slices.Equal(aContracts, bContracts)
	ifcChanged := aIFC != bIFC

	if fromSig == toSig && !effectsChanged && !contractsChanged && !ifcChanged {
		return FuncChange{}, false
	}

	fromStr := fromSig
	toStr := toSig
	if fromStr == toStr {
		if effectsChanged {
			fromStr = appendEffectsSuffix(fromStr, aEffects, a.Pure)
			toStr = appendEffectsSuffix(toStr, bEffects, b.Pure)
		}
		if contractsChanged {
			fromStr += " contracts[" + strings.Join(aContracts, "; ") + "]"
			toStr += " contracts[" + strings.Join(bContracts, "; ") + "]"
		}
		if ifcChanged {
			fromStr += " ifc[" + aIFC + "]"
			toStr += " ifc[" + bIFC + "]"
		}
	}

	return FuncChange{
		Name:             a.Name,
		From:             fromStr,
		To:               toStr,
		EffectRowChanged: effectsChanged,
	}, true
}

func formatFuncSig(f FuncJSON) string {
	sig := f.Type
	if f.TypeRows != "" {
		sig = f.TypeRows
	}
	if len(f.Constraints) > 0 {
		sig = strings.Join(sortedCopy(f.Constraints), ", ") + " => " + sig
	}
	if len(f.Literals) > 0 {
		sig += " literal[" + strings.Join(sortedCopy(f.Literals), ", ") + "]"
	}
	return sig
}

func appendEffectsSuffix(sig string, effects []string, pure bool) string {
	if len(effects) == 0 {
		if pure {
			return sig + " (pure)"
		}
		return sig + " !{}"
	}
	return sig + " !{" + strings.Join(effects, ",") + "}"
}

func canonicalIFC(sig *types.ImportedIFCSig) string {
	if sig == nil || sig.IsUnlabelled() {
		return ""
	}
	raw, err := json.Marshal(sig)
	if err != nil {
		return ""
	}
	return string(raw)
}

func diffTypes(aTypes, bTypes []TypeJSON) *TypeDiff {
	aMap := make(map[string]TypeJSON, len(aTypes))
	for _, t := range aTypes {
		aMap[t.Name] = t
	}
	bMap := make(map[string]TypeJSON, len(bTypes))
	for _, t := range bTypes {
		bMap[t.Name] = t
	}

	diff := &TypeDiff{
		Added:        make([]string, 0),
		Removed:      make([]string, 0),
		CtorsChanged: make([]TypeChange, 0),
	}

	for name, bt := range bMap {
		at, existed := aMap[name]
		if !existed {
			diff.Added = append(diff.Added, name)
			continue
		}
		if ch, changed := compareType(at, bt); changed {
			diff.CtorsChanged = append(diff.CtorsChanged, ch)
		}
	}
	for name := range aMap {
		if _, exists := bMap[name]; !exists {
			diff.Removed = append(diff.Removed, name)
		}
	}

	sort.Strings(diff.Added)
	sort.Strings(diff.Removed)
	sort.Slice(diff.CtorsChanged, func(i, j int) bool {
		return diff.CtorsChanged[i].Name < diff.CtorsChanged[j].Name
	})
	return diff
}

func compareType(a, b TypeJSON) (TypeChange, bool) {
	aCtors := sortedCopy(a.Ctors)
	bCtors := sortedCopy(b.Ctors)

	addedCtors, removedCtors := diffSortedSets(aCtors, bCtors)
	paramsChanged := !slices.Equal(a.Params, b.Params)
	aliasChanged := a.Alias != b.Alias

	if len(addedCtors) == 0 && len(removedCtors) == 0 && !paramsChanged && !aliasChanged {
		return TypeChange{}, false
	}

	ch := TypeChange{
		Name:    a.Name,
		Added:   addedCtors,
		Removed: removedCtors,
	}
	if paramsChanged {
		ch.FromParams = append([]string(nil), a.Params...)
		ch.ToParams = append([]string(nil), b.Params...)
	}
	if aliasChanged {
		ch.FromAlias = a.Alias
		ch.ToAlias = b.Alias
	}
	return ch, true
}

func diffSortedSets(a, b []string) (added, removed []string) {
	aSet := make(map[string]struct{}, len(a))
	for _, s := range a {
		aSet[s] = struct{}{}
	}
	bSet := make(map[string]struct{}, len(b))
	for _, s := range b {
		bSet[s] = struct{}{}
	}
	for s := range bSet {
		if _, ok := aSet[s]; !ok {
			added = append(added, s)
		}
	}
	for s := range aSet {
		if _, ok := bSet[s]; !ok {
			removed = append(removed, s)
		}
	}
	sort.Strings(added)
	sort.Strings(removed)
	return added, removed
}

func sortedCopy(in []string) []string {
	if len(in) == 0 {
		return nil
	}
	out := append([]string(nil), in...)
	sort.Strings(out)
	return out
}
