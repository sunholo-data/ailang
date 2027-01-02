package smt

import (
	"errors"
	"fmt"
	"strings"

	"github.com/sunholo-data/ailang/internal/ast"
	"github.com/sunholo-data/ailang/internal/core"
	"github.com/sunholo-data/ailang/internal/types"
)

// crossModuleInlineDepth is the maximum number of hops through imported-module
// function bodies we will follow before refusing to inline (falling back to M3
// contract-based reasoning).
const crossModuleInlineDepth = 3

// CalleeInfo describes a resolved callee function for SMT encoding.
type CalleeInfo struct {
	Name       string
	Params     []FunctionParam
	Body       core.CoreExpr
	ReturnSort string
	ADTTypes   map[string][]ADTVariant
}

// CalleeDef holds a ready-to-emit SMT-LIB define-fun for a callee.
type CalleeDef struct {
	ConditionName string        // Paired Bool helper with exactly the value definition's parameters.
	Contract      *ContractSpec // Finite actual-call template; never a global axiom.
	Module        string        // Normalized module path ("" for the checked module)
	Name          string
	SMTLib        string // Value/condition definitions or typed contract UF declaration
	ADTDecl       string // Any ADT declarations needed (may be empty)
	IsContract    bool   // True when using contract-as-spec fallback (not define-fun)
	ResultConst   string // Non-empty when IsContract: the UF symbol applied to actual arguments
	// HOFBoundedDepth > 0: the callee's body specialised HOF calls to this depth,
	// so any proof through it is bounded (see EncodeResult.HOFBoundedDepth).
	HOFBoundedDepth int
	// RequiresName is the Bool define-fun holding the callee's requires over
	// its parameters; UncheckableRequires says why it could not be encoded.
	// Each call in the contracted body must meet it (codegen_obligations.go).
	RequiresName        string
	UncheckableRequires string
	// Unrolled: a self-recursive callee encoded by unrollRecursiveCallee.
	Unrolled bool
	// Opaque, when set, says why this helper is an uninterpreted function
	// (declareOpaqueHelper): its body could not be encoded.
	Opaque string
}

func (d CalleeDef) key() funcKey {
	return funcKey{Module: d.Module, Name: d.Name}
}

// ResolveCallees finds all user-defined function calls in the body,
// resolves their Core bodies from the program (and optionally from
// importedPrograms for cross-module calls), and returns ordered
// define-fun declarations for SMT-LIB emission.
//
// The returned definitions are topologically ordered: if A calls B,
// B's definition appears before A's. Circular calls are detected
// and produce an error.
//
// importedPrograms may be nil — when nil, only same-module callees are resolved.
func ResolveCallees(
	funcName string,
	body core.CoreExpr,
	prog *core.Program,
	surfaceParams map[string][]FunctionParam,
	surfaceReturnSorts map[string]string,
	adtTypes map[string][]ADTVariant,
	importedPrograms ...map[string]*core.Program,
) ([]CalleeDef, error) {
	return ResolveCalleesFromRoots(funcName, []core.CoreExpr{body}, prog,
		surfaceParams, surfaceReturnSorts, adtTypes, importedPrograms...)
}

// ResolveCalleesFromRoots is ResolveCallees over several root expressions — the
// function body plus its requires/ensures predicates — so a user function called
// only from a contract (e.g. `ensures { result <= cap() }`) is also defined.
func ResolveCalleesFromRoots(
	funcName string,
	roots []core.CoreExpr,
	prog *core.Program,
	surfaceParams map[string][]FunctionParam,
	surfaceReturnSorts map[string]string,
	adtTypes map[string][]ADTVariant,
	importedPrograms ...map[string]*core.Program,
) ([]CalleeDef, error) {
	return resolveCalleesFromRoots(funcName, roots, prog, surfaceParams, surfaceReturnSorts, adtTypes, nil, importedPrograms...)
}

