package smt

import (
	"errors"
	"fmt"
	"github.com/sunholo-data/ailang/internal/strutil"
	"sort"
	"strings"

	"github.com/sunholo-data/ailang/internal/ast"
	"github.com/sunholo-data/ailang/internal/core"
	"github.com/sunholo-data/ailang/internal/types"
)

// ErrUnresolvableTypes indicates that the function references types
// (ADTs, record aliases) that cannot be fully resolved in Z3.
// Functions with this error should be SKIPPED, not reported as errors.
var ErrUnresolvableTypes = errors.New("unresolvable SMT declaration types")

// ErrUnsupportedConstruct marks a Core construct the SMT encoder cannot
// represent (e.g. a list pattern nested in a record pattern). Functions with
// this error should be SKIPPED with an honest capability reason, not reported
// as hard errors — the tool has a skip path with good diagnostics and the
// construct is a language-feature boundary, not a verifier fault (#757).
var ErrUnsupportedConstruct = errors.New("unsupported construct in SMT encoding")

// defaultHOFInlineDepth is how many levels a map/filter/foldl/any/flatMap
// specialisation is unrolled when no depth is configured.
const defaultHOFInlineDepth = 3

// FunctionParam describes a function parameter for SMT encoding.
type FunctionParam struct {
	Name string
	Type types.Type
}

// activeResolvedCallees holds the set of callee function names that have been
// resolved as define-fun during the current EncodeFunction call.
// This is a package-level variable set during encoding (sequential per function).
var activeResolvedCallees map[string]bool

// activeUserFunctions holds the set of ALL user-defined function names visible to
// the current EncodeFunction call (same-module + imported). It lets encodeApp
// distinguish a real ADT constructor application (fine to encode) from a call to a
// user function that was NOT resolved into a define-fun or contract substitution —
// i.e. a leak that would otherwise emit a raw uninterpreted symbol and make Z3
// hard-error with "unknown constant". When encodeApp sees such an unresolved user
// function it returns ErrUnresolvableTypes so the driver skips gracefully.
// See M-SMT-CALLEE-SORT-GATE (leak-site detection).
var activeUserFunctions map[string]bool

// activeRecordTypes maps record sort names to their type info.
// Populated during EncodeFunction, used by encodeRecord/encodeRecordUpdate.
var activeRecordTypes map[string]*RecordTypeInfo

// activeFieldSetToSort maps a canonical field-set key to sort name,
// enabling record construction lookup by field names.
var activeFieldSetToSort map[string]string

// activeContractCallees maps resolved contract-only callees to typed UF symbols.
// Their guarded specifications are instantiated only at evaluated applications.
var activeContractCallees map[string]string

// activeParamRenames maps an AILANG parameter name to its prefixed Z3 form.
// We prefix every parameter declare-const with `$p_` so the symbol cannot
// collide with a record accessor function of the same field name (e.g., a
// parameter named `text` no longer clashes with `(text TableCell) -> String`).
// Set on EncodeFunction entry, cleared on exit. EncodeExpr's *core.Var case
// rewrites bare names to the prefixed form when present.
var activeParamRenames map[string]string

// ParamRenamePrefix is the prefix used for parameter rename to avoid
// collisions with record accessor functions. Exposed (but typed as a const)
// so test code can verify the chosen scheme.
const ParamRenamePrefix = "$p_"

