package smt

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/sunholo-data/ailang/internal/ast"
	"github.com/sunholo-data/ailang/internal/core"
	"github.com/sunholo-data/ailang/internal/types"
)

// newVerifyEnv builds the per-program verification environment shared by
// Verify and SatisfyingInputs so both resolve types, aliases, and imported
// modules identically.
func newVerifyEnv(coreProg *core.Program, surfaceAST *ast.File, modules map[string]VerifyModule, opts VerifyOptions) *verifyEnv {
	vt := extractVerifyTypes(surfaceAST, modules)
	owner := surfaceAST.Path
	if surfaceAST.Module != nil {
		owner = surfaceAST.Module.Path
	}
	adtTypes, adtParams := vt.adts, vt.params // addTupleDatatypes extends vt.adts in place
	adtRecordDecls, recordAliases := vt.recordDecls, vt.aliases
	tupleShadowed := addTupleDatatypes(adtTypes, adtParams)

	surfaceFuncs := make(map[string]*ast.FuncDecl)
	for _, f := range surfaceAST.Funcs {
		surfaceFuncs[f.Name] = resolveFuncDeclAliases(f, vt.astAliases)
	}

	declarations := make(map[*core.DeclMeta]*ast.FuncDecl)
	for name, fd := range surfaceFuncs {
		if meta := coreProg.Meta[name]; meta != nil {
			declarations[meta] = fd
		}
	}

	allSurfaceParams := make(map[string][]FunctionParam)
	allSurfaceReturnSorts := make(map[string]string)
	for funcName, fd := range surfaceFuncs {
		allSurfaceParams[funcName] = SurfaceFunctionParams(fd)
		if fd.ReturnType != nil {
			allSurfaceReturnSorts[funcName] = ASTTypeToSMTSort(fd.ReturnType)
		}
	}

	modulePaths := make([]string, 0, len(modules))
	for modPath := range modules {
		modulePaths = append(modulePaths, modPath)
	}
	sort.Strings(modulePaths)
	importedPrograms := make(map[string]*core.Program)
	for _, modPath := range modulePaths {
		mod := modules[modPath]
		if mod.Core != nil {
			importedPrograms[modPath] = mod.Core
			if mod.File != nil {
				for _, fd := range mod.File.Funcs {
					if meta := mod.Core.Meta[fd.Name]; meta != nil {
						declarations[meta] = resolveFuncDeclAliases(fd, vt.astAliases)
					}
				}
			}
		}
		if mod.File != nil {
			for _, fd := range mod.File.Funcs {
				if _, exists := allSurfaceParams[fd.Name]; exists {
					continue
				}
				resolvedFD := resolveFuncDeclAliases(fd, vt.astAliases)
				allSurfaceParams[fd.Name] = SurfaceFunctionParams(resolvedFD)
				if resolvedFD.ReturnType != nil {
					allSurfaceReturnSorts[fd.Name] = ASTTypeToSMTSort(resolvedFD.ReturnType)
				}
			}
		}
	}

	importedTI := make(map[string]types.CoreTypeInfo)
	for path, mod := range modules {
		importedTI[path] = mod.CoreTI
	}
	encOpts := EncodeFunctionOpts{
		CoreTI:              opts.CoreTI,
		ImportedCoreTI:      importedTI,
		ADTTypeParams:       adtParams,
		SurfaceDeclarations: declarations,
		Program:             coreProg,
		SurfaceParams:       allSurfaceParams,
		SurfaceReturnSorts:  allSurfaceReturnSorts,
		ExtraDeclarations:   adtRecordDecls,
		RecordTypeAliases:   recordAliases,
		ImportedPrograms:    importedPrograms,
	}

	calleeASTFuncs := make(map[string]*ast.FuncDecl)
	for name, fd := range surfaceFuncs {
		calleeASTFuncs[name] = fd
	}
	allTypeFiles := []*ast.File{surfaceAST}
	for _, modPath := range modulePaths {
		mod := modules[modPath]
		if mod.File == nil {
			continue
		}
		allTypeFiles = append(allTypeFiles, mod.File)
		for _, fd := range mod.File.Funcs {
			if _, exists := calleeASTFuncs[fd.Name]; !exists {
				calleeASTFuncs[fd.Name] = resolveFuncDeclAliases(fd, vt.astAliases)
			}
		}
	}
	declarableADTs := CollectDeclarableTypes(allTypeFiles)
	encOpts.UnencodableSignatures = UnencodableSignatures(calleeASTFuncs, declarableADTs)
	encOpts.SurfaceReturnTypes = SurfaceReturnTypes(calleeASTFuncs)

	return &verifyEnv{
		prog: coreProg, imported: importedPrograms, surfaceFuncs: surfaceFuncs,
		calleeASTFuncs: calleeASTFuncs, declarable: declarableADTs, owner: owner,
		opts: opts, encOpts: encOpts, vt: vt, tupleShadowed: tupleShadowed,
	}
}

