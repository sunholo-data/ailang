// Package smt provides SMT-LIB encoding for AILANG contract verification.
// It translates AILANG Core AST functions with contracts into SMT-LIB format
// for verification by Z3 or other SMT solvers.
package smt

import (
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/sunholo-data/ailang/internal/ast"
	"github.com/sunholo-data/ailang/internal/core"
)

// RejectionCode identifies why a function cannot be SMT-verified.
type RejectionCode string

const (
	RejectNoContracts  RejectionCode = "NO_CONTRACTS"
	RejectNotPure      RejectionCode = "NOT_PURE"
	RejectRecursive    RejectionCode = "RECURSIVE"
	RejectHigherOrder  RejectionCode = "HIGHER_ORDER"
	RejectDeepPatterns RejectionCode = "DEEP_PATTERNS"
	RejectUnencodable  RejectionCode = "UNENCODABLE_TYPE"
)

// SMTRejectionReason describes why a function cannot be SMT-verified.
type SMTRejectionReason struct {
	Code     RejectionCode
	Message  string
	Location string // Source location if available
	Hint     string // Suggestion to make it encodable
	builtin  string // identity of the builtin which blocked encoding
}

func (r SMTRejectionReason) String() string {
	s := fmt.Sprintf("[%s] %s", r.Code, r.Message)
	if r.Hint != "" {
		s += " (" + r.Hint + ")"
	}
	return s
}

// IsSMTEncodable checks whether a function can be SMT-verified.
// Returns true with empty reasons if the function is in the decidable fragment.
// Returns false with rejection reasons otherwise.
func IsSMTEncodable(funcName string, meta *core.DeclMeta, body core.CoreExpr, decl ...*ast.FuncDecl) (bool, []SMTRejectionReason) {
	return smtEncodable(encodeInt, funcName, meta, body, decl...)
}

func smtEncodable(mode intEncodingMode, funcName string, meta *core.DeclMeta, body core.CoreExpr, decl ...*ast.FuncDecl) (bool, []SMTRejectionReason) {
	var reasons []SMTRejectionReason

	// Check 1: Must have contracts
	if !hasContracts(meta) {
		reasons = append(reasons, SMTRejectionReason{
			Code:    RejectNoContracts,
			Message: fmt.Sprintf("Function %q has no contracts to verify", funcName),
			Hint:    "Add requires/ensures clauses",
		})
	}

	// Check 2: Must have an SMT-admissible declaration
	if !smtAdmissible(meta, decl...) {
		reasons = append(reasons, SMTRejectionReason{
			Code:    RejectNotPure,
			Message: fmt.Sprintf("Function %q has effects", funcName),
			Hint:    "Use pure or an explicit closed row containing only Declassify (or ! {})",
		})
	}

	// Check 3: Must be non-recursive
	if isRecursive(body, funcName) {
		reasons = append(reasons, SMTRejectionReason{
			Code:    RejectRecursive,
			Message: fmt.Sprintf("Function %q is recursive", funcName),
			Hint:    "SMT verification requires non-recursive functions",
		})
	}

	// Check 4: No higher-order functions (unless all HOF calls are inlinable)
	if hasHigherOrder(body) && !AllHigherOrderIsInlinable(body) {
		reasons = append(reasons, SMTRejectionReason{
			Code:    RejectHigherOrder,
			Message: fmt.Sprintf("Function %q uses higher-order functions", funcName),
			Hint:    "Inline function arguments or extract to named functions",
		})
	}

	// Check 5: Shallow patterns only (depth ≤ 1)
	if hasDeepPatterns(body) {
		reasons = append(reasons, SMTRejectionReason{
			Code:    RejectDeepPatterns,
			Message: fmt.Sprintf("Function %q has deeply nested patterns", funcName),
			Hint:    "Flatten nested pattern matches",
		})
	}

	// Check 6: Encodable types only (no list or unsupported string builtins)
	if blocker := mode.firstUnencodableBuiltin(body); blocker != "" {
		// M4: name the specific builtin that blocks encoding so users can
		// narrow contracts or refactor rather than guessing which call is
		// the offender. We keep the leading underscore (e.g., `_str_trim`)
		// so the message matches what users see in source / error logs.
		reasons = append(reasons, showAwareRejection(funcName, blocker, meta))
	} else if mode.hasUnencodableTypes(body) {
		// Fallback: the body has an unencodable shape (e.g., core.Array)
		// that isn't a named builtin. Keep the generic message.
		reasons = append(reasons, SMTRejectionReason{
			Code:    RejectUnencodable,
			Message: fmt.Sprintf("Function %q uses types not encodable in SMT", funcName),
			Hint:    "Use int, float, bool, string, records, or enum ADTs.",
		})
	} else if r, ok := contractEncodabilityRejection(mode, funcName, meta); ok {
		reasons = append(reasons, r)
	}

	// Check 7: every parameter is annotated (S5). An unannotated parameter has
	// no surface sort, so it would be dropped from the declarations and reach
	// Z3 as an unknown constant.
	if name := firstUnannotatedParam(decl...); name != "" {
		reasons = append(reasons, unannotatedParamRejection("Function", funcName, name))
	}

	return len(reasons) == 0, reasons
}

