package types

import (
	"fmt"

	"github.com/sunholo-data/ailang/internal/ast"
	"github.com/sunholo-data/ailang/internal/core"
)

// TypeInfo maps AST expression nodes to their inferred types (principal types after generalization)
// This uses pointer identity as the key, which is stable across compilation passes
type TypeInfo map[ast.Expr]Type

// Must returns the type for the given expression, or panics with a helpful error if not found
func (ti TypeInfo) Must(expr ast.Expr) Type {
	if t, ok := ti[expr]; ok {
		return t
	}
	panic(fmt.Sprintf("TypeInfo.Must: no type found for expression %T at %v\nThis is likely a compiler bug. The typechecker should have populated TypeInfo for all expressions.", expr, expr.Position()))
}

// Get returns the type for the given expression and a boolean indicating if it was found
func (ti TypeInfo) Get(expr ast.Expr) (Type, bool) {
	t, ok := ti[expr]
	return t, ok
}

// Set stores a type for the given expression
func (ti TypeInfo) Set(expr ast.Expr, t Type) {
	ti[expr] = t
}

// Has checks if a type exists for the given expression
func (ti TypeInfo) Has(expr ast.Expr) bool {
	_, ok := ti[expr]
	return ok
}

// NewTypeInfo creates a new TypeInfo map
func NewTypeInfo() TypeInfo {
	return make(TypeInfo)
}

// CoreTypeInfo maps Core expression NodeIDs to their inferred types (principal types after generalization)
// This is populated during Core type checking and used during operator lowering
type CoreTypeInfo map[uint64]Type

// Must returns the type for the given Core NodeID, or panics with a helpful error if not found
func (cti CoreTypeInfo) Must(nodeID uint64) Type {
	if t, ok := cti[nodeID]; ok {
		return t
	}
	panic(fmt.Sprintf("CoreTypeInfo.Must: no type found for Core NodeID %d\nThis is likely a compiler bug. The typechecker should have populated CoreTypeInfo for all Core expressions.", nodeID))
}

// Get returns the type for the given Core NodeID and a boolean indicating if it was found
func (cti CoreTypeInfo) Get(nodeID uint64) (Type, bool) {
	t, ok := cti[nodeID]
	return t, ok
}

// Set stores a type for the given Core NodeID
func (cti CoreTypeInfo) Set(nodeID uint64, t Type) {
	cti[nodeID] = t
}

// Has checks if a type exists for the given Core NodeID
func (cti CoreTypeInfo) Has(nodeID uint64) bool {
	_, ok := cti[nodeID]
	return ok
}

// GetForExpr is a convenience method to get the type for a Core expression
func (cti CoreTypeInfo) GetForExpr(expr core.CoreExpr) (Type, bool) {
	if expr == nil {
		return nil, false
	}
	return cti.Get(expr.ID())
}

// MustForExpr is a convenience method that panics if the type is not found
func (cti CoreTypeInfo) MustForExpr(expr core.CoreExpr) Type {
	if expr == nil {
		panic("CoreTypeInfo.MustForExpr: nil expression")
	}
	return cti.Must(expr.ID())
}

// NewCoreTypeInfo creates a new CoreTypeInfo map
func NewCoreTypeInfo() CoreTypeInfo {
	return make(CoreTypeInfo)
}

// ApplySubstitution applies a type substitution to all entries in CoreTypeInfo
// This is critical for fixing the CoreTI population gaps bug (M-DX4):
// After defaulting resolves type variables (e.g., t1 → Float), we must update
// CoreTypeInfo with the concrete types, not leave them as type variables.
//
// Note: Substitutions may form chains (e.g., α37 → α38 → float).
// We repeatedly apply the substitution until we reach a fixed point to fully resolve chains.
func (cti CoreTypeInfo) ApplySubstitution(sub Substitution) {
	if len(sub) == 0 || len(cti) == 0 {
		return
	}
	// Share a single visited map across all entries so shared nested types
	// (e.g. deep records or list chains) are walked and copied once instead
	// of O(depth^2) times (#2361).
	visited := getTypeTypeMap()
	defer putTypeTypeMap(visited)
	var changed []uint64
	for nodeID, typ := range cti {
		next := safeSubstitute(typ, sub, visited)
		if next != typ {
			cti[nodeID] = next
			changed = append(changed, nodeID)
		}
	}
	// Resolve any remaining multi-hop effect rows (the only case a single
	// safeSubstitute pass can leave un-resolved) using a shared check map.
	if len(changed) == 0 {
		return
	}
	for len(changed) > 0 {
		check := getTypeTypeMap()
		stillChanged := changed[:0]
		for _, nodeID := range changed {
			prev := cti[nodeID]
			next := safeSubstitute(prev, sub, check)
			if next != prev && !typesIdentical(next, prev) {
				cti[nodeID] = next
				stillChanged = append(stillChanged, nodeID)
			}
		}
		putTypeTypeMap(check)
		changed = stillChanged
	}
}

// ApplySubstitutionNodes applies a per-declaration substitution ONLY to the
// given nodeIDs (the current declaration's nodes), avoiding an O(D * N) full
// CoreTI scan across all prior declarations in a large module (#2903).
func (cti CoreTypeInfo) ApplySubstitutionNodes(sub Substitution, nodeIDs []uint64) {
	if len(sub) == 0 || len(cti) == 0 || len(nodeIDs) == 0 {
		return
	}
	visited := getTypeTypeMap()
	defer putTypeTypeMap(visited)
	var changed []uint64
	for _, nodeID := range nodeIDs {
		typ, ok := cti[nodeID]
		if !ok {
			continue
		}
		next := safeSubstitute(typ, sub, visited)
		if next != typ {
			cti[nodeID] = next
			changed = append(changed, nodeID)
		}
	}
	for len(changed) > 0 {
		check := getTypeTypeMap()
		stillChanged := changed[:0]
		for _, nodeID := range changed {
			prev := cti[nodeID]
			next := safeSubstitute(prev, sub, check)
			if next != prev && !typesIdentical(next, prev) {
				cti[nodeID] = next
				stillChanged = append(stillChanged, nodeID)
			}
		}
		putTypeTypeMap(check)
		changed = stillChanged
	}
}

// typesIdentical checks if two types are identical (same structure, same names)
// Used to detect fixed points in substitution application
//
// IMPORTANT: Uses Equals() instead of String() comparison to avoid O(n²) behavior
// with large record types. String() comparison caused infinite loops with records
// containing 9+ fields due to mutual recursion between Row.String() and TRecord.String().
// See: design_docs/planned/v0_5_7/types-identical-performance.md
func typesIdentical(t1, t2 Type) bool {
	// Quick check: same pointer
	if t1 == t2 {
		return true
	}

	// Use Equals() for structural comparison - O(n) vs O(n × string_length)
	// Equals() is implemented for all Type interfaces and handles cycles correctly
	return t1.Equals(t2)
}
