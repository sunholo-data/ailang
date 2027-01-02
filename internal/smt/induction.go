package smt

// induction.go — decision D-T1 (m-verify-coverage-tail.md T6), ruled 2026-11-30:
// option (a) structural list induction plus the int countdown shape, both on
// by default; a `decreases` clause (option b) is deferred.
//
// A self-recursive contracted function is normally verified by bounded
// unrolling (unroll.go): its self-calls bottom out in an uninterpreted stub, so
// a sat is only "inconclusive". For one syntactic shape the verifier can do
// better and prove the ensures for EVERY input by well-founded induction:
//
//	structural (D-T1 option a): every self-call, on every path, passes as
//	argument i the tail `rest` bound by a list pattern `x :: rest` /
//	`[x, ...rest]` (at least one element) whose scrutinee is parameter i
//	itself, or a tail already bound that way (`rest` of `rest`).
//
// The proof is ONE query: each self-call f(a) is encoded as the uninterpreted
// value $spec_f(a), constrained by f's own contract instantiated at a — the
// induction hypothesis R(a) => E(a, $spec_f(a)) — and the call's requires R(a)
// is checked at the call by the existing call-obligation machinery
// (contractCallObligation). unsat then proves R(x) => E(x, f(x)) for all x.
//
// Soundness, enforced by recogniseInduction and guardInductiveFact:
//  1. Termination: argument i strictly shrinks at every self-call (a proper
//     tail of the same parameter), so the recursion is well-founded on the
//     length of argument i; the hypothesis is only ever used at a smaller
//     argument. The hypothesis is additionally GUARDED by that decrease,
//     (< (seq.len a_i) (seq.len x_i)), so even an unguarded fact could not
//     use it at an argument that is not smaller.
//  2. Mutual recursion is excluded: no callee reachable from the body may
//     refer to f, and f may not appear in its own contracts.
//  3. The hypothesis is exactly the declared contract — requires as the
//     premise, ensures as the conclusion — and nothing else.
//  4. Every self-reference is a direct, saturated call outside any lambda;
//     f is never passed as a value, shadowed, or called under a lambda.
//
// If any condition fails the plan is nil and the bounded unrolling runs
// unchanged. Only an unsat of the inductive query (with every call obligation
// discharged) changes a verdict, and only from inconclusive/unknown/
// bounded-verified to verified: a sat of the inductive query is never reported.
//
// COUNTDOWN: self-calls on `n - k` (k a literal >= 1) of
// an int parameter n. Well-founded on the naturals only if n >= 0 wherever f
// runs, so the inductive query must also prove R(x) => x_i >= 0 (added to the
// ensures conjunction), and every self-call's requires is checked: then every
// call's argument is >= 0 and strictly smaller. The hypothesis is guarded by
// (and (<= 0 a_i) (< a_i x_i)).

import (
	"fmt"
	"strings"

	"github.com/sunholo-data/ailang/internal/core"
)

// InductionKind names the well-founded measure an InductionPlan uses.
type InductionKind string

const (
	// InductionStructural: argument Param is a proper list tail (D-T1 a).
	InductionStructural InductionKind = "structural"
	// InductionCountdown: argument Param is n - k, k >= 1, n >= 0.
	InductionCountdown InductionKind = "countdown"
)

// Induction modes (VerifyOptions.Induction / InductionMode).
const (
	InductionOff                 = "off"
	InductionModeStructural      = "structural"
	InductionModeStructCountdown = "structural+countdown"
)

// InductionMode is the default induction mode of Verify when
// VerifyOptions.Induction is empty. Tests and the gap map set
// VerifyOptions.Induction = InductionOff to measure bounded unrolling alone.
const InductionMode = InductionModeStructCountdown

// InductionPlan says which parameter decreases and how. A nil plan means
// bounded unrolling.
type InductionPlan struct {
	Kind      InductionKind
	Param     int    // index into the function's parameters
	ParamName string // its name, for the report
}

// Label is the short form printed with a verified result.
func (p *InductionPlan) Label() string {
	return fmt.Sprintf("%s on %s", p.Kind, p.ParamName)
}

// bindKind classifies what a local name is bound to, as far as the recogniser
// can tell syntactically.
type bindKind int

const (
	bindOther bindKind = iota // anything the recogniser does not track
	bindParam                 // parameter `param`, unshadowed
	bindTail                  // a proper tail of parameter `param`
	bindDec                   // parameter `param` minus a literal >= 1
)

type binding struct {
	kind  bindKind
	param int
}

