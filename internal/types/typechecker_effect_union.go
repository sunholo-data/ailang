package types

import "github.com/sunholo-data/ailang/internal/core"

// Effect-row union with operand resolution (#1958 re-land, F-A1 and F-A2).
//
// Effect rows of sibling sub-expressions are combined bottom-up while their
// operands can still be bare tails: inferApp leaves a callee's row unsubstituted,
// so `{ println(x); println(x) }` meets as `{...ε9} ∪ {...ε11}`. combineEffects
// cannot merge two distinct tails and closes the row, so the lambda published
// `{}` with no labels. That made an IO lambda look pure to a callback slot
// whenever its body made more than one call.
//
// unionEffects resolves such operands first, against the equality constraints
// added since the enclosing lambda began. It follows the same rules as #386's
// application-local solve in inferApp: bindings of variables owned by an
// enclosing scope are dropped, and an operand is replaced only when it resolves
// to a closed row. One exception is fixpoint absorption: an operand whose tail
// is the effect row of a let-rec binding being inferred is its own recursive
// call, and contributes only its labels (rho = L ∪ rho has least solution
// rho = L). A callback parameter's row is not a self row and is never absorbed.

// unionFrame is the resolution scope of one lambda body. Its local solve is
// cached and extended with only the constraints added since the last union,
// so a body with n unions costs one pass over its constraints, not n.
type unionFrame struct {
	checkpoint          int             // first constraint added inside the lambda
	env                 *TypeEnv        // the lambda's environment at entry (persistent)
	outer               map[string]bool // its type/row vars, computed on first use
	solvedTo            int             // constraints [checkpoint, solvedTo) are folded into sub
	sub                 Substitution    // equalities solved so far (nil until first use)
	local               Substitution    // sub without the outer bindings
	failed              bool            // a local equality failed; SolveConstraints reports it
	allowSelfAbsorption bool            // true only for let-rec binding lambdas (and their curried spine)
}

// solve extends the frame's cached solve to the current constraints.
func (f *unionFrame) solve(ctx *InferenceContext) bool {
	if f.failed {
		return false
	}
	if f.outer == nil {
		f.outer = envOwnedVars(f.env)
	}
	if f.sub == nil || f.solvedTo > len(ctx.constraints) {
		f.sub, f.solvedTo = make(Substitution), f.checkpoint
	}
	if f.solvedTo == len(ctx.constraints) && f.local != nil {
		return true
	}
	sub, err := ctx.solveEqualitiesInto(f.sub, ctx.constraints[f.solvedTo:])
	if err != nil {
		f.failed = true
		return false
	}
	f.sub, f.solvedTo = sub, len(ctx.constraints)
	f.local = make(Substitution, len(sub))
	for v, t := range sub {
		if !f.outer[v] {
			f.local[v] = t
		}
	}
	return true
}

// pushUnionFrame opens a lambda's resolution scope; call the result to close it.
// allowSelfAbsorption must be true ONLY for lambdas on the direct spine of a
// let-rec binding being inferred (never for nested callback lambdas, whose own
// effect row is not a fixpoint of the enclosing let-rec group).
// Walking the environment is deferred to the frame's first distinct-tail union:
// most lambdas never have one, and the walk dominated the type-check profile.
func (ctx *InferenceContext) pushUnionFrame(allowSelfAbsorption bool) func() {
	ctx.unionFrames = append(ctx.unionFrames, &unionFrame{
		checkpoint:          len(ctx.constraints),
		env:                 ctx.env,
		allowSelfAbsorption: allowSelfAbsorption,
	})
	depth := len(ctx.unionFrames) - 1
	return func() { ctx.unionFrames = ctx.unionFrames[:depth] }
}

// pushSelfTypes records the binding types and binding-spine lambda NodeIDs of
// a let-rec group being inferred.
func (ctx *InferenceContext) pushSelfTypes(types []Type, lambdaIDs []uint64) func() {
	depth := len(ctx.selfTypes)
	ctx.selfTypes = append(ctx.selfTypes, types...)
	if len(lambdaIDs) > 0 {
		if ctx.selfLambdas == nil {
			ctx.selfLambdas = make(map[uint64]int, len(lambdaIDs))
		}
		for _, id := range lambdaIDs {
			ctx.selfLambdas[id]++
		}
	}
	return func() {
		ctx.selfTypes = ctx.selfTypes[:depth]
		for _, id := range lambdaIDs {
			if ctx.selfLambdas[id] <= 1 {
				delete(ctx.selfLambdas, id)
			} else {
				ctx.selfLambdas[id]--
			}
		}
	}
}

// unionEffectList combines effect rows left to right with unionEffects.
func (ctx *InferenceContext) unionEffectList(effects []*Row) *Row {
	result := EmptyEffectRow()
	for _, e := range effects {
		result = ctx.unionEffects(result, e)
	}
	return result
}