func resolveCalleesFromRoots(funcName string, roots []core.CoreExpr, prog *core.Program, surfaceParams map[string][]FunctionParam, surfaceReturnSorts map[string]string, adtTypes map[string][]ADTVariant, declarations map[*core.DeclMeta]*ast.FuncDecl, importedPrograms ...map[string]*core.Program) ([]CalleeDef, error) {
	return resolveCalleesFromRootsInModule(funcName, "", roots, prog, surfaceParams, surfaceReturnSorts, adtTypes, declarations, importedPrograms...)
}

func resolveCalleesFromRootsInModule(funcName, owner string, roots []core.CoreExpr, prog *core.Program, surfaceParams map[string][]FunctionParam, surfaceReturnSorts map[string]string, adtTypes map[string][]ADTVariant, declarations map[*core.DeclMeta]*ast.FuncDecl, importedPrograms ...map[string]*core.Program) ([]CalleeDef, error) {
	if prog == nil {
		return nil, nil
	}

	var imported map[string]*core.Program
	if len(importedPrograms) > 0 {
		imported = importedPrograms[0]
	}
	if activeImportedModules == nil && imported != nil {
		defer beginModuleScope(owner, imported)()
	}

	self := funcKey{Name: funcName}
	// Find all user-defined function calls in the roots (same-module + cross-module)
	callees := collectCalleeKeysFromRoots(roots, self, owner, prog, imported)
	if len(callees) == 0 {
		return nil, nil
	}

	// Callee bodies are encoded in dependency order; register each successfully
	// defined callee as it is emitted so a later callee's call to it encodes as a
	// define-fun application (dropping unit args of nullary callees) rather than
	// falling through to the constructor path. Restore the caller's view after.
	previousSpecs, previousContractCallees, previousConditions := activeContractSpecs, activeContractCallees, activeHelperConditions
	previousReqs, previousUncheckable := activeCalleeRequires, activeUncheckableRequires
	activeContractSpecs = make(map[string]*ContractSpec)
	activeContractCallees = make(map[string]string)
	activeHelperConditions = make(map[string]string)
	activeCalleeRequires = make(map[string]string)
	activeUncheckableRequires = make(map[string]string)
	defer func() {
		activeContractSpecs = previousSpecs
		activeContractCallees = previousContractCallees
		activeHelperConditions = previousConditions
		activeCalleeRequires, activeUncheckableRequires = previousReqs, previousUncheckable
	}()
	prevResolved := activeResolvedCallees
	resolvedSoFar := make(map[string]bool)
	activeResolvedCallees = resolvedSoFar
	defer func() { activeResolvedCallees = prevResolved }()

	// Build topological order; members of a call cycle are called opaquely
	// (or by their contract) instead of being defined.
	order, cyclic := topoSortKeys(callees, self, owner, prog, imported)
	orderKeys := make([]string, len(order))
	for i, k := range order {
		orderKeys[i] = k.String()
	}
	noteCalleeOrder(orderKeys)

	// Encode each callee as a define-fun
	mode := currentIntEncoding()
	var defs []CalleeDef
	for _, key := range order {
		symKey := key.String()
		// Look up body strictly in the module named by key.
		calleeBody, calleeProg := findFuncBodyByKey(key, prog, imported)
		if calleeBody == nil || calleeProg == nil {
			recordCalleeFailure(symKey, "its definition was not found")
			continue
		}
		if bad, ok := lookupSurfaceEntry(activeUnencodableSignatures, key, prog); ok && bad != "" {
			// No sort to define it, or to call it opaquely, at: a helper
			// calling it fails to encode and is called opaquely itself.
			recordCalleeFailure(symKey, fmt.Sprintf("its signature uses an unencodable type %q", bad))
			continue
		}

		// Unwrap lambda to get inner body
		_, innerBody := unwrapLambda(calleeBody)

		// Check if callee is SMT-encodable
		meta := calleeProg.Meta[key.Name]
		if meta == nil {
			recordCalleeFailure(symKey, "it has no declaration metadata")
			continue
		}

		// Get params and return sort
		params, _ := lookupSurfaceEntry(surfaceParams, key, prog)
		if mode == encodeBV64 {
			for _, p := range params {
				if carriesInt(p.Type, false) {
					return nil, errBV64ScalarOnly
				}
			}
		}

		// Contract-as-spec reasoning must not bypass the declaration row gate.
		if !smtAdmissible(meta, declarations[meta]) {
			return nil, inadmissibleCalleeError{symKey}
		}
		rawReturnSort, _ := lookupSurfaceEntry(surfaceReturnSorts, key, prog)
		fallbackReturnSort, err := mode.scalarSort(rawReturnSort)
		if err != nil {
			return nil, err
		}
		returnSort := fallbackReturnSort
		if returnSort == "" {
			// No annotation: the checked type says what it returns. An
			// invented Int made any other return a Z3 sort error.
			if returnSort = checkedReturnSort(calleeBody, calleeProg); returnSort == "" {
				recordCalleeFailure(symKey, "it has no return annotation, and its checked return type has no SMT sort")
				continue
			}
		}
		if mode == encodeBV64 {
			fallbackReturnSort = returnSort
		}
		encodable, rejections := smtEncodableForCalleeInModule(mode, key.Module, key.Name, owner, meta, calleeBody, declarations[meta])
		if cycle := cyclic[key]; cycle != "" {
			// A define-fun cannot refer forward, so a cycle member is never
			// defined: its contract stands in for it, else it is opaque.
			encodable = false
			rejections = []SMTRejectionReason{{Code: RejectRecursive, Message: "it is mutually recursive (" + cycle + ")"}}
		}
		// A self-recursive callee with no ensures has no contract to stand in
		// for it: unroll it instead of dropping it (callers were skipped).
		unrollSelf := !encodable && cyclic[key] == "" && onlyRecursive(rejections) && len(buildContractSpecKey(key, meta, params, returnSort).Ensures) == 0
		if !encodable && !unrollSelf {
			// Publish only a typed UF declaration and the original template.
			// Actual arguments and selected-path facts are instantiated by the caller.
			spec := buildContractSpecKey(key, meta, params, returnSort)
			if len(spec.Ensures) > 0 {
				declaration, err := declareContractFunction(spec)
				if err != nil {
					return nil, err
				}
				defs = append(defs, CalleeDef{Module: key.Module, Name: key.Name, SMTLib: declaration, IsContract: true, ResultConst: contractSymbol(spec), Contract: &spec})
				activeContractSpecs[symKey] = &spec
				activeContractCallees[symKey] = contractSymbol(spec)
			} else {
				defs = appendSpecOrOpaque(defs, key, meta, params, returnSort, rejectionsReason(rejections))
			}
			continue
		}

		// Encode the callee body (under the callee program's type info and module scope)
		var previousTI types.CoreTypeInfo
		if activeADTContext != nil {
			previousTI = activeADTContext.ti
			activeADTContext.ti = activeADTContext.programTI[calleeProg]
		}
		restoreMod := inCurrentModule(key.Module)
		// Literal-lambda HOF calls in the callee are specialised exactly as in a
		// contracted body; their chains are declared ahead of the callee.
		var hofDecls []string
		hofDepth := 0
		if r := InlineHOFCalls(symKey, innerBody, defaultHOFInlineDepth); r != nil {
			if r.Unsupported != "" {
				restoreMod()
				if activeADTContext != nil {
					activeADTContext.ti = previousTI
				}
				// Like any body that does not encode: by contract, or opaque.
				defs = appendSpecOrOpaque(defs, key, meta, params, fallbackReturnSort, r.Unsupported)
				continue
			}
			innerBody = r.NewBody
			for _, spec := range r.Specializations {
				registerSpecParamSorts(spec)
				hofDecls = append(hofDecls, spec.Declarations...)
				resolvedSoFar[spec.TopLevelName] = true
			}
			if len(r.Specializations) > 0 {
				hofDepth = defaultHOFInlineDepth
			}
		}
		if unrollSelf {
			smtDef, defParams, uerr := unrollRecursiveCallee(key, owner, params, innerBody, returnSort)
			if errors.Is(uerr, errBV64ScalarOnly) {
				restoreMod()
				if activeADTContext != nil {
					activeADTContext.ti = previousTI
				}
				return nil, uerr
			}
			if uerr != nil {
				restoreMod()
				if activeADTContext != nil {
					activeADTContext.ti = previousTI
				}
				defs = appendSpecOrOpaque(defs, key, meta, params, fallbackReturnSort, failureReason(uerr))
				continue // as for any callee body we cannot encode
			}
			if len(hofDecls) > 0 {
				smtDef = strings.Join(hofDecls, "\n") + "\n" + smtDef
			}
			reqName, reqUncheckable := calleeRequiresDef(symKey, meta, params, defParams, &smtDef)
			restoreMod()
			if activeADTContext != nil {
				activeADTContext.ti = previousTI
			}
			registerCalleeRequires(symKey, reqName, reqUncheckable)
			defs = append(defs, CalleeDef{
				Module:              key.Module,
				Name:                key.Name,
				SMTLib:              smtDef,
				HOFBoundedDepth:     defaultCalleeUnrollDepth,
				Unrolled:            true,
				RequiresName:        reqName,
				UncheckableRequires: reqUncheckable,
			})
			resolvedSoFar[symKey] = true
			continue
		}
		var bodyExpr, bodyFacts string
		var bounded map[string]bool
		defParams, _, err := withArgRenames(params, func() (string, error) {
			var encErr error
			bodyExpr, bodyFacts, bounded, encErr = captureDefinition(func() (string, error) { return encodeExprWithSortHint(innerBody, returnSort) })
			return bodyExpr, encErr
		})
		if errors.Is(err, errBV64ScalarOnly) {
			restoreMod()
			if activeADTContext != nil {
				activeADTContext.ti = previousTI
			}
			return nil, err
		}
		if err != nil {
			restoreMod()
			if activeADTContext != nil {
				activeADTContext.ti = previousTI
			}
			// A callee we cannot encode is called opaquely when its signature
			// allows; otherwise a caller that reaches it reports why.
			defs = appendSpecOrOpaque(defs, key, meta, params, fallbackReturnSort, failureReason(err))
			continue
		}

		// Build define-fun (parameters bound under $a_ names: see argSymbol)
		smtDef := buildDefineFun(symKey, defParams, returnSort, bodyExpr)
		if len(hofDecls) > 0 {
			smtDef = strings.Join(hofDecls, "\n") + "\n" + smtDef
		}
		// The body's obligations become $ob_ define-funs; the rest of its
		// facts, with every obligation off, is its condition.
		obDecls, bodyFacts := definitionObligations(symKey, defParams, bodyFacts, bounded)
		for _, d := range obDecls {
			smtDef += "\n" + d
		}
		conditionName := ""
		if bodyFacts != "true" {
			conditionName = factsSymbol(key.Module, key.Name).String()
			smtDef += "\n" + buildDefineFun(conditionName, defParams, "Bool", bodyFacts)
			activeHelperConditions[symKey] = conditionName
		}
		// The callee's requires, over the same renamed parameters: each call in
		// the contracted body must meet it (codegen_obligations.go).
		reqName, reqUncheckable := calleeRequiresDef(symKey, meta, params, defParams, &smtDef)
		restoreMod()
		if activeADTContext != nil {
			activeADTContext.ti = previousTI
		}
		registerCalleeRequires(symKey, reqName, reqUncheckable)
		defs = append(defs, CalleeDef{
			Module:              key.Module,
			Name:                key.Name,
			SMTLib:              smtDef,
			ConditionName:       conditionName,
			RequiresName:        reqName,
			UncheckableRequires: reqUncheckable,
			HOFBoundedDepth:     hofDepth,
		})
		resolvedSoFar[symKey] = true
	}

	return defs, nil
}

