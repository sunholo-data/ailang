package main

import (
	"fmt"
	"reflect"
	"sort"
	"strings"
)

// Golden is the part of a .stdlib-golden/<module>.json file the gate reads
// (schema ailang.iface/v2, written by `ailang iface std/<module>`).
type Golden struct {
	Module string       `json:"module"`
	Types  []GoldenType `json:"types"`
	Funcs  []GoldenFunc `json:"funcs"`
}

// GoldenType is one exported type.
type GoldenType struct {
	Name   string   `json:"name"`
	Params []string `json:"params,omitempty"`
	Ctors  []string `json:"ctors,omitempty"`
	Alias  string   `json:"alias,omitempty"`
	Tier   string   `json:"tier,omitempty"`
}

// GoldenFunc is one exported function.
type GoldenFunc struct {
	Name        string   `json:"name"`
	Type        string   `json:"type"`
	TypeRows    string   `json:"type_rows,omitempty"`
	Constraints []string `json:"constraints,omitempty"`
	Literals    []string `json:"literals,omitempty"`
	Effects     []string `json:"effects"`
	Tier        string   `json:"tier,omitempty"`
	Contracts   []string `json:"contracts,omitempty"`
}

// Finding is one difference between the baseline and the working tree.
type Finding struct {
	Item   string // "std/list.mapE", "std/json.Json", or "std/list" for a module
	Kind   string // removed | retyped | effects | tier-lowered | ctors | alias | contracts
	Detail string
	// Breaking findings fail the gate unless an override names the item.
	Breaking bool
}

func (f Finding) String() string {
	return fmt.Sprintf("%s: %s — %s", f.Item, f.Kind, f.Detail)
}

const tierStable = "stable"

// Compare reports every way head breaks the Stable surface of base.
//
// base and head map a module path ("std/list") to its golden. baseRows, when
// non-nil, maps "std/list.mapE" to the baseline's type_rows for goldens frozen
// before type_rows existed (see stability/baseline-type-rows/); an export
// absent from it had type_rows equal to its type.
//
// Rules (m-v1-release-gates §4.2): a Stable export removed, re-typed, with its
// effect row changed, or with its tier lowered is breaking. The tier is read
// from the BASELINE, so re-marking an export experimental cannot launder its
// removal. New modules, new exports, Experimental→Stable, and any change to a
// baseline Experimental or Internal item are allowed. Contract changes are
// reported, never failed: the 1.x promise covers types and effects.
func Compare(base, head map[string]*Golden, baseRows map[string]string) []Finding {
	// Row variables are compared only when the baseline's are known: from its
	// own type_rows, or from a recorded baseRows. Otherwise every head
	// type_rows would read as a change against a baseline type without rows.
	rowsKnown := baseRows != nil || hasTypeRows(base)
	var out []Finding
	for _, mod := range sortedKeys(base) {
		b := base[mod]
		h := head[mod]
		if h == nil {
			if stableCount(b) > 0 {
				out = append(out, Finding{Item: mod, Kind: "removed", Breaking: true,
					Detail: fmt.Sprintf("module removed with %d Stable export(s)", stableCount(b))})
			}
			continue
		}
		out = append(out, compareFuncs(mod, b, h, baseRows, rowsKnown)...)
		out = append(out, compareTypes(mod, b, h)...)
	}
	return out
}

func compareFuncs(mod string, b, h *Golden, baseRows map[string]string, rowsKnown bool) []Finding {
	var out []Finding
	headFuncs := make(map[string]GoldenFunc, len(h.Funcs))
	for _, f := range h.Funcs {
		headFuncs[f.Name] = f
	}
	for _, bf := range b.Funcs {
		if bf.Tier != tierStable {
			continue
		}
		item := mod + "." + bf.Name
		hf, ok := headFuncs[bf.Name]
		if !ok {
			out = append(out, Finding{Item: item, Kind: "removed", Breaking: true, Detail: "Stable function removed"})
			continue
		}
		if hf.Tier != tierStable {
			out = append(out, Finding{Item: item, Kind: "tier-lowered", Breaking: true,
				Detail: fmt.Sprintf("tier stable → %s", orNone(hf.Tier))})
		}
		bSig, hSig := funcSig(bf, false, nil, ""), funcSig(hf, false, nil, "")
		if bSig != hSig {
			out = append(out, Finding{Item: item, Kind: "retyped", Breaking: true,
				Detail: fmt.Sprintf("%s → %s", bSig, hSig)})
		} else if bRows, hRows := funcSig(bf, true, baseRows, item), funcSig(hf, true, nil, ""); rowsKnown && bRows != hRows {
			// Same labels, different row variables: a callback's effects no
			// longer reach the result, or an export gained an open row.
			out = append(out, Finding{Item: item, Kind: "effects", Breaking: true,
				Detail: fmt.Sprintf("%s → %s", bRows, hRows)})
		}
		if be, he := sortedCopy(bf.Effects), sortedCopy(hf.Effects); bSig == hSig && !reflect.DeepEqual(be, he) {
			out = append(out, Finding{Item: item, Kind: "effects", Breaking: true,
				Detail: fmt.Sprintf("effects {%s} → {%s}", strings.Join(be, ","), strings.Join(he, ","))})
		}
		if bc, hc := sortedCopy(bf.Contracts), sortedCopy(hf.Contracts); !reflect.DeepEqual(bc, hc) {
			out = append(out, Finding{Item: item, Kind: "contracts", Breaking: false,
				Detail: fmt.Sprintf("contracts %q → %q", bc, hc)})
		}
	}
	return out
}