// recogniser walks a function body collecting the argument shape of every
// self-call; ok goes false on any self-reference it cannot account for.
type recogniser struct {
	self  string
	owner string
	calls [][]binding
	ok    bool
}

// recogniseInduction returns the plan for funcName's body, or nil.
func recogniseInduction(mode, funcName string, params []FunctionParam, body core.CoreExpr, meta *core.DeclMeta, prog *core.Program, imported map[string]*core.Program) *InductionPlan {
	return recogniseInductionInModule(mode, funcName, "", params, body, meta, prog, imported)
}

func recogniseInductionInModule(mode, funcName, owner string, params []FunctionParam, body core.CoreExpr, meta *core.DeclMeta, prog *core.Program, imported map[string]*core.Program) *InductionPlan {
	if mode != InductionModeStructural && mode != InductionModeStructCountdown {
		return nil
	}
	if meta == nil || body == nil || len(params) == 0 || !isRecursiveInModule(body, "", funcName, owner) {
		return nil
	}
	hasEnsures := false
	for _, c := range meta.Contracts {
		if c == nil || c.Expr == nil {
			continue
		}
		if containsRefInModule(c.Expr, "", funcName, owner) {
			return nil // the hypothesis would mention f itself
		}
		if c.Kind == core.EnsuresKind {
			hasEnsures = true
		}
	}
	if !hasEnsures {
		return nil
	}
	// Mutual recursion: a callee that can reach f again is excluded.
	for _, callee := range collectCalleeKeys(body, funcKey{Name: funcName}, owner, prog, imported, 0) {
		if cb, _ := findFuncBodyByKey(callee, prog, imported); cb != nil && containsRefInModule(cb, "", funcName, owner) {
			return nil
		}
	}
	r := &recogniser{self: funcName, owner: owner, ok: true}
	env := make(map[string]binding, len(params))
	for i, p := range params {
		env[p.Name] = binding{kind: bindParam, param: i}
	}
	r.walk(body, env)
	if !r.ok || len(r.calls) == 0 {
		return nil
	}
	for i, p := range params {
		sort, err := MapType(p.Type)
		if err != nil {
			continue
		}
		if seqElementSort(sort) != "" && r.allCalls(i, bindTail) {
			return &InductionPlan{Kind: InductionStructural, Param: i, ParamName: p.Name}
		}
	}
	if mode != InductionModeStructCountdown {
		return nil
	}
	for i, p := range params {
		if sort, err := MapType(p.Type); err == nil && sort == "Int" && r.allCalls(i, bindDec) {
			return &InductionPlan{Kind: InductionCountdown, Param: i, ParamName: p.Name}
		}
	}
	return nil
}

// allCalls: every self-call's argument i is bound as kind to parameter i.
func (r *recogniser) allCalls(i int, kind bindKind) bool {
	for _, args := range r.calls {
		if i >= len(args) || args[i].kind != kind || args[i].param != i {
			return false
		}
	}
	return true
}

func (r *recogniser) isSelf(e core.CoreExpr) bool {
	switch v := e.(type) {
	case *core.Var:
		return v.Name == r.self
	case *core.VarGlobal:
		return refersToFuncInModule(v.Ref, "", r.self, r.owner)
	}
	return false
}

// lookup classifies an atomic argument.
func lookup(e core.CoreExpr, env map[string]binding) binding {
	if v, ok := e.(*core.Var); ok {
		if b, ok := env[v.Name]; ok {
			return b
		}
	}
	return binding{kind: bindOther}
}

// shadow returns env with names rebound to bindOther (copy-on-write).
func shadow(env map[string]binding, names ...string) map[string]binding {
	out := make(map[string]binding, len(env)+len(names))
	for k, v := range env {
		out[k] = v
	}
	for _, n := range names {
		out[n] = binding{kind: bindOther}
	}
	return out
}

// letBinding classifies `let name = value` for the recogniser: an alias of a
// tracked name, or `n - k` (k a literal int >= 1) of a parameter.
func letBinding(value core.CoreExpr, env map[string]binding) binding {
	if v, ok := value.(*core.Var); ok {
		return lookup(v, env)
	}
	var left, right core.CoreExpr
	switch x := value.(type) {
	case *core.DictApp:
		if x.Method == "sub" && len(x.Args) == 2 && dictIsInt(x.Dict) {
			left, right = x.Args[0], x.Args[1]
		}
	case *core.BinOp:
		if x.Op == "-" {
			left, right = x.Left, x.Right
		}
	case *core.Intrinsic:
		if x.Op == core.OpSub && len(x.Args) == 2 {
			left, right = x.Args[0], x.Args[1]
		}
	}
	if left == nil {
		return binding{kind: bindOther}
	}
	b := lookup(left, env)
	lit, ok := right.(*core.Lit)
	if b.kind != bindParam || !ok {
		return binding{kind: bindOther}
	}
	if k, ok := lit.Value.(int64); ok && k >= 1 {
		return binding{kind: bindDec, param: b.param}
	}
	if k, ok := lit.Value.(int); ok && k >= 1 {
		return binding{kind: bindDec, param: b.param}
	}
	return binding{kind: bindOther}
}

