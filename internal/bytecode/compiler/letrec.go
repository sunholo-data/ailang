package compiler

import (
	"fmt"
	"slices"

	"github.com/sunholo-data/ailang/internal/bytecode"
	"github.com/sunholo-data/ailang/internal/gen/stmt"
)

// Local `letrec` (M-VM-COVERAGE G1).
//
// A local letrec lowers to consecutive stmt.VarDecls that share a non-empty
// RecGroup. Compiling each value as an ordinary lambda is wrong: the value is
// compiled before its own name is a local, so a self reference is not
// captured and falls through to a top-level function of the same name. That
// gave a silent wrong answer (G1b: shadow.ail printed 1000 instead of 10).
//
// The scheme here needs no new opcode. Every member of a group gets its own
// prototype, and all members share ONE capture list: the union of the
// members' free variables, minus the group names. Inside a member body, a
// reference to any member that no local shadows is rebuilt on the spot,
// with OpClosure on that member's prototype and pseudo-MOVEs from this
// frame's own capture registers. Since the capture lists are identical, the
// rebuilt closure is the same value the enclosing scope holds. A self call
// in tail position is therefore an OpTailCall on a closure, which reuses the
// frame like any other tail call.

// compileStmts compiles a statement list with no trailing return expression.
func (fc *funcCompiler) compileStmts(stmts []stmt.Stmt) error {
	_, err := fc.compileStmtsWithRet(stmts, nil)
	return err
}

// compileStmtsWithRet compiles a statement list followed by an optional
// trailing return expression, releasing dead local VarDecl registers back to
// the allocator's free list once their last use in stmts has been compiled.
// It returns the return expression to compile next, which may differ from ret:
// an argument temporary can move out of stmts and into it (fold_args.go).
func (fc *funcCompiler) compileStmtsWithRet(stmts []stmt.Stmt, ret stmt.Expr) (stmt.Expr, error) {
	stmts, ret = foldArgTemps(stmts, ret)
	deadAfter := computeDeadAfter(stmts, ret)
	var declRegs []uint8
	var declValid []bool
	if deadAfter != nil {
		declRegs = make([]uint8, len(stmts))
		declValid = make([]bool, len(stmts))
	}

	releaseAt := func(idx int) {
		if deadAfter == nil {
			return
		}
		for _, declIdx := range deadAfter[idx] {
			if declValid[declIdx] {
				name := stmts[declIdx].(stmt.VarDecl).Name
				fc.locals.releaseScoped(name, declRegs[declIdx])
				declValid[declIdx] = false
			}
		}
	}

	for i := 0; i < len(stmts); i++ {
		d, ok := stmts[i].(stmt.VarDecl)
		if !ok || len(d.RecGroup) == 0 {
			if err := fc.compileStmt(stmts[i]); err != nil {
				return nil, err
			}
			if ok && deadAfter != nil {
				if reg, found := fc.locals.topReg(d.Name); found {
					declRegs[i] = reg
					declValid[i] = true
				}
			}
			releaseAt(i)
			continue
		}
		startIdx := i
		group, err := recGroupAt(stmts, i)
		if err != nil {
			return nil, err
		}
		i += len(group) - 1
		if err := fc.compileRecGroup(group); err != nil {
			return nil, err
		}
		for idx := startIdx; idx <= i; idx++ {
			releaseAt(idx)
		}
	}
	return ret, nil
}

// recGroupAt returns the run of declarations that belong to the letrec group of
// the one at index i.
func recGroupAt(stmts []stmt.Stmt, i int) ([]stmt.VarDecl, error) {
	names := stmts[i].(stmt.VarDecl).RecGroup
	var group []stmt.VarDecl
	for _, s := range stmts[i:] {
		d, ok := s.(stmt.VarDecl)
		if !ok || !slices.Equal(d.RecGroup, names) || len(group) == len(names) {
			break
		}
		group = append(group, d)
	}
	if len(group) != len(names) {
		return nil, fmt.Errorf("compiler: letrec group %v has %d consecutive bindings, want %d", names, len(group), len(names))
	}
	return group, nil
}

// compileRecGroup compiles one local letrec group and binds each member name
// to a closure in the current scope.
func (fc *funcCompiler) compileRecGroup(group []stmt.VarDecl) error {
	prevLine := fc.currentLine
	defer func() { fc.currentLine = prevLine }()
	if group[0].Line > 0 {
		fc.currentLine = group[0].Line
	}

	lams, free, err := recGroupLambdas(group)
	if err != nil {
		return err
	}
	captures, captureSrc, captureTemps, err := fc.resolveCaptures(free)
	if err != nil {
		return err
	}

	// Register every member prototype first, so each body can rebuild any
	// member's closure (mutual recursion).
	members, err := fc.compileRecMembers(group, lams, captures)
	if err != nil {
		return err
	}

	// Materialise each member's closure in the enclosing scope. Members do
	// not read each other's closures at run time (they rebuild them), so the
	// order does not matter.
	dsts := make([]uint8, len(group))
	for i, d := range group {
		dst, err := fc.regs.allocTemp()
		if err != nil {
			return err
		}
		if err := fc.emitClosure(dst, members[d.Name], captures, captureSrc); err != nil {
			return err
		}
		dsts[i] = dst
	}
	fc.freeTemps(captureTemps)
	for i, d := range group {
		fc.locals.bindScoped(d.Name, dsts[i])
	}
	return nil
}