// EncodeResult holds the generated SMT-LIB program for a function.
type EncodeResult struct {
	intEncoding              intEncodingMode
	contractShiftObligations []CallObligation
	// SMTLib is the complete SMT-LIB program text.
	SMTLib string
	// Declarations are the type/constant declarations.
	Declarations []string
	// Assertions are the assert statements.
	Assertions []string
	// BodyExpr is the encoded function body expression.
	BodyExpr string
	// HOFBoundedDepth > 0 means literal-lambda map/filter/foldl calls were
	// replaced by specialised chains unrolled this deep, bottoming out in an
	// uninterpreted stub. Like bounded recursion, a sat on such an encoding may
	// rest on an invented stub value, so Verify classifies it inconclusive.
	HOFBoundedDepth int
	// Uninterpreted lists the builtins (std/math sqrt/exp/…, std/string
	// trim/split/…) the encoding leaves uninterpreted. A sat may then rest on a value the real
	// function never returns (exp(x) = 0), so Verify classifies it
	// inconclusive, like a bounded unrolling, and witness replay decides it.
	Uninterpreted []string
	// Obligations check each callee's requires at its calls in the body
	// (one query per callee). Run only when SMTLib verifies.
	Obligations []CallObligation
	// UnrolledCallees are the self-recursive callees encoded as a bounded
	// unrolling. A solver that cannot decide through them reports a skip, as
	// before they were encoded, not a new unknown.
	UnrolledCallees []string
	// UncheckedObligations: obligations checked only to an unrolling depth.
	UncheckedObligations []string
	// OpaqueHelpers are the helpers called as uninterpreted functions because
	// their bodies could not be encoded (opaque_helpers.go). Their symbols are
	// in Uninterpreted too, so a model through one is inconclusive.
	OpaqueHelpers []OpaqueHelper
}

// EncodeFunctionOpts holds optional parameters for cross-function call resolution.
type EncodeFunctionOpts struct {
	intEncoding    intEncodingMode
	CoreTI         types.CoreTypeInfo
	ImportedCoreTI map[string]types.CoreTypeInfo
	ADTTypeParams  map[string][]string
	// SurfaceDeclarations preserves declaration provenance for SMT admission, keyed by metadata identity.
	SurfaceDeclarations map[*core.DeclMeta]*ast.FuncDecl
	// Program is the full Core program (needed for resolving cross-function calls).
	Program *core.Program
	// SurfaceParams maps function names to their parameter info.
	SurfaceParams map[string][]FunctionParam
	// UnencodableSignatures: functions whose signature has a type with no SMT
	// sort, and that type. The resolver never defines one.
	UnencodableSignatures map[string]string
	// SurfaceReturnTypes: each function's declared return type, for the
	// records an opaque or contract helper's signature names.
	SurfaceReturnTypes map[string]types.Type
	// SurfaceReturnSorts maps function names to their return sort strings.
	SurfaceReturnSorts map[string]string
	// ReturnType is the function's return type (used to discover record types in return position).
	ReturnType types.Type
	// Body is the function body expression (used to discover record types constructed in the body).
	Body core.CoreExpr
	// Contracts are the function's contracts (used to discover record types in ensures clauses).
	Contracts []*core.Contract
	// RecursiveDepth enables bounded recursion unrolling at the given depth (1-10).
	// When > 0 and the function is self-recursive, generates a define-fun chain
	// instead of rejecting. 0 means no unrolling (default behavior).
	RecursiveDepth int
	// HOFInlineDepth controls the unrolling depth for HOF specializations
	// (map, filter, foldl with literal lambda arguments). When > 0, inlinable
	// HOF calls are specialized into recursive functions and unrolled.
	// Default: 3 if not specified and HOF calls are detected.
	HOFInlineDepth int
	// ExtraDeclarations are additional SMT-LIB declarations to prepend
	// (e.g., record types found in ADT constructor fields that need
	// to be declared before the ADT itself).
	ExtraDeclarations []string
	// RecordTypeAliases maps named record type aliases (e.g., "TableCell", "Point")
	// to their TRecord types. These are pre-registered during record type collection
	// so that named sorts take priority over anonymous Record_field1_field2 sorts.
	RecordTypeAliases map[string]*types.TRecord
	// ImportedPrograms maps module paths to their compiled Core programs.
	// Used to inline or contract-verify calls to imported pure functions.
	// Nil map means no cross-module function resolution (backwards-compatible default).
	ImportedPrograms map[string]*core.Program
	// Induction, when set, encodes the function's self-calls by its own
	// contract (the induction hypothesis) instead of unrolling them
	// (induction.go). Only recogniseInduction builds one.
	Induction *InductionPlan
}

