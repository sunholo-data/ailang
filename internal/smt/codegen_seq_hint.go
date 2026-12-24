package smt

import (
	"fmt"
	"strings"

	"github.com/sunholo-data/ailang/internal/core"
)

// An empty list literal carries no element type of its own, but SMT-LIB is
// monomorphically sorted: `(as seq.empty (Seq X))` fixes X at the term, and Z3
// will NOT unify it with a differently-sorted sequence. Encoding every empty
// list as `(Seq Int)` therefore produces an ill-sorted term wherever the
// expected element type is anything but int, and Z3 rejects the whole query
// with a raw sort error (ailang#689).
//
// The expected sort is available at the points where a *declared* type is
// known — a record field's sort, a function's return sort — so it is threaded
// down from there as a hint. Where no hint is available the behaviour is
// unchanged, so this can only replace an ill-sorted `(Seq Int)` with the sort
// the declaration already committed to.

// seqElemSort returns the element sort of an SMT-LIB sequence sort:
// "(Seq String)" → "String", "(Seq (Seq String))" → "(Seq String)".
// The second result is false when sort is not a sequence sort.
func seqElemSort(sort string) (string, bool) {
	s := strings.TrimSpace(sort)
	if !strings.HasPrefix(s, "(Seq ") || !strings.HasSuffix(s, ")") {
		return "", false
	}
	elem := strings.TrimSpace(s[len("(Seq ") : len(s)-1])
	if elem == "" {
		return "", false
	}
	return elem, true
}

// optionElemSort returns the payload sort of an SMT-LIB Option sort:
// "(Option Int)" → "Int", "(Option (Seq Json))" → "(Seq Json)".
// The second result is false when sort is not an Option sort.
func optionElemSort(sort string) (string, bool) {
	s := strings.TrimSpace(sort)
	if !strings.HasPrefix(s, "(Option ") || !strings.HasSuffix(s, ")") {
		return "", false
	}
	elem := strings.TrimSpace(s[len("(Option ") : len(s)-1])
	if elem == "" {
		return "", false
	}
	return elem, true
}

// encodeExprWithSortHint encodes expr exactly as EncodeExpr does, except that
// empty list literals reachable from expr are given expectedSort's element sort
// instead of the Int default. The hint propagates through the constructs that
// pass a value through unchanged (if-branches, let bodies) and into list
// elements; every other expression is delegated to EncodeExpr untouched.
//
// An empty hint, or a hint that is not a sequence sort, reproduces EncodeExpr's
// behaviour exactly.
func encodeExprWithSortHint(expr core.CoreExpr, expectedSort string) (string, error) {
	if expr == nil {
		return "", fmt.Errorf("nil expression")
	}
	if expectedSort == "" {
		return EncodeExpr(expr)
	}

	// ANF hoists every literal into a temporary, so an empty list literal is
	// never syntactically AT the site whose declared type would give it an
	// element sort. Put it back there first.
	expr = inlineEmptyListBindings(expr)

	switch e := expr.(type) {
	case *core.List:
		return encodeListWithSortHint(e, expectedSort)

	case *core.Record:
		return encodeRecordWithSortHint(e, expectedSort)

	case *core.If:
		if activeCallFacts != nil {
			return encodeFactIfHint(e, expectedSort)
		}
		// Both branches produce the function's value, so both inherit the hint.
		cond, err := EncodeExpr(e.Cond)
		if err != nil {
			return "", fmt.Errorf("if condition: %w", err)
		}
		then, err := encodeExprWithSortHint(e.Then, expectedSort)
		if err != nil {
			return "", fmt.Errorf("if then: %w", err)
		}
		els, err := encodeExprWithSortHint(e.Else, expectedSort)
		if err != nil {
			return "", fmt.Errorf("if else: %w", err)
		}
		return fmt.Sprintf("(ite %s %s %s)", cond, then, els), nil

	case *core.Let:
		if activeCallFacts != nil {
			return encodeFactLetHint(e, expectedSort)
		}
		return encodeLetWithHint(e, expectedSort)

	case *core.Match:
		if activeCallFacts != nil {
			return encodeFactMatchWithHint(e, expectedSort)
		}
		return encodeMatchWithHint(e, expectedSort)

	default:
		return EncodeExpr(expr)
	}
}