// firstUnannotatedParam returns the first non-unit parameter of decl that has
// no type annotation, or "".
func firstUnannotatedParam(decl ...*ast.FuncDecl) string {
	if len(decl) == 0 || decl[0] == nil {
		return ""
	}
	for _, p := range decl[0].Params {
		if p != nil && p.Type == nil && !isUnitParam(p) {
			return p.Name
		}
	}
	return ""
}

// unannotatedParamRejection is the skip for a parameter without a type.
func unannotatedParamRejection(kind, funcName, param string) SMTRejectionReason {
	return SMTRejectionReason{
		Code:    RejectUnencodable,
		Message: fmt.Sprintf("%s %q has an unannotated parameter %q, which has no SMT sort", kind, funcName, param),
		Hint:    fmt.Sprintf("Annotate it, e.g. `%s: int`.", param),
	}
}

// CollectCalleeNames returns the names of all user-defined functions reachable
// (transitively) as cross-function calls from a function body — exactly the set
// that ResolveCallees would attempt to inline. Exported so the verify driver can
// gate a caller on its callees' signature types. Names are returned sorted for
// deterministic downstream reporting.
func CollectCalleeNames(body core.CoreExpr, selfName string, prog *core.Program, imported map[string]*core.Program) []string {
	if body == nil || prog == nil {
		return nil
	}
	names := collectCalleeCalls(body, selfName, prog, imported, 0)
	sort.Strings(names)
	return names
}

// hasContracts checks if the function has any contracts.
func hasContracts(meta *core.DeclMeta) bool {
	return meta != nil && len(meta.Contracts) > 0
}

// isRecursive checks if the body references the function name (self-recursion).
func isRecursive(body core.CoreExpr, funcName string) bool {
	if body == nil {
		return false
	}
	return containsRef(body, funcName)
}

// IsRecursiveFunc is the exported version of isRecursive for use by CLI code.
func IsRecursiveFunc(body core.CoreExpr, funcName string) bool {
	return isRecursive(body, funcName)
}

// nativelyEncoded reports a library function the encoder recognises by
// (module, name) and never looks up as a body.
func nativelyEncoded(ref core.GlobalRef) bool {
	if _, ok := ResolveStdlibToBuiltin(ref.Module, ref.Name); ok {
		return true
	}
	if ref.Module != "std/list" {
		return false
	}
	_, hof := knownHOFStdlib[ref.Name]
	_, special := ListBuiltinSpecial[ref.Name]
	return hof || special
}

// refersToFunction reports whether a global reference can mean the user function
// called name. A builtin, a constructor and a library function the encoder maps
// natively never do, whatever their name: a function `absInt` that calls
// `std/math.absInt` is not recursive, and unrolling it as if it were proved
// contracts it breaks. Between two ordinary modules the name decides, and
// firstMisresolvedCallee refuses the call when that finds the wrong one.
func refersToFunction(ref core.GlobalRef, name string) bool {
	return ref.Name == name && !strings.HasPrefix(ref.Module, "$") && !nativelyEncoded(ref)
}