// dictIsInt: the dictionary of a DictApp is Num[Int] (never a float or a
// user instance, whose `sub` need not decrease).
func dictIsInt(d core.CoreExpr) bool {
	switch x := d.(type) {
	case *core.DictRef:
		return x.ClassName == "Num" && x.TypeName == "Int"
	case *core.Var:
		return strings.HasSuffix(x.Name, "Num_Int")
	}
	return false
}

func (r *recogniser) walk(e core.CoreExpr, env map[string]binding) {
	if !r.ok || e == nil {
		return
	}
	switch x := e.(type) {
	case *core.Var, *core.VarGlobal:
		if r.isSelf(x) {
			r.ok = false // f as a value: passed, stored, or partially applied
		}
	case *core.App:
		if r.isSelf(x.Func) {
			args := make([]binding, len(x.Args))
			for i, a := range x.Args {
				args[i] = lookup(a, env)
				r.walk(a, env)
			}
			r.calls = append(r.calls, args)
			return
		}
		r.walk(x.Func, env)
		for _, a := range x.Args {
			r.walk(a, env)
		}
	case *core.Lambda:
		// A self-call under a lambda may run anywhere (a HOF, a stored
		// closure): not tracked.
		for _, p := range x.Params {
			if p == r.self {
				r.ok = false
				return
			}
		}
		if containsRef(x.Body, r.self) {
			r.ok = false
		}
	case *core.Let:
		if x.Name == r.self {
			r.ok = false
			return
		}
		r.walk(x.Value, env)
		inner := shadow(env, x.Name)
		inner[x.Name] = letBinding(x.Value, env)
		r.walk(x.Body, inner)
	case *core.LetRec:
		names := make([]string, 0, len(x.Bindings))
		for _, b := range x.Bindings {
			if b.Name == r.self {
				r.ok = false
				return
			}
			names = append(names, b.Name)
		}
		inner := shadow(env, names...)
		for _, b := range x.Bindings {
			r.walk(b.Value, inner)
		}
		r.walk(x.Body, inner)
	case *core.Match:
		r.walk(x.Scrutinee, env)
		scrut := lookup(x.Scrutinee, env)
		for _, arm := range x.Arms {
			vars := patternVarNames(arm.Pattern)
			for _, v := range vars {
				if v == r.self {
					r.ok = false
					return
				}
			}
			inner := shadow(env, vars...)
			if lp, ok := arm.Pattern.(*core.ListPattern); ok && len(lp.Elements) >= 1 && lp.Tail != nil &&
				(scrut.kind == bindParam || scrut.kind == bindTail) {
				if tv, ok := (*lp.Tail).(*core.VarPattern); ok {
					inner[tv.Name] = binding{kind: bindTail, param: scrut.param}
				}
			}
			r.walk(arm.Guard, inner)
			r.walk(arm.Body, inner)
		}
	case *core.If:
		r.walk(x.Cond, env)
		r.walk(x.Then, env)
		r.walk(x.Else, env)
	case *core.BinOp:
		r.walk(x.Left, env)
		r.walk(x.Right, env)
	case *core.UnOp:
		r.walk(x.Operand, env)
	case *core.Intrinsic:
		for _, a := range x.Args {
			r.walk(a, env)
		}
	case *core.DictApp:
		r.walk(x.Dict, env)
		for _, a := range x.Args {
			r.walk(a, env)
		}
	case *core.Record:
		for _, v := range x.Fields {
			r.walk(v, env)
		}
	case *core.RecordAccess:
		r.walk(x.Record, env)
	case *core.RecordUpdate:
		r.walk(x.Base, env)
		for _, v := range x.Updates {
			r.walk(v, env)
		}
	case *core.List:
		for _, v := range x.Elements {
			r.walk(v, env)
		}
	case *core.Tuple:
		for _, v := range x.Elements {
			r.walk(v, env)
		}
	case *core.Lit, *core.DictRef:
	default:
		// An expression form the recogniser does not know: track nothing,
		// unless it cannot refer to f.
		if containsRefInModule(e, "", r.self, r.owner) {
			r.ok = false
		}
	}
}