// encodeListWithSortHint encodes a list literal, using expectedSort to resolve
// the element sort of an empty literal and to propagate into nested elements.
func encodeListWithSortHint(list *core.List, expectedSort string) (string, error) {
	elemSort, ok := seqElemSort(expectedSort)
	if !ok {
		// Not a sequence sort — no usable hint, so behave exactly as before.
		return encodeList(list)
	}

	if len(list.Elements) == 0 {
		return fmt.Sprintf("(as seq.empty (Seq %s))", elemSort), nil
	}

	// Non-empty: element sorts are inferable from the elements themselves, but
	// an element may ITSELF be an empty list (e.g. [[]] at list[list[string]]),
	// so the hint has to reach them too.
	encoded := make([]string, len(list.Elements))
	for i, elem := range list.Elements {
		enc, err := encodeExprWithSortHint(elem, elemSort)
		if err != nil {
			return "", fmt.Errorf("list element %d: %w", i, err)
		}
		encoded[i] = fmt.Sprintf("(seq.unit %s)", enc)
	}
	if len(encoded) == 1 {
		return encoded[0], nil
	}
	return fmt.Sprintf("(seq.++ %s)", strings.Join(encoded, " ")), nil
}

// isEmptyListLiteral reports whether expr is a literal `[]`.
func isEmptyListLiteral(expr core.CoreExpr) bool {
	l, ok := expr.(*core.List)
	return ok && len(l.Elements) == 0
}

// inlineEmptyListBindings rewrites `let x = [] in body` to `body[x := []]`
// along the ANF let-spine.
//
// The rewrite is semantically neutral: an empty list literal is a pure,
// constant, argument-free value, so substituting it for its single binding
// changes no evaluation order and duplicates no work. What it buys is
// position — after inlining, the literal sits at the record field / cons /
// element position whose declared sort can supply its element type.
//
// Shadowing is handled by SubstituteLambdaVar, which stops at any binder that
// rebinds the name.
func inlineEmptyListBindings(expr core.CoreExpr) core.CoreExpr {
	let, ok := expr.(*core.Let)
	if !ok {
		return expr
	}
	body := inlineEmptyListBindings(let.Body)
	if isEmptyListLiteral(let.Value) {
		return SubstituteLambdaVar(body, let.Name, let.Value)
	}
	if body == let.Body {
		return expr
	}
	return &core.Let{Name: let.Name, Value: let.Value, Body: body}
}

// encodeLetValue encodes a let-bound value. An empty list literal carries an
// unresolved element type (`[α]`) in Core's type info, so when ANF hoists it
// (`let $t = [] in … $other == $t …`) its sort is taken from its first binary
// use whose other operand has a known list type. Otherwise it is encoded as
// usual.
// encodeLetValueWithHint encodes a let-bound value and returns its inferred
// SMT sort (when known) so the let body can track variable sorts for record
// patterns and nested record literals.
func encodeLetValue(let *core.Let) (string, error) {
	val, _, err := encodeLetValueWithHint(let, "")
	return val, err
}

func encodeLetValueWithHint(let *core.Let, bodyExpectedSort string) (string, string, error) {
	valSort := checkedNonAnonSort(let.Value)
	if valSort == "" {
		valSort = varExpectedSortInBody(let.Name, let.Body, bodyExpectedSort)
	}
	if isEmptyListLiteral(let.Value) {
		if _, isSeq := seqElemSort(valSort); isSeq {
			return fmt.Sprintf("(as seq.empty %s)", valSort), valSort, nil
		}
		if sort := emptyListSortFromUse(let.Name, let.Body); sort != "" {
			return fmt.Sprintf("(as seq.empty %s)", sort), sort, nil
		}
	}
	valHint := ""
	if isCompoundOrRecordHintSort(valSort) {
		valHint = valSort
	}
	enc, err := encodeExprWithSortHint(let.Value, valHint)
	return enc, valSort, err
}

func isCompoundOrRecordHintSort(sort string) bool {
	switch sort {
	case "", "Int", "Bool", "String", "Real", bv64Sort:
		return false
	}
	return true
}

