// Package compiler lowers Statement IR (internal/gen/stmt) into bytecode
// images runnable by the register VM (internal/vm).
//
// Per M-BYTECODE-VM §10 Phase 2C, this package:
//   - reads from internal/gen/stmt (read-only)
//   - writes to internal/bytecode (mutates the image)
//   - does NOT import internal/vm, internal/eval, internal/core, internal/lower
//
// The compiler is intentionally dumb: a single linear pass per function with
// a bump-style register allocator. No SSA, no graph coloring, no liveness
// intervals, no spilling. A function that does not fit the registers or operands
// of an instruction is compiled again in the wide form (limit.go, wide.go).
//
// Milestone scope:
//
//	M1 (this file)  : skeleton, literals, arithmetic, locals
//	M2              : control flow, comparisons, short-circuit
//	M3              : calls, recursion, TCO
//	M4              : lambdas, closures, free-variable analysis
//	M5              : collections, ADTs, pattern matching
//	M6              : builtins + golden parity gate
package compiler

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"sort"

	"github.com/sunholo-data/ailang/internal/bytecode"
	"github.com/sunholo-data/ailang/internal/gen/stmt"
)

// Compile lowers a Statement IR program into a bytecode image. The first
// exported function in prog.FuncDecls is set as the entry point if any
// function is exported; otherwise the first function is used.
//
// On success, the returned image has been validated via BytecodeImage.Validate().
// A validation failure is treated as a compiler bug and surfaces as an error.
func Compile(prog *stmt.Program) (*bytecode.BytecodeImage, error) {
	return compile(prog, nil)
}

// NotCompiled is the EvalReason of a function CompileReachable left out.
const NotCompiled = "not compiled: the program does not reach it"

// CompileReachable is Compile for a program that starts at the roots, which are
// canonical names ("module/path.name", or the bare name in a single-module
// program): its entry function and its top-level values. It compiles only the
// functions that the roots reach through compiled code: those
// are all the VM can call, because bytecode names another function only through
// NestedProtos, and a function on the evaluator calls the rest there.
//
// What the VM runs is the same as with Compile. Every other function keeps its
// prototype, at the same index, as an evaluator-only stub with the reason
// NotCompiled. A root that is not in the program is ignored.
func CompileReachable(prog *stmt.Program, roots ...string) (*bytecode.BytecodeImage, error) {
	return compile(prog, append([]string{}, roots...))
}

