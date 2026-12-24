package smt

// verify_encode.go — the per-function encoding step of Verify: body lookup,
// admission, callee gates, signature sorts, demand-driven type filtering and
// EncodeFunction. Shared by the postcondition proof (verify.go) and the
// call-site requires check of a function with no ensures
// (verify_caller_requires.go), so both see one encoding.

import (
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/sunholo-data/ailang/internal/ast"
	"github.com/sunholo-data/ailang/internal/core"
	"github.com/sunholo-data/ailang/internal/types"
	"github.com/sunholo-data/ailang/internal/verification"
)

// verifyEnv is what Verify builds once per program and every function's
// encoding reads.
type verifyEnv struct {
	prog           *core.Program
	imported       map[string]*core.Program
	surfaceFuncs   map[string]*ast.FuncDecl
	calleeASTFuncs map[string]*ast.FuncDecl
	declarable     map[string]int
	owner          string
	opts           VerifyOptions
	encOpts        EncodeFunctionOpts
	vt             verifyTypes
	tupleShadowed  map[string]bool
}

// encodedFunc is one function encoded for the solver.
type encodedFunc struct {
	enc       *EncodeResult
	params    []FunctionParam
	innerBody core.CoreExpr
	depth     int // effective recursive unrolling depth
	// returnSort, adts and encOpts are EncodeFunction's inputs, kept so the
	// structural-induction retry (induction_verify.go) re-encodes the same
	// function with the induction hypothesis in place of the unrolling.
	returnSort string
	adts       map[string][]ADTVariant
	encOpts    EncodeFunctionOpts
}

