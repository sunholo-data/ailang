package smt

import (
	"github.com/sunholo-data/ailang/internal/core"
	"github.com/sunholo-data/ailang/internal/types"
)

// activeVarSorts tracks lexically scoped SMT sorts of source parameters,
// define-fun arguments, let bindings, and pattern binders so match scrutinees
// resolve record pattern constructors deterministically even without CoreTI.
var activeVarSorts map[string]string

func recordVarSort(name string, t types.Type) {
	if activeVarSorts == nil || name == "" || t == nil {
		return
	}
	if s, err := MapType(t); err == nil && s != "" {
		activeVarSorts[name] = resolveASTAliasSortName(s)
	}
}

// Local binders shadow the symbolic parameter constants. Keep expression
// encoding lexical: a parameter's $p_ rename cannot capture a let or pattern var.
func withoutParameterRenames(names []string) func() {
	previous := activeParamRenames
	local := make(map[string]string, len(previous))
	for name, value := range previous {
		local[name] = value
	}
	for _, name := range names {
		delete(local, name)
	}
	activeParamRenames = local

	prevSorts := activeVarSorts
	if prevSorts != nil {
		localSorts := make(map[string]string, len(prevSorts))
		for name, value := range prevSorts {
			localSorts[name] = value
		}
		for _, name := range names {
			delete(localSorts, name)
		}
		activeVarSorts = localSorts
	}
	return func() {
		activeParamRenames = previous
		activeVarSorts = prevSorts
	}
}

func patternBinders(p core.CorePattern) []string {
	switch x := p.(type) {
	case *core.VarPattern:
		return []string{x.Name}
	case *core.ConstructorPattern:
		var names []string
		for _, arg := range x.Args {
			names = append(names, patternBinders(arg)...)
		}
		return names
	case *core.ListPattern:
		var names []string
		for _, el := range x.Elements {
			names = append(names, patternBinders(el)...)
		}
		if x.Tail != nil {
			names = append(names, patternBinders(*x.Tail)...)
		}
		return names
	case *core.TuplePattern:
		var names []string
		for _, el := range x.Elements {
			names = append(names, patternBinders(el)...)
		}
		return names
	case *core.RecordPattern:
		var names []string
		for _, arg := range x.Fields {
			names = append(names, patternBinders(arg)...)
		}
		return names
	}
	return nil
}

func collectPatternBinderSorts(p core.CorePattern, sort string, out map[string]string) {
	if p == nil || sort == "" {
		return
	}
	sort = resolveASTAliasSortName(sort)
	switch x := p.(type) {
	case *core.VarPattern:
		out[x.Name] = sort
	case *core.ConstructorPattern:
		if fields, ok := constructorFields(sort, x.Name); ok && len(fields) == len(x.Args) {
			for i, arg := range x.Args {
				collectPatternBinderSorts(arg, fields[i].Sort, out)
			}
		}
	case *core.RecordPattern:
		if activeRecordTypes != nil {
			if info := activeRecordTypes[sort]; info != nil {
				for field, sub := range x.Fields {
					collectPatternBinderSorts(sub, info.FieldSorts[field], out)
				}
			}
		}
	case *core.ListPattern:
		if elem, ok := seqElemSort(sort); ok {
			for _, el := range x.Elements {
				collectPatternBinderSorts(el, elem, out)
			}
			if x.Tail != nil {
				collectPatternBinderSorts(*x.Tail, sort, out)
			}
		}
	}
}

// encodePatternScoped encodes an arm's body or guard with each variable the
// pattern binds referring to its letSymbol, the symbol every pattern encoder
// binds it under. A raw name would collide with a declared accessor or
// function of the same name (`Some(p) => p.p` was a Z3 error), as for let (#215).
func encodePatternScoped(expr core.CoreExpr, p core.CorePattern) (string, error) {
	return encodePatternScopedWithHint(expr, p, "", "")
}