// InputSearchStatus classifies the outcome of searching for inputs that
// satisfy a function's requires clauses (optionally conjoined with extra
// SMT-LIB assertions).
type InputSearchStatus int

const (
	// InputSearchFound means the solver found at least one satisfying model
	// (and, when MaxInputs > 0, converted at least one model to runtime inputs).
	InputSearchFound InputSearchStatus = iota
	// InputSearchUnsat means the solver's model has no input satisfying the
	// requires clauses (and any extra assertions). With no extra assertions,
	// this is the single typed definition of a vacuous proof.
	InputSearchUnsat
	// InputSearchUndecided means the solver returned unknown, timed out, or
	// produced a model that could not be converted to runtime inputs.
	InputSearchUndecided
	// InputSearchError means inputs were invalid, encoding failed, or invoking
	// the solver failed.
	InputSearchError
)

// InputSearchOptions configures a solver search over a function's requires
// clauses.
type InputSearchOptions struct {
	// MaxInputs is the maximum number of distinct concrete runtime inputs to
	// extract. 0 checks satisfiability only (one solver query, no runtime
	// model conversion), used for vacuity detection.
	MaxInputs int
	// ExtraAssertions are additional SMT-LIB assertions inserted before
	// (check-sat) (e.g. gap, two-answer, or outside-requires conditions).
	ExtraAssertions []string
}

// InputSearchResult is the typed outcome of SearchRequiresInputs. Both
// `ailang verify --exercise` and Verify's vacuous-proof caveat read this type
// so there is one definition of "covers nothing".
type InputSearchResult struct {
	Status  InputSearchStatus
	Inputs  [][]WitnessArg
	Reason  string // human-readable detail when Status != InputSearchFound
	Cached  bool   // true when every solver query executed hit the local verify cache
	Queried bool   // true when at least one solver query executed
}

// SearchRequiresInputs searches Z3 for concrete inputs (or satisfiability when
// searchOpts.MaxInputs == 0) satisfying funcName's requires clauses bounded to
// int64 for Int parameters, plus any ExtraAssertions.
func SearchRequiresInputs(
	coreProg *core.Program,
	surfaceAST *ast.File,
	modules map[string]VerifyModule,
	opts VerifyOptions,
	funcName string,
	searchOpts InputSearchOptions,
) InputSearchResult {
	if coreProg == nil || surfaceAST == nil || searchOpts.MaxInputs < 0 {
		return InputSearchResult{Status: InputSearchError, Reason: "invalid verification inputs"}
	}
	meta := coreProg.Meta[funcName]
	if meta == nil {
		return InputSearchResult{Status: InputSearchError, Reason: fmt.Sprintf("function %s metadata not found", funcName)}
	}
	body := FindFunctionBody(coreProg, funcName)
	if body == nil {
		return InputSearchResult{Status: InputSearchError, Reason: fmt.Sprintf("function %s body not found", funcName)}
	}

	defer func() { activeRecordNameConflicts = nil }()
	env := newVerifyEnv(coreProg, surfaceAST, modules, opts)
	return env.searchRequiresInputs(funcName, meta, body, searchOpts)
}