// recGroupLambdas returns the function each member of a group is, and the union
// of their free variables, minus the group names, in a deterministic first-seen
// order.
func recGroupLambdas(group []stmt.VarDecl) (lams []stmt.Lambda, free []string, err error) {
	names := make(map[string]bool, len(group))
	lams = make([]stmt.Lambda, len(group))
	for i, d := range group {
		lam, ok := d.Value.(stmt.Lambda)
		if !ok {
			// The lowering gives any other recursive value a cell (cells.go).
			return nil, nil, fmt.Errorf("compiler: letrec binding %q is not a lambda (%T)", d.Name, d.Value)
		}
		lams[i] = lam
		names[d.Name] = true
	}
	seen := map[string]bool{}
	for _, lam := range lams {
		for _, n := range freeVarsLambda(lam) {
			if !names[n] && !seen[n] {
				seen[n] = true
				free = append(free, n)
			}
		}
	}
	return lams, free, nil
}

// compileRecMembers compiles the functions of a group and returns the image
// index of each by name. The captures are the same for all.
func (fc *funcCompiler) compileRecMembers(group []stmt.VarDecl, lams []stmt.Lambda, captures []string) (map[string]int, error) {
	members := make(map[string]int, len(group))
	inner := make([]*funcCompiler, len(group))
	for i, d := range group {
		line := d.Line
		if line == 0 {
			line = fc.currentLine
		}
		p := &bytecode.FuncPrototype{
			Name:  fmt.Sprintf("%s$letrec$%s$%d", fc.proto.Name, d.Name, fc.nextNested()),
			File:  fc.proto.File,
			Line:  line,
			Frame: frameModeOf(lams[i].FrameMode),
			Type:  typeOf(lams[i].Inferred),
		}
		// Set before any body is compiled: a body may make any member's closure.
		packed := setSignature(p, len(lams[i].Params), len(captures))
		if packed && fc.wide == nil {
			return nil, limitErrorf("a closure with %d parameters and %d captures", len(lams[i].Params), len(captures))
		}
		inner[i] = fc.child(p)
		inner[i].recGroup = members
		inner[i].recCaptures = len(captures)
		members[d.Name] = fc.img.AddPrototype(p)
	}
	for i, d := range group {
		if err := inner[i].compileBody(lams[i].Params, captures, lams[i].Body, lams[i].Return); err != nil {
			return nil, fmt.Errorf("letrec %q: %w", d.Name, err)
		}
	}
	return members, nil
}

// recMember reports whether name refers to a member of the letrec group this
// function belongs to. A local of the same name shadows the member, so the
// caller must check locals first.
func (fc *funcCompiler) recMember(name string) (int, bool) {
	if fc.recGroup == nil {
		return 0, false
	}
	idx, ok := fc.recGroup[name]
	return idx, ok
}

// emitRecClosure writes the closure of group member imageIdx into dst,
// rebuilt from this frame's capture registers.
func (fc *funcCompiler) emitRecClosure(dst uint8, imageIdx int) error {
	if n := len(fc.recCapRegs); packsCaptures(fc.img.Prototypes[imageIdx].Arity(), n) {
		return limitErrorf("a closure with %d captures", n)
	}
	nestedIdx, err := fc.lookupNestedProto(imageIdx)
	if err != nil {
		return err
	}
	fc.emit(bytecode.EncodeABx(bytecode.OpClosure, dst, nestedIdx))
	for _, r := range fc.recCapRegs {
		fc.emit(bytecode.EncodeABC(bytecode.OpMove, 0, r, 0))
	}
	return nil
}

// emitClosure emits OpClosure for imageIdx plus one pseudo-MOVE per capture.
func (fc *funcCompiler) emitClosure(dst uint8, imageIdx int, captures []string, src map[string]uint8) error {
	nestedIdx, err := fc.lookupNestedProto(imageIdx)
	if err != nil {
		return err
	}
	fc.emit(bytecode.EncodeABx(bytecode.OpClosure, dst, nestedIdx))
	for _, name := range captures {
		fc.emit(bytecode.EncodeABC(bytecode.OpMove, 0, src[name], 0))
	}
	return nil
}

// resolveCaptures picks, from a list of free variable names, those the
// current scope can supply as captures, and the register each comes from.
// A local supplies its own register. A letrec group member that no local
// shadows is materialised into a temp first; the temps are returned so the
// caller frees them after emitting the closure. Any other name is left to
// the inner body to resolve (a top-level function, or a compile error).
func (fc *funcCompiler) resolveCaptures(free []string) ([]string, map[string]uint8, []uint8, error) {
	var captures []string
	src := make(map[string]uint8)
	var temps []uint8
	for _, name := range free {
		if r, ok := fc.locals.lookup(name); ok {
			captures = append(captures, name)
			src[name] = r
			continue
		}
		if idx, ok := fc.recMember(name); ok {
			r, err := fc.regs.allocTemp()
			if err != nil {
				return nil, nil, nil, err
			}
			if err := fc.emitRecClosure(r, idx); err != nil {
				return nil, nil, nil, err
			}
			captures = append(captures, name)
			src[name] = r
			temps = append(temps, r)
		}
	}
	if len(captures) > 255 {
		return nil, nil, nil, limitErrorf("closure has %d captures, exceeds 255", len(captures))
	}
	return captures, src, temps, nil
}

func (fc *funcCompiler) freeTemps(regs []uint8) {
	for _, r := range regs {
		fc.regs.freeTemp(r)
	}
}
