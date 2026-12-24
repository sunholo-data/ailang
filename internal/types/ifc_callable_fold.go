package types

import "fmt"

// ifc_callable_fold.go — finite callables for recursive lambdas
// (M-IFC-RECURSIVE-LAMBDA-FOLD, M-IFC-SUMMARY-CONVERGENCE).
//
// A lambda instance carries its result callable and deferred applications
// inline (fnKey content-addresses them). When a lambda's body reaches itself
// through recursion — `f(xs) = flatMap(\b. … f(…) …, xs)` — the module fixed
// point builds λ whose result holds the previous round's λ, whose result holds
// the round before's, and so on: every round is a new, deeper value, so
// summariseModule never converges and runs until the work budget, retaining
// every key (1.4 GB on a 239-line module).
//
// foldSelf cuts that chain: inside a fresh instance of lambda X, any nested
// instance of the same literal X is merged into the outer one (its deferred
// applications and result alternatives are joined in) and replaced by fnSelf,
// "lambda X itself". Merging alternatives of one literal is a join, which is
// checked against every demand of either side, so no demand is dropped.
//
// When hoisting an instance of X out of an enclosing lambda Y (a mutual cycle
// X <-> Y), any fnSelf(Y) inside the hoisted X is resolved against the rebuilt
// Y so no fnSelf ever escapes its owning lambda. For larger mutually recursive
// lambda cliques (N >= 3 lambdas reaching one another, which otherwise expand
// factorially in nesting depth), cyclic lambdas at depth >= ifcMaxCyclicLambdaDepth
// (and any nested lambda at depth >= ifcMaxLambdaDepth) are soundly absorbed
// into their enclosing lambda by unioning params/deferred/results and renaming
// owner references to the enclosing lambda's fnSelf/ρ/probe.
//
// Deferred applications are always deduplicated by canonical deferredKey so
// repeated folds converge. resolveSelf turns fnSelf back into the instance it
// denotes whenever a lambda's result or deferred applications are read, so
// fnSelf never leaves the instance it belongs to.

const (
	ifcMaxCyclicLambdaDepth = 2
	ifcMaxLambdaDepth       = 4
)

// foldSelf normalises a freshly built lambda instance in place: afterwards no
// instance of n's own literal occurs inside n.result or n.deferred, and
// n.deferred contains no duplicate canonical entries.
func foldSelf(n *ifcFn) {
	foldSelfWith(n, nil)
}

func (c *ifcChecker) foldSelf(n *ifcFn) {
	foldSelfWith(n, c.rho)
}

func foldSelfWith(n *ifcFn, mkRho func(owner string, idx int) Label) {
	var nested []*ifcFn
	cut := func(cl *ifcCallable) *ifcCallable { return cutSelf(cl, n.owner, &nested) }
	n.result = cut(n.result)
	n.deferred = dedupDeferred(cutDeferred(n.deferred, cut))
	seen := make(map[string]bool, len(n.deferred))
	for _, d := range n.deferred {
		seen[deferredKey(d)] = true
	}
	for len(nested) > 0 {
		inner := nested[0]
		nested = nested[1:]
		n.result = joinCallable(n.result, cut(inner.result))
		for _, d := range cutDeferred(inner.deferred, cut) {
			if k := deferredKey(d); !seen[k] {
				seen[k] = true
				n.deferred = append(n.deferred, d)
			}
		}
	}
	boundLambdaNest(n, 0, mkRho)
	n.key = ""
}