// containsRef walks the Core AST looking for references to the given name.
func containsRef(expr core.CoreExpr, name string) bool {
	if expr == nil {
		return false
	}
	switch e := expr.(type) {
	case *core.Var:
		return e.Name == name
	case *core.VarGlobal:
		return refersToFunction(e.Ref, name)
	case *core.Lit:
		return false
	case *core.Lambda:
		// If the lambda re-binds the name, it shadows — not a self-reference
		for _, p := range e.Params {
			if p == name {
				return false
			}
		}
		return containsRef(e.Body, name)
	case *core.App:
		if containsRef(e.Func, name) {
			return true
		}
		for _, arg := range e.Args {
			if containsRef(arg, name) {
				return true
			}
		}
		return false
	case *core.If:
		return containsRef(e.Cond, name) || containsRef(e.Then, name) || containsRef(e.Else, name)
	case *core.Let:
		if containsRef(e.Value, name) {
			return true
		}
		// If the let re-binds the name, it shadows
		if e.Name == name {
			return false
		}
		return containsRef(e.Body, name)
	case *core.LetRec:
		for _, b := range e.Bindings {
			if containsRef(b.Value, name) {
				return true
			}
		}
		return containsRef(e.Body, name)
	case *core.Match:
		if containsRef(e.Scrutinee, name) {
			return true
		}
		for _, arm := range e.Arms {
			if slices.Contains(patternBinders(arm.Pattern), name) {
				continue // the pattern variable shadows the function
			}
			if containsRef(arm.Body, name) {
				return true
			}
			if arm.Guard != nil && containsRef(arm.Guard, name) {
				return true
			}
		}
		return false
	case *core.BinOp:
		return containsRef(e.Left, name) || containsRef(e.Right, name)
	case *core.UnOp:
		return containsRef(e.Operand, name)
	case *core.Intrinsic:
		for _, arg := range e.Args {
			if containsRef(arg, name) {
				return true
			}
		}
		return false
	case *core.Record:
		for _, v := range e.Fields {
			if containsRef(v, name) {
				return true
			}
		}
		return false
	case *core.RecordAccess:
		return containsRef(e.Record, name)
	case *core.List:
		for _, elem := range e.Elements {
			if containsRef(elem, name) {
				return true
			}
		}
		return false
	case *core.Tuple:
		for _, elem := range e.Elements {
			if containsRef(elem, name) {
				return true
			}
		}
		return false
	case *core.Forall:
		if containsRef(e.Lo, name) || containsRef(e.Hi, name) {
			return true
		}
		// If the forall variable shadows the name, don't search body
		if e.Var == name {
			return false
		}
		return containsRef(e.Body, name)
	case *core.DictApp:
		return containsRef(e.Dict, name) || containsRefsInSlice(e.Args, name)
	case *core.DictAbs:
		return containsRef(e.Body, name)
	case *core.DictRef:
		return false
	default:
		return false
	}
}

func containsRefsInSlice(exprs []core.CoreExpr, name string) bool {
	for _, e := range exprs {
		if containsRef(e, name) {
			return true
		}
	}
	return false
}

// hasHigherOrder checks if the body contains Lambda expressions as arguments.
// Top-level Lambda (function body) is fine; Lambda inside App args is higher-order.
func hasHigherOrder(body core.CoreExpr) bool {
	if body == nil {
		return false
	}
	return walkForHigherOrder(body, false)
}

func walkForHigherOrder(expr core.CoreExpr, inArgPosition bool) bool {
	if expr == nil {
		return false
	}
	switch e := expr.(type) {
	case *core.Lambda:
		if inArgPosition {
			return true
		}
		return walkForHigherOrder(e.Body, false)
	case *core.App:
		if walkForHigherOrder(e.Func, false) {
			return true
		}
		for _, arg := range e.Args {
			if walkForHigherOrder(arg, true) {
				return true
			}
		}
		return false
	case *core.If:
		return walkForHigherOrder(e.Cond, false) || walkForHigherOrder(e.Then, false) || walkForHigherOrder(e.Else, false)
	case *core.Let:
		return walkForHigherOrder(e.Value, false) || walkForHigherOrder(e.Body, false)
	case *core.LetRec:
		for _, b := range e.Bindings {
			if walkForHigherOrder(b.Value, false) {
				return true
			}
		}
		return walkForHigherOrder(e.Body, false)
	case *core.Match:
		if walkForHigherOrder(e.Scrutinee, false) {
			return true
		}
		for _, arm := range e.Arms {
			if walkForHigherOrder(arm.Body, false) {
				return true
			}
		}
		return false
	case *core.BinOp:
		return walkForHigherOrder(e.Left, false) || walkForHigherOrder(e.Right, false)
	case *core.UnOp:
		return walkForHigherOrder(e.Operand, false)
	case *core.Intrinsic:
		for _, arg := range e.Args {
			if walkForHigherOrder(arg, false) {
				return true
			}
		}
		return false
	case *core.Forall:
		return walkForHigherOrder(e.Lo, false) || walkForHigherOrder(e.Hi, false) || walkForHigherOrder(e.Body, false)
	default:
		return false
	}
}