// findFuncBodyInAnyProg looks up a function body by BARE name: first in the
// current program, then in importedPrograms in sorted path order. Returns
// (body, sourceProg) or (nil, nil) if not found. The order is fixed so the
// result never depends on map iteration; Verify refuses any call whose module
// this lookup would not pick (firstMisresolvedCallee, callee_identity.go).
func findFuncBodyInAnyProg(funcName string, prog *core.Program, importedPrograms map[string]*core.Program) (core.CoreExpr, *core.Program) {
	if prog != nil {
		if body := findFuncBody(prog, funcName); body != nil {
			return body, prog
		}
	}
	for _, path := range sortedProgramPaths(importedPrograms) {
		imp := importedPrograms[path]
		if imp == nil {
			continue
		}
		if body := findFuncBody(imp, funcName); body != nil {
			return body, imp
		}
	}
	return nil, nil
}

// buildDefineFun generates an SMT-LIB define-fun declaration.
//
//	(define-fun name ((p1 Sort1) (p2 Sort2)) RetSort body)
func buildDefineFun(name string, params []FunctionParam, returnSort string, bodyExpr string) string {
	var paramParts []string
	for _, p := range params {
		sort, err := MapType(p.Type)
		if err != nil {
			sort = "Int" // fallback
		}
		paramParts = append(paramParts, fmt.Sprintf("(%s %s)", p.Name, sort))
	}
	return fmt.Sprintf("(define-fun %s (%s) %s %s)",
		functionSymbol(name), strings.Join(paramParts, " "), returnSort, bodyExpr)
}