// encode encodes funcName. A non-nil result row means it was not encoded:
// a skip (outside the decidable fragment, an unresolved type) or an error.
// admitUncontracted admits a function with no contract at all (the call-site
// requires check of an uncontracted export).
func (e *verifyEnv) encode(funcName string, meta *core.DeclMeta, admitUncontracted bool) (*encodedFunc, *VerifyResult) {
	body := FindFunctionBody(e.prog, funcName)
	if body == nil {
		return nil, &VerifyResult{
			Function:   funcName,
			Status:     "skipped",
			Reason:     "function body not found in Core AST",
			ReasonCode: verification.MissingBody,
		}
	}

	// M4: Determine effective recursive depth for this function
	// Per-function @verify(depth: N) overrides global --verify-recursive-depth
	effectiveDepth := e.opts.RecursiveDepth
	if meta.VerifyDepth > 0 {
		effectiveDepth = meta.VerifyDepth
	}

	// Apply the same gates in both modes, with a retry in the 64-bit
	// bitvector model only when the body pre-check would skip solely for a
	// bitwise builtin.
	_, rejections := IsSMTEncodable(funcName, meta, body, e.surfaceFuncs[funcName])
	gates := calleeGateRejections(funcName, e.owner, body, meta.Contracts, e.prog, e.imported, e.calleeASTFuncs, e.declarable)
	rejections = applicableRejections(append(rejections, gates...), effectiveDepth, e.opts.CoreTI != nil, admitUncontracted)
	mode := bodyBV64Mode(rejections)
	if mode == encodeBV64 {
		_, rejections = smtEncodable(mode, funcName, meta, body, e.surfaceFuncs[funcName])
		rejections = applicableRejections(append(rejections, gates...), effectiveDepth, e.opts.CoreTI != nil, admitUncontracted)
	}
	if len(rejections) > 0 {
		reasons := make([]string, len(rejections))
		for i, r := range rejections {
			reasons[i] = r.Message
		}
		return nil, &VerifyResult{
			Function:   funcName,
			Status:     "skipped",
			Reason:     strings.Join(reasons, "; "),
			Rejections: rejections,
			ReasonCode: verification.UnsupportedEncoding,
		}
	}

	// Unwrap Lambda nodes to separate params from body
	params, innerBody := UnwrapLambdaParams(funcName, e.surfaceFuncs, body)

	// Determine return sort from Surface AST
	returnSort := ""
	var returnType types.Type
	if fd, ok := e.surfaceFuncs[funcName]; ok && fd.ReturnType != nil {
		returnSort = ASTTypeToSMTSort(fd.ReturnType)
		returnType = ConvertASTTypeToType(fd.ReturnType)
	}

	// Refuse unsupported/open signature sorts before body encoding or Z3.
	var signatureErr error
	for _, p := range params {
		if _, err := MapType(p.Type); err != nil {
			signatureErr = err
			break
		}
	}
	if returnType != nil {
		if sort, err := MapType(returnType); err != nil {
			signatureErr = err
		} else {
			returnSort = sort
		}
	}
	if signatureErr != nil {
		r := UnresolvedTypeVerifyResult(funcName, signatureErr)
		return nil, &r
	}

	// Build per-function encode options (return type, body, contracts for record discovery)
	funcEncOpts := e.encOpts
	funcEncOpts.ReturnType = returnType
	funcEncOpts.intEncoding = mode
	funcEncOpts.Body = innerBody
	funcEncOpts.Contracts = meta.Contracts
	funcEncOpts.RecursiveDepth = effectiveDepth

	// Demand-driven ADT filtering: only pass ADT types that this function actually
	// references via its params, return type, or body. This prevents cascade failures
	// where unrelated cross-module types (e.g., Json) poison functions that only use
	// primitive types (e.g., int → int).
	seedParams, extraRoots := e.demandInputsForFunction(funcName, params, innerBody, meta)
	vt := e.vt
	seeds := buildNeededSortSet(seedParams, returnSort, innerBody, vt.adts, vt.aliases, vt.recordDecls, extraRoots...)
	var ambiguousName string
	ambiguousKeys := make([]string, 0, len(vt.ambiguous))
	for name := range vt.ambiguous {
		ambiguousKeys = append(ambiguousKeys, name)
	}
	sort.Strings(ambiguousKeys)
	for _, name := range ambiguousKeys {
		if seeds[name] {
			ambiguousName = name
			break
		}
	}
	if ambiguousName != "" {
		r := UnresolvedTypeVerifyResult(funcName, fmt.Errorf("ambiguous imported ADT identity %s", ambiguousName))
		return nil, &r
	}
	if err := neededSortConflict(seeds, vt.conflicts, e.tupleShadowed); err != nil {
		r := UnresolvedTypeVerifyResult(funcName, err)
		return nil, &r
	}
	funcADTTypes, funcAliases, funcExtraDecls :=
		FilterSMTInputsForFunction(seedParams, returnSort, innerBody, vt.adts, vt.aliases, vt.recordDecls, extraRoots...)
	funcEncOpts.RecordTypeAliases = funcAliases
	funcEncOpts.ExtraDeclarations = funcExtraDecls

	// Encode function to SMT-LIB (with cross-function call support)
	encResult, err := encodeGoal(funcName, params, innerBody, returnSort, meta, funcADTTypes, funcEncOpts)
	if err != nil {
		return nil, encodeErrorResult(funcName, err)
	}
	return &encodedFunc{enc: encResult, params: params, innerBody: innerBody, depth: effectiveDepth,
		returnSort: returnSort, adts: funcADTTypes, encOpts: funcEncOpts}, nil
}