// compile compiles the functions roots reach, or all of them if roots is nil.
func compile(prog *stmt.Program, roots []string) (*bytecode.BytecodeImage, error) {
	if prog == nil {
		return nil, fmt.Errorf("compiler: nil program")
	}

	img := bytecode.NewImage()

	// Phase 0: register type declarations. ADT tags get source-order ordinals
	// keyed by (module, name) so two modules declaring same-named ADTs never
	// overwrite each other (#2260). Record types record their
	// alphabetically-sorted field list.
	recordTypes := make(map[string]recordTypeInfo)
	adtTypes := make(map[string]adtTypeInfo)
	adtBare := make(map[string]adtTypeInfo)
	adtHasQualified := make(map[string]bool)
	aliases := map[string]string{} // alias name → named target type
	for _, td := range prog.TypeDecls {
		switch k := td.Kind.(type) {
		case stmt.ADTDecl:
			info := adtTypeInfo{
				tagOrdinal: make(map[string]int, len(k.Variants)),
				tagFields:  make(map[string]int, len(k.Variants)),
			}
			ctors := make([]string, len(k.Variants))
			for i, v := range k.Variants {
				info.tagOrdinal[v.Tag] = i
				info.tagFields[v.Tag] = len(v.Fields)
				ctors[i] = v.Tag
			}
			info.typ = bytecode.NewADTType(td.Module, td.Name, ctors...)
			img.AddADTType(info.typ)
			adtTypes[adtKey(td.Module, td.Name)] = info
			if td.Module != "" {
				adtHasQualified[td.Name] = true
			}
			if _, exists := adtBare[td.Name]; exists {
				adtBare[td.Name] = adtTypeInfo{ambiguous: true}
			} else {
				adtBare[td.Name] = info
			}
		case stmt.RecordDecl:
			names := make([]string, len(k.Fields))
			for i, f := range k.Fields {
				names[i] = f.Name
			}
			sortedNames := append([]string(nil), names...)
			sort.Strings(sortedNames)
			registerRecordType(recordTypes, td.Name, sortedNames)
		case stmt.TypeAliasDecl:
			if nt, ok := k.Target.(stmt.NamedType); ok {
				aliases[td.Name] = nt.Name
			}
		}
	}
	resolveRecordAliases(recordTypes, aliases)

	// Phase 1: register every function so calls (M3) can resolve forward refs.
	//
	// funcIdx is keyed by the function's *canonical* name:
	//   - bare `Name` for single-module programs (fd.Module == "")
	//   - `Module + "." + Name` for multi-module programs
	//
	// This keying is what allows M-BYTECODE-MULTIMODULE to lower every
	// reachable module's functions into a single bytecode image without
	// bare-name collisions (e.g. two modules that both define `helper`).
	funcIdx := make(map[string]int, len(prog.FuncDecls))
	decls := make(map[string]*stmt.FuncDecl, len(prog.FuncDecls))
	for i := range prog.FuncDecls {
		fd := &prog.FuncDecls[i]
		canonical := canonicalFuncName(fd.Module, fd.Name)
		proto := &bytecode.FuncPrototype{
			Name:  canonical,
			File:  fd.File,
			Line:  fd.Line,
			Frame: frameModeOf(fd.FrameMode),
			Type:  typeOf(fd.Inferred),
		}
		setArity(proto, len(fd.Params))
		idx := img.AddPrototype(proto)
		funcIdx[canonical] = idx
		decls[canonical] = fd
	}
	addContracts(img, prog, funcIdx)
	edges := make(map[int]map[int]bool, len(prog.FuncDecls))

	// Phase 2: compile each function body. Per M-BYTECODE-2D M3, a per-function
	// compile failure does NOT abort the whole image — instead the prototype is
	// marked EvalOnly so the VM dispatches it through the evaluator at call
	// time. Other functions can keep referencing it via OpClosure/NestedProtos.
	//
	// M-BYTECODE-BATCH extends this: if the lower pass caught a panic while
	// producing this FuncDecl (LowerError set), skip compilation entirely and
	// tag the proto EvalOnly with the lower-pass reason, so the bridge
	// dispatches the call to the evaluator transparently.
	compileDecl := func(fd *stmt.FuncDecl) {
		topIdx := funcIdx[canonicalFuncName(fd.Module, fd.Name)]
		proto := img.Prototypes[topIdx]

		if fd.LowerError != "" {
			proto.Frame = nil
			proto.EvalOnly = true
			proto.EvalReason = fd.LowerError
			return
		}

		// Snapshot the prototype-table length so we can roll back any partial
		// child lambda prototypes appended by a failed compile. (Constants are
		// dedup-shared and harmless to leave behind as orphans.)
		protoCheckpoint := len(img.Prototypes)

		// wideFns holds the numbers of the functions in this FuncDecl that did
		// not fit the ordinary form (limit.go). Each retry adds one.
		wideFns := map[int]bool{}
	retry:
		fc := newFuncCompiler(img, proto, funcIdx)
		fc.currentModule = fd.Module
		fc.recordTypes = recordTypes
		fc.adtTypes = adtTypes
		fc.adtBare = adtBare
		fc.adtHasQualified = adtHasQualified
		fc.decls = decls
		fc.edges = map[int]bool{}
		fc.wideFns = wideFns
		compileErr := fc.compile(fd)
		if compileErr == nil {
			compileErr = refusedForTest(img, proto, img.Prototypes[protoCheckpoint:])
		}

		// After a successful compile, run per-proto structural validation on
		// every prototype registered during this FuncDecl's compile — both
		// the top-level proto AND any child lambdas appended to img.Prototypes
		// between protoCheckpoint and the current end.
		//
		// M-BYTECODE-MULTIMODULE M1 uncovered that whole-image Validate() was
		// masking register-allocation bugs in specific stdlib/docparse protos:
		// a single bad proto would fail the entire image. By validating here,
		// we can roll back just this FuncDecl's protos and tag the top-level
		// one EvalOnly, matching the compile-error path.
		//
		// Note: lifted lambdas often live as child NestedProtos, so a parent
		// function with a clean body can still have a buggy child — we must
		// walk the appended range, not just the top-level proto.
		if compileErr == nil {
			if vErr := img.ValidatePrototype(topIdx); vErr != nil {
				compileErr = vErr
			} else {
				for childIdx := protoCheckpoint; childIdx < len(img.Prototypes); childIdx++ {
					if vErr := img.ValidatePrototype(childIdx); vErr != nil {
						compileErr = vErr
						break
					}
				}
			}
		}

		if compileErr != nil {
			// Roll back any orphan child lambdas the failed compile registered,
			// and any funcIdx key that pointed into the dropped range (the
			// synthetic prelude/builtin prototypes, prelude.go & builtin_values.go):
			// a later function would otherwise resolve that key to whatever reuses
			// the index.
			dropFuncIdxFrom(funcIdx, img.Prototypes[protoCheckpoint:], protoCheckpoint)
			img.Prototypes = img.Prototypes[:protoCheckpoint]
			var limit *limitError
			if errors.As(compileErr, &limit) && !wideFns[limit.fn] {
				wideFns[limit.fn] = true
				clearCode(proto)
				goto retry
			}
			// Reset any partial state on the failed prototype itself and tag
			// it as an evaluator-only stub. Name, NumParams and File stay
			// intact so the bridge can still resolve and call it.
			markEvalOnly(proto, compileErr.Error())
		} else {
			referClauses(proto, fc.edges)
			edges[topIdx] = fc.edges
		}
	}
	if roots == nil {
		for i := range prog.FuncDecls {
			compileDecl(&prog.FuncDecls[i])
		}
	} else {
		compileFrom(img, prog, funcIdx, edges, roots, compileDecl)
	}

	markUncheckable(img)

	// Phase 2b: a native function must not reach an evaluator-only one with
	// a value the bridge cannot carry (bridge_safety.go).
	markBridgeUnsafeCallers(img, prog, funcIdx, edges)

	// Phase 3: pick an entry point. Prefer the first exported function; fall
	// back to the first function. Tests that don't care can ignore EntryPoint.
	entry := -1
	for i := range prog.FuncDecls {
		fd := &prog.FuncDecls[i]
		if fd.Exported {
			entry = funcIdx[canonicalFuncName(fd.Module, fd.Name)]
			break
		}
	}
	if entry == -1 && len(prog.FuncDecls) > 0 {
		fd := &prog.FuncDecls[0]
		entry = funcIdx[canonicalFuncName(fd.Module, fd.Name)]
	}
	if entry >= 0 {
		if err := img.SetEntryPoint(entry); err != nil {
			return nil, fmt.Errorf("compiler: %w", err)
		}
	}

	if err := img.Validate(); err != nil {
		return nil, fmt.Errorf("compiler produced invalid image: %w", err)
	}

	return img, nil
}