// boundLambdaNest prevents factorial nesting in large mutually recursive lambda
// cliques. At depth >= 1, any child lambda that is cyclic (depth+1 >= 2 and
// contains a fnSelf) or exceeds ifcMaxLambdaDepth is soundly absorbed into its
// enclosing lambda p (params, deferred, and result unioned; child replaced by
// fnSelf(p.owner)).
func boundLambdaNest(p *ifcFn, depth int, mkRho func(string, int) Label) {
	if p == nil || p.kind != fnLambda {
		return
	}
	if depth == 0 {
		step := func(cl *ifcCallable) *ifcCallable {
			if cl == nil {
				return nil
			}
			return mapAlts(cl, func(a *ifcFn) *ifcFn {
				if a.kind != fnLambda {
					return a
				}
				cp := cloneLambda(a)
				boundLambdaNest(cp, depth+1, mkRho)
				if fnKey(cp) == fnKey(a) {
					return a
				}
				return cp
			})
		}
		p.result = step(p.result)
		p.deferred = dedupDeferred(cutDeferred(p.deferred, step))
		p.key = ""
		return
	}
	var absorbed []*ifcFn
	shouldAbsorb := func(ch *ifcFn) bool {
		if depth+1 >= ifcMaxLambdaDepth {
			return true
		}
		return depth+1 >= ifcMaxCyclicLambdaDepth && lambdaContainsSelf(ch)
	}
	absorbPass := func(cl *ifcCallable) *ifcCallable {
		if cl == nil {
			return nil
		}
		return mapAlts(cl, func(a *ifcFn) *ifcFn {
			if a.kind != fnLambda {
				return a
			}
			if a.owner == p.owner || shouldAbsorb(a) {
				absorbed = append(absorbed, a)
				return &ifcFn{kind: fnSelf, name: p.name, owner: p.owner}
			}
			cp := cloneLambda(a)
			boundLambdaNest(cp, depth+1, mkRho)
			if fnKey(cp) == fnKey(a) {
				return a
			}
			return cp
		})
	}
	p.result = absorbPass(p.result)
	p.deferred = dedupDeferred(cutDeferred(p.deferred, absorbPass))
	seen := make(map[string]bool, len(p.deferred))
	for _, d := range p.deferred {
		seen[deferredKey(d)] = true
	}
	for len(absorbed) > 0 {
		ch := absorbed[0]
		absorbed = absorbed[1:]
		if ch.owner != p.owner {
			p.params = mergeParams(p.params, ch.params)
			ch = renameLambdaOwner(ch, ch.owner, p.owner, mkRho)
		}
		p.result = joinCallable(p.result, absorbPass(ch.result))
		for _, d := range cutDeferred(ch.deferred, absorbPass) {
			if k := deferredKey(d); !seen[k] {
				seen[k] = true
				p.deferred = append(p.deferred, d)
			}
		}
	}
	p.key = ""
}

func cloneLambda(a *ifcFn) *ifcFn {
	return &ifcFn{
		kind:     fnLambda,
		name:     a.name,
		params:   a.params,
		owner:    a.owner,
		result:   a.result,
		deferred: a.deferred,
	}
}

func lambdaContainsSelf(a *ifcFn) bool {
	if a == nil {
		return false
	}
	if callableContainsSelf(a.result) {
		return true
	}
	for _, d := range a.deferred {
		if callableContainsSelf(d.target) {
			return true
		}
		for _, arg := range d.args {
			if callableContainsSelf(arg.fn) {
				return true
			}
		}
	}
	return false
}

func callableContainsSelf(cl *ifcCallable) bool {
	if cl == nil {
		return false
	}
	for _, a := range cl.alts {
		if a.kind == fnSelf {
			return true
		}
		if a.kind == fnLambda && lambdaContainsSelf(a) {
			return true
		}
	}
	return false
}

func mergeParams(a, b []ifcDemand) []ifcDemand {
	n := len(a)
	if len(b) > n {
		n = len(b)
	}
	if n == 0 {
		return nil
	}
	out := make([]ifcDemand, n)
	for i := 0; i < n; i++ {
		var d ifcDemand
		if i < len(a) {
			d = a[i]
			d.forbid = append([]string(nil), a[i].forbid...)
			d.covers = append([]Label(nil), a[i].covers...)
		}
		if i < len(b) {
			if d.param == "" {
				d.param = b[i].param
				d.typ = b[i].typ
			}
			d.forbid = append(d.forbid, b[i].forbid...)
			for _, cv := range b[i].covers {
				dup := false
				for _, ex := range d.covers {
					if LabelEqual(ex, cv) {
						dup = true
						break
					}
				}
				if !dup {
					d.covers = append(d.covers, cv)
				}
			}
		}
		out[i] = canonicalDemand(d)
	}
	return out
}