// EncodeFunction generates a complete SMT-LIB program for verifying a function's contracts.
//
// The encoding follows the standard pattern for bounded verification:
//  1. Declare types (datatypes for ADTs)
//  2. Declare symbolic variables (function parameters)
//  3. Assert preconditions (requires clauses)
//  4. Define function body as "result"
//  5. Assert negation of postconditions (ensures clauses)
//  6. Check satisfiability
//
// If the result is "unsat", all postconditions hold for all inputs satisfying preconditions.
// If "sat", the model provides a counterexample.
func EncodeFunction(
	funcName string,
	params []FunctionParam,
	body core.CoreExpr,
	returnSort string,
	meta *core.DeclMeta,
	adtTypes map[string][]ADTVariant,
	opts ...EncodeFunctionOpts,
) (*EncodeResult, error) {
	if len(opts) > 0 && opts[0].intEncoding == encodeBV64 {
		var err error
		returnSort, err = opts[0].intEncoding.scalarSort(returnSort)
		if err != nil {
			return nil, err
		}
		if err := checkBV64Datatypes(adtTypes, opts[0]); err != nil {
			return nil, err
		}
	}
	restoreADT := activateADTContext(adtTypes, opts)
	defer restoreADT()
	ctx := NewSMTContext()
	if len(opts) > 0 {
		if err := validateParametricDefinitions(adtTypes, opts[0].ADTTypeParams); err != nil {
			return nil, err
		}
	}
	result := &EncodeResult{intEncoding: currentIntEncoding()}

	// Record every user-defined function name visible to this encoding so encodeApp
	// can tell a real ADT constructor from a call to a user function that wasn't
	// resolved (which would otherwise leak a raw "unknown constant" symbol into Z3).
	// It must be set BEFORE callee resolution: helper bodies are encoded there,
	// and with the guard off a helper calling std/math.sqrt emitted a raw
	// `(sqrt s)` and Z3 hard-errored (stapledons report, 2026-11-02).
	defer beginUserFunctionScope()()
	activeUninterpreted = make(map[string]string)
	defer func() { activeUninterpreted = nil }()
	if len(opts) > 0 {
		defer setUserParamSorts(opts[0].SurfaceParams)()
		previousBad := activeUnencodableSignatures
		activeUnencodableSignatures = opts[0].UnencodableSignatures
		defer func() { activeUnencodableSignatures = previousBad }()
	}
	if len(opts) > 0 && opts[0].Program != nil {
		for _, name := range collectFunctionNames(opts[0].Program) {
			activeUserFunctions[name] = true
		}
		for _, imp := range opts[0].ImportedPrograms {
			for _, name := range collectFunctionNames(imp) {
				activeUserFunctions[name] = true
			}
		}
	}

	// Runtime code carries obligations; contracts are encoded with them off.
	bounded, restoreObligations := beginObligations()
	defer restoreObligations()

	// Record sorts first: helper bodies encoded below build records too.
	aliasDecls, endRecordSorts, err := beginRecordSorts(opts)
	defer endRecordSorts()
	if err != nil {
		return nil, err
	}

	// Resolve cross-function call dependencies
	var calleeDefs []CalleeDef
	if len(opts) > 0 && opts[0].Program != nil {
		var err error
		// Roots: the body plus every contract predicate, so user functions called
		// from requires/ensures (e.g. a nullary named constant) are defined too.
		roots := []core.CoreExpr{body}
		for _, c := range opts[0].Contracts {
			if c != nil && c.Expr != nil {
				roots = append(roots, c.Expr)
			}
		}
		calleeDefs, err = resolveCalleesFromRoots(
			funcName, roots, opts[0].Program,
			opts[0].SurfaceParams, opts[0].SurfaceReturnSorts, adtTypes,
			opts[0].SurfaceDeclarations, opts[0].ImportedPrograms,
		)
		if err != nil {
			return nil, fmt.Errorf("resolving cross-function calls: %w", err)
		}
		// Register resolved callees so encodeApp can recognize them.
		// Contract-based callees use the separate finite-spec application path.
		for _, def := range calleeDefs {
			if !def.IsContract {
				ctx.ResolvedCallees[def.Name] = true
			}
		}
	}

	// Set active resolved callees for encodeApp to use
	activeResolvedCallees = ctx.ResolvedCallees
	defer func() { activeResolvedCallees = nil }()

	// Finite facts are collected for evaluated expressions only.
	previousSpecs, previousFacts, previousConditions := activeContractSpecs, activeCallFacts, activeHelperConditions
	previousReqs, previousUncheckable := activeCalleeRequires, activeUncheckableRequires
	activeHelperConditions = make(map[string]string)
	activeContractSpecs = make(map[string]*ContractSpec)
	activeCalleeRequires = make(map[string]string)
	activeUncheckableRequires = make(map[string]string)
	var callFacts []string
	activeCallFacts = nil
	defer func() {
		activeContractSpecs = previousSpecs
		activeCallFacts = previousFacts
		activeHelperConditions = previousConditions
		activeCalleeRequires, activeUncheckableRequires = previousReqs, previousUncheckable
	}()
	for _, def := range calleeDefs {
		if def.ConditionName != "" {
			activeHelperConditions[def.Name] = def.ConditionName
		}
		if def.RequiresName != "" {
			activeCalleeRequires[def.Name] = def.RequiresName
		}
		if def.UncheckableRequires != "" {
			activeUncheckableRequires[def.Name] = def.UncheckableRequires
		}
		if def.Unrolled {
			result.UnrolledCallees = append(result.UnrolledCallees, def.Name)
		}
		if def.Opaque != "" {
			result.OpaqueHelpers = append(result.OpaqueHelpers, OpaqueHelper{Name: def.Name, Reason: def.Opaque})
		}
		if def.Contract != nil {
			activeContractSpecs[def.Name] = def.Contract
		}
	}

	// Populate contract callee substitutions
	activeContractCallees = make(map[string]string)
	defer func() { activeContractCallees = nil }()
	for _, def := range calleeDefs {
		if def.IsContract && def.ResultConst != "" {
			activeContractCallees[def.Name] = def.ResultConst
		}
	}

	// Activate parameter renames for this function's body encoding.
	activeParamRenames = make(map[string]string)
	defer func() { activeParamRenames = nil }()

	var returnType types.Type
	var coreBody core.CoreExpr
	var contracts []*core.Contract
	if len(opts) > 0 {
		returnType = opts[0].ReturnType
		coreBody = opts[0].Body
		contracts = opts[0].Contracts
	}

	// The records this function's signature, body and contracts name join the
	// dependency-ordered pass below rather than being emitted here: a record
	// with an ADT field ({ name: string, q: Question }) was declared before
	// its ADT, and the closure check skipped the function.
	firstRecordDecl := len(result.Declarations)
	collectAndDeclareRecordTypes(params, returnSort, returnType, coreBody, contracts, ctx, result)
	// A helper called by its signature alone (opaque, or by its contract)
	// needs the records that signature names: an anonymous {left, runs}
	// result was never declared, and the closure check skipped the caller.
	for _, def := range calleeDefs {
		if def.Contract == nil {
			continue
		}
		for _, p := range def.Contract.Params {
			collectRecordType(p.Type, ctx, result)
		}
		if len(opts) > 0 {
			collectRecordType(opts[0].SurfaceReturnTypes[def.Name], ctx, result)
		}
	}
	recordDecls := append([]string(nil), result.Declarations[firstRecordDecl:]...)
	result.Declarations = result.Declarations[:firstRecordDecl]

	// Step 0.5 + Step 1: Declare inline record types and ADT types.
	// Use multi-pass to handle dependencies: declarations are only emitted when
	// all sort references they contain are already declared or primitive.
	// This prevents cascading errors from recursive ADTs (e.g., Block → Record_blocks_kind → Block).
	{
		// Collect all pending declarations
		pending := append([]pendingDecl(nil), aliasDecls...)
		for _, decl := range recordDecls {
			sortName := ExtractSortNameFromDecl(decl)
			delete(ctx.DeclaredTypes, sortName) // declared by the pass, in order
			pending = append(pending, pendingDecl{sortName: sortName, decl: decl})
		}

		// Add extra declarations (inline record types from ADT constructor fields)
		if len(opts) > 0 {
			for _, decl := range opts[0].ExtraDeclarations {
				sortName := ExtractSortNameFromDecl(decl)
				if sortName != "" && ctx.DeclaredTypes[sortName] {
					continue
				}
				pending = append(pending, pendingDecl{sortName: sortName, decl: decl})
			}
		}

		// Add ADT type declarations.
		// Iterate in sorted name order, NOT Go map order: mutually independent ADTs are
		// emitted in `pending` order, so a bare `range` makes the generated SMT-LIB differ
		// between runs on identical input — a direct A1 (Determinism) violation. Mirrors the
		// alias pass above.
		adtNames := make([]string, 0, len(adtTypes))
		for typeName := range adtTypes {
			adtNames = append(adtNames, typeName)
		}
		sort.Strings(adtNames)
		var batchNewtypes []string // monomorphic ADTs this batch declares: newtype candidates
		for _, typeName := range adtNames {
			if !ctx.DeclaredTypes[typeName] {
				var binders []string
				if len(opts) > 0 {
					binders = opts[0].ADTTypeParams[typeName]
				}
				decl := DeclareParametricDatatype(typeName, binders, adtTypes[typeName])
				pending = append(pending, pendingDecl{sortName: typeName, decl: decl})
				if len(binders) == 0 {
					batchNewtypes = append(batchNewtypes, typeName)
				}
			}
		}

		// Multi-pass: emit declarations only when all referenced sorts are declared.
		for {
			progress := false
			var remaining []pendingDecl
			for _, pd := range pending {
				if ctx.DeclaredTypes[pd.sortName] {
					progress = true
					continue // already declared in a previous pass
				}
				if declReferencesUndeclaredSort(pd.decl, ctx) {
					remaining = append(remaining, pd) // defer
					continue
				}
				result.Declarations = append(result.Declarations, pd.decl)
				if pd.sortName != "" {
					ctx.DeclaredTypes[pd.sortName] = true
				}
				progress = true
			}
			if !progress || len(remaining) == 0 {
				break
			}
			pending = remaining
		}
		// If any declarations remain unresolved after multi-pass, we have
		// circular dependencies (mutual recursion). Group them into SCCs and
		// emit each SCC of size > 1 as a single `declare-datatypes` (plural)
		// block — Z3's only supported encoding for mutual recursion.
		// Self-recursive singletons (e.g., a list type) stay in the singular
		// form, which Z3 also accepts.
		if len(pending) > 0 {
			pendingDecls := make([]string, 0, len(pending))
			declBySort := make(map[string]string, len(pending))
			for _, pd := range pending {
				if ctx.DeclaredTypes[pd.sortName] {
					continue
				}
				pendingDecls = append(pendingDecls, pd.decl)
				declBySort[pd.sortName] = pd.decl
			}
			sccs := findSCCs(pendingDecls)
			for _, scc := range sccs {
				if len(scc) > 1 {
					// Mutual recursion — emit plural form.
					group := make([]string, 0, len(scc))
					for _, name := range scc {
						if d, ok := declBySort[name]; ok {
							group = append(group, d)
						}
					}
					result.Declarations = append(result.Declarations, DeclareDatatypesMutual(group))
					for _, name := range scc {
						ctx.DeclaredTypes[name] = true
					}
				} else {
					// Singleton (possibly self-recursive) — singular form is fine.
					name := scc[0]
					if d, ok := declBySort[name]; ok {
						result.Declarations = append(result.Declarations, d)
						ctx.DeclaredTypes[name] = true
					}
				}
			}
		}
		// After the datatypes, which the accessors' bodies name (#2743).
		result.Declarations = append(result.Declarations, newtypeRecordAccessors(batchNewtypes, adtTypes, ctx)...)
	}

	typeDeclEnd := len(result.Declarations) // datatype-sorted uninterpreted functions go here

	// Step 1.5: Add callee define-fun declarations (for cross-function calls)
	for _, def := range calleeDefs {
		result.Declarations = append(result.Declarations, def.SMTLib)
	}

	// Step 1.55: HOF inlining — specialize map/filter/foldl with literal lambdas
	hofDepth := 0
	if len(opts) > 0 {
		hofDepth = opts[0].HOFInlineDepth
	}
	if hofDepth == 0 {
		hofDepth = defaultHOFInlineDepth
	}
	for _, def := range calleeDefs {
		if def.HOFBoundedDepth > result.HOFBoundedDepth {
			result.HOFBoundedDepth = def.HOFBoundedDepth // a callee's specialisation bounds this proof too
		}
	}
	inlineResult := InlineHOFCalls(funcName, body, hofDepth)
	if inlineResult != nil && inlineResult.Unsupported != "" {
		return nil, fmt.Errorf("%w: %s", ErrUnsupportedConstruct, inlineResult.Unsupported)
	}
	if inlineResult != nil {
		body = inlineResult.NewBody
		if len(inlineResult.Specializations) > 0 {
			result.HOFBoundedDepth = hofDepth
		}
		for _, spec := range inlineResult.Specializations {
			registerSpecParamSorts(spec)
			result.Declarations = append(result.Declarations, spec.Declarations...)
			// Register specialized functions as resolved callees so encodeApp recognizes them
			ctx.ResolvedCallees[spec.TopLevelName] = true
		}
	}

	// Step 1.6: Bounded recursion unrolling (if enabled)
	var unrollTopName string
	recursiveDepth := 0
	if len(opts) > 0 {
		recursiveDepth = opts[0].RecursiveDepth
	}
	var induction *InductionPlan
	if len(opts) > 0 {
		induction = opts[0].Induction
	}
	if induction != nil {
		restoreInduction, err := beginInductiveSelf(induction, funcName, meta, params, returnSort, result)
		if err != nil {
			return nil, err
		}
		defer restoreInduction()
	} else if recursiveDepth > 0 && isRecursive(body, funcName) {
		// Recursive calls must meet the function's own requires (induction).
		selfReq, inductive := selfCallRequires(funcName, meta, params, recursiveDepth, result)
		defer selfReq()
		unrollResult, err := UnrollRecursiveFunction(UnrollConfig{
			FuncName:   funcName,
			Params:     params,
			Body:       body,
			ReturnSort: returnSort,
			Depth:      recursiveDepth,
			Inductive:  inductive,
		})
		if err != nil {
			return nil, fmt.Errorf("unrolling recursive function: %w", err)
		}
		result.Declarations = append(result.Declarations, unrollResult.Declarations...)
		unrollTopName = unrollResult.TopLevelName
	}

	activeCallFacts = &callFacts

	// Step 2: Declare symbolic variables for function parameters.
	//
	// Parameter names are prefixed with `$p_` to avoid colliding with record
	// accessor function names. Without the prefix, a parameter named `text`
	// would clash with `(text TableCell) -> String` in Z3's symbol table and
	// the solver would report "ambiguous constant reference 'text'".
	for _, p := range params {
		sort, err := MapType(p.Type)
		if err != nil {
			return nil, fmt.Errorf("cannot encode parameter %q: %w", p.Name, err)
		}
		renamed := ParamRenamePrefix + p.Name
		decl := DeclareConst(renamed, sort)
		result.Declarations = append(result.Declarations, decl)
		ctx.Variables[p.Name] = sort
		activeParamRenames[p.Name] = renamed
	}

	var rootShifts contractShiftChecks

	// Step 3: Assert preconditions
	for _, contract := range meta.Contracts {
		if contract.Kind != core.RequiresKind {
			continue
		}
		if contract.Expr == nil {
			continue
		}
		pred, err := inlineContractHOFs(funcName, "req", contract.Expr, hofDepth, result)
		if err != nil {
			return nil, contractClauseError{"requires", err}
		}
		encoded, err := rootShifts.encode(pred)
		if err != nil {
			return nil, contractClauseError{"requires", err}
		}
		result.Assertions = append(result.Assertions, Assert(encoded))
	}
	requiresAssertions := append([]string(nil), result.Assertions...)

	// Step 4: Encode function body and bind to "result"
	bodyFactStart := len(callFacts)
	var bodyExpr string
	if unrollTopName != "" {
		// Bounded recursion: call the top-level unrolled function with the
		// renamed (prefixed) parameter symbols. The unroll's own internal
		// define-fun uses bare names as locally bound formal params, but the
		// top-level call must reference the constants we declared above.
		var paramNames []string
		for _, p := range params {
			if renamed, ok := activeParamRenames[p.Name]; ok {
				paramNames = append(paramNames, renamed)
			} else {
				paramNames = append(paramNames, p.Name)
			}
		}
		bodyExpr = functionSymbol(unrollTopName) // a nullary level is a constant, never `(f )`
		if len(paramNames) > 0 {
			bodyExpr = fmt.Sprintf("(%s %s)", bodyExpr, strings.Join(paramNames, " "))
		}
		addDefinitionObligations(unrollTopName, paramNames)
	} else {
		var err error
		// The result sort is determined BEFORE the body is encoded so it can
		// resolve empty list literals in the body, whose element sort is not
		// recoverable from the literal itself (ailang#689).
		bodyExpr, err = encodeExprWithSortHint(body, resultSortFor(params, body, ctx, adtTypes, returnSort))
		if err != nil {
			return nil, fmt.Errorf("cannot encode function body: %w", err)
		}
	}
	result.BodyExpr = bodyExpr
	rootShifts.afterBody(callFacts[bodyFactStart:])

	// Determine result type
	resultSort := resultSortFor(params, body, ctx, adtTypes, returnSort)
	resultDecl := fmt.Sprintf("(define-const result %s %s)", resultSort, bodyExpr)
	result.Declarations = append(result.Declarations, resultDecl)

	// Step 5: Assert negation of the conjunction of all postconditions.
	//
	// Each ensures clause is a separate predicate, but we want Z3 to find a
	// model where AT LEAST ONE clause fails. Asserting `(not P_i)` per clause
	// asks Z3 for a model where ALL clauses fail simultaneously, which is
	// strictly stronger and silently misses real violations. Combine them
	// into one `(assert (not (and P_1 ... P_n)))`.
	var ensuresExprs []string
	for _, contract := range meta.Contracts {
		if contract.Kind != core.EnsuresKind {
			continue
		}
		if contract.Expr == nil {
			continue
		}
		pred, err := inlineContractHOFs(funcName, "ens", contract.Expr, hofDepth, result)
		if err != nil {
			return nil, contractClauseError{"ensures", err}
		}
		// In an ensures, `result` is the return value even when a parameter
		// is named result (the checker types it so): its $p_ rename made
		// docparse's formatResult apply str.len to the parameter, a Z3 ERROR.
		restore := withoutParameterRenames([]string{"result"})
		encoded, err := rootShifts.encode(pred)
		restore()
		if err != nil {
			return nil, contractClauseError{"ensures", err}
		}
		ensuresExprs = append(ensuresExprs, encoded)
	}
	if floor := countdownFloor(induction, params); floor != "" {
		ensuresExprs = append(ensuresExprs, floor)
	}
	switch len(ensuresExprs) {
	case 0:
		// No postconditions — nothing to assert.
	case 1:
		result.Assertions = append(result.Assertions, AssertNot(ensuresExprs[0]))
	default:
		conj := fmt.Sprintf("(and %s)", strings.Join(ensuresExprs, " "))
		result.Assertions = append(result.Assertions, AssertNot(conj))
	}

	// Callee preconditions are assumed in the postcondition query and checked
	// in one obligation query per callee (codegen_obligations.go).
	callees := obligationCallees(callFacts)
	for _, fact := range callFacts {
		result.Assertions = append(result.Assertions, Assert(bindPostconditionAssumptions(fact, callees)))
	}
	if err := leakedObligation(result.Declarations); err != nil {
		return nil, err
	}

	// Step 5.5: Validate declarations — check for forward references to undeclared sorts.
	// If any declaration references a sort that's not primitive and not declared,
	// return ErrUnresolvableTypes so the caller can skip this function gracefully
	// instead of sending broken SMT-LIB to Z3.
	if err := validateDeclarations(result.Declarations, ctx); err != nil {
		return nil, err
	}

	front, afterTypes, err := placeUninterpretedDeclarations(ctx.DeclaredTypes)
	if err != nil {
		return nil, err
	}
	result.Declarations = append(append(append([]string(nil), result.Declarations[:typeDeclEnd]...), afterTypes...), result.Declarations[typeDeclEnd:]...)

	// Step 6: Build complete SMT-LIB program
	var lines []string
	lines = append(lines, fmt.Sprintf("; Verification of %s", funcName))
	lines = append(lines, "(set-logic ALL)")
	lines = append(lines, "")
	result.OpaqueHelpers = referencedOpaqueHelpers(result.OpaqueHelpers, result.Declarations, result.Assertions)
	result.Uninterpreted = append(usedUninterpreted(), opaqueSymbols(result.OpaqueHelpers)...)
	lines = append(lines, front...) // before any use, including callee define-funs
	lines = append(lines, result.Declarations...)
	lines = append(lines, "")
	preamble := len(lines) // header and declarations, shared by the obligation queries
	result.contractShiftObligations = rootShifts.build(lines, result)
	lines = append(lines, result.Assertions...)
	lines = append(lines, "")
	lines = append(lines, CheckSat())
	lines = append(lines, GetModel(), GetResultValue())

	result.SMTLib = strings.Join(lines, "\n")
	result.UncheckedObligations = sortedKeys(bounded)
	for _, g := range callees {
		q := append(append([]string(nil), lines[:preamble]...), requiresAssertions...)
		q = append(q, obligationAssertions(callFacts, callees, g)...)
		q = append(q, "", CheckSat(), GetModel(), GetResultValue())
		result.Obligations = append(result.Obligations, CallObligation{Callee: g, SMTLib: strings.Join(q, "\n"), DependsOnUninterpreted: obligationDependsOn(callFacts, g, result.Uninterpreted)})
	}
	return result, nil
}