// topoSort is the bare-name wrapper retained for legacy unit tests; production
// resolution uses topoSortKeys.
func topoSort(callees []string, rootFunc string, prog *core.Program, imported map[string]*core.Program) ([]string, map[string]string) {
	keys := make([]funcKey, len(callees))
	for i, c := range callees {
		keys[i] = funcKey{Name: c}
	}
	orderKeys, cyclicKeys := topoSortKeys(keys, funcKey{Name: rootFunc}, "", prog, imported)
	order := make([]string, len(orderKeys))
	for i, k := range orderKeys {
		order[i] = k.Name
	}
	cyclic := make(map[string]string, len(cyclicKeys))
	for k, v := range cyclicKeys {
		cyclic[k.Name] = v
	}
	return order, cyclic
}

// topoSortKeys returns a topological ordering of callee keys: if A calls B,
// B appears before A. Call cycles are returned in cyclic keyed by funcKey.
func topoSortKeys(callees []funcKey, rootFunc funcKey, owner string, prog *core.Program, imported map[string]*core.Program) ([]funcKey, map[funcKey]string) {
	adj := make(map[funcKey][]funcKey)
	for _, key := range callees {
		body, sourceProg := findFuncBodyByKey(key, prog, imported)
		if body == nil {
			continue
		}
		_, innerBody := unwrapLambda(body)
		adj[key] = collectDirectCallKeys(innerBody, key, owner, prog, sourceProg, imported)
	}

	var order []funcKey
	state := make(map[funcKey]int) // 0=unvisited, 1=visiting, 2=visited
	cyclic := make(map[funcKey]string)
	var stack []funcKey

	var visit func(funcKey)
	visit = func(key funcKey) {
		if state[key] == 2 {
			return
		}
		if state[key] == 1 {
			i := len(stack) - 1
			for i > 0 && stack[i] != key {
				i--
			}
			members := make([]string, 0, len(stack)-i+1)
			for _, m := range stack[i:] {
				members = append(members, m.String())
			}
			members = append(members, key.String())
			text := strings.Join(members, " → ")
			for _, m := range stack[i:] {
				if cyclic[m] == "" {
					cyclic[m] = text
				}
			}
			return
		}
		state[key] = 1
		stack = append(stack, key)
		for _, dep := range adj[key] {
			visit(dep)
		}
		state[key] = 2
		stack = stack[:len(stack)-1]
		order = append(order, key)
	}

	for _, key := range callees {
		if state[key] == 0 {
			visit(key)
		}
	}
	return order, cyclic
}

