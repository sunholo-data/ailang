package types

import (
	"sort"
	"strings"

	"github.com/sunholo-data/ailang/internal/ast"
)

// ifc_param_bound_struct.go — position-precise structural parameter-bound
// checking (#2196).
//
// Values carry a flat join label (ifcVal.label) for general propagation, and
// composite expressions (records, tuples, lists, arrays, constructors) also
// carry an optional ifcShape mapping each syntactic position to its child
// ifcVal. When a call checks an argument against a parameter's declared type,
// checkArgDemand walks the parameter type alongside arg.shape so sibling
// positions keep distinct bounds:
//
//   - `{ a: string<sqlsafe>, b: string<email> }` rejects `{ a: email, b: sqlsafe }`
//     instead of admitting it under the flat join cover `<sqlsafe, email>`;
//   - `{ q: string<sqlsafe>, note: string }` admits an unlabelled sibling field
//     without conflating it with `q`'s cover.
//
// Whenever shape is absent or does not match the parameter type, checking falls
// back to the flat bound on arg.label (always sound).

// ifcShape tracks per-position abstract values for composite expressions.
// Children carry only labels and optional nested shapes (fn is always nil on
// shape children because the enclosing ifcVal.fn already carries the join of
// all child callables, and walkStructDemand only inspects labels).
const (
	ifcMaxShapeDepth = 4
	ifcMaxShapeNodes = 32
)

type ifcShape struct {
	fields map[string]ifcVal // record fields
	elems  []ifcVal          // tuple elements or constructor fields
	list   *ifcVal           // list/array element join
	ctor   string            // constructor name when constructed via Ctor(...)
}

func shapeChild(v ifcVal) ifcVal {
	return ifcVal{label: v.label, shape: v.shape}
}

// normalizeShape bounds a shape's depth and total node count (dropping deeper
// subtrees to nil while keeping their joined labels — always sound because
// walkStructDemand falls back to the conservative flat bound) and collapses
// uniform non-ADT shapes whose children all share parentLabel with no nested
// shape (exact: checking L against every field bound equals checking L against
// their meet). ADT constructor shapes are kept even when uniform because
// paramBoundIn meets across sibling constructors.
func normalizeShape(parentLabel Label, s *ifcShape, maxDepth int) *ifcShape {
	if s == nil || maxDepth <= 0 {
		return nil
	}
	budget := ifcMaxShapeNodes
	return normalizeShapeBudget(parentLabel, s, maxDepth, &budget)
}

func normalizeShapeBudget(parentLabel Label, s *ifcShape, depthLeft int, budget *int) *ifcShape {
	if s == nil || depthLeft <= 0 || *budget <= 0 {
		return nil
	}
	*budget--
	normVal := func(v ifcVal) ifcVal {
		return ifcVal{
			label: v.label,
			shape: normalizeShapeBudget(v.label, v.shape, depthLeft-1, budget),
		}
	}
	if len(s.fields) > 0 {
		fields := make(map[string]ifcVal, len(s.fields))
		uniform := true
		for k, v := range s.fields {
			nv := normVal(v)
			fields[k] = nv
			if nv.shape != nil || !LabelEqual(nv.label, parentLabel) {
				uniform = false
			}
		}
		if uniform {
			return nil
		}
		return &ifcShape{fields: fields}
	}
	if len(s.elems) > 0 {
		elems := make([]ifcVal, len(s.elems))
		uniform := s.ctor == ""
		for i, e := range s.elems {
			ne := normVal(e)
			elems[i] = ne
			if ne.shape != nil || !LabelEqual(ne.label, parentLabel) {
				uniform = false
			}
		}
		if uniform {
			return nil
		}
		return &ifcShape{ctor: s.ctor, elems: elems}
	}
	if s.list != nil {
		nl := normVal(*s.list)
		if nl.shape == nil && LabelEqual(nl.label, parentLabel) {
			return nil
		}
		return &ifcShape{list: &nl}
	}
	if s.ctor != "" {
		return &ifcShape{ctor: s.ctor}
	}
	return nil
}

