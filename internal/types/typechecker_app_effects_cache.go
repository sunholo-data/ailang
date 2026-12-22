package types

// envRowFrame caches the bindings in a single TypeEnv frame that may own
// effect rows (or contain type variables, arrows, or aliases that could resolve
// to them), plus a skip pointer to the nearest ancestor frame before base that
// also contains any (#2903).
type envRowFrame struct {
	types []Type
	next  *TypeEnv
}

type envRowCacheState struct {
	frames map[*TypeEnv]envRowFrame
	base   *TypeEnv
	epoch  uint64
}

const maxQuickRowCheckDepth = 8

func (tc *CoreTypeChecker) resetEnvRowCache(base *TypeEnv) {
	epoch := envEpoch.Load()
	if tc.envRowCache.base != base || tc.envRowCache.epoch != epoch || tc.envRowCache.frames == nil {
		if tc.envRowCache.frames == nil {
			tc.envRowCache.frames = make(map[*TypeEnv]envRowFrame)
		} else {
			clear(tc.envRowCache.frames)
		}
		tc.envRowCache.base = base
		tc.envRowCache.epoch = epoch
	}
}

// envRowFrameFor returns the cached envRowFrame for env relative to base.
// The prefix of uncached frames is walked iteratively so deep let chains
// never overflow the stack.
func (tc *CoreTypeChecker) envRowFrameFor(env, base *TypeEnv) envRowFrame {
	if env == nil || env == base {
		return envRowFrame{}
	}
	tc.resetEnvRowCache(base)
	var uncached []*TypeEnv
	cur := env
	for cur != nil && cur != base {
		if _, ok := tc.envRowCache.frames[cur]; ok {
			break
		}
		uncached = append(uncached, cur)
		cur = cur.parent
	}
	var nextNonEmpty *TypeEnv
	if cur != nil && cur != base {
		cached := tc.envRowCache.frames[cur]
		if len(cached.types) > 0 {
			nextNonEmpty = cur
		} else {
			nextNonEmpty = cached.next
		}
	}
	for i := len(uncached) - 1; i >= 0; i-- {
		f := uncached[i]
		var kept []Type
		for _, binding := range f.bindings {
			if typ, ok := binding.(Type); ok && tc.mayOwnEffectRow(typ, 0) {
				kept = append(kept, typ)
			}
		}
		tc.envRowCache.frames[f] = envRowFrame{types: kept, next: nextNonEmpty}
		if len(kept) > 0 {
			nextNonEmpty = f
		}
	}
	return tc.envRowCache.frames[env]
}

// implicitRowsAboveUsingCache computes the same set as TypeEnv.implicitRowsAbove
// while skipping frames whose bindings cannot contain any function or effect row.
func (tc *CoreTypeChecker) implicitRowsAboveUsingCache(env, base *TypeEnv, expand func(Type) Type, work *unifyWork) map[string]bool {
	rows := make(map[string]bool)
	var written map[string]bool
	for e := env; e != nil && e != base; {
		frame := tc.envRowFrameFor(e, base)
		for _, typ := range frame.types {
			envScanBindings.Add(1)
			callerSuppliedArrows(typ, true, expand, work, func(fn *TFunc2, nested bool) {
				if fn.EffectRow == nil || fn.EffectRow.Tail == nil {
					return
				}
				if fn.ConcreteEffectContract || fn.ImplicitEffectContract && !nested {
					rows[fn.EffectRow.Tail.Name] = true
				} else if !fn.ImplicitEffectContract && !fn.ConcreteEffectContract {
					if written == nil {
						written = make(map[string]bool)
					}
					written[fn.EffectRow.Tail.Name] = true
				}
			})
		}
		e = frame.next
	}
	for name := range written {
		delete(rows, name)
	}
	return rows
}