// ExtractSortNameFromDecl extracts the sort name from a "(declare-datatype SortName ...)" string.
// Exported so cmd/ailang/verify.go can filter ExtraDeclarations per-function.
func ExtractSortNameFromDecl(decl string) string {
	const prefix = "(declare-datatype "
	if !strings.HasPrefix(decl, prefix) {
		return ""
	}
	rest := decl[len(prefix):]
	idx := strings.IndexByte(rest, ' ')
	if idx < 0 {
		return ""
	}
	return rest[:idx]
}

// declReferencesUndeclaredSort checks if a single declare-datatype declaration
// references any sort that is not yet declared in the context.
func declReferencesUndeclaredSort(decl string, ctx *SMTContext) bool {
	if !strings.HasPrefix(decl, "(declare-datatype ") {
		return false
	}
	name, body := splitDeclareDatatype(decl)
	return datatypeUndeclaredSort(body, map[string]bool{name: true}, ctx.DeclaredTypes) != ""
}

// sortRefPattern matches sort names referenced inside SMT-LIB declarations.
// Captures sort names from (Seq SortName), (define-const result SortName ...),
// and (fieldName SortName) patterns.
var sortRefPattern = strutil.NewLazyRegexp(`\b([A-Z][A-Za-z_0-9]*)\b`)