// hasDeepPatterns checks if match arms have nested constructor patterns (depth > 1).
func hasDeepPatterns(body core.CoreExpr) bool {
	if body == nil {
		return false
	}
	return walkForDeepPatterns(body)
}

func walkForDeepPatterns(expr core.CoreExpr) bool {
	if expr == nil {
		return false
	}
	switch e := expr.(type) {
	case *core.Match:
		for _, arm := range e.Arms {
			if patternDepth(arm.Pattern) > 1 {
				return true
			}
			if walkForDeepPatterns(arm.Body) {
				return true
			}
		}
		return walkForDeepPatterns(e.Scrutinee)
	case *core.If:
		return walkForDeepPatterns(e.Cond) || walkForDeepPatterns(e.Then) || walkForDeepPatterns(e.Else)
	case *core.Let:
		return walkForDeepPatterns(e.Value) || walkForDeepPatterns(e.Body)
	case *core.LetRec:
		for _, b := range e.Bindings {
			if walkForDeepPatterns(b.Value) {
				return true
			}
		}
		return walkForDeepPatterns(e.Body)
	case *core.App:
		if walkForDeepPatterns(e.Func) {
			return true
		}
		for _, arg := range e.Args {
			if walkForDeepPatterns(arg) {
				return true
			}
		}
		return false
	case *core.Lambda:
		return walkForDeepPatterns(e.Body)
	case *core.Forall:
		return walkForDeepPatterns(e.Lo) || walkForDeepPatterns(e.Hi) || walkForDeepPatterns(e.Body)
	default:
		return false
	}
}

// patternDepth returns the nesting depth of a pattern.
// VarPattern, LitPattern, WildcardPattern have depth 0.
// ConstructorPattern with no nested constructors has depth 1.
// ConstructorPattern with nested constructors has depth > 1.
func patternDepth(pat core.CorePattern) int {
	if pat == nil {
		return 0
	}
	switch p := pat.(type) {
	case *core.ConstructorPattern:
		maxChildDepth := 0
		for _, arg := range p.Args {
			d := patternDepth(arg)
			if d > maxChildDepth {
				maxChildDepth = d
			}
		}
		return 1 + maxChildDepth
	case *core.TuplePattern:
		maxChildDepth := 0
		for _, elem := range p.Elements {
			d := patternDepth(elem)
			if d > maxChildDepth {
				maxChildDepth = d
			}
		}
		return 1 + maxChildDepth
	case *core.RecordPattern:
		maxChildDepth := 0
		for _, fieldPat := range p.Fields {
			d := patternDepth(fieldPat)
			if d > maxChildDepth {
				maxChildDepth = d
			}
		}
		return 1 + maxChildDepth
	default:
		return 0
	}
}

// hasUnencodableTypes checks if the body uses types that can't be encoded in SMT-LIB.
// Specifically: List operations and unsupported string builtins.
// Records are supported (M-SMT-RECORDS). Strings are supported (M-SMT-STRINGS).
// Note: we check structural usage, not type annotations.
func hasUnencodableTypes(body core.CoreExpr) bool {
	return encodeInt.hasUnencodableTypes(body)
}

func (mode intEncodingMode) hasUnencodableTypes(body core.CoreExpr) bool {
	if body == nil {
		return false
	}
	return mode.walkForUnencodableTypes(body)
}

