package smt

import "github.com/sunholo-data/ailang/internal/core"

// collectCalleeCalls walks the body and collects bare names of user-defined
// functions that are called. Retained for legacy unit-test callers; production
// resolution uses collectCalleeKeys / collectCalleeKeysFromRoots.
func collectCalleeCalls(body core.CoreExpr, selfName string, prog *core.Program, imported map[string]*core.Program, xmodDepth int) []string {
	keys := collectCalleeKeys(body, funcKey{Name: selfName}, "", prog, imported, xmodDepth)
	seen := make(map[string]bool, len(keys))
	out := make([]string, 0, len(keys))
	for _, k := range keys {
		if !seen[k.Name] {
			seen[k.Name] = true
			out = append(out, k.Name)
		}
	}
	return out
}

// collectCalleeCallsFromRoots is collectCalleeCalls over several root expressions,
// de-duplicated and sorted.
func collectCalleeCallsFromRoots(roots []core.CoreExpr, selfName string, prog *core.Program, imported map[string]*core.Program) []string {
	keys := collectCalleeKeysFromRoots(roots, funcKey{Name: selfName}, "", prog, imported)
	seen := make(map[string]bool, len(keys))
	for _, k := range keys {
		seen[k.Name] = true
	}
	return sortedKeys(seen)
}

// collectCalleeKeys walks body and returns every reachable user-defined callee
// keyed by (Module, Name) in deterministic order. xmodDepth caps cross-module
// hops at crossModuleInlineDepth.
func collectCalleeKeys(body core.CoreExpr, self funcKey, owner string, prog *core.Program, imported map[string]*core.Program, xmodDepth int) []funcKey {
	seen := make(map[funcKey]bool)
	collectCalleeKeysInner(body, self, calleeWalk{root: prog, current: prog, currentModule: "", owner: owner, imported: imported}, seen, xmodDepth)
	return sortedFuncKeys(seen)
}

// collectCalleeKeysFromRoots collects all reachable user-defined callees across
// roots, de-duplicated and sorted by (Module, Name) for A1 determinism.
func collectCalleeKeysFromRoots(roots []core.CoreExpr, self funcKey, owner string, prog *core.Program, imported map[string]*core.Program) []funcKey {
	seen := make(map[funcKey]bool)
	w := calleeWalk{root: prog, current: prog, currentModule: "", owner: owner, imported: imported}
	for _, root := range roots {
		collectCalleeKeysInner(root, self, w, seen, 0)
	}
	return sortedFuncKeys(seen)
}