// primitiveSorts are Z3 built-in sorts that don't need declaration.
var primitiveSorts = map[string]bool{
	"Int": true, "Bool": true, "String": true, "Real": true,
	"Seq": true, "ALL": true, "Array": true,
}

// contractHOFCounter keeps contract specialisation names unique within one
// EncodeFunction (several clauses may each contain a map/any call).
var contractHOFCounter int

// inlineContractHOFs specialises literal-lambda HOF calls in a contract
// predicate exactly as in a body (`ensures { any(\r. r.ok, result) }`), adding
// their chains to result.Declarations. Sound in both positions: a bounded chain
// in `ensures` makes any model inconclusive (HOFBoundedDepth), and in `requires`
// its free frontier only weakens the assumption.
func inlineContractHOFs(funcName, kind string, pred core.CoreExpr, depth int, result *EncodeResult) (core.CoreExpr, error) {
	contractHOFCounter++
	defer obligationsOff()()
	// In BV64, shifts inside these specialized predicate evaluators must
	// use the same path checks as direct predicate expressions.
	rootShiftObligationsOn = currentIntEncoding() == encodeBV64
	r := InlineHOFCalls(fmt.Sprintf("%s_%s%d", funcName, kind, contractHOFCounter), pred, depth)
	if r == nil {
		return pred, nil
	}
	if r.Unsupported != "" {
		if bitwiseApplicationFailure(r.encodingFailure) {
			return nil, r.encodingFailure
		}
		return nil, fmt.Errorf("%w: %s", ErrUnsupportedConstruct, r.Unsupported)
	}
	for _, spec := range r.Specializations {
		registerSpecParamSorts(spec)
		result.Declarations = append(result.Declarations, spec.Declarations...)
		if activeResolvedCallees != nil {
			activeResolvedCallees[spec.TopLevelName] = true
		}
	}
	if len(r.Specializations) > 0 && depth > result.HOFBoundedDepth {
		result.HOFBoundedDepth = depth
	}
	return r.NewBody, nil
}