// renameLambdaOwner rewrites references to fromOwner (ρ, fnProbe, fnSelf)
// inside fn's result and deferred calls to toOwner.
func renameLambdaOwner(fn *ifcFn, fromOwner, toOwner string, mkRho func(string, int) Label) *ifcFn {
	if fn == nil || fromOwner == toOwner {
		return fn
	}
	prefix := "ρ" + fromOwner + "#"
	renameLbl := func(l Label) Label {
		if !hasLabelVar(l) {
			return l
		}
		return mapParts(l, func(p Label) Label {
			lv, ok := p.(labelVar)
			if !ok || len(lv.name) <= len(prefix) || lv.name[:len(prefix)] != prefix {
				return p
			}
			var idx int
			if _, err := fmt.Sscanf(lv.name[len(prefix):], "%d", &idx); err != nil {
				return p
			}
			if mkRho != nil {
				return mkRho(toOwner, idx)
			}
			return LabelVar(fmt.Sprintf("ρ%s#%d", toOwner, idx))
		})
	}
	var renameShape func(*ifcShape) *ifcShape
	renameShape = func(s *ifcShape) *ifcShape {
		if s == nil {
			return nil
		}
		if len(s.fields) > 0 {
			fields := make(map[string]ifcVal, len(s.fields))
			for k, v := range s.fields {
				fields[k] = ifcVal{label: renameLbl(v.label), shape: renameShape(v.shape)}
			}
			return &ifcShape{fields: fields}
		}
		if len(s.elems) > 0 {
			elems := make([]ifcVal, len(s.elems))
			for i, e := range s.elems {
				elems[i] = ifcVal{label: renameLbl(e.label), shape: renameShape(e.shape)}
			}
			return &ifcShape{ctor: s.ctor, elems: elems}
		}
		if s.list != nil {
			lv := ifcVal{label: renameLbl(s.list.label), shape: renameShape(s.list.shape)}
			return &ifcShape{list: &lv}
		}
		return s
	}
	var renameCl func(*ifcCallable) *ifcCallable
	var renameDs func([]ifcDeferred) []ifcDeferred
	renameCl = func(cl *ifcCallable) *ifcCallable {
		if cl == nil {
			return nil
		}
		return mapAlts(cl, func(a *ifcFn) *ifcFn {
			switch a.kind {
			case fnSelf:
				if a.owner == fromOwner {
					return &ifcFn{kind: fnSelf, name: a.name, owner: toOwner}
				}
			case fnProbe:
				if a.owner == fromOwner {
					return &ifcFn{kind: fnProbe, owner: toOwner, idx: a.idx, res: a.res}
				}
			case fnLambda:
				if a.owner == fromOwner {
					return a
				}
				nr := renameCl(a.result)
				nd := renameDs(a.deferred)
				if nr == a.result && sameDeferred(nd, a.deferred) {
					return a
				}
				return &ifcFn{kind: fnLambda, name: a.name, params: a.params, owner: a.owner, result: nr, deferred: dedupDeferred(nd)}
			}
			return a
		})
	}
	renameDs = func(ds []ifcDeferred) []ifcDeferred {
		if len(ds) == 0 {
			return ds
		}
		out := make([]ifcDeferred, len(ds))
		for i, d := range ds {
			args := make([]ifcVal, len(d.args))
			for j, x := range d.args {
				args[j] = ifcVal{label: renameLbl(x.label), fn: renameCl(x.fn), shape: renameShape(x.shape)}
			}
			out[i] = ifcDeferred{target: renameCl(d.target), args: args, via: d.via}
		}
		return dedupDeferred(out)
	}
	return &ifcFn{
		kind:     fnLambda,
		name:     fn.name,
		params:   fn.params,
		owner:    toOwner,
		result:   renameCl(fn.result),
		deferred: renameDs(fn.deferred),
	}
}

// mergeLambda merges two instances of the same lambda literal (same owner) into
// one canonical instance whose deferred set is the deduplicated union and whose
// result is the join. Soundness: applying the merged instance checks every
// demand of both inputs.
func mergeLambda(x, y *ifcFn) *ifcFn {
	merged := make([]ifcDeferred, 0, len(x.deferred)+len(y.deferred))
	merged = append(merged, x.deferred...)
	merged = append(merged, y.deferred...)
	m := &ifcFn{
		kind:     fnLambda,
		name:     x.name,
		params:   mergeParams(x.params, y.params),
		owner:    x.owner,
		result:   joinCallable(x.result, y.result),
		deferred: dedupDeferred(merged),
	}
	foldSelf(m)
	return m
}

// dedupDeferred removes duplicate deferred applications by canonical key while
// preserving order. Returns ds itself when no duplicates exist.
func dedupDeferred(ds []ifcDeferred) []ifcDeferred {
	if len(ds) <= 1 {
		return ds
	}
	seen := make(map[string]bool, len(ds))
	var out []ifcDeferred
	for i, d := range ds {
		k := deferredKey(d)
		if seen[k] {
			if out == nil {
				out = append(make([]ifcDeferred, 0, len(ds)-1), ds[:i]...)
			}
			continue
		}
		seen[k] = true
		if out != nil {
			out = append(out, d)
		}
	}
	if out == nil {
		return ds
	}
	return out
}