// unionEffects is combineEffects with distinct-tail operands resolved first.
func (ctx *InferenceContext) unionEffects(e1, e2 *Row) *Row {
	if len(ctx.unionFrames) == 0 {
		return combineEffects(e1, e2)
	}
	if !hasDistinctEffectTails(e1, e2) {
		return ctx.absorbSingleSelfTail(e1, e2)
	}
	frame := ctx.unionFrames[len(ctx.unionFrames)-1]
	if !frame.solve(ctx) {
		// The enclosing SolveConstraints reports the error with its full path.
		return combineEffects(e1, e2)
	}
	r1 := ctx.resolveUnionOperand(frame, e1)
	r2 := ctx.resolveUnionOperand(frame, e2)
	if hasDistinctEffectTails(r1, r2) {
		// If both operands resolve via local equalities to the SAME open tail
		// (e.g. calling the same let-rec binding twice inside a callback lambda),
		// substitute so combineEffects preserves that tail instead of closing to {}.
		l1 := resolveEffectRow(frame.local, r1)
		l2 := resolveEffectRow(frame.local, r2)
		if t := effectTailName(l1); t != "" && t == effectTailName(l2) {
			// frame.local runs a speculative RowUnifier pass that may mint a
			// fresh ρuN tail absent from the final SolveConstraints(). Leaving
			// that phantom tail in the combined row disconnects it from r1/r2
			// (e.g. opened local lambda tails), causing TC_CALLBACK_ROW_001.
			t1, t2 := effectTailName(r1), effectTailName(r2)
			if t != t1 && t != t2 {
				if sameEffectLabels(l1, r1) {
					l1 = cloneApplicationRow(l1)
					l2 = cloneApplicationRow(l2)
					l1.Tail, l2.Tail = r1.Tail, r1.Tail
				} else if sameEffectLabels(l2, r2) {
					l1 = cloneApplicationRow(l1)
					l2 = cloneApplicationRow(l2)
					l1.Tail, l2.Tail = r2.Tail, r2.Tail
				} else {
					ctx.addConstraint(TypeEq{
						Left:  r1,
						Right: l1,
						Path:  []string{"effect union tail link"},
					})
				}
			}
			r1, r2 = l1, l2
		}
	}
	return combineEffects(r1, r2)
}

// absorbSingleSelfTail handles a union with at most one open tail, which
// combineEffects keeps as is. When that tail is a let-rec binding's own row
// (its recursive call) AND we are directly inside a let-rec binding lambda, it
// is absorbed like a distinct tail would be: otherwise `{ println(x); loop(n - 1) }`
// publishes {IO | ρ} for the row ρ it is the call of, and the binding's ρ ~ {IO | ρ}
// fails with "same row variable with different extensions" (#2074). Inside a nested
// callback lambda (allowSelfAbsorption == false), the self tail is NEVER absorbed:
// the callback's row is not a fixpoint of the enclosing let-rec binding, so dropping
// it would make an effectful recursive callback look pure.
func (ctx *InferenceContext) absorbSingleSelfTail(e1, e2 *Row) *Row {
	if len(ctx.selfTypes) == 0 || effectTailName(e1) == effectTailName(e2) {
		return combineEffects(e1, e2) // no let-rec in scope, or no tail / one shared tail
	}
	frame := ctx.unionFrames[len(ctx.unionFrames)-1]
	if !frame.allowSelfAbsorption {
		return combineEffects(e1, e2)
	}
	if !frame.solve(ctx) {
		return combineEffects(e1, e2)
	}
	return combineEffects(ctx.absorbSelfOperand(frame.sub, e1), ctx.absorbSelfOperand(frame.sub, e2))
}

// absorbSelfOperand drops row's tail when it resolves to a self row, keeping
// its labels; any other row is returned unchanged.
func (ctx *InferenceContext) absorbSelfOperand(full Substitution, row *Row) *Row {
	if row == nil || row.Tail == nil {
		return row
	}
	resolved := resolveEffectRow(full, row)
	if resolved == nil || resolved.Tail == nil || !ctx.isSelfEffectTail(full, resolved.Tail.Name) {
		return row
	}
	absorbed := *resolved
	absorbed.Tail = nil
	return &absorbed
}

// effectTailName is the name of row's effect-row tail, or "" when it has none.
func effectTailName(r *Row) string {
	if r == nil {
		return ""
	}
	if tv := effectTailOnly(r.Tail); tv != nil {
		return tv.Name
	}
	return ""
}

func hasDistinctEffectTails(e1, e2 *Row) bool {
	if e1 == nil || e2 == nil {
		return false
	}
	t1, t2 := effectTailOnly(e1.Tail), effectTailOnly(e2.Tail)
	return t1 != nil && t2 != nil && t1.Name != t2.Name
}

// resolveUnionOperand applies fixpoint absorption against the full local
// solution (when inside a let-rec binding lambda), then closeIfResolved
// against the solution without outer bindings.
func (ctx *InferenceContext) resolveUnionOperand(frame *unionFrame, row *Row) *Row {
	if row == nil || row.Tail == nil {
		return row
	}
	if frame.allowSelfAbsorption {
		resolved := resolveEffectRow(frame.sub, row)
		if resolved != nil && resolved.Tail != nil && ctx.isSelfEffectTail(frame.sub, resolved.Tail.Name) {
			absorbed := *resolved
			absorbed.Tail = nil
			return &absorbed
		}
	}
	return closeIfResolved(row, resolveEffectRow(frame.local, row))
}