func compareTypes(mod string, b, h *Golden) []Finding {
	var out []Finding
	headTypes := make(map[string]GoldenType, len(h.Types))
	for _, t := range h.Types {
		headTypes[t.Name] = t
	}
	for _, bt := range b.Types {
		if bt.Tier != tierStable {
			continue
		}
		item := mod + "." + bt.Name
		ht, ok := headTypes[bt.Name]
		if !ok {
			out = append(out, Finding{Item: item, Kind: "removed", Breaking: true, Detail: "Stable type removed"})
			continue
		}
		if ht.Tier != tierStable {
			out = append(out, Finding{Item: item, Kind: "tier-lowered", Breaking: true,
				Detail: fmt.Sprintf("tier stable → %s", orNone(ht.Tier))})
		}
		if len(bt.Params) != len(ht.Params) {
			out = append(out, Finding{Item: item, Kind: "retyped", Breaking: true,
				Detail: fmt.Sprintf("%d type parameter(s) → %d", len(bt.Params), len(ht.Params))})
		}
		// Adding a constructor is breaking too: a match that was exhaustive
		// stops compiling (TC_MATCH_002).
		bc, hc := normalizeAll(bt.Ctors), normalizeAll(ht.Ctors)
		if !reflect.DeepEqual(bc, hc) {
			out = append(out, Finding{Item: item, Kind: "ctors", Breaking: true,
				Detail: fmt.Sprintf("constructors [%s] → [%s]", strings.Join(bc, ", "), strings.Join(hc, ", "))})
		}
		if ba, ha := NormalizeType(bt.Alias), NormalizeType(ht.Alias); ba != ha {
			out = append(out, Finding{Item: item, Kind: "alias", Breaking: true,
				Detail: fmt.Sprintf("%s → %s", orNone(ba), orNone(ha))})
		}
	}
	return out
}

// funcSig is the comparable form of a function: constraints, normalised type
// and literal variables. With rows it uses type_rows (falling back to type,
// which is what an absent type_rows means), taking the baseline's from baseRows
// when the baseline golden predates the field.
func funcSig(f GoldenFunc, rows bool, baseRows map[string]string, item string) string {
	typ := f.Type
	if rows {
		switch {
		case f.TypeRows != "":
			typ = f.TypeRows
		case baseRows != nil:
			if r, ok := baseRows[item]; ok {
				typ = r
			}
		}
	}
	sig := NormalizeType(typ)
	if len(f.Constraints) > 0 {
		sig = strings.Join(normalizeAll(f.Constraints), ", ") + " => " + sig
	}
	if len(f.Literals) > 0 {
		sig += " literal[" + strings.Join(sortedCopy(f.Literals), ", ") + "]"
	}
	return sig
}

// NormalizeType makes equal types compare equal (§4.4): `[t]` is `list[t]`,
// and spaces are dropped. Type variables are already named a, b, c… in order
// of first appearance by `ailang iface`, and record fields and effect labels
// are already sorted, so neither is re-done here.
func NormalizeType(s string) string {
	s = strings.ReplaceAll(s, " ", "")
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c == '[' && (i == 0 || !isIdentByte(s[i-1])) {
			b.WriteString("list[")
			continue
		}
		b.WriteByte(c)
	}
	return b.String()
}

func isIdentByte(c byte) bool {
	return c == '_' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}

func normalizeAll(xs []string) []string {
	out := make([]string, len(xs))
	for i, x := range xs {
		out[i] = NormalizeType(x)
	}
	sort.Strings(out)
	return out
}

func hasTypeRows(m map[string]*Golden) bool {
	for _, g := range m {
		for _, f := range g.Funcs {
			if f.TypeRows != "" {
				return true
			}
		}
	}
	return false
}

func stableCount(g *Golden) int {
	n := 0
	for _, f := range g.Funcs {
		if f.Tier == tierStable {
			n++
		}
	}
	for _, t := range g.Types {
		if t.Tier == tierStable {
			n++
		}
	}
	return n
}

func sortedCopy(xs []string) []string {
	out := append([]string{}, xs...)
	sort.Strings(out)
	return out
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func orNone(s string) string {
	if s == "" {
		return "(none)"
	}
	return s
}
