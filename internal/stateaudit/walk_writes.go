package stateaudit

import (
	"github.com/sunholo-data/ailang/internal/core"
	"github.com/sunholo-data/ailang/internal/types"
)

// match records the match for coverage, recognises a string-mode access
// compared against literal patterns, and walks the arms with their pattern
// variables in scope.
func (w *walker) match(x *core.Match, c ctx) {
	w.matches = append(w.matches, &matchSite{fn: w.fn, m: x, arms: c.arms})
	if !w.literalMatch(x, c) {
		w.walk(x.Scrutinee, c)
	}
	for _, arm := range x.Arms {
		ac := c
		for _, name := range patternVars(arm.Pattern, nil) {
			ac = ac.bind(name, nil)
		}
		ac.arms = append(append([]string(nil), c.arms...), renderArm(arm.Pattern))
		w.walk(arm.Guard, ac)
		w.walk(arm.Body, ac)
	}
}

// literalMatch recognises `match t { "a" => …, "b" => …, _ => … }` with t a
// tracked access: each literal pattern is a comparison with a literal.
// A variable pattern would bind the value, so it is not recognised.
func (w *walker) literalMatch(x *core.Match, c ctx) bool {
	v, ok := x.Scrutinee.(*core.Var)
	if !ok {
		return false
	}
	b := c.env.lookup(v.Name)
	if b == nil || b.kind != bindAccess {
		return false
	}
	lits := map[string]bool{}
	for _, arm := range x.Arms {
		switch p := arm.Pattern.(type) {
		case *core.WildcardPattern:
		case *core.LitPattern:
			s, ok := p.Value.(string)
			if !ok {
				return false
			}
			lits[s] = true
		default:
			return false
		}
	}
	if b.acc.cmpLits == nil {
		b.acc.cmpLits = map[string][]int{}
	}
	for s := range lits {
		b.acc.cmpLits[s] = append(b.acc.cmpLits[s], line(x))
	}
	return true
}

// patternVars lists the names a pattern binds.
func patternVars(p core.CorePattern, out []string) []string {
	switch p := p.(type) {
	case *core.VarPattern:
		out = append(out, p.Name)
	case *core.ConstructorPattern:
		for _, a := range p.Args {
			out = patternVars(a, out)
		}
	case *core.TuplePattern:
		for _, a := range p.Elements {
			out = patternVars(a, out)
		}
	case *core.ListPattern:
		for _, a := range p.Elements {
			out = patternVars(a, out)
		}
		if p.Tail != nil {
			out = patternVars(*p.Tail, out)
		}
	case *core.RecordPattern:
		for _, a := range p.Fields {
			out = patternVars(a, out)
		}
	}
	return out
}

// update records `{ base | f: v, … }`.
func (w *walker) update(x *core.RecordUpdate, c ctx) {
	rec := w.nominal(x)
	if rec == "" {
		if t, ok := w.in.CoreTI.Get(x.Base.ID()); ok {
			rec = w.nominalType(t)
		}
	}
	wr := &write{rec: rec, isUpdate: true, fn: w.fn, line: line(x), fields: map[string]value{}}
	if bv, ok := x.Base.(*core.Var); ok {
		wr.base = bv.Name
		wr.facts = map[string]bool{}
		for _, f := range c.facts {
			if f.base == bv.Name {
				wr.facts[f.field] = f.val
			}
		}
	}
	w.walk(x.Base, c)
	for f, v := range x.Updates {
		wr.fields[f] = w.classify(v, rec, f, c)
	}
	w.addWrite(wr)
}

// construct records a record literal attributed to rec ("" = unattributed).
func (w *walker) construct(x *core.Record, rec string, c ctx) {
	wr := &write{rec: rec, fn: w.fn, line: line(x), fields: map[string]value{}}
	for f, v := range x.Fields {
		wr.fields[f] = w.classify(v, rec, f, c)
	}
	w.addWrite(wr)
}

func (w *walker) addWrite(wr *write) {
	if wr.rec == "" {
		for f := range wr.fields {
			w.unattributed[f]++
			w.unattrWrites[f] = true
		}
		return
	}
	w.recordKeys[wr.rec] = true
	for f, v := range wr.fields {
		if v.kind == valLit {
			switch v.lit.(type) {
			case bool:
				w.noteFieldKind(wr.rec, f, "bool")
			case string:
				w.noteFieldKind(wr.rec, f, "string")
			}
		}
	}
	w.writes = append(w.writes, wr)
}