// cutSelf replaces every instance of lambda owner inside cl (at any depth) by
// fnSelf and appends the replaced instances to nested. When descending into an
// enclosing lambda a (a.owner != owner), any instance of owner extracted from
// inside a has its fnSelf(a.owner) resolved against the rebuilt a before being
// hoisted, preventing fnSelf(a.owner) from escaping a in mutual lambda cycles.
// cl is not modified.
func cutSelf(cl *ifcCallable, owner string, nested *[]*ifcFn) *ifcCallable {
	if cl == nil {
		return nil
	}
	return mapAlts(cl, func(a *ifcFn) *ifcFn {
		if a.kind != fnLambda {
			return a
		}
		if a.owner == owner {
			*nested = append(*nested, a)
			return &ifcFn{kind: fnSelf, name: a.name, owner: owner}
		}
		var sub []*ifcFn
		rebuilt := rebuildLambda(a, func(x *ifcCallable) *ifcCallable { return cutSelf(x, owner, &sub) })
		for _, inner := range sub {
			*nested = append(*nested, resolveSelfInFn(inner, rebuilt))
		}
		return rebuilt
	})
}

// resolveSelf replaces fnSelf(inst.owner) inside cl, at any depth (capture-
// avoiding across nested lambdas of the same owner), by inst.
func resolveSelf(cl *ifcCallable, inst *ifcFn) *ifcCallable {
	if cl == nil {
		return nil
	}
	return mapAlts(cl, func(a *ifcFn) *ifcFn {
		switch {
		case a.kind == fnSelf && a.owner == inst.owner:
			return inst
		case a.kind == fnLambda && a.owner != inst.owner:
			return rebuildLambda(a, func(x *ifcCallable) *ifcCallable { return resolveSelf(x, inst) })
		}
		return a
	})
}

func resolveSelfInFn(fn, inst *ifcFn) *ifcFn {
	if fn == nil || fn.kind != fnLambda {
		return fn
	}
	return rebuildLambda(fn, func(x *ifcCallable) *ifcCallable { return resolveSelf(x, inst) })
}

// resolveDeferred resolves fnSelf in deferred applications read from inst.
func resolveDeferred(ds []ifcDeferred, inst *ifcFn) []ifcDeferred {
	if inst == nil {
		return ds
	}
	return cutDeferred(ds, func(x *ifcCallable) *ifcCallable { return resolveSelf(x, inst) })
}

// rebuildLambda applies f to a lambda's result and deferred callables, and
// returns a itself when nothing changed (keeps memoised keys and sharing).
func rebuildLambda(a *ifcFn, f func(*ifcCallable) *ifcCallable) *ifcFn {
	res := f(a.result)
	ds := cutDeferred(a.deferred, f)
	if res == a.result && sameDeferred(ds, a.deferred) {
		return a
	}
	return &ifcFn{kind: fnLambda, name: a.name, params: a.params, owner: a.owner, result: res, deferred: dedupDeferred(ds)}
}

// mapAlts rebuilds cl with f applied to each alternative, deduplicating by
// identity; it returns cl itself when f changed nothing.
func mapAlts(cl *ifcCallable, f func(*ifcFn) *ifcFn) *ifcCallable {
	changed := false
	alts := make([]*ifcFn, len(cl.alts))
	for i, a := range cl.alts {
		alts[i] = f(a)
		changed = changed || alts[i] != a
	}
	if !changed {
		return cl
	}
	var out *ifcCallable
	for _, a := range alts {
		out = joinCallable(out, single(a))
	}
	return out
}

// cutDeferred applies f to every callable of ds; it returns ds itself when f
// changed nothing.
func cutDeferred(ds []ifcDeferred, f func(*ifcCallable) *ifcCallable) []ifcDeferred {
	var out []ifcDeferred
	for i, d := range ds {
		nd := ifcDeferred{target: f(d.target), via: d.via, args: d.args}
		argsChanged := false
		for j, x := range d.args {
			if fx := f(x.fn); fx != x.fn {
				if !argsChanged {
					nd.args = append([]ifcVal(nil), d.args...)
					argsChanged = true
				}
				nd.args[j] = ifcVal{label: x.label, fn: fx, shape: x.shape}
			}
		}
		if out == nil && (nd.target != d.target || argsChanged) {
			out = append(make([]ifcDeferred, 0, len(ds)), ds[:i]...)
		}
		if out != nil {
			out = append(out, nd)
		}
	}
	if out == nil {
		return ds
	}
	return out
}

func sameDeferred(a, b []ifcDeferred) bool {
	return len(a) == len(b) && (len(a) == 0 || &a[0] == &b[0])
}
