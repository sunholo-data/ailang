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
	if coreProg == nil || surfaceAST == nil || maxInputs <= 0 {
		return nil, "invalid verification inputs"
	}
	meta := coreProg.Meta[funcName]
	if meta == nil {
		return nil, fmt.Sprintf("function %s metadata not found", funcName)
	}
	body := FindFunctionBody(coreProg, funcName)
	if body == nil {
		return nil, fmt.Sprintf("function %s body not found", funcName)
	}

	defer func() { activeRecordNameConflicts = nil }()
	coreProg, modules, problem := qualifyModules(coreProg, surfaceAST, modules)
	if problem != "" {
		return nil, problem
	}
	meta = coreProg.Meta[funcName] // the qualified copies, not the originals
	body = FindFunctionBody(coreProg, funcName)
	env := newVerifyEnv(coreProg, surfaceAST, modules, opts)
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

	encResult, err := EncodeFunction(funcName, params, trivialBody, "Bool", &reqMeta, funcADTTypes, funcEncOpts)
	if err != nil {
		return nil, fmt.Sprintf("could not encode requires for Z3 input search: %v", err)
	}

	script := encResult.SMTLib
	if encResult.intEncoding != encodeBV64 {
		var bounds []string
		for _, p := range params {
			if sortName, err := MapType(p.Type); err == nil && sortName == "Int" {
				bounds = append(bounds, Assert(in64(ParamRenamePrefix+p.Name)))
			}
		}
		if len(bounds) > 0 {
			if idx := strings.LastIndex(script, CheckSat()); idx >= 0 {
				script = script[:idx] + strings.Join(bounds, "\n") + "\n" + script[idx:]
			}
		}
	}

	totalBudget := opts.Timeout
	if totalBudget <= 0 {
		totalBudget = 5 * time.Second
	}
	perQuery := totalBudget
	if perQuery > 2*time.Second {
		perQuery = 2 * time.Second
	}
	deadline := time.Now().Add(totalBudget)

	var results [][]WitnessArg
	for attempt := 0; attempt < maxInputs; attempt++ {
		if time.Now().After(deadline) {
			if len(results) == 0 {
				return nil, "Z3 input search timed out"
			}
			break
		}
		sr, err := Solve(script, SolverConfig{Timeout: perQuery})
		if err != nil {
			if len(results) == 0 {
				return nil, fmt.Sprintf("Z3 input search error: %v", err)
			}
			break
		}
		switch sr.Status {
		case StatusVerified:
			// unsat: no (more) models satisfy requires.
			if len(results) == 0 {
				return nil, "requires is unsatisfiable"
			}
			return results, ""
		case StatusCounterexample:
			// sat: Z3 produced a model satisfying requires.
			args, err := witnessArgs(params, sr.Model, encResult.SMTLib)
			if err != nil {
				if len(results) == 0 {
					return nil, fmt.Sprintf("Z3 model could not be converted to runtime input: %v", err)
				}
				return results, ""
			}
			results = append(results, args)
			if len(params) == 0 {
				return results, ""
			}
			block := modelBlockingClause(params, sr.Model)
			if block == "" {
				return results, ""
			}
			idx := strings.LastIndex(script, CheckSat())
			if idx < 0 {
				return results, ""
			}
			script = script[:idx] + block + "\n" + script[idx:]
		default:
			if len(results) == 0 {
				return nil, fmt.Sprintf("Z3 could not find a satisfying input (%s)", sr.Status)
			}
			return results, ""
		}
	}
	return results, ""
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