// isSelfEffectTail reports whether tail is the (resolved) effect-row tail of a
// let-rec binding currently being inferred, or of any arrow it returns: a
// curried binding `\i. \acc. … loop(i + 1)(acc')` calls its own INNER arrow, so
// that arrow's row is the self row of the inner lambda (#2074).
//
// Cycle-safety: the walk follows Return through at most maxSelfArrowDepth
// arrows, so a cyclic type cannot loop it.
func (ctx *InferenceContext) isSelfEffectTail(sub Substitution, tail string) bool {
	for _, self := range ctx.selfTypes {
		t := ApplySubstitution(sub, self)
		for depth := 0; depth < maxSelfArrowDepth; depth++ {
			fn, ok := t.(*TFunc2)
			if !ok {
				break
			}
			if fn.EffectRow != nil {
				if row := resolveEffectRow(sub, fn.EffectRow); row != nil && row.Tail != nil && row.Tail.Name == tail {
					return true
				}
			}
			t = ApplySubstitution(sub, fn.Return)
		}
	}
	return false
}

// maxSelfArrowDepth bounds how many curried arrows isSelfEffectTail inspects.
const maxSelfArrowDepth = 16

// envOwnedVars returns the type, row and effect-row variables free in env.
// The result is shared and must not be modified.
func envOwnedVars(env *TypeEnv) map[string]bool {
	return env.ownedVars().all()
}

// resolveEffectRow resolves row's tail through every link of sub, not just one.
// The row unifier does not keep its substitution idempotent: once ρ1 ↦ {...ρ3}
// is recorded, a later ρ3 ↦ {...ρ6} leaves ρ1's entry pointing at ρ3. Each
// recursive call of a let-rec unifies its row with the previous representative,
// so the self row sits one link further away per call, and a one-step
// substitution stopped recognising it from the third call on ("same row
// variable with different extensions" on three nested branches, found in the
// v0.57.0 pre-release eval-code sweep). zonkApplicationRow follows the chain
// and is cycle-safe.
func resolveEffectRow(sub Substitution, row *Row) *Row {
	if row == nil || len(sub) == 0 {
		return row
	}
	return zonkApplicationRow(sub, row)
}

// initialLetRecBindingType returns the initial type bound for a let-rec member
// while its SCC is being inferred. When the binding is a lambda with an explicit
// closed effect annotation (e.g. `! {FS}` or `! {}`), seeding a TFunc2 with
// fresh param/return TVars and that declared effect row lets calls to a
// mutually-recursive sibling inside a callback (e.g. `map(\p. b(p), ps)`)
// immediately observe the sibling's effects and report callback-purity errors
// at the call site. Unannotated or row-polymorphic bindings keep a fresh TVar.
func (tc *CoreTypeChecker) initialLetRecBindingType(ctx *InferenceContext, val core.CoreExpr) Type {
	lam, ok := val.(*core.Lambda)
	if !ok {
		return ctx.freshTypeVar()
	}
	var declaredRow *Row
	if effectAnnots, explicit := tc.effectAnnotsFull[lam.ID()]; explicit {
		row, err := declaredEffectRow(effectAnnots)
		if err != nil {
			return ctx.freshTypeVar()
		}
		declaredRow = row
	} else if effectNames := tc.effectAnnots[lam.ID()]; len(effectNames) > 0 {
		row, err := ElaborateEffectRow(effectNames)
		if err != nil {
			return ctx.freshTypeVar()
		}
		declaredRow = row
	}
	if declaredRow == nil || declaredRow.Tail != nil {
		return ctx.freshTypeVar()
	}
	params := make([]Type, len(lam.Params))
	for i := range params {
		params[i] = ctx.freshTypeVar()
	}
	return &TFunc2{
		Params:    params,
		EffectRow: declaredRow,
		Return:    ctx.freshTypeVar(),
	}
}

// collectLetRecLambdaIDs collects the NodeIDs of all lambdas on the direct
// curried spine of letrec's bindings.
func collectLetRecLambdaIDs(bindings []core.RecBinding) []uint64 {
	var ids []uint64
	for _, binding := range bindings {
		for cur := binding.Value; cur != nil; {
			lam, ok := cur.(*core.Lambda)
			if !ok {
				break
			}
			ids = append(ids, lam.ID())
			cur = lam.Body
		}
	}
	return ids
}

func sameEffectLabels(a, b *Row) bool {
	if a == nil || b == nil {
		return (a == nil || len(a.Labels) == 0) && (b == nil || len(b.Labels) == 0)
	}
	if len(a.Labels) != len(b.Labels) {
		return false
	}
	for k := range a.Labels {
		if _, ok := b.Labels[k]; !ok {
			return false
		}
	}
	return true
}