// compileFrom calls compileDecl for the roots and for each function that compiled
// code references, once each, and marks the rest NotCompiled.
func compileFrom(img *bytecode.BytecodeImage, prog *stmt.Program, funcIdx map[string]int, edges map[int]map[int]bool, roots []string, compileDecl func(*stmt.FuncDecl)) {
	// Before the first compile, the prototypes are those of prog.FuncDecls in
	// the same order. Later ones belong to the function that made them.
	reached := make([]bool, len(prog.FuncDecls))
	var next []int
	for _, root := range roots {
		if idx, ok := funcIdx[root]; ok && !reached[idx] {
			reached[idx] = true
			next = append(next, idx)
		}
	}
	for len(next) > 0 {
		idx := next[0]
		next = next[1:]
		compileDecl(&prog.FuncDecls[idx])
		for _, callee := range sortedKeys(edges[idx]) {
			if callee < len(reached) && !reached[callee] {
				reached[callee] = true
				next = append(next, callee)
			}
		}
	}
	for idx, ok := range reached {
		if !ok {
			markEvalOnly(img.Prototypes[idx], NotCompiled)
		}
	}
}

// dropFuncIdxFrom deletes every funcIdx key whose prototype was among the
// rolled-back slice (at or past checkpoint). Lazily compiled synthetic
// prototypes (prelude.go, builtin_values.go) are registered in funcIdx under
// proto.Name during a function's compile, so their keys would otherwise dangle
// after a rollback.
func dropFuncIdxFrom(funcIdx map[string]int, dropped []*bytecode.FuncPrototype, checkpoint int) {
	for _, p := range dropped {
		if idx, ok := funcIdx[p.Name]; ok && idx >= checkpoint {
			delete(funcIdx, p.Name)
		}
	}
}