// collectDirectCallKeys collects only the direct (non-transitive) callee
// funcKeys in a function body (living in currentProg / self.Module).
func collectDirectCallKeys(body core.CoreExpr, self funcKey, owner string, root, currentProg *core.Program, imported map[string]*core.Program) []funcKey {
	seen := make(map[funcKey]bool)
	w := calleeWalk{root: root, current: currentProg, currentModule: self.Module, owner: owner, imported: imported}
	collectDirectCallKeysInner(body, self, w, seen)
	return sortedFuncKeys(seen)
}

func collectDirectCallKeysInner(expr core.CoreExpr, self funcKey, w calleeWalk, seen map[funcKey]bool) {
	if expr == nil {
		return
	}
	switch e := expr.(type) {
	case *core.App:
		if call, ok := matchHOFCall(e); ok { // specialised in place, not a callee
			for _, part := range hofCallParts(call) {
				collectDirectCallKeysInner(part, self, w, seen)
			}
			return
		}
		if vg, ok := e.Func.(*core.VarGlobal); ok {
			if vg.Ref.Module != "$builtin" && !nativelyEncoded(vg.Ref) {
				key := normalizeCallKey(vg.Ref.Module, vg.Ref.Name, w.owner, w.imported)
				if key != self {
					if body, _ := findFuncBodyByKey(key, w.root, w.imported); body != nil {
						seen[key] = true
					}
				}
			}
		}
		// Plain Var refers to the current module's function.
		if v, ok := e.Func.(*core.Var); ok {
			key := normalizeFuncKey(w.currentModule, v.Name, w.owner)
			if key != self && findFuncBody(w.current, v.Name) != nil {
				seen[key] = true
			}
		}
		for _, arg := range e.Args {
			collectDirectCallKeysInner(arg, self, w, seen)
		}
		collectDirectCallKeysInner(e.Func, self, w, seen)
	case *core.If:
		collectDirectCallKeysInner(e.Cond, self, w, seen)
		collectDirectCallKeysInner(e.Then, self, w, seen)
		collectDirectCallKeysInner(e.Else, self, w, seen)
	case *core.Let:
		collectDirectCallKeysInner(e.Value, self, w, seen)
		collectDirectCallKeysInner(e.Body, self, w, seen)
	case *core.LetRec:
		for _, b := range e.Bindings {
			collectDirectCallKeysInner(b.Value, self, w, seen)
		}
		collectDirectCallKeysInner(e.Body, self, w, seen)
	case *core.Match:
		collectDirectCallKeysInner(e.Scrutinee, self, w, seen)
		for _, arm := range e.Arms {
			collectDirectCallKeysInner(arm.Body, self, w, seen)
			collectDirectCallKeysInner(arm.Guard, self, w, seen)
		}
	case *core.BinOp:
		collectDirectCallKeysInner(e.Left, self, w, seen)
		collectDirectCallKeysInner(e.Right, self, w, seen)
	case *core.UnOp:
		collectDirectCallKeysInner(e.Operand, self, w, seen)
	case *core.Intrinsic:
		for _, arg := range e.Args {
			collectDirectCallKeysInner(arg, self, w, seen)
		}
	case *core.DictApp:
		collectDirectCallKeysInner(e.Dict, self, w, seen)
		for _, arg := range e.Args {
			collectDirectCallKeysInner(arg, self, w, seen)
		}
	case *core.DictAbs:
		collectDirectCallKeysInner(e.Body, self, w, seen)
	case *core.Lambda:
		collectDirectCallKeysInner(e.Body, self, w, seen)
	case *core.Forall:
		collectDirectCallKeysInner(e.Lo, self, w, seen)
		collectDirectCallKeysInner(e.Hi, self, w, seen)
		collectDirectCallKeysInner(e.Body, self, w, seen)
	}
}

