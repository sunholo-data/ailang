package iface

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
)

// hashProjectionSchema is the schema string every projection hashes, whatever
// schema the interface JSON itself carries. The identity format is versioned by
// the "ifacev2:" prefix, not by the iface JSON schema: moving the JSON from
// ailang.iface/v1 to v2 (M-IFC-CROSS-MODULE) must not change the identity of a
// package whose exports are unchanged, or every publisher on a different binary
// from the registry validator is refused with PUB005.
const hashProjectionSchema = "ailang.iface/v1"

// HashProjection implements M1 of m-registry-interface-hash-blind-to-signatures.md:
// it returns canonical interface JSON for hashing while excluding type aliases.
// An export's IFC summary is hashed only when it carries labels (M-IFC-CROSS-MODULE):
// a label change is a security-interface change and changes the identity, while
// an unlabelled export hashes exactly as it did before summaries existed.
func HashProjection(j *InterfaceJSON) ([]byte, error) {
	if j == nil {
		return nil, fmt.Errorf("hash projection: nil interface")
	}

	projection := InterfaceJSON{
		Module: j.Module,
		Schema: hashProjectionSchema,
		Types:  make([]TypeJSON, 0, len(j.Types)),
		Funcs:  make([]FuncJSON, 0, len(j.Funcs)),
	}
	for _, t := range j.Types {
		out := t
		// Params is copied defensively. No test can distinguish this from sharing t's
		// backing array (measured, iteration 311: neutering the copy leaves the whole
		// internal/iface suite green) — and it is in fact structurally unreachable,
		// because HashProjection returns []byte and never hands the projection struct
		// to a caller. Kept as defence-in-depth against a future signature that does.
		out.Params = append([]string(nil), t.Params...)
		out.Ctors = nil
		if len(t.Ctors) > 0 {
			out.Ctors = append([]string(nil), t.Ctors...)
			sort.Strings(out.Ctors)
		}
		if t.Alias != "" {
			out.Alias = ""
		}
		// Tiers are promise metadata, not interface: re-tiering a module must
		// not change its packages' identity (M-V1-STDLIB-SURFACE-POLISH §6.1).
		out.Tier = ""
		projection.Types = append(projection.Types, out)
	}
	sort.Slice(projection.Types, func(a, b int) bool {
		return projection.Types[a].Name < projection.Types[b].Name
	})

	for _, f := range j.Funcs {
		if j.Schema == SchemaVersion || f.IFC != nil {
			if err := f.IFC.Validate(); err != nil {
				return nil, fmt.Errorf("export %s: %w", f.Name, err)
			}
		}
		out := f
		out.Effects = append([]string{}, f.Effects...)
		sort.Strings(out.Effects)
		if out.IFC.IsUnlabelled() {
			out.IFC = nil
		}
		// @experimental / @deprecated mark a function without changing it:
		// marking one must leave interface_hash unchanged (§6.1 item 4).
		out.Tier, out.ReplacedBy, out.DeprecationNote = "", "", ""
		// Contracts reach classification through SignatureSet's contract lines;
		// they must not move interface_hash_v2 (M-PKG-PARALLEL-AGENTS D7).
		out.Contracts = nil
		// TypeRows records effect-row variables the hashed Type never carried;
		// hashing it would move every effect-polymorphic package's identity.
		out.TypeRows = ""
		projection.Funcs = append(projection.Funcs, out)
	}
	sort.Slice(projection.Funcs, func(a, b int) bool {
		return projection.Funcs[a].Name < projection.Funcs[b].Name
	})
	// Purity is hashed as the constant every identity was computed with. Before
	// M-PURE-ROW-AND-IFACE-PURITY (#1443) the published flag was a stub reporting
	// true for every export; it is now derived from the export's effect row and
	// type, which this projection already hashes through "effects" and "type".
	// Hashing the derived flag would change the identity of every package with an
	// effectful export without any interface change, and PUB005 refuses that skew.
	for i := range projection.Funcs {
		projection.Funcs[i].Pure = true
	}

	return json.Marshal(projection)
}

// escapeSigField makes a field safe to interpolate into a ':'-delimited signature.
// Without it the encoding is NOT injective: a func whose rendered type is "A:B" and a
// func of type "A" with effect "B:" both produce "mod:func:run:A:B:" — measured, and
// reproduced first-party at iteration 311 by the sprint evaluator. M5 diffs these sets
// to decide ADDED vs REMOVED vs RETYPED, and M7 will feed them from untrusted uploads,
// so a collision is a wrong release classification, not a cosmetic issue. Backslash is
// escaped first so the mapping stays invertible.
func escapeSigField(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, ":", `\:`)
	return strings.ReplaceAll(s, ",", `\,`)
}

// SignatureSet implements M1 of m-registry-interface-hash-blind-to-signatures.md:
// it returns stable signatures for exported functions, types, and constructors.
// The encoding is injective (see escapeSigField): distinct interfaces never share a
// signature, which is what lets M5 use plain set difference.
// ContractsMarker is the set-level line that marks a v2 signature set as
// contract-aware. It must equal messaging.SignatureContractsMarker (pinned by a
// test); messaging does not import iface, to keep its package closure small.
const ContractsMarker = "meta:contracts:v1"

func SignatureSet(j *InterfaceJSON) []string {
	if j == nil {
		return nil
	}

	mod := escapeSigField(j.Module)
	sigs := make([]string, 0, len(j.Funcs)+len(j.Types))
	for _, f := range j.Funcs {
		effects := make([]string, 0, len(f.Effects))
		for _, e := range f.Effects {
			effects = append(effects, escapeSigField(e))
		}
		sort.Strings(effects)
		// A class constraint is part of the signature (#2290): adding one
		// rejects callers that passed, so it must read as RETYPED, not as an
		// unchanged export. Unconstrained exports keep their signature.
		typ := f.Type
		if len(f.Constraints) > 0 {
			typ = strings.Join(f.Constraints, ", ") + " => " + typ
		}
		// Which variables carry a literal decides which compiled variants an
		// importer calls (#2378): a change must read as RETYPED.
		if len(f.Literals) > 0 {
			typ += " literal[" + strings.Join(f.Literals, ", ") + "]"
		}
		sigs = append(sigs, fmt.Sprintf("%s:func:%s:%s:%s", mod, escapeSigField(f.Name), escapeSigField(typ), strings.Join(effects, ",")))
		for _, c := range f.Contracts {
			sigs = append(sigs, fmt.Sprintf("%s:contract:%s:%s", mod, escapeSigField(f.Name), escapeSigField(c)))
		}
	}
	// Every contract-aware set carries the marker, whether or not any export has
	// a contract: "no contract lines" must be distinguishable from "produced
	// before contracts were recorded" (M-PKG-PARALLEL-AGENTS D7).
	sigs = append(sigs, ContractsMarker)
	for _, t := range j.Types {
		sigs = append(sigs, fmt.Sprintf("%s:type:%s/%d", mod, escapeSigField(t.Name), len(t.Params)))
		for _, ctor := range t.Ctors {
			sigs = append(sigs, fmt.Sprintf("%s:ctor:%s:%s", mod, escapeSigField(t.Name), escapeSigField(ctor)))
		}
	}
	sort.Strings(sigs)
	return sigs
}