// encodeErrorResult is the row for an EncodeFunction error.
func encodeErrorResult(funcName string, err error) *VerifyResult {
	// If the error is due to unresolvable cross-module types,
	// skip gracefully instead of reporting as error
	if errors.Is(err, ErrUnresolvableTypes) {
		r := UnresolvedTypeVerifyResult(funcName, err)
		return &r
	}
	// #757: an unsupported Core construct (e.g. a tuple expression)
	// is an honest capability boundary of the decidable fragment — skip
	// with the reason, never a hard ERROR leaking Go type names. Every
	// command reports it this way: ai-check's former error lane was
	// retired with the shared exit contract (M-V1-VERIFICATION-HONESTY
	// M1), under which a skip passes loudly and --strict fails it.
	if errors.Is(err, ErrUnsupportedConstruct) {
		return &VerifyResult{
			Function:   funcName,
			Status:     "skipped",
			Reason:     unsupportedConstructReason(err),
			ReasonCode: verification.UnsupportedEncoding,
			Rejections: []SMTRejectionReason{{
				Code:    RejectUnencodable,
				Message: fmt.Sprintf("Function %q uses a construct the SMT encoder cannot represent", funcName),
				Hint:    unsupportedConstructHint(err),
			}},
		}
	}
	return &VerifyResult{
		Function:   funcName,
		Status:     "error",
		Reason:     fmt.Sprintf("encoding error: %v", err),
		ReasonCode: encodingErrorReason(err),
	}
}

// demandInputsForFunction augments params (for demand-closure seeding only) and
// extraRoots with every transitively reachable encodable callee's signature,
// body, and contracts, plus nominal record alias sorts carried on checked CoreTI
// nodes in those expressions.
func (e *verifyEnv) demandInputsForFunction(
	funcName string,
	params []FunctionParam,
	innerBody core.CoreExpr,
	meta *core.DeclMeta,
) ([]FunctionParam, []core.CoreExpr) {
	seedParams := append([]FunctionParam(nil), params...)
	extraRoots := make([]core.CoreExpr, 0, len(meta.Contracts))

	progTI := make(map[*core.Program]types.CoreTypeInfo, 1+len(e.imported))
	if e.prog != nil {
		progTI[e.prog] = e.opts.CoreTI
	}
	for path, p := range e.imported {
		progTI[p] = e.encOpts.ImportedCoreTI[path]
	}

	checkedAliases := make(map[string]bool)
	collectCheckedRecordAliases(innerBody, e.opts.CoreTI, e.vt.aliases, checkedAliases)
	for _, c := range meta.Contracts {
		if c != nil && c.Expr != nil {
			extraRoots = append(extraRoots, c.Expr)
			collectCheckedRecordAliases(c.Expr, e.opts.CoreTI, e.vt.aliases, checkedAliases)
		}
	}

	queue := append([]core.CoreExpr{innerBody}, extraRoots...)
	seenCallee := map[string]bool{funcName: true}
	for len(queue) > 0 {
		root := queue[0]
		queue = queue[1:]
		callees := CollectCalleeNames(root, funcName, e.prog, e.imported)
		sort.Strings(callees)
		for _, callee := range callees {
			if seenCallee[callee] {
				continue
			}
			seenCallee[callee] = true
			if e.encOpts.UnencodableSignatures[callee] != "" {
				continue
			}
			seedParams = append(seedParams, e.encOpts.SurfaceParams[callee]...)
			if rt := e.encOpts.SurfaceReturnTypes[callee]; rt != nil {
				seedParams = append(seedParams, FunctionParam{Type: rt})
			} else if rs := e.encOpts.SurfaceReturnSorts[callee]; rs != "" {
				for _, sym := range sortSymbols(rs) {
					if !isPrimitiveSMTSort(sym) {
						seedParams = append(seedParams, FunctionParam{Type: &types.TCon{Name: sym}})
					}
				}
			}
			calleeBody, calleeProg := findFuncBodyInAnyProg(callee, e.prog, e.imported)
			ti := progTI[calleeProg]
			if calleeBody != nil {
				extraRoots = append(extraRoots, calleeBody)
				queue = append(queue, calleeBody)
				collectCheckedRecordAliases(calleeBody, ti, e.vt.aliases, checkedAliases)
			}
			if calleeProg != nil {
				if cMeta := calleeProg.Meta[callee]; cMeta != nil {
					for _, cc := range cMeta.Contracts {
						if cc != nil && cc.Expr != nil {
							extraRoots = append(extraRoots, cc.Expr)
							queue = append(queue, cc.Expr)
							collectCheckedRecordAliases(cc.Expr, ti, e.vt.aliases, checkedAliases)
						}
					}
				}
			}
		}
	}

	if len(checkedAliases) > 0 {
		names := make([]string, 0, len(checkedAliases))
		for name := range checkedAliases {
			names = append(names, name)
		}
		sort.Strings(names)
		for _, name := range names {
			seedParams = append(seedParams, FunctionParam{Type: &types.TCon{Name: name}})
		}
	}
	return seedParams, extraRoots
}

