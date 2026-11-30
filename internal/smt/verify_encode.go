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

	// Check if function is in the decidable SMT fragment
	encodable, rejections := IsSMTEncodable(funcName, meta, body, e.surfaceFuncs[funcName])
	if e.opts.CoreTI != nil || admitUncontracted {
		filtered := rejections[:0]
		for _, r := range rejections {
			if (e.opts.CoreTI != nil && r.Code == RejectDeepPatterns) || (admitUncontracted && r.Code == RejectNoContracts) {
				continue
			}
			filtered = append(filtered, r)
		}
		rejections = filtered
		encodable = len(rejections) == 0
	}
	if gates := calleeGateRejections(funcName, e.owner, body, meta.Contracts, e.prog, e.imported, e.calleeASTFuncs, e.declarable); len(gates) > 0 {
		rejections = append(rejections, gates...)
		encodable = false
	}
	if !encodable {
		// If bounded recursion is enabled, filter out RejectRecursive
		if effectiveDepth > 0 {
			var filtered []SMTRejectionReason
			for _, r := range rejections {
				if r.Code != RejectRecursive {
					filtered = append(filtered, r)
				}
			}
			rejections = filtered
			encodable = len(rejections) == 0
		}
		if !encodable {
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
	funcEncOpts.Body = innerBody
	funcEncOpts.Contracts = meta.Contracts
	funcEncOpts.RecursiveDepth = effectiveDepth

	// Demand-driven ADT filtering: only pass ADT types that this function actually
	// references via its params, return type, or body. This prevents cascade failures
	// where unrelated cross-module types (e.g., Json) poison functions that only use
	// primitive types (e.g., int → int).
	extraRoots := make([]core.CoreExpr, 0, len(meta.Contracts))
	for _, c := range meta.Contracts {
		if c != nil {
			extraRoots = append(extraRoots, c.Expr)
		}
	}
	allRoots := append([]core.CoreExpr{innerBody}, extraRoots...)
	for _, root := range allRoots {
		for _, callee := range CollectCalleeNames(root, funcName, e.prog, e.imported) {
			calleeBody, _ := findFuncBodyInAnyProg(callee, e.prog, e.imported)
			extraRoots = append(extraRoots, calleeBody)
		}
	}
	vt := e.vt
	seeds := buildNeededSortSet(params, returnSort, innerBody, vt.adts, vt.aliases, vt.recordDecls, extraRoots...)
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
		FilterSMTInputsForFunction(params, returnSort, innerBody, vt.adts, vt.aliases, vt.recordDecls, extraRoots...)
	funcEncOpts.RecordTypeAliases = funcAliases
	funcEncOpts.ExtraDeclarations = funcExtraDecls

	// Encode function to SMT-LIB (with cross-function call support)
	encResult, err := EncodeFunction(funcName, params, innerBody, returnSort, meta, funcADTTypes, funcEncOpts)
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