// varExpectedSortInBody finds an expected SMT sort for Var(name) from tail
// position (when bodyExpectedSort is set) or from a typed use site in body.
func varExpectedSortInBody(name string, body core.CoreExpr, tailSort string) string {
	if name == "" || body == nil {
		return ""
	}
	var tailCheck func(e core.CoreExpr) bool
	tailCheck = func(e core.CoreExpr) bool {
		switch x := e.(type) {
		case *core.Var:
			return x.Name == name
		case *core.If:
			return tailCheck(x.Then) || tailCheck(x.Else)
		case *core.Let:
			if x.Name == name {
				return false
			}
			return tailCheck(x.Body)
		case *core.Match:
			for _, arm := range x.Arms {
				shadowed := false
				for _, b := range patternBinders(arm.Pattern) {
					if b == name {
						shadowed = true
						break
					}
				}
				if !shadowed && tailCheck(arm.Body) {
					return true
				}
			}
		}
		return false
	}
	if tailSort != "" && tailCheck(body) {
		return tailSort
	}

	found := ""
	var walk func(e core.CoreExpr)
	walk = func(expr core.CoreExpr) {
		if found != "" || expr == nil {
			return
		}
		switch e := expr.(type) {
		case *core.Var:
			if e.Name == name {
				if s := checkedNonAnonSort(e); s != "" {
					found = s
					return
				}
			}
		case *core.App:
			var head string
			switch f := e.Func.(type) {
			case *core.Var:
				head = f.Name
			case *core.VarGlobal:
				head = f.Ref.Name
			}
			if head != "" {
				if sorts, ok := activeUserParamSorts[head]; ok && len(sorts) == len(e.Args) {
					for i, a := range e.Args {
						if v, ok := a.(*core.Var); ok && v.Name == name && sorts[i] != "" {
							found = sorts[i]
							return
						}
					}
				}
				if fields, ok := constructorFields(checkedSort(e), stripConstructorPrefix(head)); ok && len(fields) == len(e.Args) {
					for i, a := range e.Args {
						if v, ok := a.(*core.Var); ok && v.Name == name && fields[i].Sort != "" {
							found = fields[i].Sort
							return
						}
					}
				}
			}
			if s := getOrElseArgSeqSort(e, name); s != "" {
				found = s
				return
			}
			walk(e.Func)
			for _, a := range e.Args {
				walk(a)
			}
		case *core.Tuple:
			tSort := checkedSort(e)
			if tSort == "" && tailCheck(body) {
				tSort = tailSort
			}
			if comps := tupleComponentSorts(tSort); len(comps) == len(e.Elements) {
				for i, el := range e.Elements {
					if v, ok := el.(*core.Var); ok && v.Name == name && comps[i] != "" {
						found = comps[i]
						return
					}
				}
			}
			for _, el := range e.Elements {
				walk(el)
			}
		case *core.Record:
			if info, _ := recordForLiteral(e, ""); info != nil {
				for field, v := range e.Fields {
					if vv, ok := v.(*core.Var); ok && vv.Name == name && info.FieldSorts[field] != "" {
						found = info.FieldSorts[field]
						return
					}
				}
			}
			for _, v := range e.Fields {
				walk(v)
			}
		case *core.RecordUpdate:
			if info, err := lookupRecordForUpdate(e); err == nil && info != nil {
				if v, ok := e.Base.(*core.Var); ok && v.Name == name {
					found = info.SortName
					return
				}
				for field, v := range e.Updates {
					if vv, ok := v.(*core.Var); ok && vv.Name == name && info.FieldSorts[field] != "" {
						found = info.FieldSorts[field]
						return
					}
				}
			}
			walk(e.Base)
			for _, v := range e.Updates {
				walk(v)
			}
		case *core.Let:
			walk(e.Value)
			if e.Name != name {
				walk(e.Body)
			}
		case *core.If:
			walk(e.Cond)
			walk(e.Then)
			walk(e.Else)
		case *core.Match:
			walk(e.Scrutinee)
			for _, arm := range e.Arms {
				shadowed := false
				for _, b := range patternBinders(arm.Pattern) {
					if b == name {
						shadowed = true
						break
					}
				}
				if !shadowed {
					walk(arm.Guard)
					walk(arm.Body)
				}
			}
		case *core.BinOp:
			walk(e.Left)
			walk(e.Right)
		case *core.DictApp:
			for _, a := range e.Args {
				walk(a)
			}
		case *core.List:
			for _, a := range e.Elements {
				walk(a)
			}
		case *core.RecordAccess:
			walk(e.Record)
		}
	}
	walk(body)
	return found
}