// patternVarNames lists the variables a pattern binds.
func patternVarNames(p core.CorePattern) []string {
	var out []string
	var walk func(core.CorePattern)
	walk = func(p core.CorePattern) {
		switch x := p.(type) {
		case *core.VarPattern:
			out = append(out, x.Name)
		case *core.ListPattern:
			for _, el := range x.Elements {
				walk(el)
			}
			if x.Tail != nil {
				walk(*x.Tail)
			}
		case *core.ConstructorPattern:
			for _, a := range x.Args {
				walk(a)
			}
		case *core.TuplePattern:
			for _, el := range x.Elements {
				walk(el)
			}
		case *core.RecordPattern:
			for _, f := range x.Fields {
				walk(f)
			}
		}
	}
	walk(p)
	return out
}

// activeInduction is the plan of the function being encoded inductively, and
// activeInductionSelf its name; nil/"" outside an inductive encoding.
var (
	activeInduction     *InductionPlan
	activeInductionSelf string
)

// inductionGuard is the decrease the hypothesis at a self-call is guarded by:
// argument arg is strictly below parameter symbol param in the plan's measure.
func inductionGuard(plan *InductionPlan, arg, param string) string {
	if plan.Kind == InductionCountdown {
		// In the 64-bit mode the parameter is a bit-vector: Int comparisons
		// are ill-sorted, the solver errors, and the proof silently backed out
		// (2026-12-01: every bitwise countdown stayed bounded-inconclusive).
		// Signed comparisons suffice: arg >= 0 and arg < param are exactly the
		// natural-number decrease, with no wrap-around inside that range.
		if currentIntEncoding() == encodeBV64 {
			return fmt.Sprintf("(and (bvsle %s %s) (bvslt %s %s))", bv64Literal(0), arg, arg, param)
		}
		return fmt.Sprintf("(and (<= 0 %s) (< %s %s))", arg, arg, param)
	}
	return fmt.Sprintf("(< (seq.len %s) (seq.len %s))", arg, param)
}

// guardInductiveFact weakens the hypothesis fact of a self-call to hold only
// where the decrease does. subs are the call's encoded arguments by parameter
// name; spec.Params are the function's parameters.
func guardInductiveFact(spec *ContractSpec, subs map[string]string, fact string) (string, error) {
	plan := activeInduction
	if plan == nil || spec.FuncName != activeInductionSelf || fact == "true" {
		return fact, nil
	}
	if plan.Param >= len(spec.Params) {
		return "", fmt.Errorf("%w: induction parameter out of range", ErrUnsupportedConstruct)
	}
	name := spec.Params[plan.Param].Name
	arg, param := subs[name], activeParamRenames[name]
	if arg == "" || param == "" {
		return "", fmt.Errorf("%w: induction parameter %q has no encoding at the self-call", ErrUnsupportedConstruct, name)
	}
	return fmt.Sprintf("(=> %s %s)", inductionGuard(plan, arg, param), fact), nil
}

// beginInductiveSelf registers funcName as a contract callee of its own body:
// its declaration goes into result, and self-calls encode through
// encodeContractApplication with the guarded hypothesis. Returns the restore.
func beginInductiveSelf(plan *InductionPlan, funcName string, meta *core.DeclMeta, params []FunctionParam, returnSort string, result *EncodeResult) (func(), error) {
	spec := BuildContractSpec(funcName, meta, params, returnSort)
	decl, err := declareContractFunction(spec)
	if err != nil {
		return nil, err
	}
	result.Declarations = append(result.Declarations, decl)
	activeContractSpecs[funcName] = &spec
	activeContractCallees[funcName] = contractSymbol(spec)
	prevPlan, prevSelf := activeInduction, activeInductionSelf
	activeInduction, activeInductionSelf = plan, funcName
	return func() { activeInduction, activeInductionSelf = prevPlan, prevSelf }, nil
}

// countdownFloor is the extra conjunct the countdown experiment must prove
// with the ensures: the decreasing parameter is a natural wherever f runs.
func countdownFloor(plan *InductionPlan, params []FunctionParam) string {
	if plan == nil || plan.Kind != InductionCountdown {
		return ""
	}
	if s := activeParamRenames[params[plan.Param].Name]; s != "" {
		if currentIntEncoding() == encodeBV64 {
			return fmt.Sprintf("(bvsge %s %s)", s, bv64Literal(0))
		}
		return fmt.Sprintf("(>= %s 0)", s)
	}
	return "false" // never proved: no symbol to state it over
}