// funcCompiler holds per-function state during a single function's lowering.
type funcCompiler struct {
	img             *bytecode.BytecodeImage
	proto           *bytecode.FuncPrototype
	funcIdx         map[string]int // canonical function name → image prototype index
	regs            *regAlloc
	locals          *scopeStack // named local → register
	recordTypes     map[string]recordTypeInfo
	adtTypes        map[string]adtTypeInfo
	adtBare         map[string]adtTypeInfo
	adtHasQualified map[string]bool

	// currentModule is the module name of the function currently being
	// compiled. Used to canonicalize bare VarRef lookups in funcIdx so that
	// intra-module calls resolve to the right prototype in a multi-module
	// image. Empty string means "single-module program" — bare names are
	// the canonical keys.
	currentModule string

	// currentLine is the source line of the statement currently being
	// compiled. emit() snapshots this into proto.LineInfo for every
	// instruction it appends, so VM runtime errors can report a source
	// location. Zero means "no line info available".
	currentLine int

	// value is set for a top-level value. It computes with one frame, below the
	// calls it makes, so no call may take the place of that frame: the recursion
	// limit is then the evaluator's.
	value bool

	// recGroup is set when this prototype is a member of a local `letrec`
	// group: member name → image prototype index. A reference to a member
	// that no local shadows rebuilds that member's closure from this
	// frame's own captures (recCapRegs), because every member of a group
	// shares one capture list. See letrec.go.
	recGroup   map[string]int
	recCapRegs []uint8

	// recCaptures is the number of those captures.
	recCaptures int

	// decls maps a funcIdx key to its FuncDecl (shared by the whole
	// image). edges collects every image prototype this top-level function
	// references through OpClosure, nested lambdas included; it feeds the
	// bridge-safety pass (bridge_safety.go).
	decls map[string]*stmt.FuncDecl
	edges map[int]bool

	// nested counts the functions inside this top-level function. It numbers
	// their names, which error messages show: a count over the whole image
	// would depend on which other functions were compiled first.
	nested *int

	// number is this function's own count from nested; the top-level function
	// is 0. wideFns, shared by the whole top-level function, holds the numbers
	// that need the wide form, and wide is the state of that form (wide.go), nil
	// in the ordinary one. farJump is set when a jump did not fit.
	number  int
	wideFns map[int]bool
	wide    *wideState
	farJump bool

	// constIdx finds a constant in proto.Constants once there are many.
	constIdx map[int]int
}

// nextNested returns the number of the next function inside fc's.
func (fc *funcCompiler) nextNested() int {
	*fc.nested++
	return *fc.nested
}