// findFuncBody finds a function's body expression in the Core program.
// collectFunctionNames returns every top-level function name bound in a Core
// program (LetRec bindings and Let declarations). Used to distinguish user
// functions from ADT constructors at the encoding leak site.
func collectFunctionNames(prog *core.Program) []string {
	if prog == nil {
		return nil
	}
	var names []string
	for _, decl := range prog.Decls {
		switch d := decl.(type) {
		case *core.LetRec:
			for _, binding := range d.Bindings {
				names = append(names, binding.Name)
			}
		case *core.Let:
			names = append(names, d.Name)
		}
	}
	return names
}

func findFuncBody(prog *core.Program, funcName string) core.CoreExpr {
	for _, decl := range prog.Decls {
		switch d := decl.(type) {
		case *core.LetRec:
			for _, binding := range d.Bindings {
				if binding.Name == funcName {
					return binding.Value
				}
			}
		case *core.Let:
			if d.Name == funcName {
				return d.Value
			}
		}
	}
	return nil
}

// unwrapLambda peels Lambda nodes from a Core expression,
// returning param names and the inner body.
func unwrapLambda(body core.CoreExpr) ([]string, core.CoreExpr) {
	var params []string
	inner := body
	for {
		lam, ok := inner.(*core.Lambda)
		if !ok {
			break
		}
		params = append(params, lam.Params...)
		inner = lam.Body
	}
	return params, inner
}