// mayOwnEffectRow conservatively reports whether t could contain a TVar,
// RowVar, TFunc2, or parameterized/deep alias that might own or resolve to an
// effect row. Returns false only for demonstrably closed, arrow-free types
// (primitives, ADTs, closed records of such types, and nullary aliases to them).
func (tc *CoreTypeChecker) mayOwnEffectRow(t Type, depth int) bool {
	if t == nil {
		return false
	}
	if depth > maxQuickRowCheckDepth {
		return true
	}
	switch x := t.(type) {
	case *TCon:
		key := x.KeyOf()
		if tc.newtypes[key] {
			return false
		}
		target, isAlias := tc.aliasEnv[key]
		if !isAlias {
			return false
		}
		if len(tc.aliasParams[key]) > 0 {
			return true
		}
		return tc.mayOwnEffectRow(target, depth+1)
	case *TVar, *TVar2, *Row, *RowVar, *TFunc2:
		return true
	case *TList:
		return tc.mayOwnEffectRow(x.Element, depth+1)
	case *TArray:
		return tc.mayOwnEffectRow(x.Element, depth+1)
	case *TMap:
		return tc.mayOwnEffectRow(x.Key, depth+1) || tc.mayOwnEffectRow(x.Value, depth+1)
	case *TTuple:
		for _, elem := range x.Elements {
			if tc.mayOwnEffectRow(elem, depth+1) {
				return true
			}
		}
		return false
	case *TApp:
		head, args := decomposeApp(x)
		if con, ok := head.(*TCon); ok {
			if _, isAlias := tc.aliasEnv[con.KeyOf()]; isAlias {
				return true
			}
		} else if tc.mayOwnEffectRow(head, depth+1) {
			return true
		}
		for _, arg := range args {
			if tc.mayOwnEffectRow(arg, depth+1) {
				return true
			}
		}
		return false
	case *TRecord:
		if x.Row != nil && tc.mayOwnEffectRow(x.Row, depth+1) {
			return true
		}
		for _, ft := range x.Fields {
			if tc.mayOwnEffectRow(ft, depth+1) {
				return true
			}
		}
		return false
	case *TRecordOpen:
		if x.Row != nil && tc.mayOwnEffectRow(x.Row, depth+1) {
			return true
		}
		for _, ft := range x.Fields {
			if tc.mayOwnEffectRow(ft, depth+1) {
				return true
			}
		}
		return false
	case *TRecord2:
		if x.Row != nil {
			if x.Row.Tail != nil {
				return true
			}
			for _, ft := range x.Row.Labels {
				if tc.mayOwnEffectRow(ft, depth+1) {
					return true
				}
			}
		}
		return false
	default:
		return true
	}
}

// mayHaveContractExtras conservatively reports whether t could contain any
// arrow with a ConcreteEffectContract, ImplicitEffectContract, or open tail
// (or a TVar/alias that could substitute to one). Used to skip allocating
// callerSuppliedArrows traversal state on closed pure types (#2903).
func (tc *CoreTypeChecker) mayHaveContractExtras(t Type, depth int) bool {
	if t == nil {
		return false
	}
	if depth > maxQuickRowCheckDepth {
		return true
	}
	switch x := t.(type) {
	case *TFunc2:
		if x.EffectRow != nil && (x.ConcreteEffectContract || x.ImplicitEffectContract || x.EffectRow.Tail != nil) {
			return true
		}
		for _, p := range x.Params {
			if tc.mayHaveContractExtras(p, depth+1) {
				return true
			}
		}
		return tc.mayHaveContractExtras(x.Return, depth+1)
	case *TCon:
		key := x.KeyOf()
		if tc.newtypes[key] {
			return false
		}
		target, isAlias := tc.aliasEnv[key]
		if !isAlias {
			return false
		}
		if len(tc.aliasParams[key]) > 0 {
			return true
		}
		return tc.mayHaveContractExtras(target, depth+1)
	case *TVar, *TVar2, *Row, *RowVar:
		return true
	case *TList:
		return tc.mayHaveContractExtras(x.Element, depth+1)
	case *TArray:
		return tc.mayHaveContractExtras(x.Element, depth+1)
	case *TMap:
		return tc.mayHaveContractExtras(x.Key, depth+1) || tc.mayHaveContractExtras(x.Value, depth+1)
	case *TTuple:
		for _, elem := range x.Elements {
			if tc.mayHaveContractExtras(elem, depth+1) {
				return true
			}
		}
		return false
	case *TApp:
		head, args := decomposeApp(x)
		if con, ok := head.(*TCon); ok {
			if _, isAlias := tc.aliasEnv[con.KeyOf()]; isAlias {
				return true
			}
		} else if tc.mayHaveContractExtras(head, depth+1) {
			return true
		}
		for _, arg := range args {
			if tc.mayHaveContractExtras(arg, depth+1) {
				return true
			}
		}
		return false
	case *TRecord:
		if x.Row != nil && tc.mayHaveContractExtras(x.Row, depth+1) {
			return true
		}
		for _, ft := range x.Fields {
			if tc.mayHaveContractExtras(ft, depth+1) {
				return true
			}
		}
		return false
	case *TRecordOpen:
		if x.Row != nil && tc.mayHaveContractExtras(x.Row, depth+1) {
			return true
		}
		for _, ft := range x.Fields {
			if tc.mayHaveContractExtras(ft, depth+1) {
				return true
			}
		}
		return false
	case *TRecord2:
		if x.Row != nil {
			if x.Row.Tail != nil {
				return true
			}
			for _, ft := range x.Row.Labels {
				if tc.mayHaveContractExtras(ft, depth+1) {
					return true
				}
			}
		}
		return false
	default:
		return true
	}
}