func joinShape(a, b *ifcShape) *ifcShape {
	if a == nil || b == nil {
		return nil
	}
	if len(a.fields) > 0 && len(b.fields) > 0 {
		fields := make(map[string]ifcVal, len(a.fields))
		for k, av := range a.fields {
			if bv, ok := b.fields[k]; ok {
				fields[k] = shapeChild(joinVals(av, bv))
			}
		}
		if len(fields) > 0 {
			return &ifcShape{fields: fields}
		}
		return nil
	}
	if a.ctor == b.ctor && len(a.elems) > 0 && len(a.elems) == len(b.elems) {
		elems := make([]ifcVal, len(a.elems))
		for i := range a.elems {
			elems[i] = shapeChild(joinVals(a.elems[i], b.elems[i]))
		}
		return &ifcShape{ctor: a.ctor, elems: elems}
	}
	if a.list != nil && b.list != nil {
		j := shapeChild(joinVals(*a.list, *b.list))
		return &ifcShape{list: &j}
	}
	return nil
}

func shapeKey(s *ifcShape) string {
	return shapeKeyDepth(s, 0)
}

func shapeKeyDepth(s *ifcShape, depth int) string {
	if s == nil || depth > ifcMaxShapeDepth {
		return ""
	}
	valKey := func(v ifcVal) string {
		sk := shapeKeyDepth(v.shape, depth+1)
		if sk != "" {
			return v.label.String() + "#" + sk
		}
		return v.label.String()
	}
	if len(s.fields) > 0 {
		keys := make([]string, 0, len(s.fields))
		for k := range s.fields {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		parts := make([]string, len(keys))
		for i, k := range keys {
			parts[i] = k + ":" + valKey(s.fields[k])
		}
		return "{" + strings.Join(parts, ",") + "}"
	}
	if len(s.elems) > 0 {
		parts := make([]string, len(s.elems))
		for i, e := range s.elems {
			parts[i] = valKey(e)
		}
		if s.ctor != "" {
			return s.ctor + "(" + strings.Join(parts, ",") + ")"
		}
		return "(" + strings.Join(parts, ",") + ")"
	}
	if s.list != nil {
		return "[" + valKey(*s.list) + "]"
	}
	if s.ctor != "" {
		return s.ctor + "()"
	}
	return ""
}

func (c *ifcChecker) trimShape(parentLabel Label, s *ifcShape, keepConcrete bool, depth int) *ifcShape {
	if s == nil || depth >= ifcMaxShapeDepth {
		return nil
	}
	trimVal := func(v ifcVal) ifcVal {
		l := c.activeRho(v.label)
		if keepConcrete {
			l = LabelJoin(l, eraseRho(v.label))
		}
		return ifcVal{label: l, shape: c.trimShape(l, v.shape, keepConcrete, depth+1)}
	}
	var out *ifcShape
	if len(s.fields) > 0 {
		fields := make(map[string]ifcVal, len(s.fields))
		for k, v := range s.fields {
			fields[k] = trimVal(v)
		}
		out = &ifcShape{fields: fields}
	} else if len(s.elems) > 0 {
		elems := make([]ifcVal, len(s.elems))
		for i, e := range s.elems {
			elems[i] = trimVal(e)
		}
		out = &ifcShape{ctor: s.ctor, elems: elems}
	} else if s.list != nil {
		v := trimVal(*s.list)
		out = &ifcShape{list: &v}
	} else if s.ctor != "" {
		out = &ifcShape{ctor: s.ctor}
	}
	return normalizeShape(parentLabel, out, ifcMaxShapeDepth-depth)
}

func (c *ifcChecker) substShape(v ifcVal, owner string, args []ifcVal, depth int) *ifcShape {
	if depth >= ifcMaxShapeDepth {
		return nil
	}
	if v.shape == nil {
		// If v.label is a bare single label variable of owner, preserve the
		// corresponding actual argument's shape through replay, bounded to
		// remaining depth so recursive calls cannot build unbounded trees.
		parts := normalisedParts(v.label)
		if len(parts) == 1 {
			if lv, ok := parts[0].(labelVar); ok {
				if r, ok := c.rhoRefOf(lv.name); ok && r.owner == owner && r.idx < len(args) {
					return normalizeShape(args[r.idx].label, args[r.idx].shape, ifcMaxShapeDepth-depth)
				}
			}
		}
		return nil
	}
	s := v.shape
	parentLabel := c.substLabel(v.label, owner, args)
	subVal := func(x ifcVal) ifcVal {
		return ifcVal{
			label: c.substLabel(x.label, owner, args),
			shape: c.substShape(x, owner, args, depth+1),
		}
	}
	var out *ifcShape
	if len(s.fields) > 0 {
		fields := make(map[string]ifcVal, len(s.fields))
		for k, fv := range s.fields {
			fields[k] = subVal(fv)
		}
		out = &ifcShape{fields: fields}
	} else if len(s.elems) > 0 {
		elems := make([]ifcVal, len(s.elems))
		for i, e := range s.elems {
			elems[i] = subVal(e)
		}
		out = &ifcShape{ctor: s.ctor, elems: elems}
	} else if s.list != nil {
		lv := subVal(*s.list)
		out = &ifcShape{list: &lv}
	} else if s.ctor != "" {
		out = &ifcShape{ctor: s.ctor}
	}
	return normalizeShape(parentLabel, out, ifcMaxShapeDepth-depth)
}

// paramBoundIn computes the flat bound of t starting from an accumulated path
// and generic parameter bindings.
func (ts *ifcTypes) paramBoundIn(t ast.Type, path ifcPath, params map[string]ifcTypeArg) ifcBound {
	w := &ifcBoundWalk{done: map[ifcBoundKey]bool{}, scopes: map[string]map[string]ifcTypeArg{},
		canon: map[ifcCanonKey]int{}, interned: map[string]int{}}
	w.size, w.limit = ts.boundWork(t)
	b := ifcBound{walk: w, has: path.name != "" || path.contra}
	ts.addBound(&b, t, path, params, map[string]bool{}, 0)
	b.walk = nil
	if b.has && b.cover == nil {
		b.cover = LabelBottom()
	}
	return b
}

// checkArgDemand checks one argument against parameter demand d, walking d.typ
// position-precisely when arg carries a matching ifcShape. Returns true when
// the argument was checked structurally (so the caller should not re-run the
// flat demand check), along with any per-position symbolic demands to record.
func (c *ifcChecker) checkArgDemand(at *ast.FuncCall, callee string, d ifcDemand, arg ifcVal, via []string) bool {
	if d.typ == nil || arg.shape == nil {
		return false
	}
	c.walkStructDemand(at, callee, d, d.typ, arg, ifcPath{}, nil, nil, via, 0)
	return true
}

func (c *ifcChecker) walkStructDemand(
	at *ast.FuncCall,
	callee string,
	root ifcDemand,
	t ast.Type,
	arg ifcVal,
	path ifcPath,
	forbid []string,
	params map[string]ifcTypeArg,
	via []string,
	depth int,
) {
	if depth > ifcAnalysisDepth {
		panic(ifcAnalysisLimit{reason: "structural parameter bound nesting", where: c.where})
	}
	// Unwrap labels, bound type parameters, and type aliases while accumulating
	// path labels and outer refinements.
	for steps := 0; steps < ifcAnalysisDepth && t != nil; steps++ {
		switch tt := t.(type) {
		case *ast.LabelledType:
			if tt.Label != nil {
				path = path.with(tt.Label.Name)
			}
			if tt.Refinement != nil {
				forbid = append(append([]string(nil), forbid...), tt.Refinement.NotLabel)
				// Enforce an outer refinement on the whole value immediately.
				c.checkLeafDemand(at, callee, ifcDemand{param: root.param, typ: root.typ, forbid: []string{tt.Refinement.NotLabel}}, arg, via)
			}
			t = tt.Base
			continue
		case *ast.TypeVar:
			if bound, ok := params[tt.Name]; ok {
				t, params = bound.t, bound.params
				continue
			}
		case *ast.SimpleType:
			if bound, ok := params[tt.Name]; ok {
				t, params = bound.t, bound.params
				continue
			}
			if td, ok := c.types.decl(tt.Name); ok && len(td.TypeParams) == 0 {
				if alias, ok := td.Definition.(*ast.TypeAlias); ok && alias.Target != nil {
					t, params = alias.Target, nil
					continue
				}
			}
		case *ast.TypeApp:
			if td, ok := c.types.decl(tt.Constructor); ok {
				if alias, ok := td.Definition.(*ast.TypeAlias); ok && alias.Target != nil {
					next := make(map[string]ifcTypeArg, len(td.TypeParams))
					for i, p := range td.TypeParams {
						if i < len(tt.Args) {
							next[p] = ifcTypeArg{t: tt.Args[i], params: params}
						}
					}
					t, params = alias.Target, next
					continue
				}
			}
		}
		break
	}

	if arg.shape != nil && t != nil {
		// Record type (inline or declared, including generic record declarations).
		if rt, recParams := c.resolveRecordStruct(t, params); rt != nil && len(arg.shape.fields) > 0 {
			for _, f := range rt.Fields {
				if f == nil {
					continue
				}
				if fv, ok := arg.shape.fields[f.Name]; ok {
					c.walkStructDemand(at, callee, root, f.Type, fv, path, forbid, recParams, via, depth+1)
				} else {
					c.walkLeafType(at, callee, root, f.Type, arg, path, forbid, recParams, via)
				}
			}
			return
		}
		// Tuple type.
		if tt, ok := t.(*ast.TupleType); ok && arg.shape.ctor == "" && len(arg.shape.elems) == len(tt.Elements) {
			for i, elemType := range tt.Elements {
				c.walkStructDemand(at, callee, root, elemType, arg.shape.elems[i], path, forbid, params, via, depth+1)
			}
			return
		}
		// List / Array type (surface AST may represent [T] as ListType or TypeApp "list").
		if arg.shape.list != nil {
			switch lt := t.(type) {
			case *ast.ListType:
				c.walkStructDemand(at, callee, root, lt.Element, *arg.shape.list, path, forbid, params, via, depth+1)
				return
			case *ast.ArrayType:
				c.walkStructDemand(at, callee, root, lt.Element, *arg.shape.list, path, forbid, params, via, depth+1)
				return
			case *ast.TypeApp:
				if (lt.Constructor == "list" || lt.Constructor == "Array") && len(lt.Args) == 1 {
					c.walkStructDemand(at, callee, root, lt.Args[0], *arg.shape.list, path, forbid, params, via, depth+1)
					return
				}
			}
		}
		// ADT constructor application.
		if arg.shape.ctor != "" {
			if fieldTypes, ctorParams, matched := c.resolveCtorFields(t, params, arg.shape.ctor); matched && len(fieldTypes) == len(arg.shape.elems) {
				for i, ft := range fieldTypes {
					c.walkStructDemand(at, callee, root, ft, arg.shape.elems[i], path, forbid, ctorParams, via, depth+1)
				}
				return
			}
		}
	}

	c.walkLeafType(at, callee, root, t, arg, path, forbid, params, via)
}

func (c *ifcChecker) walkLeafType(
	at *ast.FuncCall,
	callee string,
	root ifcDemand,
	t ast.Type,
	arg ifcVal,
	path ifcPath,
	forbid []string,
	params map[string]ifcTypeArg,
	via []string,
) {
	b := c.types.paramBoundIn(t, path, params)
	for _, f := range forbid {
		b.addForbid(f)
	}
	dm := ifcDemand{param: root.param, typ: root.typ, forbid: b.forbidden()}
	if b.has {
		dm.covers = []Label{b.cover}
	}
	c.checkLeafDemand(at, callee, canonicalDemand(dm), arg, via)
}

func (c *ifcChecker) checkLeafDemand(at *ast.FuncCall, callee string, d ifcDemand, arg ifcVal, via []string) {
	if d.empty() {
		return
	}
	if !c.silent {
		c.addErrs(demandErrors(at, callee, d, eraseRho(arg.label), via))
	}
	if !LabelEqual(c.activeRho(arg.label), LabelBottom()) {
		c.recordDeferred(single(&ifcFn{kind: fnDeclared, name: callee, params: []ifcDemand{d}}), []ifcVal{arg}, via, false)
	}
}

func (c *ifcChecker) resolveRecordStruct(t ast.Type, params map[string]ifcTypeArg) (*ast.RecordType, map[string]ifcTypeArg) {
	switch tt := t.(type) {
	case *ast.RecordType:
		return tt, params
	case *ast.SimpleType:
		if td, ok := c.types.decl(tt.Name); ok && len(td.TypeParams) == 0 {
			if rt, ok := td.Definition.(*ast.RecordType); ok {
				return rt, nil
			}
		}
	case *ast.TypeApp:
		if td, ok := c.types.decl(tt.Constructor); ok {
			if rt, ok := td.Definition.(*ast.RecordType); ok {
				next := make(map[string]ifcTypeArg, len(td.TypeParams))
				for i, p := range td.TypeParams {
					if i < len(tt.Args) {
						next[p] = ifcTypeArg{t: tt.Args[i], params: params}
					}
				}
				return rt, next
			}
		}
	}
	return nil, nil
}

func (c *ifcChecker) resolveCtorFields(t ast.Type, params map[string]ifcTypeArg, ctorName string) ([]ast.Type, map[string]ifcTypeArg, bool) {
	var name string
	var args []ast.Type
	switch tt := t.(type) {
	case *ast.SimpleType:
		name = tt.Name
	case *ast.TypeApp:
		name = tt.Constructor
		args = tt.Args
	default:
		return nil, nil, false
	}
	if td, ok := c.types.decl(name); ok {
		if alg, ok := td.Definition.(*ast.AlgebraicType); ok {
			for _, ctor := range alg.Constructors {
				if ctor != nil && ctor.Name == ctorName {
					next := make(map[string]ifcTypeArg, len(td.TypeParams))
					for i, p := range td.TypeParams {
						if i < len(args) {
							next[p] = ifcTypeArg{t: args[i], params: params}
						}
					}
					fields := make([]ast.Type, 0, len(ctor.Fields))
					for _, f := range ctor.Fields {
						if f != nil {
							fields = append(fields, f.Type)
						}
					}
					return fields, next, true
				}
			}
		}
		return nil, nil, false
	}
	// Builtin Option / Result constructors.
	switch {
	case name == "Option" && ctorName == "Some" && len(args) == 1:
		return []ast.Type{args[0]}, params, true
	case name == "Option" && ctorName == "None":
		return nil, params, true
	case name == "Result" && ctorName == "Ok" && len(args) == 2:
		return []ast.Type{args[0]}, params, true
	case name == "Result" && ctorName == "Err" && len(args) == 2:
		return []ast.Type{args[1]}, params, true
	}
	return nil, nil, false
}

func (c *ifcChecker) recordVal(e *ast.Record, env ifcEnv) ifcVal {
	result := ifcVal{label: LabelBottom()}
	fields := make(map[string]ifcVal, len(e.Fields))
	for _, f := range e.Fields {
		fv := c.valueOf(f.Value, env)
		fields[f.Name] = shapeChild(fv)
		result.label = LabelJoin(result.label, fv.label)
		result.fn = joinCallable(result.fn, fv.fn)
	}
	if len(fields) > 0 {
		result.shape = normalizeShape(result.label, &ifcShape{fields: fields}, ifcMaxShapeDepth)
	}
	return result
}

func (c *ifcChecker) recordUpdateVal(e *ast.RecordUpdate, env ifcEnv) ifcVal {
	base := c.valueOf(e.Base, env)
	result := ifcVal{label: base.label, fn: base.fn}
	var fields map[string]ifcVal
	if base.shape != nil && len(base.shape.fields) > 0 {
		fields = make(map[string]ifcVal, len(base.shape.fields)+len(e.Fields))
		for k, v := range base.shape.fields {
			fields[k] = shapeChild(v)
		}
	}
	for _, f := range e.Fields {
		fv := c.valueOf(f.Value, env)
		if fields != nil {
			fields[f.Name] = shapeChild(fv)
		}
		result.label = LabelJoin(result.label, fv.label)
		result.fn = joinCallable(result.fn, fv.fn)
	}
	if len(fields) > 0 {
		result.shape = normalizeShape(result.label, &ifcShape{fields: fields}, ifcMaxShapeDepth)
	}
	return result
}

func (c *ifcChecker) joinListElems(elems []ast.Expr, env ifcEnv) ifcVal {
	if len(elems) == 0 {
		return ifcVal{label: LabelBottom()}
	}
	vals := make([]ifcVal, len(elems))
	for i, el := range elems {
		vals[i] = c.valueOf(el, env)
	}
	joined := joinVals(vals...)
	elem := shapeChild(joined)
	return ifcVal{
		label: joined.label,
		fn:    joined.fn,
		shape: normalizeShape(joined.label, &ifcShape{list: &elem}, ifcMaxShapeDepth),
	}
}

func (c *ifcChecker) joinTupleElems(elems []ast.Expr, env ifcEnv) ifcVal {
	result := ifcVal{label: LabelBottom()}
	parts := make([]ifcVal, len(elems))
	for i, el := range elems {
		ev := c.valueOf(el, env)
		parts[i] = shapeChild(ev)
		result.label = LabelJoin(result.label, ev.label)
		result.fn = joinCallable(result.fn, ev.fn)
	}
	if len(parts) > 0 {
		result.shape = normalizeShape(result.label, &ifcShape{elems: parts}, ifcMaxShapeDepth)
	}
	return result
}