func (mode intEncodingMode) walkForUnencodableTypes(expr core.CoreExpr) bool {
	if expr == nil {
		return false
	}
	switch e := expr.(type) {
	case *core.Lit:
		// String literals are now encodable (M-SMT-STRINGS)
		return false
	case *core.Record:
		// Records with encodable field values are allowed
		for _, v := range e.Fields {
			if mode.walkForUnencodableTypes(v) {
				return true
			}
		}
		return false
	case *core.RecordAccess:
		return mode.walkForUnencodableTypes(e.Record)
	case *core.RecordUpdate:
		if mode.walkForUnencodableTypes(e.Base) {
			return true
		}
		for _, v := range e.Updates {
			if mode.walkForUnencodableTypes(v) {
				return true
			}
		}
		return false
	case *core.List:
		// List literals are now encodable (M-SMT-LISTS)
		for _, elem := range e.Elements {
			if mode.walkForUnencodableTypes(elem) {
				return true
			}
		}
		return false
	case *core.Array:
		return true
	case *core.VarGlobal:
		// Check for string/list builtins
		if e.Ref.Module == "$builtin" {
			return mode.unencodableBuiltin(e.Ref.Name)
		}
		// Stdlib functions with SMT mappings are encodable
		if _, ok := ResolveStdlibToBuiltin(e.Ref.Module, e.Ref.Name); ok {
			return false
		}
		// Stdlib functions WITHOUT SMT mappings are unencodable
		// (higher-order, recursive, or no Z3 equivalent)
		if e.Ref.Module == "std/string" || e.Ref.Module == "std/list" {
			return true
		}
		return false
	case *core.App:
		// Check if this is an inlinable HOF call (map/filter/foldl with literal lambda).
		// If so, the HOF builtin itself is not unencodable — it will be specialized.
		// We still need to check the lambda body and list arg for unencodable types.
		if _, ok := matchHOFCall(e); ok {
			for _, arg := range e.Args {
				if lam, isLam := arg.(*core.Lambda); isLam {
					// Walk the lambda body, not the lambda itself
					if mode.walkForUnencodableTypes(lam.Body) {
						return true
					}
				} else {
					if mode.walkForUnencodableTypes(arg) {
						return true
					}
				}
			}
			return false
		}
		if mode.walkForUnencodableTypes(e.Func) {
			return true
		}
		for _, arg := range e.Args {
			if mode.walkForUnencodableTypes(arg) {
				return true
			}
		}
		return false
	case *core.If:
		return mode.walkForUnencodableTypes(e.Cond) || mode.walkForUnencodableTypes(e.Then) || mode.walkForUnencodableTypes(e.Else)
	case *core.Let:
		return mode.walkForUnencodableTypes(e.Value) || mode.walkForUnencodableTypes(e.Body)
	case *core.LetRec:
		for _, b := range e.Bindings {
			if mode.walkForUnencodableTypes(b.Value) {
				return true
			}
		}
		return mode.walkForUnencodableTypes(e.Body)
	case *core.Match:
		if mode.walkForUnencodableTypes(e.Scrutinee) {
			return true
		}
		for _, arm := range e.Arms {
			if mode.walkForUnencodableTypes(arm.Body) {
				return true
			}
		}
		return false
	case *core.BinOp:
		return mode.walkForUnencodableTypes(e.Left) || mode.walkForUnencodableTypes(e.Right)
	case *core.UnOp:
		return mode.walkForUnencodableTypes(e.Operand)
	case *core.Intrinsic:
		// OpConcat is now encodable as str.++ (M-SMT-STRINGS)
		for _, arg := range e.Args {
			if mode.walkForUnencodableTypes(arg) {
				return true
			}
		}
		return false
	case *core.Lambda:
		return mode.walkForUnencodableTypes(e.Body)
	case *core.Forall:
		return mode.walkForUnencodableTypes(e.Lo) || mode.walkForUnencodableTypes(e.Hi) || mode.walkForUnencodableTypes(e.Body)
	default:
		return false
	}
}