// IsSMTEncodableForCallee checks if a function can be used as a callee
// in cross-function verification. Similar to IsSMTEncodable but doesn't
// require contracts (callees don't need their own contracts to be inlined).
func IsSMTEncodableForCallee(funcName string, meta *core.DeclMeta, body core.CoreExpr, decl ...*ast.FuncDecl) (bool, []SMTRejectionReason) {
	return smtEncodableForCallee(encodeInt, funcName, meta, body, decl...)
}

func smtEncodableForCallee(mode intEncodingMode, funcName string, meta *core.DeclMeta, body core.CoreExpr, decl ...*ast.FuncDecl) (bool, []SMTRejectionReason) {
	return smtEncodableForCalleeInModule(mode, "", funcName, "", meta, body, decl...)
}

func smtEncodableForCalleeInModule(mode intEncodingMode, module, funcName, owner string, meta *core.DeclMeta, body core.CoreExpr, decl ...*ast.FuncDecl) (bool, []SMTRejectionReason) {
	var reasons []SMTRejectionReason

	// Must have an SMT-admissible declaration
	if !smtAdmissible(meta, decl...) {
		reasons = append(reasons, SMTRejectionReason{
			Code:    RejectNotPure,
			Message: fmt.Sprintf("Callee %q has effects", funcName),
		})
	}

	// Must be non-recursive to inline. resolveCalleesFromRoots then uses the
	// callee's contract when it has an ensures, and otherwise unrolls a
	// self-recursive callee to a bounded depth (unrollRecursiveCallee).
	if isRecursiveInModule(body, module, funcName, owner) {
		reasons = append(reasons, SMTRejectionReason{
			Code:    RejectRecursive,
			Message: fmt.Sprintf("Callee %q is recursive", funcName),
		})
	}

	// No higher-order functions, except literal-lambda HOF calls, which are
	// specialised inside the callee's own define-fun (resolveCalleesFromRoots).
	if hasHigherOrder(body) && !AllHigherOrderIsInlinable(body) {
		reasons = append(reasons, SMTRejectionReason{
			Code:    RejectHigherOrder,
			Message: fmt.Sprintf("Callee %q uses higher-order functions", funcName),
		})
	}

	// Encodable builtins and shapes only. Name the builtin, as the
	// function-level check does: "uses unencodable types" was the largest
	// skip bucket in the gap map and said nothing about what to change.
	if blocker := mode.firstUnencodableBuiltin(body); blocker != "" {
		reasons = append(reasons, SMTRejectionReason{
			Code:    RejectUnencodable,
			Message: fmt.Sprintf("Callee %q uses an unencodable builtin: %s", funcName, blocker),
		})
	} else if mode.hasUnencodableTypes(body) {
		reasons = append(reasons, SMTRejectionReason{
			Code:    RejectUnencodable,
			Message: fmt.Sprintf("Callee %q uses an array literal, which has no SMT sort", funcName),
		})
	}

	if name := firstUnannotatedParam(decl...); name != "" {
		reasons = append(reasons, unannotatedParamRejection("Callee", funcName, name))
	}

	return len(reasons) == 0, reasons
}