func collectCalleeKeysInner(expr core.CoreExpr, self funcKey, w calleeWalk, seen map[funcKey]bool, xmodDepth int) {
	if expr == nil {
		return
	}
	switch e := expr.(type) {
	case *core.App:
		// A literal-lambda map/filter/foldl/any/flatMap is specialised in place
		// (InlineHOFCalls), never resolved as a callee body: walk its arguments
		// (the lambda body's own calls still count) but not its head.
		if call, ok := matchHOFCall(e); ok {
			for _, part := range hofCallParts(call) {
				collectCalleeKeysInner(part, self, w, seen, xmodDepth)
			}
			return
		}
		// User-defined call via VarGlobal: look up strictly in the module named by Ref.
		if vg, ok := e.Func.(*core.VarGlobal); ok {
			if vg.Ref.Module != "$builtin" && !nativelyEncoded(vg.Ref) {
				key := normalizeCallKey(vg.Ref.Module, vg.Ref.Name, w.owner, w.imported)
				if key != self {
					calleeBody, source := findFuncBodyByKey(key, w.root, w.imported)
					if calleeBody != nil && !seen[key] {
						seen[key] = true
						nextDepth := xmodDepth
						if key.Module != w.currentModule {
							nextDepth++ // crossing a module boundary
						}
						if nextDepth <= crossModuleInlineDepth {
							_, innerBody := unwrapLambda(calleeBody)
							nextWalk := calleeWalk{
								root:          w.root,
								current:       source,
								currentModule: key.Module,
								owner:         w.owner,
								imported:      w.imported,
							}
							collectCalleeKeysInner(innerBody, self, nextWalk, seen, nextDepth)
						}
					}
				}
			}
		}
		// A plain Var call is to a function of the module whose body this is
		// (w.current / w.currentModule).
		if v, ok := e.Func.(*core.Var); ok {
			key := normalizeFuncKey(w.currentModule, v.Name, w.owner)
			if key != self {
				if calleeBody := findFuncBody(w.current, v.Name); calleeBody != nil {
					if !seen[key] {
						seen[key] = true
						_, innerBody := unwrapLambda(calleeBody)
						collectCalleeKeysInner(innerBody, self, w, seen, xmodDepth)
					}
				}
			}
		}
		// Also check for curried calls: App(App(VarGlobal(...), args1), args2)
		if innerApp, ok := e.Func.(*core.App); ok {
			collectCalleeKeysInner(innerApp, self, w, seen, xmodDepth)
		}
		// Walk arguments
		for _, arg := range e.Args {
			collectCalleeKeysInner(arg, self, w, seen, xmodDepth)
		}
		collectCalleeKeysInner(e.Func, self, w, seen, xmodDepth)
	case *core.If:
		collectCalleeKeysInner(e.Cond, self, w, seen, xmodDepth)
		collectCalleeKeysInner(e.Then, self, w, seen, xmodDepth)
		collectCalleeKeysInner(e.Else, self, w, seen, xmodDepth)
	case *core.Let:
		collectCalleeKeysInner(e.Value, self, w, seen, xmodDepth)
		collectCalleeKeysInner(e.Body, self, w, seen, xmodDepth)
	case *core.LetRec:
		for _, b := range e.Bindings {
			collectCalleeKeysInner(b.Value, self, w, seen, xmodDepth)
		}
		collectCalleeKeysInner(e.Body, self, w, seen, xmodDepth)
	case *core.Match:
		collectCalleeKeysInner(e.Scrutinee, self, w, seen, xmodDepth)
		for _, arm := range e.Arms {
			collectCalleeKeysInner(arm.Body, self, w, seen, xmodDepth)
			collectCalleeKeysInner(arm.Guard, self, w, seen, xmodDepth)
		}
	case *core.BinOp:
		collectCalleeKeysInner(e.Left, self, w, seen, xmodDepth)
		collectCalleeKeysInner(e.Right, self, w, seen, xmodDepth)
	case *core.UnOp:
		collectCalleeKeysInner(e.Operand, self, w, seen, xmodDepth)
	case *core.Intrinsic:
		for _, arg := range e.Args {
			collectCalleeKeysInner(arg, self, w, seen, xmodDepth)
		}
	case *core.DictApp:
		collectCalleeKeysInner(e.Dict, self, w, seen, xmodDepth)
		for _, arg := range e.Args {
			collectCalleeKeysInner(arg, self, w, seen, xmodDepth)
		}
	case *core.DictAbs:
		collectCalleeKeysInner(e.Body, self, w, seen, xmodDepth)
	case *core.Lambda:
		collectCalleeKeysInner(e.Body, self, w, seen, xmodDepth)
	case *core.Forall:
		collectCalleeKeysInner(e.Lo, self, w, seen, xmodDepth)
		collectCalleeKeysInner(e.Hi, self, w, seen, xmodDepth)
		collectCalleeKeysInner(e.Body, self, w, seen, xmodDepth)
	}
}

// calleeWalk tracks the module context during callee collection: root is the
// checked program (module path owner), current is the program whose body is
// currently being walked (normalized module currentModule: "" for root, or an
// imported module path), and imported maps imported module paths to programs.
type calleeWalk struct {
	root, current *core.Program
	currentModule string
	owner         string
	imported      map[string]*core.Program
}