// child returns a compiler for a prototype nested inside fc's function (a
// lambda or a letrec member). It shares the image-wide tables, and edges,
// so a reference made from a nested body counts for the enclosing function.
//
// Its number is the last one nextNested gave out, so the prototype's name must
// have been made first.
func (fc *funcCompiler) child(proto *bytecode.FuncPrototype) *funcCompiler {
	inner := newFuncCompiler(fc.img, proto, fc.funcIdx)
	inner.recordTypes = fc.recordTypes
	inner.adtTypes = fc.adtTypes
	inner.adtBare = fc.adtBare
	inner.adtHasQualified = fc.adtHasQualified
	inner.currentModule = fc.currentModule
	inner.currentLine = fc.currentLine
	inner.decls = fc.decls
	inner.edges = fc.edges
	inner.nested = fc.nested
	inner.number = *fc.nested
	inner.wideFns = fc.wideFns
	return inner
}

// canonicalFuncName returns the funcIdx key for a function. Single-module
// programs (Module == "") use the bare name; multi-module programs use
// "module/path.name". This must stay in lockstep with Phase 1 registration,
// classifyCallee (call.go), and the expr.go funcIdx lookups.
func canonicalFuncName(module, name string) string {
	if module == "" {
		return name
	}
	return module + "." + name
}

func newFuncCompiler(img *bytecode.BytecodeImage, proto *bytecode.FuncPrototype, funcIdx map[string]int) *funcCompiler {
	alloc := newRegAlloc()
	return &funcCompiler{
		img:     img,
		proto:   proto,
		funcIdx: funcIdx,
		regs:    alloc,
		locals:  newScopeStack(alloc),
		nested:  new(int),
	}
}

// compile lowers a single FuncDecl into the funcCompiler's prototype.
func (fc *funcCompiler) compile(fd *stmt.FuncDecl) error {
	fc.value = fd.Value
	// Seed source-location info from the FuncDecl. Statements override the
	// line on entry; if a statement has no line of its own, the function's
	// declaration line is the best fallback.
	fc.proto.File = fd.File
	fc.currentLine = fd.Line

	return fc.compileBody(fd.Params, nil, fd.Body, fd.Return)
}

// markDiv records where the next instruction, a / or %, is in the source.
func (fc *funcCompiler) markDiv(pos string) {
	if pos == "" {
		return
	}
	if fc.proto.DivPos == nil {
		fc.proto.DivPos = map[int]string{}
	}
	fc.proto.DivPos[len(fc.proto.Instructions)] = pos
}

// emit appends an instruction to the current prototype. It also pushes the
// current source line into proto.LineInfo so the slot stays in lockstep with
// Instructions (Image.Validate enforces equal lengths).
func (fc *funcCompiler) emit(inst bytecode.Instruction) {
	fc.proto.Instructions = append(fc.proto.Instructions, inst)
	fc.proto.LineInfo = append(fc.proto.LineInfo, fc.currentLine)
}

// addLocalConst registers a Value in the image constant pool and returns the
// LOCAL constant index (suitable for an OpLoadConst Bx). The local table is
// deduplicated against the pool index, so two LitInt(42) in one function
// share a single local entry.
func (fc *funcCompiler) addLocalConst(v bytecode.Value) (uint16, error) {
	idx := fc.localConst(v)
	if idx > math.MaxUint16 {
		return 0, limitErrorf("constant table overflow (%d entries)", idx)
	}
	return uint16(idx), nil
}

// localConst is addLocalConst for an operand of any size. A long table is
// searched through an index: a function may hold a whole data set.
func (fc *funcCompiler) localConst(v bytecode.Value) int {
	const indexed = 64
	poolIdx := fc.img.AddConstant(v)
	n := len(fc.proto.Constants)
	if n < indexed {
		if i := slices.Index(fc.proto.Constants, poolIdx); i >= 0 {
			return i
		}
	} else {
		if fc.constIdx == nil {
			fc.constIdx = make(map[int]int, 2*n)
			for i, c := range fc.proto.Constants {
				fc.constIdx[c] = i
			}
		}
		if i, ok := fc.constIdx[poolIdx]; ok {
			return i
		}
		fc.constIdx[poolIdx] = n
	}
	fc.proto.Constants = append(fc.proto.Constants, poolIdx)
	return n
}