// emptyListSortFromUse finds, in body, the first two-operand application with
// Var(name) as one operand and a list-typed other operand, and returns that
// list's SMT sort ("" when none is found).
func emptyListSortFromUse(name string, body core.CoreExpr) string {
	found := ""
	var walk func(e core.CoreExpr)
	sortOf := seqSortOf
	pair := func(a, b core.CoreExpr) {
		if found != "" {
			return
		}
		if v, ok := a.(*core.Var); ok && v.Name == name {
			found = sortOf(b)
		} else if v, ok := b.(*core.Var); ok && v.Name == name {
			found = sortOf(a)
		}
	}
	walk = func(expr core.CoreExpr) {
		if found != "" || expr == nil {
			return
		}
		switch e := expr.(type) {
		case *core.App:
			// A user or specialised function's argument takes its declared
			// sort, before the two-operand rule below: the [] init of
			// `_foldl_spec(xs, $t)` took the list's sort, not the accumulator's.
			if s := userCallArgSeqSort(e, name); s != "" {
				found = s
				return
			}
			if s := constructorArgSeqSort(e, name); s != "" {
				found = s
				return
			}
			if s := getOrElseArgSeqSort(e, name); s != "" {
				found = s
				return
			}
			if len(e.Args) == 2 {
				pair(e.Args[0], e.Args[1])
			}
			walk(e.Func)
			for _, a := range e.Args {
				walk(a)
			}
		case *core.DictApp:
			if len(e.Args) == 2 {
				pair(e.Args[0], e.Args[1])
			}
			for _, a := range e.Args {
				walk(a)
			}
		case *core.BinOp:
			pair(e.Left, e.Right)
			walk(e.Left)
			walk(e.Right)
		case *core.Let:
			if e.Name == name {
				walk(e.Value)
				return // shadowed below
			}
			walk(e.Value)
			walk(e.Body)
		case *core.If:
			walk(e.Cond)
			walk(e.Then)
			walk(e.Else)
		case *core.Match:
			walk(e.Scrutinee)
			for _, arm := range e.Arms {
				walk(arm.Guard)
				walk(arm.Body)
			}
		case *core.Record:
			// `{cells: $t, idx: 0}`: the field's declared sort. ANF hoists the
			// [] of a foldl accumulator or state record out of the literal,
			// where encodeRecord's own field hint cannot reach it.
			found = recordFieldSortOfVar(e, name)
			for _, v := range e.Fields {
				walk(v)
			}
		case *core.RecordUpdate:
			// `{st | buf: $t}`: the updated field's declared sort.
			if info, err := lookupRecordForUpdate(e); err == nil {
				for field, v := range e.Updates {
					if vv, ok := v.(*core.Var); ok && vv.Name == name {
						if _, isSeq := seqElemSort(info.FieldSorts[field]); isSeq {
							found = info.FieldSorts[field]
							return
						}
					}
				}
			}
			walk(e.Base)
			for _, v := range e.Updates {
				walk(v)
			}
		}
	}
	walk(body)
	return found
}

// recordFieldSortOfVar is the declared sort of the field of rec whose value is
// Var(name), when rec's field set names a declared record ("" otherwise).
func recordFieldSortOfVar(rec *core.Record, name string) string {
	info, _ := recordForLiteral(rec, "")
	if info == nil {
		return ""
	}
	for field, v := range rec.Fields {
		if vv, ok := v.(*core.Var); ok && vv.Name == name {
			if _, isSeq := seqElemSort(info.FieldSorts[field]); isSeq {
				return info.FieldSorts[field]
			}
		}
	}
	return ""
}

// constructorFieldSeqSort is field i's sort when ctor belongs to exactly one
// declared, non-parametric ADT and that field is a sequence. An empty list
// literal in that position has no element type of its own (Core types it
// [α]), and defaulting to (Seq Int) made Z3 reject the script: JArray([])
// was an ERROR. A hoisted `let xs = [] in JArray(xs)` reaches it too, once
// inlineEmptyListBindings has put the literal back in place. A parametric
// ADT's field sort is a type parameter, so it is left to the caller's default.
func constructorFieldSeqSort(ctor string, i int) string {
	c := activeADTContext
	if c == nil {
		return ""
	}
	found := ""
	for owner, variants := range c.adts {
		for _, v := range variants {
			if v.Name != ctor {
				continue
			}
			if found != "" || len(c.params[owner]) > 0 || i >= len(v.Fields) {
				return "" // ambiguous, parametric or out of range
			}
			if _, isSeq := seqElemSort(v.Fields[i].Sort); !isSeq {
				return ""
			}
			found = v.Fields[i].Sort
		}
	}
	return found
}

// seqSortOf returns expr's SMT sequence sort from its elaborated type, or ""
// when it has none or is not a list (an empty list literal is typed [α]).
func seqSortOf(expr core.CoreExpr) string {
	if t := hofExprType(expr); t != nil {
		if s, err := MapType(t); err == nil {
			if _, isSeq := seqElemSort(s); isSeq {
				return s
			}
		}
	}
	return ""
}

// activeUserParamSorts maps each user function the current EncodeFunction can
// call to its parameters' SMT sorts ("" for one without), from the surface
// signatures. Set by EncodeFunction.
var activeUserParamSorts map[string][]string