// IsUserDefinedCall checks whether an App expression represents a call to
// a user-defined function (not a builtin or ADT constructor).
// Handles both VarGlobal (cross-module) and plain Var (same-module) references.
func IsUserDefinedCall(app *core.App, prog *core.Program) (string, bool) {
	// Check VarGlobal (cross-module references)
	if vg, ok := app.Func.(*core.VarGlobal); ok {
		if vg.Ref.Module == "$builtin" {
			return "", false
		}
		name := vg.Ref.Name
		if findFuncBody(prog, name) != nil {
			return name, true
		}
		return "", false
	}
	// Check plain Var (same-module references)
	if v, ok := app.Func.(*core.Var); ok {
		if findFuncBody(prog, v.Name) != nil {
			return v.Name, true
		}
	}
	return "", false
}

// defaultCalleeUnrollDepth bounds a self-recursive callee's unrolling, as
// defaultHOFInlineDepth bounds a HOF specialisation.
const defaultCalleeUnrollDepth = defaultHOFInlineDepth

// unrollRecursiveCallee encodes a self-recursive callee as a bounded unrolling
// (name_0 … name_N, name_0 an uninterpreted stub) plus a define-fun `name` over
// name_N, so call sites encode exactly as for any inline callee. Any proof
// through it is bounded: the caller reports HOFBoundedDepth, and a sat is
// inconclusive until witness replay decides it. Facts inside the unrolled
// levels are kept only as each level's obligations ($ob_ define-funs); the
// rest would escape their define-funs, and dropping them only weakens what the
// solver knows.
func unrollRecursiveCallee(key funcKey, owner string, params []FunctionParam, body core.CoreExpr, returnSort string) (string, []FunctionParam, error) {
	savedFacts := activeCallFacts
	activeCallFacts = nil
	defer func() { activeCallFacts = savedFacts }()
	unrolled, err := UnrollRecursiveFunction(UnrollConfig{
		FuncModule:  key.Module,
		OwnerModule: owner,
		FuncName:    key.Name,
		Params:      params,
		Body:        body,
		ReturnSort:  returnSort,
		Depth:       defaultCalleeUnrollDepth,
	})
	if err != nil {
		return "", nil, err
	}
	defParams, _, _ := withArgRenames(params, func() (string, error) { return "", nil })
	args := make([]string, len(defParams))
	for i, p := range defParams {
		args[i] = p.Name
	}
	top := functionSymbol(unrolled.TopLevelName)
	if len(args) > 0 {
		top = fmt.Sprintf("(%s %s)", top, strings.Join(args, " "))
	}
	symKey := key.String()
	decls := append(unrolled.Declarations, buildDefineFun(symKey, defParams, returnSort, top))
	decls = append(decls, aliasDefinitionObligations(symKey, unrolled.TopLevelName, defParams)...)
	return strings.Join(decls, "\n"), defParams, nil
}

// calleeRequiresDef appends to *smtDef the Bool define-fun holding the
// callee's requires (M3), returning its name, or why it could not be encoded.
func calleeRequiresDef(name string, meta *core.DeclMeta, params, defParams []FunctionParam, smtDef *string) (string, string) {
	reqs := requiresContracts(meta)
	if len(reqs) == 0 {
		return "", ""
	}
	_, reqBody, err := withArgRenames(params, func() (string, error) { return encodeRequiresBody(reqs) })
	if err != nil {
		return "", err.Error()
	}
	reqName := "$req_" + name
	*smtDef += "\n" + buildDefineFun(reqName, defParams, "Bool", reqBody)
	return reqName, ""
}

// onlyRecursive reports whether recursion is the callee's only rejection.
func onlyRecursive(reasons []SMTRejectionReason) bool {
	return len(reasons) == 1 && reasons[0].Code == RejectRecursive
}

// registerCalleeRequires makes a resolved callee's requires checkable at calls
// encoded after it: later callees' bodies as well as the contracted body.
func registerCalleeRequires(name, reqName, uncheckable string) {
	if reqName != "" {
		activeCalleeRequires[name] = reqName
	}
	if uncheckable != "" {
		activeUncheckableRequires[name] = uncheckable
	}
}