// SatisfyingInputs asks Z3 for up to maxInputs distinct concrete inputs that
// satisfy funcName's requires clauses (bounded to int64 for Int parameters so
// every value can be passed to the AILANG runtime). Used by `ailang verify
// --exercise` when random generators cannot hit a narrow requires predicate.
//
// Returns the converted inputs and a non-empty reason when no inputs could be
// produced (e.g. "requires is unsatisfiable").
func SatisfyingInputs(
	coreProg *core.Program,
	surfaceAST *ast.File,
	modules map[string]VerifyModule,
	opts VerifyOptions,
	funcName string,
	maxInputs int,
) ([][]WitnessArg, string) {
	if maxInputs <= 0 {
		return nil, "invalid verification inputs"
	}
	res := SearchRequiresInputs(coreProg, surfaceAST, modules, opts, funcName, InputSearchOptions{MaxInputs: maxInputs})
	if len(res.Inputs) > 0 {
		return res.Inputs, ""
	}
	return nil, res.Reason
}

func (env *verifyEnv) searchRequiresInputs(
	funcName string,
	meta *core.DeclMeta,
	body core.CoreExpr,
	searchOpts InputSearchOptions,
) InputSearchResult {
	params, _ := UnwrapLambdaParams(funcName, env.surfaceFuncs, body)

	// Build a requires-only contract list and a trivial Bool body so Z3 solves
	// ONLY for parameter assignments that satisfy requires (without negating
	// ensures or unrolling the function body).
	var reqContracts []*core.Contract
	var extraRoots []core.CoreExpr
	for _, c := range meta.Contracts {
		if c != nil && c.Kind == core.RequiresKind {
			reqContracts = append(reqContracts, c)
			if c.Expr != nil {
				extraRoots = append(extraRoots, c.Expr)
			}
		}
	}
	reqMeta := *meta
	reqMeta.Contracts = reqContracts
	trivialBody := &core.Lit{Kind: core.BoolLit, Value: true}

	for _, root := range append([]core.CoreExpr(nil), extraRoots...) {
		for _, callee := range CollectCalleeNames(root, funcName, env.prog, env.imported) {
			calleeBody, _ := findFuncBodyInAnyProg(callee, env.prog, env.imported)
			extraRoots = append(extraRoots, calleeBody)
		}
	}

	_, rejections := IsSMTEncodable(funcName, &reqMeta, trivialBody, env.surfaceFuncs[funcName])
	mode := bodyBV64Mode(rejections)

	funcEncOpts := env.encOpts
	funcEncOpts.ReturnType = &types.TCon{Name: "bool"}
	funcEncOpts.intEncoding = mode
	funcEncOpts.Body = trivialBody
	funcEncOpts.Contracts = reqContracts
	funcEncOpts.RecursiveDepth = 0

	funcADTTypes, funcAliases, funcExtraDecls :=
		FilterSMTInputsForFunction(params, "Bool", trivialBody, env.vt.adts, env.vt.aliases, env.vt.recordDecls, extraRoots...)
	funcEncOpts.RecordTypeAliases = funcAliases
	funcEncOpts.ExtraDeclarations = funcExtraDecls

	encResult, err := encodeGoal(funcName, params, trivialBody, "Bool", &reqMeta, funcADTTypes, funcEncOpts)
	if err != nil {
		return InputSearchResult{
			Status: InputSearchError,
			Reason: fmt.Sprintf("could not encode requires for Z3 input search: %v", err),
		}
	}

	script := encResult.SMTLib
	var injected []string
	if encResult.intEncoding != encodeBV64 {
		for _, p := range params {
			if sortName, err := MapType(p.Type); err == nil && sortName == "Int" {
				injected = append(injected, Assert(in64(ParamRenamePrefix+p.Name)))
			}
		}
	}
	injected = append(injected, searchOpts.ExtraAssertions...)
	if len(injected) > 0 {
		if idx := strings.LastIndex(script, CheckSat()); idx >= 0 {
			script = script[:idx] + strings.Join(injected, "\n") + "\n" + script[idx:]
		}
	}

	totalBudget := env.opts.Timeout
	if totalBudget <= 0 {
		totalBudget = 5 * time.Second
	}
	perQuery := totalBudget
	if perQuery > 2*time.Second {
		perQuery = 2 * time.Second
	}
	deadline := time.Now().Add(totalBudget)

	attempts := searchOpts.MaxInputs
	if attempts == 0 {
		attempts = 1
	}

	var results [][]WitnessArg
	allCached := true
	queried := false
	for attempt := 0; attempt < attempts; attempt++ {
		if time.Now().After(deadline) {
			if len(results) == 0 {
				return InputSearchResult{
					Status:  InputSearchUndecided,
					Reason:  "Z3 input search timed out",
					Cached:  allCached,
					Queried: queried,
				}
			}
			break
		}
		sr, err := solveChecked(script, SolverConfig{Timeout: perQuery})
		queried = true
		if err != nil {
			allCached = false
			if len(results) == 0 {
				return InputSearchResult{
					Status:  InputSearchError,
					Reason:  fmt.Sprintf("Z3 input search error: %v", err),
					Cached:  false,
					Queried: true,
				}
			}
			break
		}
		allCached = allCached && sr.Cached
		switch sr.Status {
		case StatusVerified:
			// unsat: no (more) models satisfy requires (+ extra assertions).
			if len(results) == 0 {
				return InputSearchResult{
					Status:  InputSearchUnsat,
					Reason:  "requires is unsatisfiable",
					Cached:  allCached,
					Queried: true,
				}
			}
			return InputSearchResult{
				Status:  InputSearchFound,
				Inputs:  results,
				Cached:  allCached,
				Queried: true,
			}
		case StatusCounterexample:
			// sat: Z3 produced a model satisfying requires (+ extra assertions).
			if searchOpts.MaxInputs == 0 {
				return InputSearchResult{
					Status:  InputSearchFound,
					Cached:  allCached,
					Queried: true,
				}
			}
			args, err := witnessArgs(params, sr.Model, encResult.SMTLib)
			if err != nil {
				if len(results) == 0 {
					return InputSearchResult{
						Status:  InputSearchUndecided,
						Reason:  fmt.Sprintf("Z3 model could not be converted to runtime input: %v", err),
						Cached:  allCached,
						Queried: true,
					}
				}
				return InputSearchResult{
					Status:  InputSearchFound,
					Inputs:  results,
					Cached:  allCached,
					Queried: true,
				}
			}
			results = append(results, args)
			if len(params) == 0 {
				return InputSearchResult{
					Status:  InputSearchFound,
					Inputs:  results,
					Cached:  allCached,
					Queried: true,
				}
			}
			block := modelBlockingClause(params, sr.Model)
			if block == "" {
				return InputSearchResult{
					Status:  InputSearchFound,
					Inputs:  results,
					Cached:  allCached,
					Queried: true,
				}
			}
			idx := strings.LastIndex(script, CheckSat())
			if idx < 0 {
				return InputSearchResult{
					Status:  InputSearchFound,
					Inputs:  results,
					Cached:  allCached,
					Queried: true,
				}
			}
			script = script[:idx] + block + "\n" + script[idx:]
		default:
			if len(results) == 0 {
				return InputSearchResult{
					Status:  InputSearchUndecided,
					Reason:  fmt.Sprintf("Z3 could not find a satisfying input (%s)", sr.Status),
					Cached:  allCached,
					Queried: true,
				}
			}
			return InputSearchResult{
				Status:  InputSearchFound,
				Inputs:  results,
				Cached:  allCached,
				Queried: true,
			}
		}
	}
	return InputSearchResult{
		Status:  InputSearchFound,
		Inputs:  results,
		Cached:  allCached,
		Queried: queried,
	}
}

// modelBlockingClause builds an SMT-LIB assertion excluding the exact
// parameter assignment in model so the next (check-sat) finds a distinct input.
func modelBlockingClause(params []FunctionParam, model []ModelBinding) string {
	byName := make(map[string]ModelBinding, len(model))
	for _, b := range model {
		byName[b.Name] = b
	}
	var eqs []string
	for _, p := range params {
		sym := ParamRenamePrefix + p.Name
		b, ok := byName[sym]
		if !ok || b.Term == nil {
			return ""
		}
		term := expandModelLets(b.Term, nil)
		if term == nil {
			return ""
		}
		eqs = append(eqs, fmt.Sprintf("(= %s %s)", sym, term.String()))
	}
	switch len(eqs) {
	case 0:
		return ""
	case 1:
		return fmt.Sprintf("(assert (not %s))", eqs[0])
	default:
		return fmt.Sprintf("(assert (not (and %s)))", strings.Join(eqs, " "))
	}
}