// firstUnencodableBuiltin walks the body and returns the FIRST builtin name
// (e.g., `_str_trim`, `_str_upper`) that has no SMT-LIB encoding. Returns ""
// if no such builtin appears (the body may still be unencodable for other
// reasons — see hasUnencodableTypes).
//
// This powers M4's named skip messages: instead of "list, unsupported string
// operations" we surface "_str_trim" so users know what to fix.
func (mode intEncodingMode) firstUnencodableBuiltin(expr core.CoreExpr) string {
	if expr == nil {
		return ""
	}
	switch e := expr.(type) {
	case *core.VarGlobal:
		if e.Ref.Module == "$builtin" && mode.unencodableBuiltin(e.Ref.Name) {
			return e.Ref.Name
		}
		// Stdlib functions in std/string or std/list without an SMT mapping
		// are also unencodable. Surface them as `module.name` so users can
		// trace exactly which call is the blocker.
		if _, ok := ResolveStdlibToBuiltin(e.Ref.Module, e.Ref.Name); ok {
			return ""
		}
		if e.Ref.Module == "std/string" || e.Ref.Module == "std/list" {
			return e.Ref.Module + "." + e.Ref.Name
		}
		return ""
	case *core.App:
		// HOF inlining: lambda + literal-list args don't disqualify the App
		// itself, but their bodies may still contain unencodable builtins.
		if _, ok := matchHOFCall(e); ok {
			for _, arg := range e.Args {
				if lam, isLam := arg.(*core.Lambda); isLam {
					if name := mode.firstUnencodableBuiltin(lam.Body); name != "" {
						return name
					}
				} else if name := mode.firstUnencodableBuiltin(arg); name != "" {
					return name
				}
			}
			return ""
		}
		if name := mode.firstUnencodableBuiltin(e.Func); name != "" {
			return name
		}
		for _, arg := range e.Args {
			if name := mode.firstUnencodableBuiltin(arg); name != "" {
				return name
			}
		}
		return ""
	case *core.If:
		if name := mode.firstUnencodableBuiltin(e.Cond); name != "" {
			return name
		}
		if name := mode.firstUnencodableBuiltin(e.Then); name != "" {
			return name
		}
		return mode.firstUnencodableBuiltin(e.Else)
	case *core.Let:
		if name := mode.firstUnencodableBuiltin(e.Value); name != "" {
			return name
		}
		return mode.firstUnencodableBuiltin(e.Body)
	case *core.LetRec:
		for _, b := range e.Bindings {
			if name := mode.firstUnencodableBuiltin(b.Value); name != "" {
				return name
			}
		}
		return mode.firstUnencodableBuiltin(e.Body)
	case *core.Match:
		if name := mode.firstUnencodableBuiltin(e.Scrutinee); name != "" {
			return name
		}
		for _, arm := range e.Arms {
			if name := mode.firstUnencodableBuiltin(arm.Body); name != "" {
				return name
			}
		}
		return ""
	case *core.BinOp:
		if name := mode.firstUnencodableBuiltin(e.Left); name != "" {
			return name
		}
		return mode.firstUnencodableBuiltin(e.Right)
	case *core.UnOp:
		return mode.firstUnencodableBuiltin(e.Operand)
	case *core.Lambda:
		return mode.firstUnencodableBuiltin(e.Body)
	case *core.Record:
		for _, v := range e.Fields {
			if name := mode.firstUnencodableBuiltin(v); name != "" {
				return name
			}
		}
		return ""
	case *core.RecordAccess:
		return mode.firstUnencodableBuiltin(e.Record)
	case *core.RecordUpdate:
		if name := mode.firstUnencodableBuiltin(e.Base); name != "" {
			return name
		}
		for _, v := range e.Updates {
			if name := mode.firstUnencodableBuiltin(v); name != "" {
				return name
			}
		}
		return ""
	case *core.List:
		for _, elem := range e.Elements {
			if name := mode.firstUnencodableBuiltin(elem); name != "" {
				return name
			}
		}
		return ""
	case *core.Intrinsic:
		for _, arg := range e.Args {
			if name := mode.firstUnencodableBuiltin(arg); name != "" {
				return name
			}
		}
		return ""
	case *core.Forall:
		if name := mode.firstUnencodableBuiltin(e.Lo); name != "" {
			return name
		}
		if name := mode.firstUnencodableBuiltin(e.Hi); name != "" {
			return name
		}
		return mode.firstUnencodableBuiltin(e.Body)
	}
	return ""
}

// isUnencodableBuiltin checks if a $builtin name has no SMT-LIB mapping.
// Uses an allowlist approach: any builtin NOT in the SMT encoding maps
// is considered unencodable. This prevents unmapped builtins from passing
// the fragment check and crashing at codegen with "unsupported application".
func isUnencodableBuiltin(name string) bool {
	if _, ok := BuiltinToSMTOp[name]; ok {
		return false // standard arithmetic/comparison/boolean — encodable
	}
	if _, ok := StringBuiltinSpecial[name]; ok {
		return false // string builtins with SMT mapping — encodable
	}
	if _, ok := ListBuiltinSpecial[name]; ok {
		return false // list builtins with SMT mapping — encodable
	}
	if _, ok := NumericBuiltinSpecial[name]; ok {
		return false // numeric conversion builtins — encodable
	}
	if _, ok := RecursiveListBuiltins[name]; ok {
		return false // recursive list builtins with bounded unrolling — encodable
	}
	if _, ok := opaqueBuiltins[name]; ok {
		return false // pure Go-backed builtins, encoded as uninterpreted functions
	}
	// Everything else from $builtin module is NOT encodable
	return true
}