// classify reads the atomic value written to field f of rec.
func (w *walker) classify(v core.CoreExpr, rec, f string, c ctx) value {
	switch x := v.(type) {
	case *core.Lit:
		switch x.Kind {
		case core.StringLit, core.BoolLit:
			return value{kind: valLit, lit: x.Value}
		}
		return value{}
	case *core.Var:
		b := c.env.lookup(x.Name)
		switch {
		case b == nil:
		case b.kind == bindAccess && b.acc.rec != "" && b.acc.rec == rec && b.acc.field == f:
			return value{kind: valCopy, src: b.acc}
		case b.kind == bindParam:
			return value{kind: valParam, fn: b.fn, idx: b.idx}
		}
	}
	w.walk(v, c)
	return value{}
}

// attributeByUse attributes a let-bound record literal the checker left
// structural (an argument built inline, V13 shows only annotated sites get
// the nominal type) by the nominal type CoreTI gives its uses in body. All
// nominal uses must agree; otherwise it stays unattributed.
func (w *walker) attributeByUse(name string, body core.CoreExpr) string {
	rec := ""
	conflict := false
	visit(body, func(e core.CoreExpr) {
		v, ok := e.(*core.Var)
		if !ok || v.Name != name {
			return
		}
		t, ok := w.in.CoreTI.Get(v.ID())
		if !ok {
			return
		}
		if k := w.nominalType(t); k != "" {
			if rec != "" && rec != k {
				conflict = true
			}
			rec = k
		}
	})
	if conflict {
		return ""
	}
	return rec
}

// visit calls fn on e and every sub-expression.
func visit(e core.CoreExpr, fn func(core.CoreExpr)) {
	if e == nil {
		return
	}
	fn(e)
	switch x := e.(type) {
	case *core.Let:
		visit(x.Value, fn)
		visit(x.Body, fn)
	case *core.LetRec:
		for _, b := range x.Bindings {
			visit(b.Value, fn)
		}
		visit(x.Body, fn)
	case *core.Lambda:
		visit(x.Body, fn)
	case *core.If:
		visit(x.Cond, fn)
		visit(x.Then, fn)
		visit(x.Else, fn)
	case *core.Match:
		visit(x.Scrutinee, fn)
		for _, a := range x.Arms {
			visit(a.Guard, fn)
			visit(a.Body, fn)
		}
	case *core.App:
		visit(x.Func, fn)
		for _, a := range x.Args {
			visit(a, fn)
		}
	case *core.DictApp:
		visit(x.Dict, fn)
		for _, a := range x.Args {
			visit(a, fn)
		}
	case *core.RecordAccess:
		visit(x.Record, fn)
	case *core.RecordUpdate:
		visit(x.Base, fn)
		for _, v := range x.Updates {
			visit(v, fn)
		}
	case *core.Record:
		for _, v := range x.Fields {
			visit(v, fn)
		}
	default:
		for _, ch := range children(e) {
			visit(ch, fn)
		}
	}
}

// nominal is the nominal record type CoreTI gives e, or "".
func (w *walker) nominal(e core.CoreExpr) string {
	if t, ok := w.in.CoreTI.Get(e.ID()); ok {
		return w.nominalType(t)
	}
	return ""
}

// nominalType is the NominalKey of a declared (module-qualified) type, or
// "" for a builtin, a structural record, an open row or a type variable.
// Not recursive: no cycle to guard.
func (w *walker) nominalType(t types.Type) string {
	switch t := t.(type) {
	case *types.TCon:
		if t.Module == "" {
			return ""
		}
		return types.NominalKey(t.Module, t.Name)
	case *types.TRecord:
		if t.TypeName == "" || t.TypeModule == "" {
			return ""
		}
		k := types.NominalKey(t.TypeModule, t.TypeName)
		for f, ft := range t.Fields {
			w.noteField(k, f, ft)
		}
		return k
	}
	return ""
}

// noteField remembers a field's type: "string", "bool", or "other".
func (w *walker) noteField(rec, field string, t types.Type) {
	kind := "other"
	if c, ok := t.(*types.TCon); ok && c.Module == "" && (c.Name == "string" || c.Name == "bool") {
		kind = c.Name
	}
	w.noteFieldKind(rec, field, kind)
}

func (w *walker) noteFieldKind(rec, field, kind string) {
	m := w.fieldTypes[rec]
	if m == nil {
		m = map[string]string{}
		w.fieldTypes[rec] = m
	}
	if prev, ok := m[field]; ok && prev != kind && kind == "other" {
		return
	}
	m[field] = kind
}