func collectCheckedRecordAliases(expr core.CoreExpr, ti types.CoreTypeInfo, aliases map[string]*types.TRecord, out map[string]bool) {
	if expr == nil || ti == nil || len(aliases) == 0 {
		return
	}
	seenTypes := make(map[types.Type]bool)
	var walkType func(t types.Type)
	walkType = func(t types.Type) {
		if t == nil || seenTypes[t] {
			return
		}
		seenTypes[t] = true
		switch ty := t.(type) {
		case *types.TRecord:
			if ty.TypeName != "" {
				name := resolveASTAliasSortName(ty.TypeName)
				if _, ok := aliases[name]; ok {
					out[name] = true
				}
			}
			for _, ft := range ty.Fields {
				walkType(ft)
			}
		case *types.TCon:
			name := resolveASTAliasSortName(ty.Name)
			if _, ok := aliases[name]; ok {
				out[name] = true
			}
		case *types.TList:
			walkType(ty.Element)
		case *types.TArray:
			walkType(ty.Element)
		case *types.TMap:
			walkType(ty.Key)
			walkType(ty.Value)
		case *types.TTuple:
			for _, el := range ty.Elements {
				walkType(el)
			}
		case *types.TApp:
			walkType(ty.Constructor)
			for _, a := range ty.Args {
				walkType(a)
			}
		case *types.TFunc2:
			for _, p := range ty.Params {
				walkType(p)
			}
			walkType(ty.Return)
		}
	}

	var walkExpr func(e core.CoreExpr)
	walkExpr = func(e core.CoreExpr) {
		if e == nil {
			return
		}
		if id := e.ID(); id != 0 {
			if typ, ok := ti.Get(id); ok {
				walkType(typ)
			}
		}
		switch x := e.(type) {
		case *core.Let:
			walkExpr(x.Value)
			walkExpr(x.Body)
		case *core.LetRec:
			for _, b := range x.Bindings {
				walkExpr(b.Value)
			}
			walkExpr(x.Body)
		case *core.If:
			walkExpr(x.Cond)
			walkExpr(x.Then)
			walkExpr(x.Else)
		case *core.Match:
			walkExpr(x.Scrutinee)
			for _, arm := range x.Arms {
				walkExpr(arm.Guard)
				walkExpr(arm.Body)
			}
		case *core.App:
			walkExpr(x.Func)
			for _, a := range x.Args {
				walkExpr(a)
			}
		case *core.Lambda:
			walkExpr(x.Body)
		case *core.BinOp:
			walkExpr(x.Left)
			walkExpr(x.Right)
		case *core.UnOp:
			walkExpr(x.Operand)
		case *core.Intrinsic:
			for _, a := range x.Args {
				walkExpr(a)
			}
		case *core.Record:
			for _, v := range x.Fields {
				walkExpr(v)
			}
		case *core.RecordAccess:
			walkExpr(x.Record)
		case *core.RecordUpdate:
			walkExpr(x.Base)
			for _, v := range x.Updates {
				walkExpr(v)
			}
		case *core.List:
			for _, el := range x.Elements {
				walkExpr(el)
			}
		case *core.Tuple:
			for _, el := range x.Elements {
				walkExpr(el)
			}
		case *core.DictApp:
			walkExpr(x.Dict)
			for _, a := range x.Args {
				walkExpr(a)
			}
		case *core.DictAbs:
			walkExpr(x.Body)
		case *core.Forall:
			walkExpr(x.Lo)
			walkExpr(x.Hi)
			walkExpr(x.Body)
		}
	}
	walkExpr(expr)
}