// setUserParamSorts installs activeUserParamSorts from surface parameters and
// returns the function restoring the previous table.
func setUserParamSorts(params map[string][]FunctionParam) func() {
	previous := activeUserParamSorts
	table := make(map[string][]string, len(params))
	for name, ps := range params {
		sorts := make([]string, len(ps))
		for i, p := range ps {
			if p.Type != nil {
				if s, err := MapType(p.Type); err == nil {
					sorts[i] = s
				}
			}
		}
		table[name] = sorts
	}
	activeUserParamSorts = table
	return func() { activeUserParamSorts = previous }
}

// userCallArgSeqSort is the declared list sort of the parameter that Var(name)
// is passed as, when app calls a user function: `mkTableFull([], [], c)`,
// whose [] ANF hoisted into lets that defaulted to (Seq Int), a Z3 ERROR
// against the callee's (Seq (Seq TableCell)).
func userCallArgSeqSort(app *core.App, name string) string {
	var head string
	switch f := app.Func.(type) {
	case *core.Var:
		head = f.Name
	case *core.VarGlobal:
		head = f.Ref.Name
	default:
		return ""
	}
	sorts, ok := activeUserParamSorts[head]
	if !ok || len(sorts) != len(app.Args) {
		return ""
	}
	for i, a := range app.Args {
		if v, ok := a.(*core.Var); ok && v.Name == name {
			if _, isSeq := seqElemSort(sorts[i]); isSeq {
				return sorts[i]
			}
		}
	}
	return ""
}

// registerSpecParamSorts records a map/filter/foldl specialisation's
// parameter sorts, read from its top-level definition, so a [] passed to it
// takes the declared sort (userCallArgSeqSort).
func registerSpecParamSorts(spec SpecializationResult) {
	if activeUserParamSorts == nil {
		return
	}
	for _, decl := range spec.Declarations {
		for _, head := range []string{"(define-fun ", "(declare-fun "} {
			if !strings.HasPrefix(decl, head+spec.TopLevelName+" ") {
				continue
			}
			es, err := ParseSExprs(decl)
			if err != nil || len(es) == 0 || len(es[0].List) < 4 {
				return
			}
			var sorts []string
			for _, p := range es[0].List[2].List {
				if head == "(define-fun " && len(p.List) == 2 {
					sorts = append(sorts, p.List[1].String())
				} else if head == "(declare-fun " {
					sorts = append(sorts, p.String())
				}
			}
			activeUserParamSorts[spec.TopLevelName] = sorts
			return
		}
	}
}

// constructorArgSeqSort is the list sort of the constructor field that the
// variable name is passed as, in a constructor application app, at app's
// checked type: `Ok($t)` building a Result[[{name, answer}], DecideError]
// gives (Seq Record_answer_name). A parametric constructor has no field sort
// of its own (constructorFieldSeqSort declines it), and the [] defaulted to
// (Seq Int), a Z3 ERROR. "" when app is not a constructor application (a
// user call is userCallArgSeqSort's, and its result type has no such
// constructor).
func constructorArgSeqSort(app *core.App, name string) string {
	var ctor string
	switch f := app.Func.(type) {
	case *core.VarGlobal:
		ctor = f.Ref.Name
	case *core.Var:
		ctor = f.Name
	default:
		return ""
	}
	fields, ok := constructorFields(checkedSort(app), stripConstructorPrefix(ctor))
	if !ok || len(fields) != len(app.Args) {
		return ""
	}
	for i, a := range app.Args {
		if v, isVar := a.(*core.Var); isVar && v.Name == name {
			return fields[i].Sort
		}
	}
	return ""
}

// getOrElseArgSeqSort is the sequence sort of the default argument (arg 1) of
// std/option.getOrElse(opt, default), taken from opt's Option payload sort
// (or the call's own checked list sort). When ANF hoists `[]` out of
// `getOrElse(getArray(doc, "k"), [])`, the two-operand rule cannot match
// because arg 0 is `(Option (Seq Json))`, not `(Seq Json)`.
func getOrElseArgSeqSort(app *core.App, name string) string {
	if len(app.Args) != 2 {
		return ""
	}
	vg, ok := app.Func.(*core.VarGlobal)
	if !ok {
		return ""
	}
	if builtin, mapped := ResolveStdlibToBuiltin(vg.Ref.Module, vg.Ref.Name); !mapped || builtin != optGetOrElse {
		return ""
	}
	v, isVar := app.Args[1].(*core.Var)
	if !isVar || v.Name != name {
		return ""
	}
	if elem, ok := optionElemSort(checkedSort(app.Args[0])); ok {
		if _, isSeq := seqElemSort(elem); isSeq {
			return elem
		}
	}
	return seqSortOf(app)
}