func encodePatternScopedWithHint(expr core.CoreExpr, p core.CorePattern, scrutSort, expectedSort string) (string, error) {
	previous := activeParamRenames
	local := make(map[string]string, len(previous))
	for k, v := range previous {
		local[k] = v
	}
	binders := patternBinders(p)
	for _, name := range binders {
		local[name] = letSymbol(name)
	}
	activeParamRenames = local

	prevSorts := activeVarSorts
	localSorts := make(map[string]string, len(prevSorts)+len(binders))
	for k, v := range prevSorts {
		localSorts[k] = v
	}
	for _, name := range binders {
		delete(localSorts, name)
	}
	collectPatternBinderSorts(p, scrutSort, localSorts)
	activeVarSorts = localSorts
	defer func() {
		activeParamRenames = previous
		activeVarSorts = prevSorts
	}()
	return encodeExprWithSortHint(expr, expectedSort)
}

// letSymbol is the SMT symbol a Core let binds name under. The $l_ prefix keeps
// a local from colliding with a declared accessor, constructor or function of
// the same name (#215); $p_ is the parameter prefix, so the two cannot clash.
func letSymbol(name string) string {
	return "$l_" + name
}

// encodeLetRenamed encodes expr with name referring to the let-bound symbol.
func encodeLetRenamed(expr core.CoreExpr, name, symbol string) (string, error) {
	return encodeLetRenamedWithHint(expr, name, symbol, "", "")
}

func encodeLetRenamedWithHint(expr core.CoreExpr, name, symbol, varSort, expectedSort string) (string, error) {
	previous := activeParamRenames
	local := make(map[string]string, len(previous)+1)
	for k, v := range previous {
		local[k] = v
	}
	local[name] = symbol
	activeParamRenames = local

	prevSorts := activeVarSorts
	localSorts := make(map[string]string, len(prevSorts)+1)
	for k, v := range prevSorts {
		localSorts[k] = v
	}
	if varSort != "" {
		localSorts[name] = resolveASTAliasSortName(varSort)
	} else {
		delete(localSorts, name)
	}
	activeVarSorts = localSorts
	defer func() {
		activeParamRenames = previous
		activeVarSorts = prevSorts
	}()
	return encodeExprWithSortHint(expr, expectedSort)
}

// argSymbol is the SMT name a define-fun binds a source parameter under: a
// helper's or an unrolled function's parameter named like a record accessor
// (`guidance(s, phase, target)` reading `t.target`) otherwise shadows the
// accessor and Z3 rejects the application. Same hygiene as letSymbol ($l_)
// and captureSymbol ($c_).
func argSymbol(name string) string {
	return "$a_" + name
}

// withArgRenames runs encode with each of params' source names bound to its
// argSymbol, and returns params renamed to match, for the define-fun header.
func withArgRenames(params []FunctionParam, encode func() (string, error)) ([]FunctionParam, string, error) {
	previous := activeParamRenames
	local := make(map[string]string, len(previous)+len(params))
	for k, v := range previous {
		local[k] = v
	}
	prevSorts := activeVarSorts
	localSorts := make(map[string]string, len(prevSorts)+len(params))
	for k, v := range prevSorts {
		localSorts[k] = v
	}
	renamed := make([]FunctionParam, len(params))
	for i, p := range params {
		renamed[i] = p
		renamed[i].Name = argSymbol(p.Name)
		local[p.Name] = renamed[i].Name
		if p.Type != nil {
			if s, err := MapType(p.Type); err == nil && s != "" {
				localSorts[p.Name] = resolveASTAliasSortName(s)
			}
		} else {
			delete(localSorts, p.Name)
		}
	}
	activeParamRenames = local
	activeVarSorts = localSorts
	defer func() {
		activeParamRenames = previous
		activeVarSorts = prevSorts
	}()
	out, err := encode()
	return renamed, out, err
}
