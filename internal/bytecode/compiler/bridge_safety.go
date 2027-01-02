package compiler

import (
	"fmt"
	"sort"

	"github.com/sunholo-data/ailang/internal/bytecode"
	"github.com/sunholo-data/ailang/internal/gen/stmt"
)

// Bridge safety net (M-VM-COVERAGE G4, narrowed by M-VM-FULL-COVERAGE).
//
// A native function may call an evaluator-only one through the interop bridge
// (internal/vm/interop.go), which converts each argument VM→evaluator and the
// result back. A value that does not convert is a run-time error, often after
// effects have run, so the runner cannot replay the program on the evaluator
// (#1545).
//
// The conversion goes by the value, not by its static type, so an erased,
// polymorphic or unknown type is no obstacle: numbers, text, lists, tuples,
// arrays, records, maps and functions always convert. An ADT converts when its
// type is declared, because the declaration gives the constructor's position.
// Every value the evaluator can make has a declared type: the program's own
// constructors are declared in it, and Go built-ins may only name std types
// (internal/vm/host_adt_types_test.go).
//
// What remains is a type name in the signature that has no declaration. No
// value of such a type is known to convert, so a native function that references
// an evaluator-only one with such a signature is made evaluator-only too, to a
// fixed point, and the failure cannot happen at run time.

// markBridgeUnsafeCallers runs after every FuncDecl is compiled.
func markBridgeUnsafeCallers(img *bytecode.BytecodeImage, prog *stmt.Program, funcIdx map[string]int, edges map[int]map[int]bool) {
	declared := map[string]bool{}
	for _, td := range prog.TypeDecls {
		declared[td.Name] = true
	}
	for _, t := range bytecode.StdADTTypes {
		declared[t.Name] = true
	}
	// Declaration order, so the EvalReason is deterministic when several
	// edges are unsafe.
	declOf := make(map[int]*stmt.FuncDecl, len(prog.FuncDecls))
	callers := make([]int, 0, len(prog.FuncDecls))
	for i := range prog.FuncDecls {
		fd := &prog.FuncDecls[i]
		idx := funcIdx[canonicalFuncName(fd.Module, fd.Name)]
		declOf[idx] = fd
		if edges[idx] != nil {
			callers = append(callers, idx)
		}
	}

	// cause is the function a chain of evaluator-only callers starts from, with
	// its reason: the thing to fix. Each caller names it once.
	cause := map[int]string{}
	for changed := true; changed; {
		changed = false
		for _, caller := range callers {
			proto := img.Prototypes[caller]
			if proto.EvalOnly {
				continue
			}
			refs := sortedKeys(edges[caller])
			for _, callee := range refs {
				target := img.Prototypes[callee]
				if !target.EvalOnly {
					continue
				}
				why := unbridgeableSignature(declOf[callee], declared)
				if why == "" {
					continue
				}
				root, chained := cause[callee]
				if !chained {
					root = fmt.Sprintf("%s: %s", target.Name, target.EvalReason)
				}
				cause[caller] = root
				reason := fmt.Sprintf("calls %s, whose %s", target.Name, why)
				if chained {
					reason = "calls " + target.Name
				}
				// Keep every branch for BC001, including calls through native
				// helpers. markEvalOnly clears the executable references.
				if img.EvalOnlyRefs == nil {
					img.EvalOnlyRefs = make(map[int][]int)
				}
				img.EvalOnlyRefs[caller] = refs
				markEvalOnly(proto, fmt.Sprintf("%s; evaluator-only because of %s", reason, root))
				changed = true
				break
			}
		}
	}
}

// clearCode takes away what compiling p gave it.
func clearCode(p *bytecode.FuncPrototype) {
	p.Instructions = nil
	p.LineInfo = nil
	p.DivPos = nil
	p.CallSites = nil
	p.Constants = nil
	p.NestedProtos = nil
	p.NumRegs = 0
	p.NumCaptures = 0
}

func markEvalOnly(p *bytecode.FuncPrototype, reason string) {
	clearCode(p)
	p.Frame = nil // the evaluator pushes the frame itself
	p.EvalOnly = true
	p.EvalReason = reason
}

func sortedKeys(m map[int]bool) []int {
	out := make([]int, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Ints(out)
	return out
}

// unbridgeableSignature names the part of fd's signature the bridge may not
// convert, or returns "" if every argument and the result are safe.
func unbridgeableSignature(fd *stmt.FuncDecl, declared map[string]bool) string {
	if fd == nil {
		return "declaration is missing"
	}
	for i, p := range fd.Params {
		if name := undeclaredType(p.Type, declared); name != "" {
			return fmt.Sprintf("parameter %d has the undeclared type %s", i+1, name)
		}
	}
	if name := undeclaredType(fd.ReturnType, declared); name != "" {
		return "result has the undeclared type " + name
	}
	return ""
}

// undeclaredType returns the first type name in t without a declaration.
func undeclaredType(t stmt.ResolvedType, declared map[string]bool) string {
	var parts []stmt.ResolvedType
	switch t := t.(type) {
	case stmt.SliceType:
		parts = []stmt.ResolvedType{t.Elem}
	case stmt.TupleType:
		parts = t.Elems
	case stmt.StructType:
		parts = t.Fields
	case stmt.FuncType:
		parts = append(append(parts, t.Params...), t.Return)
	case stmt.NamedType:
		if !declared[t.Name] {
			return t.Name
		}
		parts = t.Args
	}
	for _, p := range parts {
		if name := undeclaredType(p, declared); name != "" {
			return name
		}
	}
	return ""
}
